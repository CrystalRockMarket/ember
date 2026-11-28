package main

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/CrystalRockMarket/ember/internal/agent"
	"github.com/CrystalRockMarket/ember/internal/broker"
	"github.com/CrystalRockMarket/ember/internal/config"
	"github.com/CrystalRockMarket/ember/internal/llm"
	"github.com/CrystalRockMarket/ember/internal/monitor"
	"github.com/CrystalRockMarket/ember/internal/policy"
	"github.com/CrystalRockMarket/ember/internal/ui"
)

func ctxBG() context.Context { return context.Background() }

type session struct {
	cfg    *config.Config
	router *llm.Router
	tb     *agent.Toolbox
	msgs   []llm.Message
	act    *ui.Activity
	steps  int
}

func newSession(cfg *config.Config) *session {
	s := &session{cfg: cfg, router: llm.NewRouter(cfg)}
	s.tb = &agent.Toolbox{Cfg: cfg, Doer: broker.NewDoer(cfg), Actor: "chat"}
	s.tb.OnTool = func(name, summary string) {
		s.steps++
		if s.act != nil {
			s.act.Set(ui.Working, "Ember is working")
			s.act.Note(fmt.Sprintf("step %d · %s", s.steps, clipS(summary, 60)))
		}
		if !ui.AnimOn {
			return
		}
	}
	s.tb.Approve = s.approve
	s.msgs = []llm.Message{{Role: "system", Content: agent.SystemPrompt(cfg, "chat")}}
	return s
}

func (s *session) approve(r policy.Request, d policy.Decision) bool {
	if s.act != nil {
		s.act.Stop("")
	}
	defer func() { s.act = ui.StartActivity(ui.Thinking, "Ember is thinking") }()
	risk := ui.Paint(ui.Amber, string(d.Risk))
	if d.Risk == policy.RiskDestructive {
		risk = ui.Paint(ui.Red, "destructive")
	}
	fmt.Println()
	fmt.Println(ui.Paint(ui.Accent, "┌ ") + ui.Bold("Ember wants to run") + ui.Dim(" ("+d.Why+")"))
	fmt.Println(ui.Paint(ui.Accent, "│ ") + ui.Paint(ui.Ivory, r.Summary()))
	if r.Reason != "" {
		fmt.Println(ui.Paint(ui.Accent, "│ ") + ui.Dim("why: "+r.Reason))
	}
	fmt.Println(ui.Paint(ui.Accent, "└ ") + "risk: " + risk)
	if os.Geteuid() != 0 {
		fmt.Println(ui.Info("Approving needs sudo. Run `sudo ember chat` to approve actions; declining for now."))
		return false
	}
	return confirm("Run it?", false)
}

func (s *session) turn(text string, tier llm.Tier) {
	s.msgs = append(s.msgs, llm.Message{Role: "user", Content: text})
	s.steps = 0
	s.act = ui.StartActivity(ui.Thinking, "Ember is thinking")
	ctx, cancel := context.WithTimeout(ctxBG(), 10*time.Minute)
	defer cancel()
	start := time.Now()
	out, msgs, err := agent.Converse(ctx, s.router, s.tb, s.msgs, tier, 14, false, func(kind, txt string) {
		if s.act == nil {
			return
		}
		switch kind {
		case "thinking":
			s.act.Set(ui.Thinking, "Ember is thinking")
			s.act.Note(txt)
		case "escalated":
			s.act.Set(ui.Thinking, "Calling in the senior model")
			s.act.Note(txt)
		}
	})
	if s.act != nil {
		s.act.Stop("")
		s.act = nil
	}
	if err != nil {
		fmt.Println(ui.Fail(err.Error()))
		s.msgs = s.msgs[:len(s.msgs)-1]
		return
	}
	s.msgs = msgs
	ui.Say(s.cfg.Agent.Name, out)
	meta := fmt.Sprintf("%s · %d step(s)", ui.Clock(time.Since(start)), s.steps)
	if s.tb.Escalated {
		meta += " · senior model"
	}
	fmt.Println(ui.Dim("  " + meta))
	s.tb.Escalated = false
}

