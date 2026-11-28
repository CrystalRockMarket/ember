package main

import (
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strings"
	"time"

	"github.com/CrystalRockMarket/ember/internal/agent"
	"github.com/CrystalRockMarket/ember/internal/audit"
	"github.com/CrystalRockMarket/ember/internal/broker"
	"github.com/CrystalRockMarket/ember/internal/config"
	"github.com/CrystalRockMarket/ember/internal/hw"
	"github.com/CrystalRockMarket/ember/internal/llm"
	"github.com/CrystalRockMarket/ember/internal/locks"
	"github.com/CrystalRockMarket/ember/internal/notify"
	"github.com/CrystalRockMarket/ember/internal/paths"
	"github.com/CrystalRockMarket/ember/internal/policy"
	"github.com/CrystalRockMarket/ember/internal/rag"
	"github.com/CrystalRockMarket/ember/internal/ui"
)

func cmdHome() {
	cfg, _ := config.Load()
	var info []string
	if _, err := os.Stat(paths.ConfigFile()); err != nil {
		info = append(info, ui.Paint(ui.Accent, "Not set up yet.")+" Run "+ui.Bold("sudo ember init"))
	} else if cfg != nil {
		state := ui.Paint(ui.Amber, "stopped")
		if active("ember-agent") {
			state = ui.Paint(ui.Sage, "running")
		}
		info = append(info, "Agent "+state+ui.Dim(" · power ")+ui.Paint(ui.Ivory, cfg.Agent.Power))
		if n := agent.PendingCount(); n > 0 {
			info = append(info, ui.Paint(ui.Amber, fmt.Sprintf("%d action(s) waiting:", n))+" sudo ember pending")
		}
	}
	info = append(info, ui.Dim("ember help · sudo ember chat · sudo ember scan"))
	ui.Splash(paths.Version, info)
}

