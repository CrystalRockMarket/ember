// Package paths centralises every filesystem location Ember uses.
//
// In production everything lives in the standard FHS locations. For
// development and testing, set EMBER_ROOT=/some/dir and every path is
// re-rooted under it, so you can run the whole stack unprivileged.
package paths

import (
	"os"
	"os/user"
	"path/filepath"
	"strconv"
)

// Version is overridden at build time with -ldflags "-X .../paths.Version=x.y.z".
var Version = "0.1.0-beta.2"

func root() string { return os.Getenv("EMBER_ROOT") }

func at(p string) string {
	if r := root(); r != "" {
		return filepath.Join(r, p)
	}
	return p
}

// DevMode reports whether Ember is running re-rooted for development.
func DevMode() bool { return root() != "" }

func ConfigDir() string   { return at("/etc/ember") }
func ConfigFile() string  { return filepath.Join(ConfigDir(), "ember.toml") }
func SecretsFile() string { return filepath.Join(ConfigDir(), "secrets.env") }
func LocksFile() string   { return filepath.Join(ConfigDir(), "locks.conf") }

func DataDir() string      { return at("/var/lib/ember") }
func EventsDir() string    { return filepath.Join(DataDir(), "events") }
func ReportsDir() string   { return filepath.Join(DataDir(), "reports") }
func DocsIndex() string    { return filepath.Join(DataDir(), "docs", "index.gob.gz") }
func BaselineFile() string { return filepath.Join(DataDir(), "baseline.json") }
func StateFile() string    { return filepath.Join(DataDir(), "state.json") }
func PendingFile() string  { return filepath.Join(DataDir(), "pending.json") }

func LogDir() string   { return at("/var/log/ember") }
func AuditLog() string { return filepath.Join(LogDir(), "audit.jsonl") }

func RunDir() string       { return at("/run/ember") }
func BrokerSocket() string { return filepath.Join(RunDir(), "broker.sock") }

func AgentDropInDir() string  { return at("/etc/systemd/system/ember-agent.service.d") }
func AgentLockDropIn() string { return filepath.Join(AgentDropInDir(), "50-locks.conf") }

// SelfBinary is the path Ember protects from modification by AI-run commands.
func SelfBinary() string { return "/usr/bin/ember" }

// Own hands a file Ember's daemon must later write back to the "ember"
// user when it was created by root (e.g. from the CLI).
func Own(p string) {
	if os.Geteuid() != 0 || DevMode() {
		return
	}
	u, err := user.Lookup("ember")
	if err != nil {
		return
	}
	uid, _ := strconv.Atoi(u.Uid)
	gid, _ := strconv.Atoi(u.Gid)
	os.Chown(p, uid, gid)
}

// GroupEmber makes a root-owned file or dir readable by the ember group.
func GroupEmber(p string) {
	if os.Geteuid() != 0 || DevMode() {
		return
	}
	if g, err := user.LookupGroup("ember"); err == nil {
		gid, _ := strconv.Atoi(g.Gid)
		os.Chown(p, 0, gid)
	}
}
