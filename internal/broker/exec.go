// Package broker is the only part of Ember that runs as root.
//
// The AI agent runs as the unprivileged "ember" user. When it wants to do
// anything, it sends a Request over a unix socket. The broker:
//
//  1. checks the caller's real uid (SO_PEERCRED) — only root or ember,
//  2. re-reads the root-owned config and locks itself,
//  3. evaluates the request with the policy package,
//  4. runs allowed work inside a systemd-run sandbox that hides every
//     locked path and protects Ember's own files,
//  5. writes the outcome to the hash-chained audit log.
package broker

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/CrystalRockMarket/ember/internal/audit"
	"github.com/CrystalRockMarket/ember/internal/config"
	"github.com/CrystalRockMarket/ember/internal/locks"
	"github.com/CrystalRockMarket/ember/internal/paths"
	"github.com/CrystalRockMarket/ember/internal/policy"
)

type Response struct {
	Decision policy.Decision `json:"decision"`
	Ran      bool            `json:"ran"`
	Exit     int             `json:"exit"`
	Output   string          `json:"output"`
	Sandbox  string          `json:"sandbox"`
	Duration string          `json:"duration"`
	AuditSeq int64           `json:"audit_seq"`
	Error    string          `json:"error,omitempty"`
}

type profile int

const (
	profRead   profile = iota // kernel-enforced read-only
	profChange                // may write, cannot touch locks or Ember, no CAP_SYS_ADMIN below full
	profPkg                   // package management: locks still hidden, fewer restrictions
)

// SandboxAvailable reports whether systemd-run sandboxing can be used.
func SandboxAvailable() bool {
	if os.Geteuid() != 0 {
		return false
	}
	if _, err := os.Stat("/run/systemd/system"); err != nil {
		return false
	}
	_, err := exec.LookPath("systemd-run")
	return err == nil
}

func unsafeDirectAllowed() bool {
	return paths.DevMode() || os.Getenv("EMBER_UNSAFE_NO_SANDBOX") == "1"
}

// Execute evaluates and (if allowed) performs a request. callerIsRoot
// must come from the kernel (SO_PEERCRED or os.Geteuid), never from the
// request itself.
func Execute(req policy.Request, cfg *config.Config, callerIsRoot bool) Response {
	if !callerIsRoot {
		req.Approved = false // only a human with root can approve
	}
	ls, err := locks.Load()
	if err != nil {
		return Response{Error: "cannot read locks: " + err.Error(), Decision: policy.Decision{Verdict: policy.Deny, Why: "locks unreadable"}}
	}
	lockPaths := locks.Paths(ls)
	now := time.Now()
	d := policy.Evaluate(req, cfg, lockPaths, now.Hour()*60+now.Minute())
	if req.Kind == policy.KindProbe && !callerIsRoot {
		d = policy.Decision{Verdict: policy.Deny, Risk: policy.RiskForbidden, Why: "probes are for root only"}
	}
	resp := Response{Decision: d}
	if d.Verdict == policy.Allow {
		argv, prof, timeout, err := plan(req, d)
		if err != nil {
			resp.Error = err.Error()
		} else {
			full := cfg.Agent.Power == "full"
			hidden := append(lockPaths, policy.BuiltinHidden(cfg)...)
			if prof == profPkg {
				hidden = lockPaths // dpkg scripts may legitimately need shadow etc.
			}
			start := time.Now()
			out, code, sb, rerr := run(argv, prof, hidden, full, timeout)
			resp.Ran = rerr == nil || code >= 0
			resp.Exit, resp.Output, resp.Sandbox = code, out, sb
			resp.Duration = time.Since(start).Round(time.Millisecond).String()
			if rerr != nil {
				resp.Error = rerr.Error()
			}
		}
	}
	if lg, err := audit.Open(paths.AuditLog()); err == nil {
		e := audit.Entry{Actor: nz(req.Actor, "agent"), Kind: string(req.Kind), Summary: trunc(req.Summary(), 300),
			Reason: trunc(req.Reason, 300), Verdict: string(d.Verdict), Risk: string(d.Risk), Why: d.Why,
			Sandbox: resp.Sandbox, Duration: resp.Duration}
		if resp.Ran {
			code := resp.Exit
			e.Exit = &code
			e.OutSHA = audit.HashOutput(resp.Output)
		}
		if ent, err := lg.Append(e); err == nil {
			resp.AuditSeq = ent.Seq
		}
	}
	return resp
}

