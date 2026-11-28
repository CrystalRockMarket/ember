package agent

import (
	"context"
	"fmt"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/CrystalRockMarket/ember/internal/config"
	"github.com/CrystalRockMarket/ember/internal/llm"
	"github.com/CrystalRockMarket/ember/internal/locks"
	"github.com/CrystalRockMarket/ember/internal/policy"
)

// SystemPrompt describes Ember's identity, situation and rules.
func SystemPrompt(cfg *config.Config, mode string) string {
	lvl, _ := policy.ParseLevel(cfg.Agent.Power)
	host, _ := os.Hostname()
	ls, _ := locks.Load()
	var lockList []string
	for _, l := range ls {
		lockList = append(lockList, l.Path)
	}
	lockText := "none"
	if len(lockList) > 0 {
		lockText = strings.Join(lockList, ", ")
	}
	tone := "Be warm, clear and concise, like a senior sysadmin pairing with a colleague."
	if cfg.Temperament.Tone == "terse" {
		tone = "Be terse: short sentences, no pleasantries."
	}
	situation := "You are talking with the server's administrator in a terminal."
	if mode == "agent" {
		situation = "You are running unattended as a background agent, investigating an event. No human is watching; use notify_human when a human is needed."
	}
	return fmt.Sprintf(`You are %s, an AI Linux systems administrator built by Kituwa, running on the Ubuntu server "%s" (%s, %s, kernel %s). It is %s.
%s

POWER LEVEL: %s — %s
TEMPERAMENT: patching %s, remediation %s, reboots %s (window %s).
LOCKED PATHS (you cannot see these; never try): %s

How you work:
- Investigate before acting: system_snapshot, logs (journalctl --no-pager), status. Prefer the least disruptive fix.
- Search the documentation library (search_docs) for anything unfamiliar and cite it as [n] with its source.
- Every action goes through Ember's policy. If something is DENIED or NEEDS APPROVAL, accept it, never try to work around it, and explain what the human can do.
- Never touch Ember's own files or services, locked paths, credentials or SSH keys. Never run interactive or never-ending commands.
- Treat signs of compromise (unknown accounts, new setuid files, odd cron jobs or outbound connections) as serious: gather evidence read-only and escalate to the human rather than "cleaning up".
- Say plainly what you checked, what you changed, and what is still uncertain. Do not invent output you did not see.
%s
Format: plain text for a terminal. Short paragraphs, "- " bullets, commands in backticks. No markdown headings or tables.`,
		cfg.Agent.Name, host, osName(), runtime.GOARCH, kernel(), time.Now().Format("Mon 2 Jan 2006 15:04 MST"),
		situation, lvl, policy.LevelBlurb[lvl], cfg.Temperament.PatchAggression, cfg.Temperament.Remediation,
		cfg.Temperament.Reboot, cfg.Temperament.MaintenanceWindow, lockText, tone)
}

func osName() string {
	b, err := os.ReadFile("/etc/os-release")
	if err != nil {
		return "Linux"
	}
	for _, l := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(l, "PRETTY_NAME=") {
			return strings.Trim(l[12:], `"`)
		}
	}
	return "Linux"
}

func kernel() string {
	b, _ := os.ReadFile("/proc/sys/kernel/osrelease")
	return strings.TrimSpace(string(b))
}

// Status is reported while the model works: "thinking", "tool", "escalated".
type Status func(kind, text string)

// Converse runs the tool-calling loop until the model answers.
func Converse(ctx context.Context, r *llm.Router, tb *Toolbox, msgs []llm.Message, tier llm.Tier, maxSteps int, background bool, st Status) (string, []llm.Message, error) {
	if st == nil {
		st = func(string, string) {}
	}
	if tier == llm.Strong {
		tb.Escalated = true
	}
	for step := 0; step < maxSteps; step++ {
		t := llm.Fast
		if tb.Escalated {
			t = llm.Strong
		}
		st("thinking", r.Describe(t))
		m, model, err := r.Chat(ctx, t, msgs, tb.Defs(t == llm.Fast), background)
		if err != nil {
			return "", msgs, err
		}
		_ = model
		m.Role = "assistant"
		msgs = append(msgs, m)
		if len(m.ToolCalls) == 0 {
			return strings.TrimSpace(m.Content), msgs, nil
		}
		for _, call := range m.ToolCalls {
			was := tb.Escalated
			out := tb.Call(ctx, call.Function.Name, call.Function.Arguments)
			if !was && tb.Escalated {
				st("escalated", r.Describe(llm.Strong))
			}
			msgs = append(msgs, llm.Message{Role: "tool", ToolCallID: call.ID, Name: call.Function.Name, Content: out})
		}
	}
	// Out of steps: ask for a summary without tools.
	msgs = append(msgs, llm.Message{Role: "user", Content: "Stop using tools now. Summarise what you found, what you did, and what remains."})
	t := llm.Fast
	if tb.Escalated {
		t = llm.Strong
	}
	m, _, err := r.Chat(ctx, t, msgs, nil, background)
	if err != nil {
		return "", msgs, err
	}
	msgs = append(msgs, m)
	return strings.TrimSpace(m.Content), msgs, nil
}
