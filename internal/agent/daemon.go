package agent

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/CrystalRockMarket/ember/internal/broker"
	"github.com/CrystalRockMarket/ember/internal/config"
	"github.com/CrystalRockMarket/ember/internal/llm"
	"github.com/CrystalRockMarket/ember/internal/monitor"
	"github.com/CrystalRockMarket/ember/internal/notify"
	"github.com/CrystalRockMarket/ember/internal/policy"
)

// Daemon is the long-running agent.
type Daemon struct {
	cfg    *config.Config
	router *llm.Router
	mon    *monitor.Monitor
	doer   broker.Doer
	state  *State
	base   *monitor.Baseline
	mailed map[string]time.Time
}

func NewDaemon(cfg *config.Config) *Daemon {
	return &Daemon{cfg: cfg, router: llm.NewRouter(cfg), mon: monitor.New(cfg), doer: broker.NewDoer(cfg),
		state: LoadState(), base: monitor.LoadBaseline(), mailed: map[string]time.Time{}}
}

func (d *Daemon) run(cmd string) (string, error) {
	resp, err := d.doer.Do(policy.Request{Kind: policy.KindExec, Command: cmd, Actor: "agent", Reason: "routine check"})
	if err != nil {
		return "", err
	}
	if resp.Decision.Verdict != policy.Allow {
		return "", fmt.Errorf("refused: %s", resp.Decision.Why)
	}
	if resp.Error != "" && !resp.Ran {
		return "", fmt.Errorf("%s", resp.Error)
	}
	return resp.Output, nil
}

// Run loops until SIGTERM/SIGINT. SIGHUP reloads the config.
func (d *Daemon) Run(ctx context.Context) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	sig := make(chan os.Signal, 4)
	signal.Notify(sig, syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP)
	d.state.Started = time.Now()
	d.state.Save()
	log.Printf("Ember agent started · power=%s · model=%s · interval=%ds", d.cfg.Agent.Power, d.router.Describe(llm.Fast), d.cfg.Agent.IntervalSeconds)
	if !d.router.Available() {
		log.Printf("no model available — running rule-based only (add DEEPSEEK_API_KEY to /etc/ember/secrets.env)")
	}

	tick := time.NewTicker(time.Duration(d.cfg.Agent.IntervalSeconds) * time.Second)
	defer tick.Stop()
	var lastChecks, lastUpdates time.Time
	first := true
	for {
		now := time.Now()
		_, ev := d.mon.Tick()
		if first || now.Sub(lastChecks) >= 5*time.Minute {
			lastChecks = now
			if us, err := monitor.FailedUnits(d.run); err == nil {
				ev = append(ev, monitor.FailedUnitEvents(us)...)
			}
			ev = append(ev, monitor.SSHFailures(d.run, d.cfg.Watch.SSHFailThreshold)...)
		}
		if first || now.Sub(d.state.LastDrift) >= 6*time.Hour {
			deep := now.Sub(d.state.LastDeepScan) >= 24*time.Hour
			ev = append(ev, monitor.Drift(d.run, d.base, deep)...)
			if deep {
				d.state.LastDeepScan = now
			}
			d.state.LastDrift = now
		}
		// Updates are checked every 30 minutes so the maintenance window
		// and aggressive patching are never missed.
		if first || now.Sub(lastUpdates) >= 30*time.Minute {
			lastUpdates = now
			if u, err := monitor.PendingUpdates(d.run); err == nil {
				ev = append(ev, u.Events()...)
				d.patch(u)
			}
		}
		for _, e := range ev {
			if d.fresh(e) {
				d.handle(ctx, e)
			}
		}
		d.maybeReport(now)
		d.state.Save()
		first = false

		select {
		case <-ctx.Done():
			return nil
		case s := <-sig:
			if s == syscall.SIGHUP {
				if c, err := config.Load(); err == nil {
					d.cfg = c
					d.router = llm.NewRouter(c)
					d.doer = broker.NewDoer(c)
					log.Printf("config reloaded · power=%s", c.Agent.Power)
				} else {
					log.Printf("config reload failed, keeping old config: %v", err)
				}
				continue
			}
			log.Printf("Ember agent stopping (%s)", s)
			d.state.Save()
			return nil
		case <-tick.C:
		}
	}
}

