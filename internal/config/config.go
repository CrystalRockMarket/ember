// Package config loads /etc/ember/ember.toml and /etc/ember/secrets.env.
package config

import (
	"bufio"
	"fmt"
	"os"
	"strings"

	"github.com/CrystalRockMarket/ember/internal/paths"
)

type Agent struct {
	Name               string
	Power              string // observe | advise | maintain | admin | full
	IntervalSeconds    int
	ProtectedProcesses []string
	HideBuiltin        bool // always hide /etc/shadow, ssh host keys, Ember's own secrets
}

type Temperament struct {
	PatchAggression   string // conservative | balanced | aggressive
	Remediation       string // cautious | balanced | assertive
	Reboot            string // never | window | asap
	MaintenanceWindow string // "03:00-04:30" local time
	Tone              string // terse | friendly
}

type LLM struct {
	Enabled         bool
	BaseURL         string
	FastModel       string
	StrongModel     string
	Escalate        string // auto | never | always
	LocalURL        string
	LocalModel      string
	PreferLocal     bool
	MaxCallsPerHour int
	TimeoutSeconds  int
	APIKey          string `json:"-"` // from secrets.env
}

type RAG struct {
	EmbedModel string // optional, served by local Ollama, e.g. "nomic-embed-text"
	TopK       int
}

type Watch struct {
	CPURunawayPercent float64
	CPURunawayMinutes int
	LeakMBPerHour     float64
	LeakWindowMinutes int
	MemCriticalPct    int
	DiskWarnPct       int
	DiskCriticalPct   int
	LoadPerCoreWarn   float64
	SSHFailThreshold  int
	IgnoreProcesses   []string
}

type Mail struct {
	Enabled     bool
	Host        string
	Port        int
	Security    string // starttls | tls | none
	Username    string
	From        string
	To          []string
	ReportTime  string // "23:30"
	MinSeverity string // severity that triggers an immediate email: high | critical
	Password    string `json:"-"` // from secrets.env
}

type Config struct {
	Agent       Agent
	Temperament Temperament
	LLM         LLM
	RAG         RAG
	Watch       Watch
	Mail        Mail
	Path        string
}

func Defaults() *Config {
	return &Config{
		Agent: Agent{Name: "Ember", Power: "observe", IntervalSeconds: 30, HideBuiltin: true,
			ProtectedProcesses: []string{"systemd", "sshd", "systemd-journald", "systemd-logind", "dbus-daemon", "ember", "init", "containerd", "dockerd"}},
		Temperament: Temperament{PatchAggression: "balanced", Remediation: "balanced", Reboot: "never",
			MaintenanceWindow: "03:00-04:30", Tone: "friendly"},
		LLM: LLM{Enabled: true, BaseURL: "https://api.deepseek.com", FastModel: "deepseek-flash",
			StrongModel: "deepseek-v4-pro", Escalate: "auto", LocalURL: "http://127.0.0.1:11434",
			MaxCallsPerHour: 60, TimeoutSeconds: 120},
		RAG: RAG{TopK: 6},
		Watch: Watch{CPURunawayPercent: 90, CPURunawayMinutes: 5, LeakMBPerHour: 50, LeakWindowMinutes: 60,
			MemCriticalPct: 95, DiskWarnPct: 85, DiskCriticalPct: 95, LoadPerCoreWarn: 2.0, SSHFailThreshold: 25},
		Mail: Mail{Port: 587, Security: "starttls", ReportTime: "23:30", MinSeverity: "high"},
	}
}

// Load reads the config file (if present) over the defaults, then secrets.
func Load() (*Config, error) { return LoadFrom(paths.ConfigFile()) }

