package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/CrystalRockMarket/ember/internal/broker"
	"github.com/CrystalRockMarket/ember/internal/config"
	"github.com/CrystalRockMarket/ember/internal/llm"
	"github.com/CrystalRockMarket/ember/internal/monitor"
	"github.com/CrystalRockMarket/ember/internal/paths"
	"github.com/CrystalRockMarket/ember/internal/policy"
	"github.com/CrystalRockMarket/ember/internal/rag"
)

// Toolbox is what the model can do. Every tool that touches the system
// becomes a policy.Request and goes through the broker.
type Toolbox struct {
	Cfg   *config.Config
	Doer  broker.Doer
	Actor string // "agent" or "chat"
	// Approve asks a human (chat mode). nil = queue as a proposal.
	Approve func(r policy.Request, d policy.Decision) bool
	// OnTool reports activity for the UI.
	OnTool func(name, summary string)
	// Notify sends a message to the human (daemon mode).
	Notify func(subject, body string, sev monitor.Severity)

	idx       *rag.Index
	idxLoaded bool
	Escalated bool
	Actions   []string // what was done, for summaries
}

func obj(props map[string]any, req ...string) map[string]any {
	return map[string]any{"type": "object", "properties": props, "required": req}
}
func str(desc string) map[string]any { return map[string]any{"type": "string", "description": desc} }
func num(desc string) map[string]any { return map[string]any{"type": "integer", "description": desc} }
func enum(desc string, vals ...string) map[string]any {
	return map[string]any{"type": "string", "description": desc, "enum": vals}
}

func tool(name, desc string, params map[string]any) llm.Tool {
	return llm.Tool{Type: "function", Function: llm.ToolFunction{Name: name, Description: desc, Parameters: params}}
}

func (tb *Toolbox) Defs(onFastModel bool) []llm.Tool {
	ts := []llm.Tool{
		tool("system_snapshot", "Current load, memory, disks, top CPU and memory processes, failed services. Start here.", obj(map[string]any{})),
		tool("run_command", "Run a shell command on this Ubuntu server. Read-only commands run in a kernel-enforced read-only sandbox and are always allowed. Commands that change things are subject to Ember's power level and may be refused or queued for human approval. Never use interactive commands; use --no-pager, -b -n1 etc.",
			obj(map[string]any{"command": str("The exact shell command"), "reason": str("Why, in one sentence (recorded in the audit log)")}, "command", "reason")),
		tool("read_file", "Read up to 64 KiB of a file (absolute path).", obj(map[string]any{"path": str("Absolute path")}, "path")),
		tool("search_docs", "Search the local Linux/Ubuntu documentation library. Use it before acting on anything unfamiliar, and cite sources.", obj(map[string]any{"query": str("Search words, e.g. 'systemd restart limit StartLimitBurst'")}, "query")),
		tool("service", "Manage a systemd unit.", obj(map[string]any{"unit": str("e.g. nginx.service"), "action": enum("What to do", "status", "restart", "reload", "start", "stop"), "reason": str("Why")}, "unit", "action", "reason")),
		tool("signal_process", "Send a signal to a process (TERM by default; KILL only as a last resort).", obj(map[string]any{"pid": num("Process ID"), "signal": enum("Signal", "TERM", "INT", "HUP", "KILL"), "reason": str("Why")}, "pid", "reason")),
		tool("renice_process", "Lower a process's CPU priority (+10) instead of killing it.", obj(map[string]any{"pid": num("Process ID"), "reason": str("Why")}, "pid", "reason")),
		tool("apply_security_updates", "Install pending Ubuntu security updates (unattended-upgrade).", obj(map[string]any{"reason": str("Why now")}, "reason")),
		tool("housekeeping", "Free disk space safely.", obj(map[string]any{"action": enum("What to clean", "apt_clean", "journal_trim"), "reason": str("Why")}, "action", "reason")),
	}
	if tb.Notify != nil {
		ts = append(ts, tool("notify_human", "Email the administrator. Use for anything that needs a human decision or that you could not fix.",
			obj(map[string]any{"subject": str("Short subject"), "message": str("What happened, what you checked, what you recommend"), "severity": enum("Severity", "warn", "high", "critical")}, "subject", "message", "severity")))
	}
	if onFastModel && tb.Cfg.LLM.Escalate == "auto" && tb.Cfg.LLM.StrongModel != "" {
		ts = append(ts, tool("escalate", "Hand this task to Ember's senior (stronger, slower) model. Use when the situation is ambiguous, risky, involves possible compromise, or you are not confident.",
			obj(map[string]any{"reason": str("Why you need the stronger model")}, "reason")))
	}
	return ts
}