func plan(r policy.Request, d policy.Decision) ([]string, profile, time.Duration, error) {
	min := time.Minute
	switch r.Kind {
	case policy.KindExec:
		p := profChange
		if d.ReadOnly {
			p = profRead
		}
		return []string{"/bin/sh", "-c", r.Command}, p, 5 * min, nil
	case policy.KindReadFile:
		return []string{"head", "-c", "65536", "--", r.Path}, profRead, min, nil
	case policy.KindService:
		if strings.HasPrefix(r.Unit, "-") {
			return nil, 0, 0, fmt.Errorf("invalid unit")
		}
		p := profChange
		if r.Action == "status" {
			return []string{"systemctl", "status", "--no-pager", "-l", r.Unit}, profRead, min, nil
		}
		return []string{"systemctl", r.Action, r.Unit}, p, 3 * min, nil
	case policy.KindKill:
		return []string{"kill", "-s", strings.ToUpper(nz(r.Signal, "TERM")), strconv.Itoa(r.PID)}, profChange, min, nil
	case policy.KindRenice:
		return []string{"renice", "-n", "10", "-p", strconv.Itoa(r.PID)}, profChange, min, nil
	case policy.KindAptClean:
		return []string{"/bin/sh", "-c", "apt-get clean && apt-get -y autoclean"}, profPkg, 5 * min, nil
	case policy.KindJournalTrim:
		return []string{"journalctl", "--vacuum-size=500M"}, profChange, 5 * min, nil
	case policy.KindAptSecurity:
		script := holdSelf + `apt-get update -q
if command -v unattended-upgrade >/dev/null 2>&1; then
  unattended-upgrade -v
else
  pkgs=$(apt-get -s upgrade | awk '/^Inst / && /-security/ && $2 != "ember" {print $2}')
  [ -n "$pkgs" ] && apt-get install -y -q --only-upgrade $pkgs || echo "no security updates pending"
fi`
		return []string{"/bin/sh", "-c", script}, profPkg, 45 * min, nil
	case policy.KindAptUpgrade:
		return []string{"/bin/sh", "-c", holdSelf + "apt-get update -q && apt-get -y -q -o Dpkg::Options::=--force-confold upgrade"}, profPkg, 60 * min, nil
	case policy.KindReboot:
		return []string{"systemctl", "reboot"}, profPkg, min, nil
	case policy.KindProbe:
		self, err := os.Executable()
		if err != nil {
			self = paths.SelfBinary()
		}
		return []string{self, "probe", r.Path}, profChange, min, nil
	}
	return nil, 0, 0, fmt.Errorf("no plan for %s", r.Kind)
}

// holdSelf keeps apt from upgrading Ember itself from inside Ember's
// sandbox (its own files are read-only there, so dpkg would fail). The
// hold is released afterwards unless you had already held the package.
const holdSelf = `set -e
if dpkg -s ember >/dev/null 2>&1 && ! apt-mark showhold | grep -qx ember; then
  apt-mark hold ember >/dev/null; trap 'apt-mark unhold ember >/dev/null' EXIT
fi
`

var protectedFiles = []string{
	"/etc/ember", "/usr/bin/ember", "/var/log/ember", "/var/lib/ember",
	"/etc/systemd/system/ember-agent.service.d",
	"/etc/systemd/system/ember-agent.service", "/etc/systemd/system/ember-broker.service",
	"/lib/systemd/system/ember-agent.service", "/lib/systemd/system/ember-broker.service",
	"/usr/lib/systemd/system/ember-agent.service", "/usr/lib/systemd/system/ember-broker.service",
}