func LoadFrom(path string) (*Config, error) {
	c := Defaults()
	c.Path = path
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			c.loadSecrets()
			return c, nil
		}
		return nil, err
	}
	t, err := parseTOML(string(b))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	g := getter{t: t}
	g.str("agent", "name", &c.Agent.Name)
	g.str("agent", "power", &c.Agent.Power)
	g.int("agent", "interval_seconds", &c.Agent.IntervalSeconds)
	g.list("agent", "protected_processes", &c.Agent.ProtectedProcesses)
	g.bool("agent", "hide_builtin", &c.Agent.HideBuiltin)

	g.str("temperament", "patch_aggression", &c.Temperament.PatchAggression)
	g.str("temperament", "remediation", &c.Temperament.Remediation)
	g.str("temperament", "reboot", &c.Temperament.Reboot)
	g.str("temperament", "maintenance_window", &c.Temperament.MaintenanceWindow)
	g.str("temperament", "tone", &c.Temperament.Tone)

	g.bool("llm", "enabled", &c.LLM.Enabled)
	g.str("llm", "base_url", &c.LLM.BaseURL)
	g.str("llm", "fast_model", &c.LLM.FastModel)
	g.str("llm", "strong_model", &c.LLM.StrongModel)
	g.str("llm", "escalate", &c.LLM.Escalate)
	g.str("llm", "local_url", &c.LLM.LocalURL)
	g.str("llm", "local_model", &c.LLM.LocalModel)
	g.bool("llm", "prefer_local", &c.LLM.PreferLocal)
	g.int("llm", "max_calls_per_hour", &c.LLM.MaxCallsPerHour)
	g.int("llm", "timeout_seconds", &c.LLM.TimeoutSeconds)

	g.str("rag", "embed_model", &c.RAG.EmbedModel)
	g.int("rag", "top_k", &c.RAG.TopK)

	g.float("watch", "cpu_runaway_percent", &c.Watch.CPURunawayPercent)
	g.int("watch", "cpu_runaway_minutes", &c.Watch.CPURunawayMinutes)
	g.float("watch", "leak_mb_per_hour", &c.Watch.LeakMBPerHour)
	g.int("watch", "leak_window_minutes", &c.Watch.LeakWindowMinutes)
	g.int("watch", "memory_critical_percent", &c.Watch.MemCriticalPct)
	g.int("watch", "disk_warn_percent", &c.Watch.DiskWarnPct)
	g.int("watch", "disk_critical_percent", &c.Watch.DiskCriticalPct)
	g.float("watch", "load_per_core_warn", &c.Watch.LoadPerCoreWarn)
	g.int("watch", "ssh_fail_threshold", &c.Watch.SSHFailThreshold)
	g.list("watch", "ignore_processes", &c.Watch.IgnoreProcesses)

	g.bool("mail", "enabled", &c.Mail.Enabled)
	g.str("mail", "host", &c.Mail.Host)
	g.int("mail", "port", &c.Mail.Port)
	g.str("mail", "security", &c.Mail.Security)
	g.str("mail", "username", &c.Mail.Username)
	g.str("mail", "from", &c.Mail.From)
	g.list("mail", "to", &c.Mail.To)
	g.str("mail", "report_time", &c.Mail.ReportTime)
	g.str("mail", "min_severity", &c.Mail.MinSeverity)
	if g.err != nil {
		return nil, g.err
	}
	c.loadSecrets()
	return c, c.Validate()
}

func (c *Config) loadSecrets() {
	sec := ReadSecrets()
	c.LLM.APIKey = firstNonEmpty(os.Getenv("DEEPSEEK_API_KEY"), sec["DEEPSEEK_API_KEY"])
	c.Mail.Password = firstNonEmpty(os.Getenv("EMBER_SMTP_PASSWORD"), sec["SMTP_PASSWORD"])
}

// ReadSecrets parses KEY=VALUE lines from secrets.env (missing file = empty).
func ReadSecrets() map[string]string {
	out := map[string]string{}
	f, err := os.Open(paths.SecretsFile())
	if err != nil {
		return out
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		l := strings.TrimSpace(sc.Text())
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		if k, v, ok := strings.Cut(l, "="); ok {
			out[strings.TrimSpace(k)] = strings.Trim(strings.TrimSpace(v), `"'`)
		}
	}
	return out
}

func firstNonEmpty(s ...string) string {
	for _, v := range s {
		if v != "" {
			return v
		}
	}
	return ""
}

func oneOf(field, v string, allowed ...string) error {
	for _, a := range allowed {
		if v == a {
			return nil
		}
	}
	return fmt.Errorf("%s = %q, must be one of: %s", field, v, strings.Join(allowed, ", "))
}