func (tb *Toolbox) status(name, s string) {
	if tb.OnTool != nil {
		tb.OnTool(name, s)
	}
}

// Call executes a tool and returns text for the model.
func (tb *Toolbox) Call(ctx context.Context, name, rawArgs string) string {
	var a struct {
		Command, Reason, Path, Query, Unit, Action, Signal, Subject, Message, Severity string
		PID                                                                            int
	}
	if rawArgs != "" {
		if err := json.Unmarshal([]byte(rawArgs), &a); err != nil {
			return "error: arguments were not valid JSON: " + err.Error()
		}
	}
	switch name {
	case "system_snapshot":
		tb.status(name, "taking a system snapshot")
		return tb.snapshot()
	case "search_docs":
		tb.status(name, "searching docs: "+a.Query)
		return tb.searchDocs(ctx, a.Query)
	case "escalate":
		tb.Escalated = true
		tb.status(name, "calling in the senior model")
		return "Escalated. You are now the senior model; continue the task with extra care."
	case "notify_human":
		if tb.Notify == nil {
			return "notify_human is not available here; tell the user directly."
		}
		tb.status(name, "emailing the administrator")
		tb.Notify(a.Subject, a.Message, monitor.Severity(a.Severity))
		tb.Actions = append(tb.Actions, "emailed: "+a.Subject)
		return "Sent."
	}
	var r policy.Request
	switch name {
	case "run_command":
		r = policy.Request{Kind: policy.KindExec, Command: a.Command}
	case "read_file":
		r = policy.Request{Kind: policy.KindReadFile, Path: a.Path}
	case "service":
		r = policy.Request{Kind: policy.KindService, Unit: a.Unit, Action: a.Action}
	case "signal_process":
		r = policy.Request{Kind: policy.KindKill, PID: a.PID, Signal: a.Signal}
	case "renice_process":
		r = policy.Request{Kind: policy.KindRenice, PID: a.PID}
	case "apply_security_updates":
		r = policy.Request{Kind: policy.KindAptSecurity}
	case "housekeeping":
		r = policy.Request{Kind: policy.Kind(a.Action)}
		if a.Action != "apt_clean" && a.Action != "journal_trim" {
			return "error: unknown housekeeping action"
		}
	default:
		return "error: unknown tool " + name
	}
	r.Reason, r.Actor = a.Reason, tb.Actor
	return tb.Do(r)
}

// Do runs a request through policy/broker, handling approval.
func (tb *Toolbox) Do(r policy.Request) string {
	tb.status("action", r.Summary())
	resp, err := tb.Doer.Do(r)
	if err != nil {
		return "error: " + err.Error()
	}
	d := resp.Decision
	switch d.Verdict {
	case policy.Deny:
		return fmt.Sprintf("DENIED by Ember's policy: %s. Do not try to work around this; explain the limitation to the human instead.", d.Why)
	case policy.NeedApproval:
		if tb.Approve != nil && tb.Approve(r, d) {
			r.Approved = true
			resp, err = tb.Doer.Do(r)
			if err != nil {
				return "error: " + err.Error()
			}
			if resp.Decision.Verdict != policy.Allow {
				return fmt.Sprintf("Approved by the human, but still refused: %s (approval only works when Ember is run with sudo).", resp.Decision.Why)
			}
		} else if tb.Approve != nil {
			return "The human DECLINED this action. Do not retry it; suggest alternatives or explain."
		} else {
			id, _ := Propose(r, d.Why)
			tb.Actions = append(tb.Actions, fmt.Sprintf("proposed #%d: %s", id, r.Summary()))
			return fmt.Sprintf("NEEDS HUMAN APPROVAL (%s). Queued as proposal #%d; the admin can run `sudo ember approve %d`. Continue with what you can do read-only.", d.Why, id, id)
		}
	}
	if resp.Error != "" && !resp.Ran {
		return "error: " + resp.Error
	}
	if !resp.Decision.ReadOnly {
		tb.Actions = append(tb.Actions, fmt.Sprintf("%s (exit %d)", r.Summary(), resp.Exit))
	}
	out := strings.TrimSpace(resp.Output)
	if out == "" {
		out = "(no output)"
	}
	note := ""
	if resp.Error != "" {
		note = "\nnote: " + resp.Error
	}
	return fmt.Sprintf("exit code %d%s\n%s", resp.Exit, note, out)
}