// SandboxArgs builds the systemd-run argument list. Exported so `ember
// lock verify` and the docs can show exactly what is enforced.
func SandboxArgs(prof profile, hidden []string, full bool, timeout time.Duration) []string {
	a := []string{"--quiet", "--pipe", "--wait", "--collect", "--service-type=exec",
		"-p", "RuntimeMaxSec=" + strconv.Itoa(int(timeout.Seconds())),
		"-p", "WorkingDirectory=/",
		"--setenv=DEBIAN_FRONTEND=noninteractive", "--setenv=NEEDRESTART_MODE=l",
		"--setenv=PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin",
		"--setenv=SYSTEMD_PAGER=", "--setenv=PAGER=cat",
	}
	for _, h := range hidden {
		a = append(a, "-p", "InaccessiblePaths=-"+h)
	}
	switch prof {
	case profRead:
		// No capabilities at all. In particular CAP_DAC_READ_SEARCH previously
		// let a misclassified read open root-only files. Root still owns its
		// own readable files; anything else must be explicitly visible.
		// The lock probe runs in profChange, never here, so it does not need
		// this capability either.
		a = append(a,
			"-p", "ProtectSystem=strict", "-p", "ProtectHome=read-only", "-p", "PrivateTmp=yes",
			"-p", "PrivateDevices=yes", "-p", "ProtectKernelTunables=yes", "-p", "ProtectKernelModules=yes",
			"-p", "ProtectControlGroups=yes", "-p", "ProtectClock=yes", "-p", "NoNewPrivileges=yes",
			"-p", "RestrictSUIDSGID=yes", "-p", "CapabilityBoundingSet=",
			// A misjudged read must not be able to exfiltrate. Unix sockets and
			// netlink stay available for systemctl/ip/ss; all IP traffic is
			// denied in both directions.
			"-p", "RestrictAddressFamilies=AF_UNIX AF_NETLINK AF_INET AF_INET6",
			"-p", "IPAddressDeny=any",
			"-p", "SystemCallFilter=~@reboot @module @mount @swap @raw-io @clock @cpu-emulation kill tkill tgkill pidfd_send_signal",
		)
	case profChange, profPkg:
		for _, f := range protectedFiles {
			a = append(a, "-p", "ReadOnlyPaths=-"+f)
		}
		if !full && prof == profChange {
			a = append(a,
				"-p", "CapabilityBoundingSet=~CAP_SYS_ADMIN CAP_SYS_MODULE CAP_SYS_RAWIO CAP_SYS_BOOT CAP_MAC_ADMIN CAP_MAC_OVERRIDE CAP_LINUX_IMMUTABLE",
				"-p", "SystemCallFilter=~@mount @module @reboot @swap",
				"-p", "ProtectKernelModules=yes",
			)
		}
	}
	return a
}

func run(argv []string, prof profile, hidden []string, full bool, timeout time.Duration) (string, int, string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout+30*time.Second)
	defer cancel()
	var cmd *exec.Cmd
	sandbox := "systemd-run"
	switch {
	case SandboxAvailable():
		args := append(SandboxArgs(prof, hidden, full, timeout), "--")
		cmd = exec.CommandContext(ctx, "systemd-run", append(args, argv...)...)
	case unsafeDirectAllowed():
		sandbox = "none (dev mode)"
		cmd = exec.CommandContext(ctx, argv[0], argv[1:]...)
		cmd.Env = append(os.Environ(), "DEBIAN_FRONTEND=noninteractive", "PAGER=cat", "SYSTEMD_PAGER=")
	default:
		return "", -1, "unavailable", fmt.Errorf("sandbox unavailable (needs root + systemd); refusing to run unsandboxed")
	}
	var buf bytes.Buffer
	cmd.Stdout, cmd.Stderr = &capWriter{&buf, 512 * 1024}, &capWriter{&buf, 512 * 1024}
	err := cmd.Run()
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code, err = ee.ExitCode(), nil
		} else {
			code = -1
		}
	}
	if ctx.Err() == context.DeadlineExceeded {
		return clip(buf.String()), 124, sandbox, fmt.Errorf("timed out after %s", timeout)
	}
	return clip(buf.String()), code, sandbox, err
}

type capWriter struct {
	b   *bytes.Buffer
	max int
}

func (w *capWriter) Write(p []byte) (int, error) {
	if room := w.max - w.b.Len(); room > 0 {
		if len(p) > room {
			w.b.Write(p[:room])
		} else {
			w.b.Write(p)
		}
	}
	return len(p), nil
}

// clip keeps output small enough for an LLM: head and tail.
func clip(s string) string {
	const head, tail = 24000, 8000
	if len(s) <= head+tail {
		return s
	}
	return s[:head] + fmt.Sprintf("\n… [%d bytes omitted] …\n", len(s)-head-tail) + s[len(s)-tail:]
}

func nz(s, d string) string {
	if s == "" {
		return d
	}
	return s
}

func trunc(s string, n int) string {
	if len(s) > n {
		return s[:n] + "…"
	}
	return s
}
