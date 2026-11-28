// Ember by Kituwa — an AI systems administrator for Ubuntu Server.
//
// Open source, beta software. Read SECURITY.md before giving it power.
package main

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"syscall"

	"github.com/CrystalRockMarket/ember/internal/config"
	"github.com/CrystalRockMarket/ember/internal/paths"
	"github.com/CrystalRockMarket/ember/internal/ui"
)

const usage = `Ember by Kituwa — AI systems administrator for Ubuntu Server (beta)

Getting started
  sudo ember init              guided setup: model, power level, email, locks
  sudo ember start             start the agent (and its privileged broker)
  ember status                 what Ember is doing and how it is configured

Talk to Ember
  sudo ember chat              interactive session; approve actions inline
  sudo ember ask "question"    one-shot question
  sudo ember scan [--deep]     health + security sweep right now

Control
  ember power [level]          observe | advise | maintain | admin | full
  ember policy check "cmd"     show the decision Ember would make; never runs it
  ember tune [knob value]      patch, remediation, reboot, window, tone, escalate
  ember lock add|remove PATH   hide a path from Ember (--sealed for encrypted data)
  ember lock list | verify     show locks / prove Ember cannot read them
  ember pending                actions waiting for your approval
  ember approve|reject ID      decide on a proposal

Knowledge and models
  ember docs ingest DIR...     build the documentation library (RAG)
  ember docs search "query"    test what Ember would find
  ember local assess           recommend a local model for this hardware
  ember local install [model]  install Ollama + model as an offline fallback

Records
  ember events [--today]       recent events
  ember report [--send]        build today's report (optionally email it)
  ember audit tail [N]         action log · ember audit verify  checks the chain
  ember mail test              send a test email

Other
  ember demo                   show Ember's animations
  ember stop | restart | reload
  ember version

Flags: --plain (no colour/animation). Env: NO_COLOR, EMBER_NO_ANIM, EMBER_THEME=light.
Docs: https://ember.kituwa.com/docs · Source: https://github.com/CrystalRockMarket/ember`

func main() {
	args := os.Args[1:]
	plain := false
	var rest []string
	for _, a := range args {
		if a == "--plain" {
			plain = true
			continue
		}
		rest = append(rest, a)
	}
	args = rest
	ui.Init(plain)

	// Always restore the cursor on Ctrl-C.
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT)
	go func() {
		<-sig
		ui.ShowCursor()
		fmt.Fprintln(os.Stderr)
		os.Exit(130)
	}()

	if len(args) == 0 {
		cmdHome()
		return
	}
	cmd, a := args[0], args[1:]
	var err error
	switch cmd {
	case "init", "setup":
		err = cmdInit(a)
	case "start":
		err = svc("start")
	case "stop":
		err = svc("stop")
	case "restart":
		err = svc("restart")
	case "reload":
		err = reload(true)
	case "status":
		err = cmdStatus()
	case "chat":
		err = cmdChat(a)
	case "ask":
		err = cmdAsk(a)
	case "scan":
		err = cmdScan(a)
	case "power":
		err = cmdPower(a)
	case "policy":
		err = cmdPolicy(a)
	case "tune":
		err = cmdTune(a)
	case "lock", "locks":
		err = cmdLock(a)
	case "pending":
		err = cmdPending()
	case "approve":
		err = cmdDecide(a, true)
	case "reject":
		err = cmdDecide(a, false)
	case "docs":
		err = cmdDocs(a)
	case "local":
		err = cmdLocal(a)
	case "events":
		err = cmdEvents(a)
	case "report":
		err = cmdReport(a)
	case "audit":
		err = cmdAudit(a)
	case "mail":
		err = cmdMail(a)
	case "demo":
		err = cmdDemo()
	case "agent":
		err = cmdAgent()
	case "broker":
		err = cmdBroker()
	case "probe":
		err = cmdProbe(a)
	case "version", "--version", "-v":
		fmt.Println("ember", paths.Version)
	case "help", "--help", "-h":
		fmt.Println(usage)
	default:
		err = fmt.Errorf("unknown command %q — try: ember help", cmd)
	}
	if err != nil {
		ui.ShowCursor()
		msg := err.Error()
		if errors.Is(err, os.ErrPermission) && os.Geteuid() != 0 {
			msg += " — try again with sudo"
		}
		fmt.Fprintln(os.Stderr, ui.Fail(msg))
		os.Exit(1)
	}
}

// ── helpers ──────────────────────────────────────────────────────────

func loadCfg() (*config.Config, error) {
	c, err := config.Load()
	if err != nil {
		return nil, fmt.Errorf("config: %w", err)
	}
	return c, nil
}

func needRoot(what string) error {
	if os.Geteuid() != 0 && !paths.DevMode() {
		return fmt.Errorf("%s needs root — run: sudo ember %s", what, strings.Join(os.Args[1:], " "))
	}
	return nil
}

var stdin = bufio.NewReader(os.Stdin)

func prompt(q, def string) string {
	d := ""
	if def != "" {
		d = ui.Dim(" [" + def + "]")
	}
	fmt.Print(ui.Paint(ui.Accent, "? ") + q + d + " ")
	line, _ := stdin.ReadString('\n')
	line = strings.TrimSpace(line)
	if line == "" {
		return def
	}
	return line
}

func confirm(q string, def bool) bool {
	d := "y/N"
	if def {
		d = "Y/n"
	}
	ans := strings.ToLower(prompt(q, d))
	if ans == strings.ToLower(d) {
		return def
	}
	return ans == "y" || ans == "yes"
}

func secret(q string) string {
	fmt.Print(ui.Paint(ui.Accent, "? ") + q + " " + ui.Dim("(input hidden)") + " ")
	if ui.IsTTY {
		exec.Command("stty", "-F", "/dev/tty", "-echo").Run()
		defer func() {
			exec.Command("stty", "-F", "/dev/tty", "echo").Run()
			fmt.Println()
		}()
	}
	line, _ := stdin.ReadString('\n')
	return strings.TrimSpace(line)
}

func choose(q string, opts []string, blurbs map[string]string, def string) string {
	fmt.Println(ui.Paint(ui.Accent, "? ") + q)
	for i, o := range opts {
		mark := "  "
		if o == def {
			mark = ui.Paint(ui.Accent, "› ")
		}
		fmt.Printf("  %s%d) %-13s %s\n", mark, i+1, o, ui.Dim(blurbs[o]))
	}
	for {
		ans := prompt("Choose 1-"+fmt.Sprint(len(opts)), def)
		for i, o := range opts {
			if ans == o || ans == fmt.Sprint(i+1) {
				return o
			}
		}
		fmt.Println(ui.Warn("Please pick one of the options."))
	}
}

func systemctl(args ...string) error {
	out, err := exec.Command("systemctl", args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("systemctl %s: %s", strings.Join(args, " "), strings.TrimSpace(string(out)))
	}
	return nil
}

func active(unit string) bool {
	return exec.Command("systemctl", "is-active", "--quiet", unit).Run() == nil
}

func reload(verbose bool) error {
	if paths.DevMode() {
		return nil
	}
	if active("ember-agent") {
		if err := systemctl("kill", "-s", "HUP", "ember-agent"); err != nil {
			return err
		}
		if verbose {
			fmt.Println(ui.OK("Agent reloaded its configuration."))
		}
	} else if verbose {
		fmt.Println(ui.Info("Agent is not running; changes apply when it starts."))
	}
	return nil
}