func cmdInit(args []string) error {
	if err := needRoot("init"); err != nil {
		return err
	}
	defaults := len(args) > 0 && args[0] == "--defaults"
	ui.Splash(paths.Version, []string{ui.Dim("Let's set up Ember on this server.")})
	fmt.Println()
	fmt.Println(ui.Paint(ui.Amber, "Before you start:") + " Ember is beta software. Giving an AI access to a server means")
	fmt.Println("hoping for the best and preparing for the worst: have backups, and test restoring them.")
	fmt.Println(ui.Dim("Start in a VM or on a machine you can rebuild. Every action Ember takes is recorded in a tamper-evident audit log."))
	fmt.Println()

	// preflight
	var warn []string
	if b, err := os.ReadFile("/etc/os-release"); err != nil || !strings.Contains(string(b), "ID=ubuntu") {
		warn = append(warn, "This does not look like Ubuntu. Ember targets Ubuntu Server 22.04/24.04 (Debian may work).")
	}
	if _, err := os.Stat("/run/systemd/system"); err != nil && !paths.DevMode() {
		warn = append(warn, "systemd is not running — Ember's sandbox and services need it.")
	}
	if _, err := user.Lookup("ember"); err != nil && !paths.DevMode() {
		warn = append(warn, "The 'ember' system user is missing. Install from the .deb, or: adduser --system --group --home /var/lib/ember ember")
	}
	for _, w := range warn {
		fmt.Println(ui.Warn(w))
	}

	cfg := config.Defaults()
	secrets := config.ReadSecrets()
	key := secrets["DEEPSEEK_API_KEY"]
	smtpPass := secrets["SMTP_PASSWORD"]
	if existing, err := config.Load(); err == nil && fileExists(paths.ConfigFile()) {
		cfg = existing
		fmt.Println(ui.Info("Existing configuration found — your answers will update it."))
	}

	power, patch, remed := "observe", cfg.Temperament.PatchAggression, cfg.Temperament.Remediation
	var lockPaths []string
	if !defaults {
		fmt.Println(ui.Bold("\n1. Brain"))
		fmt.Println(ui.Dim("   DeepSeek API key from https://platform.deepseek.com (Enter to keep current / skip)."))
		if k := secret("DeepSeek API key"); k != "" {
			key = k
		}
		if key != "" {
			cfg.LLM.APIKey = key
			a := ui.StartActivity(ui.Thinking, "Checking the key")
			_, _, err := llm.NewRouter(cfg).Chat(ctxBG(), llm.Fast, []llm.Message{{Role: "user", Content: "Reply with the single word: ready"}}, nil, false)
			if err != nil {
				a.Stop(ui.Warn("Could not reach DeepSeek: " + err.Error() + " (saved anyway; fix later in /etc/ember/secrets.env)"))
			} else {
				a.Stop(ui.OK("DeepSeek answered. Fast model: " + cfg.LLM.FastModel + ", senior model: " + cfg.LLM.StrongModel))
			}
		} else {
			fmt.Println(ui.Info("No key: Ember will watch and act on rules only, until you add one or a local model."))
		}

		fmt.Println(ui.Bold("\n2. Power level"))
		blurbs := map[string]string{}
		for l := policy.Observe; l <= policy.Full; l++ {
			blurbs[l.String()] = policy.LevelBlurb[l]
		}
		fmt.Println(ui.Dim("   Tip: start with observe for a day, read the report, then raise it."))
		power = choose("How much may Ember change on this server?", []string{"observe", "advise", "maintain", "admin", "full"}, blurbs, "observe")
		if power == "full" && !confirmFull() {
			power = "admin"
			fmt.Println(ui.Info("Using admin instead."))
		}

		fmt.Println(ui.Bold("\n3. Temperament"))
		patch = choose("Security updates?", []string{"conservative", "balanced", "aggressive"}, map[string]string{
			"conservative": "report only, never install", "balanced": "install security updates in the maintenance window", "aggressive": "install security updates as soon as they appear"}, patch)
		remed = choose("Misbehaving processes?", []string{"cautious", "balanced", "assertive"}, map[string]string{
			"cautious": "alert only", "balanced": "restart the owning service", "assertive": "renice, restart, then stop it if it persists"}, remed)
		cfg.Temperament.MaintenanceWindow = prompt("Maintenance window (local time)", cfg.Temperament.MaintenanceWindow)
		if _, _, err := config.ParseWindow(cfg.Temperament.MaintenanceWindow); err != nil {
			fmt.Println(ui.Warn(err.Error() + " — using 03:00-04:30"))
			cfg.Temperament.MaintenanceWindow = "03:00-04:30"
		}

		fmt.Println(ui.Bold("\n4. Email"))
		if confirm("Send alerts and a nightly report by email?", true) {
			cfg.Mail.Enabled = true
			cfg.Mail.Host = prompt("SMTP host", nzs(cfg.Mail.Host, "mail.example.com"))
			sec := choose("Connection security?", []string{"starttls", "tls", "none"}, map[string]string{"starttls": "port 587 (most common)", "tls": "port 465", "none": "local relay only"}, cfg.Mail.Security)
			cfg.Mail.Security = sec
			defPort := map[string]string{"starttls": "587", "tls": "465", "none": "25"}[sec]
			fmt.Sscan(prompt("Port", defPort), &cfg.Mail.Port)
			cfg.Mail.Username = prompt("SMTP username (Enter for none)", cfg.Mail.Username)
			if cfg.Mail.Username != "" {
				if p := secret("SMTP password (Enter to keep current)"); p != "" {
					smtpPass = p
				}
			}
			cfg.Mail.From = prompt("From address", nzs(cfg.Mail.From, "ember@"+hostname()))
			to := prompt("Send to (comma separated)", strings.Join(cfg.Mail.To, ", "))
			cfg.Mail.To = splitList(to)
			cfg.Mail.ReportTime = prompt("Nightly report time", cfg.Mail.ReportTime)
		} else {
			cfg.Mail.Enabled = false
		}

		fmt.Println(ui.Bold("\n5. Locks"))
		fmt.Println(ui.Dim("   Folders Ember must never see (client data, backups, keys). You can add more later: ember lock add PATH"))
		lockPaths = splitList(prompt("Paths to lock (comma separated, Enter for none)", ""))
	}
	cfg.Agent.Power, cfg.Temperament.PatchAggression, cfg.Temperament.Remediation = power, patch, remed

	fmt.Println()
	p := ui.NewPanel("setting up", "Write configuration", "Store secrets", "Apply locks", "Prepare folders", "Reload systemd")
	p.Begin(0, paths.ConfigFile())
	if err := writeConfig(cfg); err != nil {
		p.Finish(0, ui.Failed, err.Error())
		p.Close("")
		return err
	}
	p.Finish(0, ui.Done, "")
	p.Begin(1, paths.SecretsFile())
	if err := writeSecrets(key, smtpPass); err != nil {
		p.Finish(1, ui.Failed, err.Error())
	} else {
		p.Finish(1, ui.Done, "root:ember 0640")
	}
	p.Begin(2, "")
	var lockErrs []string
	for _, lp := range lockPaths {
		if _, err := locks.Add(lp, "hide"); err != nil {
			lockErrs = append(lockErrs, err.Error())
		}
	}
	if len(lockErrs) > 0 {
		p.Finish(2, ui.Warned, strings.Join(lockErrs, "; "))
	} else {
		ls, _ := locks.Load()
		if err := locks.Sync(); err != nil {
			p.Finish(2, ui.Warned, err.Error())
		} else {
			p.Finish(2, ui.Done, fmt.Sprintf("%d locked", len(ls)))
		}
	}
	p.Begin(3, paths.DataDir())
	for _, d := range []string{paths.DataDir(), paths.EventsDir(), paths.ReportsDir(), filepath.Dir(paths.DocsIndex())} {
		os.MkdirAll(d, 0o750)
		paths.Own(d)
	}
	os.MkdirAll(paths.LogDir(), 0o750)
	paths.GroupEmber(paths.LogDir())
	p.Finish(3, ui.Done, "")
	p.Begin(4, "")
	if !paths.DevMode() {
		if err := systemctl("daemon-reload"); err != nil {
			p.Finish(4, ui.Warned, err.Error())
		} else {
			p.Finish(4, ui.Done, "")
		}
	} else {
		p.Finish(4, ui.Skipped, "dev mode")
	}
	p.Close(ui.OK("Ember is configured.") + ui.Dim(" Config: "+paths.ConfigFile()))

	if !defaults && cfg.Mail.Enabled && confirm("Send a test email now?", true) {
		cfg.Mail.Password = smtpPass
		a := ui.StartActivity(ui.Working, "Sending test email")
		err := notify.Send(cfg, "Hello from Ember", "Ember is set up on "+hostname()+".\n\nYou will get alerts at severity "+cfg.Mail.MinSeverity+" and above, and a nightly report at "+cfg.Mail.ReportTime+".")
		if err != nil {
			a.Stop(ui.Fail("Email failed: " + err.Error()))
		} else {
			a.Stop(ui.OK("Test email sent to " + strings.Join(cfg.Mail.To, ", ")))
		}
	}
	if !defaults && confirm("Check this machine for a local fallback model?", false) {
		cmdLocal([]string{"assess"})
	}
	if _, err := rag.Load(paths.DocsIndex()); err != nil {
		fmt.Println(ui.Info("No documentation library yet. When your docs are ready: " + ui.Bold("sudo ember docs ingest /path/to/docs")))
	}
	if !paths.DevMode() && (defaults || confirm("Start Ember now?", true)) {
		return svc("start")
	}
	fmt.Println(ui.Info("Start any time with: sudo ember start"))
	return nil
}

