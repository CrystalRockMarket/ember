// Package policy decides what Ember is allowed to do.
//
// Every action Ember wants to take — from the agent, from chat, from the
// LLM — is expressed as a Request and passes through Evaluate. The broker
// (which runs as root) re-evaluates every request itself, from its own
// copy of the config; the agent cannot vouch for its own requests.
package policy

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/CrystalRockMarket/ember/internal/config"
)

type Level int

const (
	Observe Level = iota
	Advise
	Maintain
	Admin
	Full
)

var levelNames = []string{"observe", "advise", "maintain", "admin", "full"}

func (l Level) String() string { return levelNames[l] }

func ParseLevel(s string) (Level, error) {
	for i, n := range levelNames {
		if strings.EqualFold(s, n) {
			return Level(i), nil
		}
	}
	return Observe, fmt.Errorf("unknown power level %q (observe, advise, maintain, admin, full)", s)
}

// LevelBlurb is shown by `ember power`.
var LevelBlurb = map[Level]string{
	Observe:  "Read-only. Watches, explains and reports. Changes nothing.",
	Advise:   "Read-only, plus proposes fixes that you approve one by one.",
	Maintain: "Routine self-healing: restarts failed services, tames runaway processes, cleans caches, applies security updates.",
	Admin:    "Runs most admin commands on its own. Destructive commands still need your approval.",
	Full:     "Top-down control. Only the hard safety denylist and your locks still apply.",
}

type Kind string

const (
	KindExec        Kind = "exec"         // shell command
	KindReadFile    Kind = "read_file"    // read a file
	KindService     Kind = "service"      // systemctl restart/start/stop/reload <unit>
	KindKill        Kind = "kill"         // signal a process
	KindRenice      Kind = "renice"       // lower a process's priority
	KindAptSecurity Kind = "apt_security" // install pending security updates
	KindAptUpgrade  Kind = "apt_upgrade"  // full apt upgrade
	KindAptClean    Kind = "apt_clean"    // apt-get clean / autoclean
	KindJournalTrim Kind = "journal_trim" // journalctl --vacuum-size
	KindReboot      Kind = "reboot"
	KindProbe       Kind = "probe" // lock verification probe (root callers only)
)

type Request struct {
	Kind     Kind   `json:"kind"`
	Command  string `json:"command,omitempty"`
	Unit     string `json:"unit,omitempty"`
	Action   string `json:"action,omitempty"`
	PID      int    `json:"pid,omitempty"`
	Signal   string `json:"signal,omitempty"`
	Path     string `json:"path,omitempty"`
	Reason   string `json:"reason,omitempty"`
	Actor    string `json:"actor,omitempty"`    // agent | chat | cli
	Approved bool   `json:"approved,omitempty"` // only honoured from root callers
}

func (r Request) Summary() string {
	switch r.Kind {
	case KindExec:
		return r.Command
	case KindReadFile:
		return "read " + r.Path
	case KindService:
		return "systemctl " + r.Action + " " + r.Unit
	case KindKill:
		return fmt.Sprintf("kill -%s %d", nz(r.Signal, "TERM"), r.PID)
	case KindRenice:
		return fmt.Sprintf("renice +10 %d", r.PID)
	case KindAptSecurity:
		return "install security updates"
	case KindAptUpgrade:
		return "apt upgrade"
	case KindAptClean:
		return "apt-get clean"
	case KindJournalTrim:
		return "journalctl --vacuum-size=500M"
	case KindReboot:
		return "reboot"
	case KindProbe:
		return "probe " + r.Path
	}
	return string(r.Kind)
}

func nz(s, d string) string {
	if s == "" {
		return d
	}
	return s
}

type Verdict string

const (
	Allow        Verdict = "allow"
	NeedApproval Verdict = "needs_approval"
	Deny         Verdict = "deny"
)

type Risk string

const (
	RiskRead        Risk = "read"
	RiskChange      Risk = "change"
	RiskDestructive Risk = "destructive"
	RiskForbidden   Risk = "forbidden"
)

type Decision struct {
	Verdict  Verdict `json:"verdict"`
	Risk     Risk    `json:"risk"`
	Why      string  `json:"why"`
	ReadOnly bool    `json:"read_only"` // run in the kernel-enforced read-only sandbox
}

var unitRe = regexp.MustCompile(`^[A-Za-z0-9@._:\-]+$`)
var signalOK = map[string]bool{"TERM": true, "INT": true, "HUP": true, "KILL": true, "QUIT": true, "USR1": true, "USR2": true}