// fresh de-duplicates events: the same key is re-raised only after a
// cooldown that shrinks with severity.
func (d *Daemon) fresh(e monitor.Event) bool {
	cool := map[monitor.Severity]time.Duration{monitor.Info: 24 * time.Hour, monitor.Warn: 6 * time.Hour, monitor.High: time.Hour, monitor.Critical: 30 * time.Minute}[e.Severity]
	last, ok := d.state.Seen[e.Key]
	if ok && time.Since(last) < cool {
		return false
	}
	d.state.Seen[e.Key] = time.Now()
	d.state.SeenCount[e.Key]++
	return true
}

func (d *Daemon) handle(ctx context.Context, e monitor.Event) {
	log.Printf("[%s] %s", e.Severity, e.Subject)
	e.Outcome = d.remediate(e)
	if e.Severity.Rank() >= monitor.High.Rank() && d.router.Available() {
		e.Notes = d.investigate(ctx, e)
	}
	SaveEvent(e)
	min := map[string]monitor.Severity{"warn": monitor.Warn, "high": monitor.High, "critical": monitor.Critical}[d.cfg.Mail.MinSeverity]
	if e.Severity.Rank() >= min.Rank() {
		body := fmt.Sprintf("%s\n\n%s\n", e.Subject, e.Detail)
		if e.Outcome != "" {
			body += "\n## What Ember did\n" + e.Outcome + "\n"
		}
		if e.Notes != "" {
			body += "\n## Ember's analysis\n" + e.Notes + "\n"
		}
		if n := PendingCount(); n > 0 {
			body += fmt.Sprintf("\n## Waiting for you\n%d proposed action(s): sudo ember pending\n", n)
		}
		d.mail(e.Key, string(e.Severity)+": "+e.Subject, body)
	}
}

func (d *Daemon) mail(key, subject, body string) {
	if !d.cfg.Mail.Enabled {
		return
	}
	if t, ok := d.mailed[key]; ok && time.Since(t) < 30*time.Minute {
		return
	}
	d.mailed[key] = time.Now()
	if err := notify.Send(d.cfg, subject, body); err != nil {
		log.Printf("email failed: %v", err)
	}
}

