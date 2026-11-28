package main

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/CrystalRockMarket/ember/internal/agent"
	"github.com/CrystalRockMarket/ember/internal/audit"
	"github.com/CrystalRockMarket/ember/internal/broker"
	"github.com/CrystalRockMarket/ember/internal/llm"
	"github.com/CrystalRockMarket/ember/internal/locks"
	"github.com/CrystalRockMarket/ember/internal/monitor"
	"github.com/CrystalRockMarket/ember/internal/notify"
	"github.com/CrystalRockMarket/ember/internal/paths"
	"github.com/CrystalRockMarket/ember/internal/policy"
	"github.com/CrystalRockMarket/ember/internal/rag"
	"github.com/CrystalRockMarket/ember/internal/ui"
)

func paths_version() string { return paths.Version }

// ── docs (RAG) ───────────────────────────────────────────────────────

func cmdDocs(args []string) error {
	if len(args) == 0 {
		args = []string{"stats"}
	}
	cfg, err := loadCfg()
	if err != nil {
		return err
	}
	switch args[0] {
	case "ingest", "build", "rebuild":
		if err := needRoot("docs ingest"); err != nil {
			return err
		}
		roots := args[1:]
		if len(roots) == 0 {
			if old, err := rag.Load(paths.DocsIndex()); err == nil {
				roots = old.Roots
			}
		}
		if len(roots) == 0 {
			return fmt.Errorf("usage: sudo ember docs ingest /path/to/docs [more dirs]")
		}
		for _, r := range roots {
			if _, err := os.Stat(r); err != nil {
				return err
			}
		}
		steps := []string{"Find documents", "Read & chunk", "Save library"}
		if cfg.RAG.EmbedModel != "" {
			steps = []string{"Find documents", "Read & chunk", "Embed (" + cfg.RAG.EmbedModel + ")", "Save library"}
		}
		p := ui.NewPanel("building the documentation library", steps...)
		phase := -1
		idxOf := map[string]int{"scan": 0, "read": 1, "embed": 2}
		p.Begin(0, strings.Join(roots, ", "))
		idx, err := rag.Build(ctxBG(), roots, cfg.LLM.LocalURL, cfg.RAG.EmbedModel, func(ph string, done, total int) {
			i := idxOf[ph]
			if i != phase {
				if phase >= 0 {
					p.Finish(phase, ui.Done, "")
				}
				phase = i
				p.Begin(i, "")
			}
			if total > 0 {
				p.Detail(fmt.Sprintf("%d / %d", done, total), float64(done)/float64(total))
			} else {
				p.Detail(fmt.Sprintf("%d files found", done), 0)
			}
		})
		if err != nil {
			if phase < 0 {
				phase = 0
			}
			p.Finish(phase, ui.Failed, err.Error())
			p.Close("")
			return err
		}
		p.Finish(phase, ui.Done, fmt.Sprintf("%d passages", len(idx.Chunks)))
		last := len(steps) - 1
		p.Begin(last, paths.DocsIndex())
		if err := idx.Save(paths.DocsIndex()); err != nil {
			p.Finish(last, ui.Failed, err.Error())
			p.Close("")
			return err
		}
		st, _ := os.Stat(paths.DocsIndex())
		p.Finish(last, ui.Done, monitor.Human(uint64(st.Size())))
		p.Close(ui.OK(fmt.Sprintf("Library ready: %d passages from %d files, %d distinct terms.", len(idx.Chunks), idx.Files, len(idx.Post))))
		fmt.Println(ui.Dim("  Try it: ember docs search \"restart limit for a failing service\""))
	case "search":
		if len(args) < 2 {
			return fmt.Errorf(`usage: ember docs search "query"`)
		}
		idx, err := rag.Load(paths.DocsIndex())
		if err != nil {
			return fmt.Errorf("no library yet — sudo ember docs ingest DIR")
		}
		q := strings.Join(args[1:], " ")
		hits := idx.Search(ctxBG(), q, max(5, cfg.RAG.TopK), cfg.LLM.LocalURL)
		if len(hits) == 0 {
			fmt.Println(ui.Info("No matches."))
		}
		for i, h := range hits {
			fmt.Printf("%s %s %s\n", ui.Paint(ui.Accent, fmt.Sprintf("[%d]", i+1)), ui.Bold(h.Title), ui.Dim(fmt.Sprintf("%.2f", h.Score)))
			fmt.Println("    " + ui.Dim(h.Source))
			fmt.Println("    " + clipS(strings.Join(strings.Fields(h.Text), " "), 240))
		}
	case "stats":
		idx, err := rag.Load(paths.DocsIndex())
		if err != nil {
			fmt.Println(ui.Info("No documentation library yet. Build one: sudo ember docs ingest /path/to/docs"))
			return nil
		}
		fmt.Printf("%d passages · %d files · %d terms · built %s\n", len(idx.Chunks), idx.Files, len(idx.Post), idx.Built.Format("2 Jan 2006 15:04"))
		fmt.Println(ui.Dim("sources: " + strings.Join(idx.Roots, ", ")))
		if idx.EmbModel != "" {
			fmt.Println(ui.Dim("semantic search: " + idx.EmbModel))
		}
	default:
		return fmt.Errorf("usage: ember docs ingest DIR... | search QUERY | stats")
	}
	return nil
}

