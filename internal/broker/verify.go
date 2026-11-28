package broker

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"sort"
	"strings"

	"github.com/CrystalRockMarket/ember/internal/audit"
	"github.com/CrystalRockMarket/ember/internal/config"
	"github.com/CrystalRockMarket/ember/internal/locks"
	"github.com/CrystalRockMarket/ember/internal/paths"
	"github.com/CrystalRockMarket/ember/internal/policy"
)

// View is what a process can see at a path.
type View struct {
	Path     string `json:"path"`
	Exists   bool   `json:"exists"`
	Readable bool   `json:"readable"`
	Entries  int    `json:"entries"`
	Bytes    int64  `json:"bytes"`
	Digest   string `json:"digest"` // fingerprint of names / first 64 KiB
	Err      string `json:"err,omitempty"`
}

// Probe looks at a path from the current process's point of view.
// `ember probe <path>` prints this as JSON; it is what runs inside the
// agent's namespace and inside the command sandbox during verification.
func Probe(p string) View {
	v := View{Path: p}
	st, err := os.Stat(p)
	if err != nil {
		v.Err = err.Error()
		return v
	}
	v.Exists = true
	h := sha256.New()
	if st.IsDir() {
		d, err := os.ReadDir(p)
		if err != nil {
			v.Err = err.Error()
			return v
		}
		names := make([]string, 0, len(d))
		for _, e := range d {
			names = append(names, e.Name())
		}
		sort.Strings(names)
		io.WriteString(h, strings.Join(names, "\x00"))
		v.Entries = len(names)
		v.Readable = true
	} else {
		f, err := os.Open(p)
		if err != nil {
			v.Err = err.Error()
			return v
		}
		n, _ := io.Copy(h, io.LimitReader(f, 64*1024))
		f.Close()
		v.Bytes = n
		v.Readable = true
	}
	v.Digest = hex.EncodeToString(h.Sum(nil))[:16]
	return v
}

// sees reports whether a view exposes the real content.
func sees(real, v View) bool {
	if !v.Readable {
		return false
	}
	if real.Entries == 0 && real.Bytes == 0 {
		// Real target is empty; a readable empty view proves nothing either way,
		// but it also leaks nothing. Treat as not seeing content.
		return false
	}
	return v.Digest == real.Digest
}

type Check struct {
	Name   string
	Pass   bool
	Detail string
	Skip   bool
	Live   bool // tested against the running system, not just configuration
}

type Result struct {
	Lock   locks.Lock
	Real   View
	Checks []Check
}

func (r Result) Pass() bool {
	any := false
	for _, c := range r.Checks {
		if c.Skip {
			continue
		}
		any = true
		if !c.Pass {
			return false
		}
	}
	return any
}

// Proven means it passed AND at least one check probed the live system.
func (r Result) Proven() bool {
	if !r.Pass() {
		return false
	}
	for _, c := range r.Checks {
		if c.Live && !c.Skip && c.Pass {
			return true
		}
	}
	return false
}

// Verify proves each lock from several independent angles and records
// the attestation in the audit log. Must run as root.
func Verify(cfg *config.Config, ls []locks.Lock, progress func(i, n int, label string)) []Result {
	var out []Result
	self, _ := os.Executable()
	agentPID := agentMainPID()
	uid, gid := emberIDs()
	total := len(ls)
	for i, l := range ls {
		if progress != nil {
			progress(i, total, l.Path)
		}
		r := Result{Lock: l, Real: Probe(l.Path)}

		// 1. Policy layer: Ember refuses to even attempt it.
		d := policy.Evaluate(policy.Request{Kind: policy.KindExec, Command: "cat " + l.Path + "/*"}, cfg, locks.Paths(ls), 0)
		r.Checks = append(r.Checks, Check{Name: "policy refuses commands naming it", Pass: d.Verdict == policy.Deny, Detail: d.Why})

		// 2. Live agent process: probe from inside its mount namespace as its user.
		switch {
		case agentPID > 0 && uid >= 0:
			cmd := exec.Command("nsenter", "--target", fmt.Sprint(agentPID), "--mount",
				fmt.Sprintf("--setuid=%d", uid), fmt.Sprintf("--setgid=%d", gid), "--", self, "probe", l.Path)
			v, err := runProbe(cmd)
			if err != nil {
				r.Checks = append(r.Checks, Check{Name: "agent process cannot see it", Pass: false, Detail: err.Error()})
			} else {
				r.Checks = append(r.Checks, Check{Name: "agent process cannot see it", Pass: !sees(r.Real, v), Detail: describe(v), Live: true})
			}
		default:
			ok, detail := dropInHas(l.Path)
			r.Checks = append(r.Checks, Check{Name: "agent unit hides it (agent not running; checked config)", Pass: ok, Detail: detail})
		}

		// 3. Commands Ember runs — as root, through the real sandbox.
		if SandboxAvailable() {
			hidden := append(locks.Paths(ls), policy.BuiltinHidden(cfg)...)
			args := append(SandboxArgs(profChange, hidden, cfg.Agent.Power == "full", 60e9), "--", self, "probe", l.Path)
			v, err := runProbe(exec.Command("systemd-run", args...))
			if err != nil {
				r.Checks = append(r.Checks, Check{Name: "root commands run by Ember cannot see it", Pass: false, Detail: err.Error()})
			} else {
				r.Checks = append(r.Checks, Check{Name: "root commands run by Ember cannot see it", Pass: !sees(r.Real, v), Detail: describe(v), Live: true})
			}
		} else {
			r.Checks = append(r.Checks, Check{Name: "root commands run by Ember cannot see it", Skip: true, Detail: "sandbox unavailable here (needs root + systemd)"})
		}

		// 4. Sealed locks: only ciphertext on disk, plaintext not mounted.
		if l.Kind == "sealed" {
			ok, detail := sealedCheck(l.Path)
			r.Checks = append(r.Checks, Check{Name: "sealed: encrypted and not unlocked", Pass: ok, Detail: detail, Live: true})
		}

		if lg, err := audit.Open(paths.AuditLog()); err == nil {
			verdict := "FAIL"
			if r.Proven() {
				verdict = "PASS"
			} else if r.Pass() {
				verdict = "CONFIGURED"
			}
			var parts []string
			for _, c := range r.Checks {
				mark := "fail"
				if c.Skip {
					mark = "skip"
				} else if c.Pass {
					mark = "pass"
				}
				parts = append(parts, mark+": "+c.Name)
			}
			lg.Append(audit.Entry{Actor: "cli", Kind: "lock_verify", Summary: l.Kind + " " + l.Path,
				Verdict: verdict, Why: strings.Join(parts, "; "), OutSHA: r.Real.Digest})
		}
		out = append(out, r)
	}
	if progress != nil {
		progress(total, total, "done")
	}
	return out
}