func confirmFull() bool {
	fmt.Println()
	fmt.Println(ui.Paint(ui.Red, "Full power gives Ember top-down control of this machine."))
	fmt.Println("Only the hard safety denylist and your locks still apply. Use it only on servers you")
	fmt.Println("can rebuild from backups you have tested. Type the hostname to confirm.")
	return prompt("Hostname", "") == hostname()
}

func writeConfig(c *config.Config) error {
	os.MkdirAll(paths.ConfigDir(), 0o755)
	q := func(s string) string { return fmt.Sprintf("%q", s) }
	var to []string
	for _, t := range c.Mail.To {
		to = append(to, q(t))
	}
	if !fileExists(paths.ConfigFile()) {
		t := strings.NewReplacer(
			"{{POWER}}", c.Agent.Power, "{{PATCH}}", c.Temperament.PatchAggression, "{{REMEDIATION}}", c.Temperament.Remediation,
			"{{MAIL_ENABLED}}", fmt.Sprint(c.Mail.Enabled), "{{MAIL_HOST}}", c.Mail.Host, "{{MAIL_PORT}}", fmt.Sprint(c.Mail.Port),
			"{{MAIL_SECURITY}}", c.Mail.Security, "{{MAIL_USER}}", c.Mail.Username, "{{MAIL_FROM}}", c.Mail.From,
			"{{MAIL_TO}}", strings.Join(to, ", "),
		).Replace(config.Template)
		if err := os.WriteFile(paths.ConfigFile(), []byte(t), 0o644); err != nil {
			return err
		}
	}
	set := []struct{ sec, key, val string }{
		{"agent", "power", q(c.Agent.Power)},
		{"temperament", "patch_aggression", q(c.Temperament.PatchAggression)},
		{"temperament", "remediation", q(c.Temperament.Remediation)},
		{"temperament", "maintenance_window", q(c.Temperament.MaintenanceWindow)},
		{"mail", "enabled", fmt.Sprint(c.Mail.Enabled)},
		{"mail", "host", q(c.Mail.Host)},
		{"mail", "port", fmt.Sprint(c.Mail.Port)},
		{"mail", "security", q(c.Mail.Security)},
		{"mail", "username", q(c.Mail.Username)},
		{"mail", "from", q(c.Mail.From)},
		{"mail", "to", "[" + strings.Join(to, ", ") + "]"},
		{"mail", "report_time", q(c.Mail.ReportTime)},
	}
	for _, s := range set {
		if err := config.SetValue(paths.ConfigFile(), s.sec, s.key, s.val); err != nil {
			return err
		}
	}
	_, err := config.Load()
	return err
}