// ── policy dry-run ───────────────────────────────────────────────────

// cmdPolicy shows the decision Ember's broker would make without running
// anything. It is deliberately side-effect free: no broker call, no sandbox,
// no audit entry. Useful for checking a command before trusting it.
func cmdPolicy(args []string) error {
	if len(args) < 2 || args[0] != "check" {
		return fmt.Errorf(`usage: ember policy check "shell command"`)
	}
	cmd := strings.Join(args[1:], " ")
	cfg, err := loadCfg()
	if err != nil {
		return err
	}
	ls, err := locks.Load()
	if err != nil {
		return fmt.Errorf("locks: %w", err)
	}
	now := time.Now()
	d := policy.Evaluate(policy.Request{Kind: policy.KindExec, Command: cmd, Actor: "cli"}, cfg, locks.Paths(ls), now.Hour()*60+now.Minute())
	fmt.Printf("command:    %s\nverdict:    %s\nrisk:       %s\nread_only:  %v\nwhy:        %s\n", cmd, d.Verdict, d.Risk, d.ReadOnly, d.Why)
	if d.Verdict != policy.Allow {
		return fmt.Errorf("refused: %s", d.Why)
	}
	return nil
}

// ── proposals ────────────────────────────────────────────────────────

func cmdPending() error {
	ps := agent.LoadProposals()
	n := 0
	for _, p := range ps {
		if p.Status != "pending" {
			continue
		}
		n++
		fmt.Printf("%s %s\n", ui.Paint(ui.Accent, fmt.Sprintf("#%d", p.ID)), ui.Bold(p.Request.Summary()))
		fmt.Printf("    %s\n    %s\n", ui.Dim(p.Time.Format("Jan 2 15:04")+" · "+p.Why), p.Request.Reason)
	}
	if n == 0 {
		fmt.Println(ui.OK("Nothing waiting for approval."))
	} else {
		fmt.Println(ui.Dim("\nsudo ember approve ID · sudo ember reject ID"))
	}
	return nil
}

func cmdDecide(args []string, approve bool) error {
	if err := needRoot("approve/reject"); err != nil {
		return err
	}
	if len(args) != 1 {
		return fmt.Errorf("usage: sudo ember approve ID")
	}
	id, err := strconv.Atoi(strings.TrimPrefix(args[0], "#"))
	if err != nil {
		return err
	}
	cfg, err := loadCfg()
	if err != nil {
		return err
	}
	ps := agent.LoadProposals()
	for i, p := range ps {
		if p.ID != id {
			continue
		}
		if p.Status != "pending" {
			return fmt.Errorf("#%d is already %s", id, p.Status)
		}
		if !approve {
			ps[i].Status = "rejected"
			fmt.Println(ui.OK(fmt.Sprintf("Rejected #%d.", id)))
			return agent.SaveProposals(ps)
		}
		fmt.Println(ui.Bold(p.Request.Summary()))
		if !confirm("Run this now as root, inside Ember's sandbox?", false) {
			return nil
		}
		r := p.Request
		r.Approved, r.Actor = true, "cli"
		a := ui.StartActivity(ui.Working, "Running #"+args[0])
		resp := broker.Execute(r, cfg, true)
		a.Stop("")
		ps[i].Status = "done"
		ps[i].Result = fmt.Sprintf("%s exit %d", resp.Decision.Verdict, resp.Exit)
		agent.SaveProposals(ps)
		if resp.Decision.Verdict != policy.Allow {
			return fmt.Errorf("still refused: %s", resp.Decision.Why)
		}
		fmt.Println(strings.TrimSpace(resp.Output))
		fmt.Println(ui.OK(fmt.Sprintf("Done (exit %d, audit #%d).", resp.Exit, resp.AuditSeq)))
		return nil
	}
	return fmt.Errorf("no proposal #%d", id)
}

// ── records ──────────────────────────────────────────────────────────

func cmdEvents(args []string) error {
	n := 30
	var ev []monitor.Event
	if len(args) > 0 && args[0] == "--today" {
		ev = agent.EventsOn(time.Now())
	} else {
		if len(args) > 0 {
			n, _ = strconv.Atoi(args[0])
		}
		ev = agent.RecentEvents(n)
	}
	if len(ev) == 0 {
		fmt.Println(ui.Info("No events recorded yet."))
	}
	for _, e := range ev {
		fmt.Printf("%s %s %s\n", sevGlyph(string(e.Severity)), ui.Dim(e.Time.Format("Jan 2 15:04")), e.Subject)
		if e.Outcome != "" {
			fmt.Println("    " + ui.Paint(ui.Sage, "did: ") + ui.Dim(strings.ReplaceAll(e.Outcome, "\n", "\n         ")))
		}
		if e.Notes != "" {
			fmt.Println("    " + ui.Dim(clipS(strings.ReplaceAll(e.Notes, "\n", " "), 200)))
		}
	}
	return nil
}