func cmdChat(args []string) error {
	cfg, err := loadCfg()
	if err != nil {
		return err
	}
	if err := needRoot("chat"); err != nil {
		return fmt.Errorf("Ember's tools run through its root broker — use: sudo ember chat")
	}
	s := newSession(cfg)
	if !s.router.Available() {
		return fmt.Errorf("no model configured — add DEEPSEEK_API_KEY to /etc/ember/secrets.env (sudo ember init) or a local model (ember local assess)")
	}
	ui.Splash(paths_version(), []string{
		ui.Dim("Chatting on ") + ui.Paint(ui.Ivory, hostname()) + ui.Dim(" · power ") + ui.Paint(ui.Ivory, cfg.Agent.Power),
		ui.Dim("/deep senior model · /clear new topic · /exit"),
	})
	fmt.Println()
	for {
		fmt.Print(ui.Paint(ui.Accent, "you › "))
		line, err := stdin.ReadString('\n')
		if err != nil {
			fmt.Println()
			return nil
		}
		line = strings.TrimSpace(line)
		switch {
		case line == "":
			continue
		case line == "/exit" || line == "/quit" || line == "exit" || line == "quit":
			return nil
		case line == "/clear":
			s.msgs = s.msgs[:1]
			fmt.Println(ui.Dim("  (fresh start)"))
			continue
		case line == "/help":
			fmt.Println(ui.Dim("  /deep QUESTION  use the senior model · /clear  forget this conversation · /exit"))
			continue
		case strings.HasPrefix(line, "/deep"):
			q := strings.TrimSpace(strings.TrimPrefix(line, "/deep"))
			if q == "" {
				q = "Think again about my last question, carefully."
			}
			s.turn(q, llm.Strong)
		default:
			s.turn(line, llm.Fast)
		}
		fmt.Println()
	}
}

func cmdAsk(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf(`usage: sudo ember ask "why is the disk filling up?"`)
	}
	cfg, err := loadCfg()
	if err != nil {
		return err
	}
	if err := needRoot("ask"); err != nil {
		return fmt.Errorf("Ember's tools run through its root broker — use: sudo ember ask \"...\"")
	}
	s := newSession(cfg)
	if !s.router.Available() {
		return fmt.Errorf("no model configured — sudo ember init")
	}
	tier := llm.Fast
	if args[0] == "--deep" {
		tier, args = llm.Strong, args[1:]
	}
	s.turn(strings.Join(args, " "), tier)
	return nil
}

// ── scan ────────────────────────────────────────────────────────────