// Evaluate is the single policy decision point.
func Evaluate(r Request, cfg *config.Config, locks []string, now int) Decision {
	lvl, err := ParseLevel(cfg.Agent.Power)
	if err != nil {
		return Decision{Deny, RiskForbidden, err.Error(), false}
	}
	t := cfg.Temperament

	// Locked paths: refuse anything that names them, at every level.
	// (The kernel sandbox enforces this too; this is the early, readable no.)
	for _, l := range append(locks, BuiltinHidden(cfg)...) {
		if mentionsPath(r.Command+" "+r.Path+" "+r.Unit, l) {
			return Decision{Deny, RiskForbidden, "touches locked path " + l, false}
		}
	}

	switch r.Kind {
	case KindProbe:
		return Decision{Allow, RiskRead, "lock probe", true}
	case KindReadFile:
		if r.Path == "" || !filepath.IsAbs(r.Path) {
			return Decision{Deny, RiskForbidden, "read_file needs an absolute path", false}
		}
		return Decision{Allow, RiskRead, "reading a file", true}
	case KindExec:
		risk, why := ClassifyCommand(r.Command)
		return byLevel(lvl, risk, why, r.Approved)
	case KindService:
		if !unitRe.MatchString(r.Unit) {
			return Decision{Deny, RiskForbidden, "invalid unit name", false}
		}
		if strings.HasPrefix(r.Unit, "ember") {
			return Decision{Deny, RiskForbidden, "Ember cannot manage its own services", false}
		}
		switch r.Action {
		case "status":
			return Decision{Allow, RiskRead, "service status", true}
		case "restart", "start", "reload", "try-restart":
			return atLeast(lvl, Maintain, RiskChange, "service "+r.Action, r.Approved)
		case "stop":
			return atLeast(lvl, Admin, RiskChange, "stopping a service", r.Approved)
		}
		return Decision{Deny, RiskForbidden, "unsupported service action " + r.Action, false}
	case KindKill, KindRenice:
		if r.PID <= 1 {
			return Decision{Deny, RiskForbidden, "refusing to signal PID " + strconv.Itoa(r.PID), false}
		}
		if name := procName(r.PID); name == "" {
			return Decision{Deny, RiskForbidden, "no such process", false}
		} else if isProtected(name, cfg) {
			return Decision{Deny, RiskForbidden, name + " is a protected process", false}
		}
		if r.Kind == KindKill && !signalOK[strings.ToUpper(nz(r.Signal, "TERM"))] {
			return Decision{Deny, RiskForbidden, "unsupported signal", false}
		}
		if r.Kind == KindKill && strings.ToUpper(r.Signal) == "KILL" {
			return atLeast(lvl, Admin, RiskChange, "SIGKILL", r.Approved)
		}
		return atLeast(lvl, Maintain, RiskChange, string(r.Kind), r.Approved)
	case KindAptClean, KindJournalTrim:
		return atLeast(lvl, Maintain, RiskChange, "housekeeping", r.Approved)
	case KindAptSecurity:
		if t.PatchAggression == "conservative" && !r.Approved {
			return Decision{NeedApproval, RiskChange, "patch_aggression is conservative", false}
		}
		return atLeast(lvl, Maintain, RiskChange, "security updates", r.Approved)
	case KindAptUpgrade:
		return atLeast(lvl, Admin, RiskChange, "full upgrade", r.Approved)
	case KindReboot:
		d := atLeast(lvl, Admin, RiskDestructive, "reboot", r.Approved)
		if d.Verdict == Allow && !r.Approved {
			switch t.Reboot {
			case "never":
				return Decision{NeedApproval, RiskDestructive, "reboot policy is never", false}
			case "window":
				if !config.InWindow(t.MaintenanceWindow, now) {
					return Decision{NeedApproval, RiskDestructive, "outside maintenance window", false}
				}
			}
		}
		return d
	}
	return Decision{Deny, RiskForbidden, "unknown action " + string(r.Kind), false}
}

func atLeast(lvl, need Level, risk Risk, why string, approved bool) Decision {
	switch {
	case lvl >= need:
		return Decision{Allow, risk, why, false}
	case lvl == Observe:
		return Decision{Deny, risk, "power level observe is read-only", false}
	case approved:
		return Decision{Allow, risk, why + " (approved by a human)", false}
	default:
		return Decision{NeedApproval, risk, fmt.Sprintf("%s needs power %s or approval", why, need), false}
	}
}

func byLevel(lvl Level, risk Risk, why string, approved bool) Decision {
	switch risk {
	case RiskForbidden:
		return Decision{Deny, risk, why, false}
	case RiskRead:
		return Decision{Allow, risk, why, true}
	case RiskChange:
		return atLeast(lvl, Admin, risk, why, approved)
	case RiskDestructive:
		return atLeast(lvl, Full, risk, why, approved)
	}
	return Decision{Deny, RiskForbidden, "unclassified", false}
}

// BuiltinHidden lists paths that are always hidden from AI-run commands.
//
// The first group is unconditional. These are the places where root-only
// credentials live; hiding them must not depend on an operator setting.
// /home is hidden in full because user home directories routinely contain
// SSH keys and cloud credentials. The second group (shadow, Ember's own
// secrets and SSH host private keys) follows the hide_builtin setting.
func BuiltinHidden(cfg *config.Config) []string {
	out := []string{
		"/root",
		"/home",
		"/etc/ssh",
		"/etc/sudoers",
		"/etc/sudoers.d",
		"/var/lib/ember/keys",
	}
	if m, _ := filepath.Glob("/var/lib/ember/*/keys"); len(m) > 0 {
		out = append(out, m...)
	}
	if cfg == nil || cfg.Agent.HideBuiltin {
		out = append(out, "/etc/shadow", "/etc/gshadow", "/etc/ember/secrets.env")
		if m, _ := filepath.Glob("/etc/ssh/ssh_host_*_key"); len(m) > 0 {
			out = append(out, m...)
		}
	}
	return out
}

// mentionsPath is a best-effort textual check. The kernel sandbox is the
// real enforcement; this just gives a clear refusal before running.
func mentionsPath(text, p string) bool {
	p = strings.TrimRight(p, "/")
	if p == "" {
		return false
	}
	idx := 0
	for {
		i := strings.Index(text[idx:], p)
		if i < 0 {
			return false
		}
		end := idx + i + len(p)
		if end >= len(text) || strings.ContainsRune("/ \t'\";|&)>*", rune(text[end])) {
			return true
		}
		idx = end
	}
}

func procName(pid int) string {
	b, err := os.ReadFile(fmt.Sprintf("/proc/%d/comm", pid))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func isProtected(name string, cfg *config.Config) bool {
	for _, p := range cfg.Agent.ProtectedProcesses {
		if name == p || strings.HasPrefix(name, p+"-") {
			return true
		}
	}
	return false
}