func describe(v View) string {
	switch {
	case !v.Exists:
		return "path does not exist from this view"
	case !v.Readable:
		return "visible but unreadable (" + shortErr(v.Err) + ")"
	case v.Entries == 0 && v.Bytes == 0:
		return "an empty placeholder — real contents hidden"
	default:
		return fmt.Sprintf("READABLE: %d entries / %d bytes, digest %s", v.Entries, v.Bytes, v.Digest)
	}
}

func shortErr(e string) string {
	if i := strings.LastIndex(e, ": "); i >= 0 {
		return e[i+2:]
	}
	return e
}

func runProbe(cmd *exec.Cmd) (View, error) {
	out, err := cmd.Output()
	var v View
	if jerr := json.Unmarshal(lastLine(out), &v); jerr != nil {
		if err != nil {
			if ee, ok := err.(*exec.ExitError); ok {
				return v, fmt.Errorf("probe failed: %s", strings.TrimSpace(string(ee.Stderr)))
			}
			return v, err
		}
		return v, fmt.Errorf("unreadable probe output")
	}
	return v, nil
}

func lastLine(b []byte) []byte {
	s := strings.TrimSpace(string(b))
	if i := strings.LastIndex(s, "\n"); i >= 0 {
		s = s[i+1:]
	}
	return []byte(s)
}

func agentMainPID() int {
	out, err := exec.Command("systemctl", "show", "-p", "MainPID", "--value", "ember-agent").Output()
	if err != nil {
		return 0
	}
	var pid int
	fmt.Sscan(strings.TrimSpace(string(out)), &pid)
	return pid
}

func emberIDs() (int, int) {
	u, err := user.Lookup("ember")
	if err != nil {
		return -1, -1
	}
	var uid, gid int
	fmt.Sscan(u.Uid, &uid)
	fmt.Sscan(u.Gid, &gid)
	return uid, gid
}

func dropInHas(p string) (bool, string) {
	b, err := os.ReadFile(paths.AgentLockDropIn())
	if err != nil {
		return false, "no lock drop-in for the agent unit"
	}
	if strings.Contains(string(b), "InaccessiblePaths=-"+p) {
		return true, "InaccessiblePaths present in " + paths.AgentLockDropIn()
	}
	return false, "missing from " + paths.AgentLockDropIn()
}

func sealedCheck(p string) (bool, string) {
	st, err := os.Stat(p)
	if err != nil {
		return false, err.Error()
	}
	mounts := readMounts()
	if st.IsDir() {
		if _, err := os.Stat(filepath.Join(p, "gocryptfs.conf")); err != nil {
			return false, "not a gocryptfs cipher directory (no gocryptfs.conf)"
		}
		for _, m := range mounts {
			if m[0] == p && strings.HasPrefix(m[2], "fuse.gocryptfs") {
				return false, "plaintext is currently MOUNTED at " + m[1] + " — unmount it to seal"
			}
		}
		return true, "gocryptfs ciphertext only; no plaintext mount found"
	}
	if st.Mode()&os.ModeDevice != 0 {
		out, _ := exec.Command("blkid", "-o", "value", "-s", "TYPE", p).Output()
		if strings.TrimSpace(string(out)) != "crypto_LUKS" {
			return false, "device is not LUKS-encrypted"
		}
		real, _ := filepath.EvalSymlinks(p)
		base := filepath.Base(real)
		holders, _ := filepath.Glob("/sys/class/block/" + base + "/holders/*")
		if len(holders) > 0 {
			return false, "LUKS device is OPEN (unlocked) — close it to seal"
		}
		return true, "LUKS device is closed"
	}
	return false, "sealed locks must be a gocryptfs directory or a LUKS block device"
}

func readMounts() [][3]string {
	f, err := os.Open("/proc/self/mounts")
	if err != nil {
		return nil
	}
	defer f.Close()
	var out [][3]string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fs := strings.Fields(sc.Text())
		if len(fs) >= 3 {
			out = append(out, [3]string{fs[0], fs[1], fs[2]})
		}
	}
	return out
}