func cmdScan(args []string) error {
	cfg, err := loadCfg()
	if err != nil {
		return err
	}
	if err := needRoot("scan"); err != nil {
		return fmt.Errorf("the sweep runs checks through Ember's root broker — use: sudo ember scan")
	}
	deep, noAI := false, false
	for _, a := range args {
		deep = deep || a == "--deep"
		noAI = noAI || a == "--no-ai"
	}
	doer := broker.NewDoer(cfg)
	run := func(c string) (string, error) {
		resp, err := doer.Do(policy.Request{Kind: policy.KindExec, Command: c, Actor: "cli", Reason: "sudo ember scan"})
		if err != nil {
			return "", err
		}
		if resp.Decision.Verdict != policy.Allow {
			return "", fmt.Errorf("%s", resp.Decision.Why)
		}
		if resp.Error != "" && !resp.Ran {
			return "", fmt.Errorf("%s", resp.Error)
		}
		return resp.Output, nil
	}
	steps := []string{"Processes & CPU", "Memory", "Disks", "Load", "Services", "Updates", "SSH logins", "Ports, accounts & persistence"}
	if deep {
		steps = append(steps, "Setuid files")
	}
	p := ui.NewPanel("health & security sweep", steps...)
	var findings []monitor.Event
	add := func(i int, evs []monitor.Event, okNote string) {
		findings = append(findings, evs...)
		worst := ui.Done
		note := okNote
		for _, e := range evs {
			if e.Severity.Rank() >= monitor.Warn.Rank() {
				if e.Severity.Rank() >= monitor.High.Rank() {
					worst = ui.Failed
				} else if worst != ui.Failed {
					worst = ui.Warned
				}
				note = e.Subject
			}
		}
		p.Finish(i, worst, note)
	}

	mon := monitor.New(cfg)
	p.Begin(0, "sampling every process twice for CPU usage")
	mon.Tick()
	time.Sleep(1200 * time.Millisecond)
	snap, ev := mon.Tick()
	top := snap.Top(1, func(pr *monitor.Proc) float64 { return pr.CPU })
	note := fmt.Sprintf("%d processes", len(snap.Procs))
	if len(top) > 0 && top[0].CPU > 5 {
		note += fmt.Sprintf(", busiest %s %.0f%%", top[0].Comm, top[0].CPU)
	}
	var cpuEv []monitor.Event
	for _, pr := range snap.Procs {
		if pr.CPU >= cfg.Watch.CPURunawayPercent {
			cpuEv = append(cpuEv, monitor.Event{Severity: monitor.Warn, Subject: fmt.Sprintf("%s (pid %d) at %.0f%% CPU", pr.Comm, pr.PID, pr.CPU), Kind: "runaway", PID: pr.PID})
		}
	}
	add(0, cpuEv, note)

	p.Begin(1, "")
	var memEv, diskEv, loadEv []monitor.Event
	for _, e := range ev {
		switch e.Kind {
		case "memory":
			memEv = append(memEv, e)
		case "disk":
			diskEv = append(diskEv, e)
		case "load":
			loadEv = append(loadEv, e)
		}
	}
	add(1, memEv, fmt.Sprintf("%.0f%% used, %s free", snap.MemUsedPct(), monitor.Human(snap.MemAvail)))
	p.Begin(2, "")
	fullest := ""
	var fp float64
	for _, d := range snap.Disks {
		if d.Pct > fp {
			fp, fullest = d.Pct, d.Mount
		}
	}
	add(2, diskEv, fmt.Sprintf("%d filesystems, fullest %s %.0f%%", len(snap.Disks), fullest, fp))
	p.Begin(3, "")
	add(3, loadEv, fmt.Sprintf("%.2f on %d cores", snap.Load1, snap.Cores))

	p.Begin(4, "systemctl --failed")
	if us, err := monitor.FailedUnits(run); err != nil {
		p.Finish(4, ui.Skipped, err.Error())
	} else {
		add(4, monitor.FailedUnitEvents(us), "no failed units")
	}
	p.Begin(5, "apt list --upgradable")
	if u, err := monitor.PendingUpdates(run); err != nil {
		p.Finish(5, ui.Skipped, err.Error())
	} else {
		add(5, u.Events(), fmt.Sprintf("%d pending, %d security", u.Total, u.Security))
	}
	p.Begin(6, "journalctl -u ssh, last 10 minutes")
	add(6, monitor.SSHFailures(run, cfg.Watch.SSHFailThreshold), "quiet")
	p.Begin(7, "comparing with the learned baseline")
	base := monitor.LoadBaseline()
	baseNote := "matches baseline"
	if base.Learned.IsZero() {
		baseNote = "baseline learned (first scan)"
	}
	add(7, monitor.Drift(run, base, deep), baseNote)
	if deep {
		p.Begin(8, "find / -perm -4000 (this takes a while)")
		p.Finish(8, ui.Done, fmt.Sprintf("%d setuid/setgid files", len(base.SUID)))
	}
	worst := 0
	for _, f := range findings {
		worst = max(worst, f.Severity.Rank())
	}
	summary := ui.OK("All clear.")
	if worst >= 1 {
		n := 0
		for _, f := range findings {
			if f.Severity.Rank() >= 1 {
				n++
			}
		}
		summary = ui.Warn(fmt.Sprintf("%d finding(s) worth a look.", n))
	}
	p.Close(summary)

	r := llm.NewRouter(cfg)
	if noAI || !r.Available() || worst == 0 {
		for _, f := range findings {
			if f.Severity.Rank() >= 1 {
				fmt.Printf("  %s %s\n    %s\n", sevGlyph(string(f.Severity)), f.Subject, ui.Dim(clipS(f.Detail, 160)))
			}
		}
		return nil
	}
	var b strings.Builder
	for _, f := range findings {
		if f.Severity.Rank() >= 1 {
			fmt.Fprintf(&b, "- [%s] %s: %s\n", f.Severity, f.Subject, f.Detail)
		}
	}
	s := newSession(cfg)
	s.turn("I just ran a health and security sweep. Findings:\n"+b.String()+"\nInvestigate read-only where useful, then give me a short prioritised list: what matters, why, and the exact next step for each. Do not change anything.", llm.Fast)
	return nil
}

func clipS(s string, n int) string {
	if len(s) > n {
		return s[:n] + "…"
	}
	return s
}