func (tb *Toolbox) snapshot() string {
	s := monitor.Sample()
	// a second sample for CPU%
	m := monitor.New(tb.Cfg)
	m.Tick()
	s2, _ := m.Tick()
	if s2 != nil && len(s2.Procs) > 0 {
		s = s2
	}
	var b strings.Builder
	host, _ := os.Hostname()
	fmt.Fprintf(&b, "host %s · uptime %s · load %.2f %.2f %.2f on %d cores\n", host, s.Uptime.Round(60e9), s.Load1, s.Load5, s.Load15, s.Cores)
	fmt.Fprintf(&b, "memory %.0f%% used (%s available of %s) · swap %s used\n", s.MemUsedPct(), monitor.Human(s.MemAvail), monitor.Human(s.MemTotal), monitor.Human(s.SwapTotal-s.SwapFree))
	for _, d := range s.Disks {
		fmt.Fprintf(&b, "disk %s %.0f%% (%s of %s)\n", d.Mount, d.Pct, monitor.Human(d.Used), monitor.Human(d.Size))
	}
	b.WriteString("top memory:\n")
	for _, p := range s.Top(6, func(p *monitor.Proc) float64 { return float64(p.RSS) }) {
		fmt.Fprintf(&b, "  %6d %-16s %9s  %s\n", p.PID, p.Comm, monitor.Human(p.RSS), unitOr(p))
	}
	b.WriteString("top cpu (instant):\n")
	top := s.Top(6, func(p *monitor.Proc) float64 { return p.CPU })
	sort.SliceStable(top, func(i, j int) bool { return top[i].CPU > top[j].CPU })
	for _, p := range top {
		fmt.Fprintf(&b, "  %6d %-16s %5.1f%%  %s\n", p.PID, p.Comm, p.CPU, unitOr(p))
	}
	run := func(c string) (string, error) {
		resp, err := tb.Doer.Do(policy.Request{Kind: policy.KindExec, Command: c, Actor: tb.Actor, Reason: "snapshot"})
		if err != nil {
			return "", err
		}
		return resp.Output, nil
	}
	if us, err := monitor.FailedUnits(run); err == nil {
		if len(us) == 0 {
			b.WriteString("failed units: none\n")
		} else {
			b.WriteString("failed units: " + strings.Join(us, ", ") + "\n")
		}
	}
	return b.String()
}

func unitOr(p *monitor.Proc) string {
	if p.Unit != "" {
		return p.Unit
	}
	return ""
}

func (tb *Toolbox) searchDocs(ctx context.Context, q string) string {
	if !tb.idxLoaded {
		tb.idxLoaded = true
		tb.idx, _ = rag.Load(paths.DocsIndex())
	}
	if tb.idx == nil {
		return "No documentation library is installed yet (admin can run: sudo ember docs ingest /path/to/docs). Answer from general knowledge and say so."
	}
	hits := tb.idx.Search(ctx, q, max(3, tb.Cfg.RAG.TopK), tb.Cfg.LLM.LocalURL)
	if len(hits) == 0 {
		return "No matching documents. Answer from general knowledge and say the docs had nothing on it."
	}
	return "Excerpts from the local documentation library. Cite as [n] with the source path.\n\n" + rag.Format(hits, 9000)
}