func writeSecrets(key, smtpPass string) error {
	os.MkdirAll(paths.ConfigDir(), 0o755)
	content := "# Ember secrets — root:ember 0640. Never commit this file.\n" +
		"DEEPSEEK_API_KEY=" + key + "\nSMTP_PASSWORD=" + smtpPass + "\n"
	if err := os.WriteFile(paths.SecretsFile(), []byte(content), 0o640); err != nil {
		return err
	}
	os.Chmod(paths.SecretsFile(), 0o640)
	paths.GroupEmber(paths.SecretsFile())
	return nil
}

func svc(action string) error {
	if err := needRoot(action); err != nil {
		return err
	}
	if paths.DevMode() {
		return fmt.Errorf("dev mode: run `ember broker` and `ember agent` in two terminals instead")
	}
	if action == "start" && !fileExists(paths.ConfigFile()) {
		return fmt.Errorf("not configured yet — run: sudo ember init")
	}
	units := []string{"ember-broker", "ember-agent"}
	a := ui.StartActivity(ui.Working, map[string]string{"start": "Starting", "stop": "Stopping", "restart": "Restarting"}[action]+" Ember")
	var err error
	switch action {
	case "start":
		err = systemctl(append([]string{"enable", "--now"}, units...)...)
	case "stop":
		err = systemctl(append([]string{"stop"}, units[1], units[0])...)
	case "restart":
		err = systemctl(append([]string{"restart"}, units...)...)
	}
	if err != nil {
		a.Stop(ui.Fail(err.Error()))
		return fmt.Errorf("see: journalctl -u ember-agent -u ember-broker -n 50")
	}
	time.Sleep(800 * time.Millisecond)
	if action != "stop" && !active("ember-agent") {
		a.Stop(ui.Fail("Ember did not stay up."))
		return fmt.Errorf("see: journalctl -u ember-agent -n 50")
	}
	a.Stop(ui.OK("Ember " + map[string]string{"start": "is running", "stop": "stopped", "restart": "restarted"}[action] + "."))
	if action == "start" {
		fmt.Println(ui.Dim("  Watch it work: journalctl -fu ember-agent · talk to it: sudo ember chat"))
	}
	return nil
}

