package broker

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"github.com/CrystalRockMarket/ember/internal/config"
	"github.com/CrystalRockMarket/ember/internal/paths"
	"github.com/CrystalRockMarket/ember/internal/policy"
)

// Serve runs the privileged broker until the listener fails.
func Serve() error {
	sock := paths.BrokerSocket()
	if err := os.MkdirAll(filepath.Dir(sock), 0o750); err != nil {
		return err
	}
	emberUID, emberGID := -1, -1
	if u, err := user.Lookup("ember"); err == nil {
		emberUID, _ = strconv.Atoi(u.Uid)
		emberGID, _ = strconv.Atoi(u.Gid)
		os.Chown(filepath.Dir(sock), 0, emberGID)
	} else if !paths.DevMode() {
		return fmt.Errorf("system user 'ember' does not exist (reinstall the package or run: adduser --system --group ember)")
	}
	os.MkdirAll(paths.LogDir(), 0o750)
	paths.GroupEmber(paths.LogDir())
	os.Remove(sock)
	ln, err := net.Listen("unix", sock)
	if err != nil {
		return err
	}
	defer ln.Close()
	if emberGID >= 0 {
		os.Chown(sock, 0, emberGID)
	}
	os.Chmod(sock, 0o660)
	log.Printf("ember broker listening on %s (sandbox available: %v)", sock, SandboxAvailable())
	for {
		c, err := ln.Accept()
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return nil
			}
			log.Printf("accept: %v", err)
			time.Sleep(100 * time.Millisecond)
			continue
		}
		go handle(c.(*net.UnixConn), emberUID)
	}
}

func peerUID(c *net.UnixConn) (int, error) {
	raw, err := c.SyscallConn()
	if err != nil {
		return -1, err
	}
	var cred *syscall.Ucred
	var cerr error
	raw.Control(func(fd uintptr) {
		cred, cerr = syscall.GetsockoptUcred(int(fd), syscall.SOL_SOCKET, syscall.SO_PEERCRED)
	})
	if cerr != nil {
		return -1, cerr
	}
	return int(cred.Uid), nil
}

func handle(c *net.UnixConn, emberUID int) {
	defer c.Close()
	uid, err := peerUID(c)
	if err != nil {
		return
	}
	isRoot := uid == 0
	if !isRoot && uid != emberUID && !(paths.DevMode() && uid == os.Getuid()) {
		json.NewEncoder(c).Encode(Response{Error: "permission denied: only root and the ember user may use the broker"})
		return
	}
	c.SetReadDeadline(time.Now().Add(30 * time.Second))
	line, err := bufio.NewReaderSize(c, 1<<20).ReadBytes('\n')
	if err != nil && len(line) == 0 {
		return
	}
	var req policy.Request
	if err := json.Unmarshal(line, &req); err != nil {
		json.NewEncoder(c).Encode(Response{Error: "bad request"})
		return
	}
	// The broker trusts nothing from the agent: it loads its own config.
	cfg, err := config.Load()
	if err != nil {
		json.NewEncoder(c).Encode(Response{Error: "config error: " + err.Error()})
		return
	}
	if !isRoot {
		req.Actor = "agent"
	}
	resp := Execute(req, cfg, isRoot)
	c.SetWriteDeadline(time.Now().Add(30 * time.Second))
	json.NewEncoder(c).Encode(resp)
}

// Call sends one request to the broker.
func Call(req policy.Request) (Response, error) {
	c, err := net.DialTimeout("unix", paths.BrokerSocket(), 3*time.Second)
	if err != nil {
		return Response{}, fmt.Errorf("broker not reachable (%w) — is ember-broker running?", err)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(65 * time.Minute))
	if err := json.NewEncoder(c).Encode(req); err != nil {
		return Response{}, err
	}
	var resp Response
	if err := json.NewDecoder(c).Decode(&resp); err != nil {
		return Response{}, fmt.Errorf("broker reply: %w", err)
	}
	return resp, nil
}

// BrokerUp reports whether the socket answers.
func BrokerUp() bool {
	c, err := net.DialTimeout("unix", paths.BrokerSocket(), time.Second)
	if err != nil {
		return false
	}
	c.Close()
	return true
}

// Doer performs requests: via the broker, or directly when we are root.
type Doer interface {
	Do(req policy.Request) (Response, error)
}

type viaBroker struct{}

func (viaBroker) Do(r policy.Request) (Response, error) { return Call(r) }

type direct struct{ cfg *config.Config }

func (d direct) Do(r policy.Request) (Response, error) {
	return Execute(r, d.cfg, os.Geteuid() == 0), nil
}

// NewDoer picks the right path: root CLI runs directly (same policy and
// sandbox); everything else goes through the broker; dev mode falls back
// to direct execution when no broker is running.
func NewDoer(cfg *config.Config) Doer {
	if os.Geteuid() == 0 {
		return direct{cfg}
	}
	if BrokerUp() || !paths.DevMode() {
		return viaBroker{}
	}
	return direct{cfg}
}
