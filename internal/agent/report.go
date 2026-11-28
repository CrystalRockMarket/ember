package agent

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/CrystalRockMarket/ember/internal/audit"
	"github.com/CrystalRockMarket/ember/internal/config"
	"github.com/CrystalRockMarket/ember/internal/llm"
	"github.com/CrystalRockMarket/ember/internal/locks"
	"github.com/CrystalRockMarket/ember/internal/monitor"
	"github.com/CrystalRockMarket/ember/internal/paths"
)

type Report struct {
	Subject string
	Text    string
}

// BuildReport assembles the daily report. Facts come from Ember's own
// records; the model only writes the short summary at the top.
func BuildReport(ctx context.Context, cfg *config.Config, r *llm.Router, peaks monitor.Peaks, run monitor.Runner, now time.Time) Report {
	midnight := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	events := EventsOn(now)
	acts := audit.Since(paths.AuditLog(), midnight)
	pkgs := monitor.AptHistory(midnight)
	upd, _ := monitor.PendingUpdates(run)
	advice := monitor.SSHDAdvice(run)
	ls, _ := locks.Load()
	props := []Proposal{}
	for _, p := range LoadProposals() {
		if p.Status == "pending" {
			props = append(props, p)
		}
	}
	snap := monitor.Sample()

	counts := map[monitor.Severity]int{}
	for _, e := range events {
		counts[e.Severity]++
	}
	var b strings.Builder
	line := func(f string, a ...any) { fmt.Fprintf(&b, f+"\n", a...) }
	host, _ := os.Hostname()

	needs := counts[monitor.Critical] + len(props)
	status := "All quiet"
	switch {
	case counts[monitor.Critical] > 0:
		status = fmt.Sprintf("%d critical event(s) today", counts[monitor.Critical])
	case len(props) > 0:
		status = fmt.Sprintf("%d action(s) waiting for your approval", len(props))
	case counts[monitor.High] > 0:
		status = fmt.Sprintf("%d issue(s) handled or flagged", counts[monitor.High])
	}

	line("## At a glance")
	line("%s — %s", host, now.Format("Monday 2 January 2006"))
	line("Status: %s", status)
	line("Power: %s · patching: %s · remediation: %s", cfg.Agent.Power, cfg.Temperament.PatchAggression, cfg.Temperament.Remediation)
	line("Events: %d critical, %d high, %d warnings, %d info", counts[monitor.Critical], counts[monitor.High], counts[monitor.Warn], counts[monitor.Info])
	summaryAt := b.Len()

	if len(props) > 0 {
		line("")
		line("## Waiting for you")
		for _, p := range props {
			line("- %s", p.String())
		}
		line("Review with: sudo ember pending · approve with: sudo ember approve <id>")
	}

	line("")
	line("## What happened")
	if len(events) == 0 {
		line("Nothing noteworthy.")
	}
	sort.SliceStable(events, func(i, j int) bool { return events[i].Severity.Rank() > events[j].Severity.Rank() })
	for i, e := range events {
		if i >= 25 {
			line("… and %d more (ember events --today)", len(events)-25)
			break
		}
		line("- [%s] %s %s", e.Severity, e.Time.Format("15:04"), e.Subject)
		if e.Outcome != "" {
			for _, o := range strings.Split(e.Outcome, "\n") {
				line("    did: %s", o)
			}
		}
	}

	var changes []audit.Entry
	for _, a := range acts {
		if a.Risk != "read" && a.Kind != "lock_verify" && !(a.Actor == "agent" && a.Verdict == "deny" && a.Reason == "routine check") {
			changes = append(changes, a)
		}
	}
	line("")
	line("## Actions Ember took or attempted")
	if len(changes) == 0 {
		line("None — only read-only checks.")
	}
	for i, a := range changes {
		if i >= 30 {
			line("… %d more in the audit log", len(changes)-30)
			break
		}
		res := a.Verdict
		if a.Exit != nil {
			res = fmt.Sprintf("exit %d", *a.Exit)
		}
		line("- %s %s → %s (audit #%d)", a.Time[11:16], a.Summary, res, a.Seq)
	}

	line("")
	line("## Patch notes")
	if len(pkgs) == 0 {
		line("No packages changed today.")
	}
	for i, p := range pkgs {
		if i >= 40 {
			line("… %d more in /var/log/apt/history.log", len(pkgs)-40)
			break
		}
		if p.From != "" {
			line("- %s %s: %s → %s", p.Action, p.Pkg, p.From, p.To)
		} else {
			line("- %s %s %s", p.Action, p.Pkg, p.To)
		}
	}
	line("Still pending: %d update(s), %d security.", upd.Total, upd.Security)
	if upd.RebootRequired {
		line("A reboot is required to finish updates (%s).", strings.Join(upd.RebootPkgs, ", "))
	}

	line("")
	line("## Security")
	sec := 0
	for _, e := range events {
		if e.Kind == "security" {
			line("- [%s] %s", e.Severity, e.Subject)
			sec++
		}
	}
	if sec == 0 {
		line("No security events. Listening ports, accounts, scheduled jobs and setuid files match the baseline.")
	}
	for _, a := range advice {
		line("- advice: %s", a)
	}
	line("Locks: %d path(s) hidden from Ember. Verify any time: sudo ember lock verify", len(ls))
	line("Zero-days: Ember cannot prevent unknown exploits. It narrows the window by patching quickly and flags the tell-tale changes attackers make.")

	line("")
	line("## Resources")
	line("Peak load %.2f on %d cores · peak memory %.0f%% · fullest disk %s at %.0f%%", peaks.MaxLoad1, snap.Cores, peaks.MaxMemPct, nz(peaks.MaxDiskName, "/"), peaks.MaxDiskPct)
	line("Now: memory %.0f%% used, uptime %s", snap.MemUsedPct(), snap.Uptime.Round(time.Minute))

	text := b.String()
	if r != nil && r.Available() {
		prompt := "Here is today's factual report for this server. Write 2-4 plain sentences summarising the day for the administrator: what mattered, what Ember did, and anything they should do. No headings, no lists, do not invent facts.\n\n" + text
		cctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
		m, _, err := r.Chat(cctx, llm.Fast, []llm.Message{{Role: "system", Content: SystemPrompt(cfg, "agent")}, {Role: "user", Content: prompt}}, nil, true)
		cancel()
		if err == nil && strings.TrimSpace(m.Content) != "" {
			text = text[:summaryAt] + "\n## Ember's summary\n" + strings.TrimSpace(m.Content) + "\n" + text[summaryAt:]
		}
	}
	text += "\n—\nEmber is beta software. Keep tested backups. Full record: sudo ember audit tail\n"

	subj := "Nightly report: " + strings.ToLower(status)
	if needs > 0 {
		subj = "Nightly report: " + status + " — needs you"
	}
	return Report{Subject: subj, Text: text}
}

func SaveReport(now time.Time, text string) string {
	os.MkdirAll(paths.ReportsDir(), 0o750)
	p := filepath.Join(paths.ReportsDir(), now.Format("2006-01-02")+".txt")
	os.WriteFile(p, []byte(text), 0o640)
	return p
}