func cmdStatus() error {
	cfg, err := loadCfg()
	if err != nil {
		return err
	}
	lvl, _ := policy.ParseLevel(cfg.Agent.Power)
	ring := ui.NewRing(16)
	mode := ui.Idle
	if !active("ember-agent") {
		mode = ui.Alert
	}
	rl := ring.Render(ui.FrameAt(mode, 0, 0))
	st := agent.LoadState()
	right := []string{
		ui.Bold(ui.Paint(ui.Ivory, "Ember")) + ui.Dim(" · "+hostname()+" · v"+paths.Version),
		"",
		kv("agent", runState("ember-agent", st.Started)),
		kv("broker", runState("ember-broker", time.Time{})),
		kv("power", ui.Paint(ui.Ivory, lvl.String())+ui.Dim(" — "+policy.LevelBlurb[lvl])),
		kv("temperament", fmt.Sprintf("patch %s · remediation %s · reboot %s", cfg.Temperament.PatchAggression, cfg.Temperament.Remediation, cfg.Temperament.Reboot)),
		kv("model", modelLine(cfg)),
	}
	ls, _ := locks.Load()
	right = append(right, kv("locks", fmt.Sprintf("%d path(s) hidden", len(ls))))
	if idx, err := rag.Load(paths.DocsIndex()); err == nil {
		right = append(right, kv("docs", fmt.Sprintf("%d passages from %d files (built %s)", len(idx.Chunks), idx.Files, idx.Built.Format("2 Jan 15:04"))))
	} else {
		right = append(right, kv("docs", ui.Dim("none — ember docs ingest DIR")))
	}
	mail := ui.Dim("off")
	if cfg.Mail.Enabled {
		mail = strings.Join(cfg.Mail.To, ", ") + ui.Dim(" · report "+cfg.Mail.ReportTime)
	}
	right = append(right, kv("email", mail))
	for i := 0; i < len(rl) || i < len(right); i++ {
		l, r := strings.Repeat(" ", ring.Cols), ""
		if i < len(rl) {
			l = rl[i]
		}
		if i < len(right) {
			r = right[i]
		}
		fmt.Println(" " + l + "   " + r)
	}
	fmt.Println()
	if n := agent.PendingCount(); n > 0 {
		fmt.Println(ui.Warn(fmt.Sprintf("%d action(s) waiting for your approval — sudo ember pending", n)))
	}
	ev := agent.RecentEvents(6)
	if len(ev) > 0 {
		fmt.Println(ui.Bold("Recent"))
		for _, e := range ev {
			fmt.Printf("  %s %s %s\n", sevGlyph(string(e.Severity)), ui.Dim(e.Time.Format("Jan 2 15:04")), e.Subject)
		}
	}
	if os.Geteuid() != 0 && !paths.DevMode() {
		fmt.Println(ui.Dim("  Run with sudo to include recent events, proposals and the audit trail."))
	}
	if n, err := audit.Verify(paths.AuditLog()); err == nil && n > 0 {
		fmt.Println(ui.Dim(fmt.Sprintf("  audit trail: %d entries, chain intact", n)))
	} else if err != nil && !os.IsNotExist(err) && !os.IsPermission(err) {
		fmt.Println(ui.Fail("audit trail: " + err.Error()))
	}
	return nil
}

func modelLine(cfg *config.Config) string {
	r := llm.NewRouter(cfg)
	if !cfg.LLM.Enabled {
		return ui.Dim("disabled (rules only)")
	}
	if !r.Available() {
		return ui.Paint(ui.Amber, "none configured") + ui.Dim(" — rules only; add a DeepSeek key or local model")
	}
	s := r.Describe(llm.Fast)
	if cfg.LLM.StrongModel != "" && cfg.LLM.APIKey != "" && cfg.LLM.Escalate != "never" {
		s += ui.Dim(" → senior: ") + cfg.LLM.StrongModel
	}
	if cfg.LLM.LocalModel != "" {
		s += ui.Dim(" · local fallback: ") + cfg.LLM.LocalModel
	}
	return s
}

func runState(unit string, since time.Time) string {
	if paths.DevMode() {
		return ui.Dim("dev mode")
	}
	if active(unit) {
		s := ui.Paint(ui.Sage, "running")
		if !since.IsZero() {
			s += ui.Dim(" since " + since.Format("Jan 2 15:04"))
		}
		return s
	}
	return ui.Paint(ui.Amber, "stopped") + ui.Dim(" — sudo ember start")
}

func kv(k, v string) string { return ui.Dim(fmt.Sprintf("%-12s", k)) + v }

func sevGlyph(s string) string {
	switch s {
	case "critical":
		return ui.Paint(ui.Red, "●")
	case "high":
		return ui.Paint(ui.Accent, "●")
	case "warn":
		return ui.Paint(ui.Amber, "●")
	}
	return ui.Dim("●")
}