// remediate applies Ember's deterministic first-aid rules. The broker
// still decides whether each step is allowed at the current power level.
func (d *Daemon) remediate(e monitor.Event) string {
	t := d.cfg.Temperament
	if t.Remediation == "cautious" && e.Kind != "service" && e.Kind != "disk" {
		return ""
	}
	tb := &Toolbox{Cfg: d.cfg, Doer: d.doer, Actor: "agent"}
	var steps []string
	do := func(r policy.Request) {
		r.Actor = "agent"
		r.Reason = "auto-remediation: " + e.Subject
		steps = append(steps, r.Summary()+" → "+firstLine(tb.Do(r)))
	}
	switch e.Kind {
	case "service":
		u := e.Unit
		recent := 0
		for _, ts := range d.state.Restarts[u] {
			if time.Since(ts) < 24*time.Hour {
				recent++
			}
		}
		if recent >= 3 {
			return "Restarted 3 times in 24h already; leaving it for a human."
		}
		d.state.Restarts[u] = append(d.state.Restarts[u], time.Now())
		do(policy.Request{Kind: policy.KindService, Unit: u, Action: "restart"})
	case "leak", "memory":
		if e.Kind == "memory" || e.Severity.Rank() >= monitor.High.Rank() {
			if e.Unit != "" && !strings.HasPrefix(e.Unit, "ember") {
				do(policy.Request{Kind: policy.KindService, Unit: e.Unit, Action: "restart"})
			} else if t.Remediation == "assertive" && e.PID > 1 {
				do(policy.Request{Kind: policy.KindKill, PID: e.PID, Signal: "TERM"})
			}
		}
	case "runaway":
		do(policy.Request{Kind: policy.KindRenice, PID: e.PID})
		if t.Remediation == "assertive" && d.state.SeenCount[e.Key] >= 2 {
			if e.Unit != "" {
				do(policy.Request{Kind: policy.KindService, Unit: e.Unit, Action: "restart"})
			} else {
				do(policy.Request{Kind: policy.KindKill, PID: e.PID, Signal: "TERM"})
			}
		}
	case "disk":
		if e.Severity == monitor.Critical {
			do(policy.Request{Kind: policy.KindAptClean})
			do(policy.Request{Kind: policy.KindJournalTrim})
		}
	}
	return strings.Join(steps, "\n")
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

// patch applies security updates according to patch_aggression.
func (d *Daemon) patch(u monitor.Updates) {
	if u.Security == 0 {
		return
	}
	now := time.Now()
	agg := d.cfg.Temperament.PatchAggression
	due := false
	switch agg {
	case "aggressive":
		due = now.Sub(d.state.LastPatch) >= 2*time.Hour
	case "balanced":
		due = config.InWindow(d.cfg.Temperament.MaintenanceWindow, now.Hour()*60+now.Minute()) && now.Sub(d.state.LastPatch) >= 20*time.Hour
	}
	if !due {
		return
	}
	d.state.LastPatch = now
	tb := &Toolbox{Cfg: d.cfg, Doer: d.doer, Actor: "agent"}
	out := tb.Do(policy.Request{Kind: policy.KindAptSecurity, Actor: "agent", Reason: fmt.Sprintf("%d security updates pending (patch_aggression=%s)", u.Security, agg)})
	ev := monitor.Event{Time: now, Key: "patched:" + now.Format("2006-01-02T15"), Kind: "updates", Severity: monitor.Info,
		Subject: fmt.Sprintf("Applied %d security update(s)", u.Security), Detail: strings.Join(u.SecurityPkgs, ", "), Outcome: firstLine(out)}
	SaveEvent(ev)
}

func (d *Daemon) investigate(ctx context.Context, e monitor.Event) string {
	tb := &Toolbox{Cfg: d.cfg, Doer: d.doer, Actor: "agent",
		Notify: func(subj, body string, sev monitor.Severity) { d.mail("llm:"+subj, string(sev)+": "+subj, body) }}
	tier := llm.Fast
	if e.Severity == monitor.Critical && d.cfg.LLM.Escalate != "never" {
		tier = llm.Strong
	}
	prompt := fmt.Sprintf("Event (%s): %s\n%s\nAlready done automatically: %s\n\nInvestigate read-only first. Fix it if your power level allows and it is clearly safe; otherwise propose the fix. End with a 3-6 line summary for the administrator.",
		e.Severity, e.Subject, e.Detail, nz(e.Outcome, "nothing"))
	msgs := []llm.Message{{Role: "system", Content: SystemPrompt(d.cfg, "agent")}, {Role: "user", Content: prompt}}
	cctx, cancel := context.WithTimeout(ctx, 6*time.Minute)
	defer cancel()
	out, _, err := Converse(cctx, d.router, tb, msgs, tier, 8, true, nil)
	if err != nil {
		return "(analysis unavailable: " + err.Error() + ")"
	}
	return out
}

func (d *Daemon) maybeReport(now time.Time) {
	at, err := config.ParseClock(d.cfg.Mail.ReportTime)
	if err != nil {
		return
	}
	today := now.Format("2006-01-02")
	if d.state.LastReport == today || now.Hour()*60+now.Minute() < at {
		return
	}
	d.state.LastReport = today
	rep := BuildReport(context.Background(), d.cfg, d.router, d.mon.Peak, d.run, now)
	SaveReport(now, rep.Text)
	d.mon.ResetPeaks()
	if d.cfg.Mail.Enabled {
		if err := notify.Send(d.cfg, rep.Subject, rep.Text); err != nil {
			log.Printf("nightly report email failed: %v", err)
		}
	}
}

func nz(s, d string) string {
	if s == "" {
		return d
	}
	return s
}