func cmdReport(args []string) error {
	cfg, err := loadCfg()
	if err != nil {
		return err
	}
	send := len(args) > 0 && args[0] == "--send"
	doer := broker.NewDoer(cfg)
	run := func(c string) (string, error) {
		resp, err := doer.Do(policy.Request{Kind: policy.KindExec, Command: c, Actor: "cli", Reason: "report"})
		if err != nil {
			return "", err
		}
		if resp.Error != "" && !resp.Ran {
			return "", fmt.Errorf("%s", resp.Error)
		}
		return resp.Output, nil
	}
	a := ui.StartActivity(ui.Writing, "Writing today's report")
	r := llm.NewRouter(cfg)
	peaks := monitor.Peaks{}
	s := monitor.Sample()
	peaks.MaxLoad1, peaks.MaxMemPct = s.Load1, s.MemUsedPct()
	rep := agent.BuildReport(context.Background(), cfg, r, peaks, run, time.Now())
	a.Stop("")
	fmt.Println(ui.Bold(rep.Subject))
	fmt.Println(rep.Text)
	if send {
		if err := notify.Send(cfg, rep.Subject, rep.Text); err != nil {
			return err
		}
		fmt.Println(ui.OK("Emailed."))
	}
	return nil
}

func cmdAudit(args []string) error {
	sub := "tail"
	if len(args) > 0 {
		sub = args[0]
	}
	switch sub {
	case "verify":
		a := ui.StartActivity(ui.Working, "Checking the hash chain")
		n, err := audit.Verify(paths.AuditLog())
		a.Stop("")
		if err != nil {
			return fmt.Errorf("audit trail BROKEN: %v", err)
		}
		fmt.Println(ui.OK(fmt.Sprintf("%d entries, chain intact — nothing was removed or edited.", n)))
	case "tail":
		n := 25
		if len(args) > 1 {
			n, _ = strconv.Atoi(args[1])
		}
		es, err := audit.Tail(paths.AuditLog(), n)
		if err != nil {
			return err
		}
		for _, e := range es {
			v := e.Verdict
			col := ui.Muted
			switch v {
			case "allow", "PASS":
				col = ui.Sage
			case "deny", "FAIL":
				col = ui.Red
			case "needs_approval":
				col = ui.Amber
			}
			exit := ""
			if e.Exit != nil {
				exit = fmt.Sprintf(" exit %d", *e.Exit)
			}
			fmt.Printf("%s %s %-6s %s %s%s\n", ui.Dim(fmt.Sprintf("#%-5d", e.Seq)), ui.Dim(e.Time[5:16]), e.Actor, ui.Paint(col, fmt.Sprintf("%-14s", v)), clipS(e.Summary, 90), ui.Dim(exit))
			if v != "allow" && e.Why != "" {
				fmt.Println("        " + ui.Dim(clipS(e.Why, 140)))
			}
		}
	default:
		return fmt.Errorf("usage: ember audit tail [N] | verify")
	}
	return nil
}

// ── demo ─────────────────────────────────────────────────────────────

func cmdDemo() error {
	if !ui.AnimOn {
		return fmt.Errorf("animations are off (not a colour terminal, or NO_COLOR/EMBER_NO_ANIM set)")
	}
	ui.Splash(paths.Version, []string{ui.Dim("A tour of Ember's states.")})
	fmt.Println()
	show := func(m ui.Mode, label, note string, d time.Duration) {
		a := ui.StartActivity(m, label)
		a.Note(note)
		time.Sleep(d)
		a.Stop(ui.OK(label))
	}
	show(ui.Thinking, "Thinking", "walls brighten in sequence", 3*time.Second)
	show(ui.Writing, "Writing", "the whole mark breathes", 2500*time.Millisecond)
	show(ui.Working, "Working", "a highlight circles the ring", 3*time.Second)
	a := ui.StartActivity(ui.Progress, "Counting")
	for i := 0; i <= 40; i++ {
		a.Step(i, 40, "progress fills the seven walls")
		time.Sleep(70 * time.Millisecond)
	}
	a.Stop(ui.OK("Progress"))
	fmt.Println()
	steps := []string{"Processes & CPU", "Memory", "Disks", "Services", "Updates", "SSH logins", "Baseline"}
	p := ui.NewPanel("sample sweep", steps...)
	for i := range steps {
		p.Begin(i, "checking "+strings.ToLower(steps[i]))
		for k := 0; k <= 5; k++ {
			p.Detail("checking "+strings.ToLower(steps[i]), float64(k)/5)
			time.Sleep(120 * time.Millisecond)
		}
		st := ui.Done
		if i == 4 {
			st = ui.Warned
		}
		p.Finish(i, st, map[bool]string{true: "3 security updates", false: ""}[i == 4])
	}
	p.Close(ui.OK("Each wall catches fire as a step completes; the bar, counts and ETA agree with it."))
	ui.Say("Ember", "That's me. When I'm thinking the ring glows wall by wall, when I'm talking it breathes, and when I'm working it turns. Run `sudo ember chat` to talk.")
	return nil
}