func cmdPower(args []string) error {
	cfg, err := loadCfg()
	if err != nil {
		return err
	}
	cur, _ := policy.ParseLevel(cfg.Agent.Power)
	if len(args) == 0 {
		fmt.Println(ui.Bold("Power levels") + ui.Dim("  (change: sudo ember power LEVEL)"))
		for l := policy.Observe; l <= policy.Full; l++ {
			mark, name := "  ", ui.Dim(fmt.Sprintf("%-9s", l))
			if l == cur {
				mark, name = ui.Paint(ui.Accent, "› "), ui.Bold(ui.Paint(ui.Ivory, fmt.Sprintf("%-9s", l)))
			}
			fmt.Printf("%s%s %s\n", mark, name, policy.LevelBlurb[l])
		}
		return nil
	}
	if err := needRoot("power"); err != nil {
		return err
	}
	lvl, err := policy.ParseLevel(args[0])
	if err != nil {
		return err
	}
	if lvl == policy.Full && !confirmFull() {
		return fmt.Errorf("not changed")
	}
	if err := config.SetValue(paths.ConfigFile(), "agent", "power", fmt.Sprintf("%q", lvl.String())); err != nil {
		return err
	}
	if lg, err := audit.Open(paths.AuditLog()); err == nil {
		lg.Append(audit.Entry{Actor: "cli", Kind: "power", Summary: cur.String() + " → " + lvl.String(), Verdict: "allow", Why: "changed by " + os.Getenv("SUDO_USER")})
	}
	fmt.Println(ui.OK("Power: " + cur.String() + " → " + ui.Bold(lvl.String())))
	fmt.Println(ui.Dim("  " + policy.LevelBlurb[lvl]))
	return reload(true)
}

var knobs = map[string][2]string{
	"patch":       {"temperament", "patch_aggression"},
	"remediation": {"temperament", "remediation"},
	"reboot":      {"temperament", "reboot"},
	"window":      {"temperament", "maintenance_window"},
	"tone":        {"temperament", "tone"},
	"escalate":    {"llm", "escalate"},
	"interval":    {"agent", "interval_seconds"},
	"report":      {"mail", "report_time"},
}

func cmdTune(args []string) error {
	cfg, err := loadCfg()
	if err != nil {
		return err
	}
	if len(args) < 2 {
		t := cfg.Temperament
		rows := [][3]string{
			{"patch", t.PatchAggression, "conservative | balanced | aggressive"},
			{"remediation", t.Remediation, "cautious | balanced | assertive"},
			{"reboot", t.Reboot, "never | window | asap"},
			{"window", t.MaintenanceWindow, "HH:MM-HH:MM local time"},
			{"tone", t.Tone, "terse | friendly"},
			{"escalate", cfg.LLM.Escalate, "auto | never | always (senior model)"},
			{"interval", fmt.Sprint(cfg.Agent.IntervalSeconds), "seconds between samples"},
			{"report", cfg.Mail.ReportTime, "nightly report time"},
		}
		fmt.Println(ui.Bold("Temperament") + ui.Dim("  (change: sudo ember tune KNOB VALUE)"))
		for _, r := range rows {
			fmt.Printf("  %-12s %s  %s\n", r[0], ui.Paint(ui.Ivory, fmt.Sprintf("%-14s", r[1])), ui.Dim(r[2]))
		}
		return nil
	}
	if err := needRoot("tune"); err != nil {
		return err
	}
	k, ok := knobs[args[0]]
	if !ok {
		return fmt.Errorf("unknown knob %q", args[0])
	}
	val := fmt.Sprintf("%q", args[1])
	if args[0] == "interval" {
		val = args[1]
	}
	backup, _ := os.ReadFile(paths.ConfigFile())
	if err := config.SetValue(paths.ConfigFile(), k[0], k[1], val); err != nil {
		return err
	}
	if _, err := config.Load(); err != nil {
		os.WriteFile(paths.ConfigFile(), backup, 0o644)
		return fmt.Errorf("rejected: %v", err)
	}
	fmt.Println(ui.OK(args[0] + " = " + args[1]))
	return reload(true)
}