func (c *Config) Validate() error {
	checks := []error{
		oneOf("agent.power", c.Agent.Power, "observe", "advise", "maintain", "admin", "full"),
		oneOf("temperament.patch_aggression", c.Temperament.PatchAggression, "conservative", "balanced", "aggressive"),
		oneOf("temperament.remediation", c.Temperament.Remediation, "cautious", "balanced", "assertive"),
		oneOf("temperament.reboot", c.Temperament.Reboot, "never", "window", "asap"),
		oneOf("temperament.tone", c.Temperament.Tone, "terse", "friendly"),
		oneOf("llm.escalate", c.LLM.Escalate, "auto", "never", "always"),
		oneOf("mail.security", c.Mail.Security, "starttls", "tls", "none"),
		oneOf("mail.min_severity", c.Mail.MinSeverity, "warn", "high", "critical"),
	}
	for _, e := range checks {
		if e != nil {
			return e
		}
	}
	if c.Agent.IntervalSeconds < 5 {
		return fmt.Errorf("agent.interval_seconds must be >= 5")
	}
	if _, _, err := ParseWindow(c.Temperament.MaintenanceWindow); err != nil {
		return err
	}
	return nil
}

// ParseWindow parses "HH:MM-HH:MM" into minutes after midnight.
func ParseWindow(w string) (int, int, error) {
	a, b, ok := strings.Cut(w, "-")
	if !ok {
		return 0, 0, fmt.Errorf("maintenance_window %q must look like 03:00-04:30", w)
	}
	s, err1 := ParseClock(a)
	e, err2 := ParseClock(b)
	if err1 != nil || err2 != nil {
		return 0, 0, fmt.Errorf("maintenance_window %q must look like 03:00-04:30", w)
	}
	return s, e, nil
}

func ParseClock(s string) (int, error) {
	var h, m int
	if _, err := fmt.Sscanf(strings.TrimSpace(s), "%d:%d", &h, &m); err != nil || h > 23 || m > 59 || h < 0 || m < 0 {
		return 0, fmt.Errorf("bad time %q", s)
	}
	return h*60 + m, nil
}

// InWindow reports whether minute-of-day now falls inside the window
// (handles windows that cross midnight).
func InWindow(window string, minuteOfDay int) bool {
	s, e, err := ParseWindow(window)
	if err != nil {
		return false
	}
	if s <= e {
		return minuteOfDay >= s && minuteOfDay < e
	}
	return minuteOfDay >= s || minuteOfDay < e
}

type getter struct {
	t   table
	err error
}

func (g *getter) val(sec, key string) (any, bool) {
	s, ok := g.t[sec]
	if !ok {
		return nil, false
	}
	v, ok := s[key]
	return v, ok
}
func (g *getter) fail(sec, key, want string) {
	if g.err == nil {
		g.err = fmt.Errorf("[%s] %s must be %s", sec, key, want)
	}
}
func (g *getter) str(sec, key string, dst *string) {
	if v, ok := g.val(sec, key); ok {
		if s, ok := v.(string); ok {
			*dst = s
		} else {
			g.fail(sec, key, "a quoted string")
		}
	}
}
func (g *getter) int(sec, key string, dst *int) {
	if v, ok := g.val(sec, key); ok {
		if i, ok := v.(int64); ok {
			*dst = int(i)
		} else {
			g.fail(sec, key, "a whole number")
		}
	}
}
func (g *getter) float(sec, key string, dst *float64) {
	if v, ok := g.val(sec, key); ok {
		switch n := v.(type) {
		case int64:
			*dst = float64(n)
		case float64:
			*dst = n
		default:
			g.fail(sec, key, "a number")
		}
	}
}
func (g *getter) bool(sec, key string, dst *bool) {
	if v, ok := g.val(sec, key); ok {
		if b, ok := v.(bool); ok {
			*dst = b
		} else {
			g.fail(sec, key, "true or false")
		}
	}
}
func (g *getter) list(sec, key string, dst *[]string) {
	if v, ok := g.val(sec, key); ok {
		if l, ok := v.([]string); ok {
			*dst = l
		} else {
			g.fail(sec, key, `a list like ["a", "b"]`)
		}
	}
}