func cmdLocal(args []string) error {
	sub := "assess"
	if len(args) > 0 {
		sub = args[0]
	}
	in := hw.Assess()
	rec := hw.Recommend(in)
	switch sub {
	case "assess":
		fmt.Println(ui.Bold("This machine"))
		fmt.Printf("  %s · %d cores%s · %.1f GiB RAM (%.1f free) · %.0f GiB free disk%s\n", nzs(in.CPUModel, in.Arch), in.Cores,
			map[bool]string{true: " · AVX2", false: ""}[in.AVX2], float64(in.RAM)/(1<<30), float64(in.AvailRAM)/(1<<30), float64(in.FreeDisk)/(1<<30),
			map[bool]string{true: " · " + in.Virtual, false: ""}[in.Virtual != "" && in.Virtual != "none"])
		for _, g := range in.GPUs {
			fmt.Printf("  GPU: %s (%.0f GiB)\n", g.Name, float64(g.VRAM)/(1<<30))
		}
		fmt.Println(ui.Bold("\nRecommendation"))
		if rec.Model == "" {
			fmt.Println("  " + rec.Expect)
			return nil
		}
		fmt.Printf("  %s %s\n  %s\n  %s\n", ui.Paint(ui.Accent, rec.Model), ui.Dim("("+rec.Tier+")"), ui.Dim(rec.Why), rec.Expect)
		fmt.Printf("  Alternatives: %s\n", ui.Dim(strings.Join(rec.Alternatives, ", ")))
		fmt.Printf("  Embeddings for semantic doc search: %s\n", ui.Dim(rec.Embed))
		fmt.Println(ui.Dim("\n  Install: sudo ember local install") + ui.Dim("  ·  model names: https://ollama.com/library"))
	case "install":
		if err := needRoot("local install"); err != nil {
			return err
		}
		model := rec.Model
		if len(args) > 1 {
			model = args[1]
		}
		if model == "" {
			return fmt.Errorf("no model recommended for this hardware; pass one explicitly: ember local install qwen3:1.7b")
		}
		if _, err := exec.LookPath("ollama"); err != nil {
			fmt.Println("Ollama is not installed. Ember will run the official installer:")
			fmt.Println(ui.Paint(ui.Ivory, "  curl -fsSL https://ollama.com/install.sh | sh"))
			fmt.Println(ui.Dim("  Read it first if you like: https://ollama.com/install.sh"))
			if !confirm("Run it now?", false) {
				return nil
			}
			c := exec.Command("/bin/sh", "-c", "curl -fsSL https://ollama.com/install.sh | sh")
			c.Stdout, c.Stderr = os.Stdout, os.Stderr
			if err := c.Run(); err != nil {
				return err
			}
		}
		for _, m := range []string{model, rec.Embed} {
			if m == "" {
				continue
			}
			if m == rec.Embed && !confirm("Also pull "+m+" for semantic doc search?", true) {
				continue
			}
			fmt.Println(ui.Info("ollama pull " + m))
			c := exec.Command("ollama", "pull", m)
			c.Stdout, c.Stderr = os.Stdout, os.Stderr
			if err := c.Run(); err != nil {
				return err
			}
			if m == rec.Embed {
				config.SetValue(paths.ConfigFile(), "rag", "embed_model", fmt.Sprintf("%q", m))
				fmt.Println(ui.Info("Rebuild the docs library to add embeddings: sudo ember docs ingest"))
			}
		}
		if err := config.SetValue(paths.ConfigFile(), "llm", "local_model", fmt.Sprintf("%q", model)); err != nil {
			return err
		}
		fmt.Println(ui.OK("Local fallback ready: " + model))
		if confirm("Prefer the local model over DeepSeek (fully offline)?", false) {
			config.SetValue(paths.ConfigFile(), "llm", "prefer_local", "true")
		}
		return reload(true)
	default:
		return fmt.Errorf("usage: ember local assess | install [model]")
	}
	return nil
}

func cmdMail(args []string) error {
	cfg, err := loadCfg()
	if err != nil {
		return err
	}
	if len(args) == 0 || args[0] != "test" {
		return fmt.Errorf("usage: ember mail test")
	}
	a := ui.StartActivity(ui.Working, "Sending test email via "+cfg.Mail.Host)
	err = notify.Send(cfg, "Test message", "If you can read this, Ember can reach you.\n\nHost: "+hostname()+"\nPower: "+cfg.Agent.Power)
	if err != nil {
		a.Stop("")
		return err
	}
	a.Stop(ui.OK("Sent to " + strings.Join(cfg.Mail.To, ", ")))
	return nil
}

func cmdAgent() error {
	cfg, err := loadCfg()
	if err != nil {
		return err
	}
	return agent.NewDaemon(cfg).Run(ctxBG())
}

func cmdBroker() error {
	if os.Geteuid() != 0 && !paths.DevMode() {
		return fmt.Errorf("the broker must run as root (it is started by systemd)")
	}
	return broker.Serve()
}

func fileExists(p string) bool { _, err := os.Stat(p); return err == nil }

func hostname() string { h, _ := os.Hostname(); return h }

func nzs(s, d string) string {
	if s == "" {
		return d
	}
	return s
}

func splitList(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
