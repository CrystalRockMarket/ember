package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/CrystalRockMarket/ember/internal/audit"
	"github.com/CrystalRockMarket/ember/internal/broker"
	"github.com/CrystalRockMarket/ember/internal/locks"
	"github.com/CrystalRockMarket/ember/internal/paths"
	"github.com/CrystalRockMarket/ember/internal/ui"
)

func cmdLock(args []string) error {
	if len(args) == 0 {
		args = []string{"list"}
	}
	switch args[0] {
	case "list", "ls":
		ls, err := locks.Load()
		if err != nil {
			return err
		}
		if len(ls) == 0 {
			fmt.Println(ui.Info("No locks. Hide a folder from Ember with: sudo ember lock add /path"))
			return nil
		}
		fmt.Println(ui.Bold("Locked paths") + ui.Dim("  (prove it: sudo ember lock verify)"))
		for _, l := range ls {
			kind := ui.Dim("hide  ")
			if l.Kind == "sealed" {
				kind = ui.Paint(ui.Accent, "sealed")
			}
			fmt.Printf("  %s %s\n", kind, l.Path)
		}
	case "add":
		if err := needRoot("lock add"); err != nil {
			return err
		}
		if len(args) < 2 {
			return fmt.Errorf("usage: sudo ember lock add PATH [--sealed]")
		}
		kind := "hide"
		var targets []string
		for _, a := range args[1:] {
			if a == "--sealed" {
				kind = "sealed"
			} else {
				targets = append(targets, a)
			}
		}
		for _, t := range targets {
			l, err := locks.Add(t, kind)
			if err != nil {
				return err
			}
			fmt.Println(ui.OK("Locked (" + l.Kind + "): " + l.Path))
			logLock("lock_add", l)
		}
		if kind == "sealed" {
			fmt.Println(ui.Dim("  Sealed locks expect a gocryptfs cipher directory or a LUKS device that stays locked."))
			fmt.Println(ui.Dim("  See: https://ember.kituwa.com/docs#sealed"))
		}
		applyLocks()
		return verifyLocks(targets)
	case "remove", "rm", "unlock":
		if err := needRoot("lock remove"); err != nil {
			return err
		}
		if len(args) < 2 {
			return fmt.Errorf("usage: sudo ember lock remove PATH")
		}
		for _, t := range args[1:] {
			if err := locks.Remove(t); err != nil {
				return err
			}
			fmt.Println(ui.OK("Unlocked: " + t))
			logLock("lock_remove", locks.Lock{Path: t})
		}
		applyLocks()
	case "verify":
		if err := needRoot("lock verify"); err != nil {
			return err
		}
		return verifyLocks(args[1:])
	default:
		return fmt.Errorf("usage: ember lock list | add PATH [--sealed] | remove PATH | verify [PATH]")
	}
	return nil
}

func logLock(kind string, l locks.Lock) {
	if lg, err := audit.Open(paths.AuditLog()); err == nil {
		lg.Append(audit.Entry{Actor: "cli", Kind: kind, Summary: strings.TrimSpace(l.Kind + " " + l.Path), Verdict: "allow", Why: "by " + nzs(os.Getenv("SUDO_USER"), "root")})
	}
}

// applyLocks restarts the agent so its mount namespace picks up the change.
func applyLocks() {
	if paths.DevMode() {
		return
	}
	if err := systemctl("daemon-reload"); err != nil {
		fmt.Println(ui.Warn(err.Error()))
	}
	if active("ember-agent") {
		a := ui.StartActivity(ui.Working, "Restarting the agent inside its new sandbox")
		if err := systemctl("restart", "ember-agent"); err != nil {
			a.Stop(ui.Fail(err.Error()))
			return
		}
		a.Stop(ui.OK("Agent restarted with the updated locks."))
	}
}

func verifyLocks(only []string) error {
	cfg, err := loadCfg()
	if err != nil {
		return err
	}
	ls, err := locks.Load()
	if err != nil {
		return err
	}
	if len(only) > 0 {
		var sel []locks.Lock
		for _, l := range ls {
			for _, o := range only {
				if c, _ := locks.Canonical(o); c == l.Path || o == l.Path {
					sel = append(sel, l)
				}
			}
		}
		ls = sel
	}
	if len(ls) == 0 {
		fmt.Println(ui.Info("Nothing to verify."))
		return nil
	}
	names := make([]string, len(ls))
	for i, l := range ls {
		names[i] = l.Path
	}
	p := ui.NewPanel("verifying locks", names...)
	results := broker.Verify(cfg, ls, func(i, n int, label string) {
		if i < n {
			p.Begin(i, "probing from the agent's view and from inside the command sandbox")
		}
	})
	allOK, allProven := true, true
	for i, r := range results {
		switch {
		case !r.Pass():
			allOK, allProven = false, false
			p.Finish(i, ui.Failed, "NOT PROVEN")
		case !r.Proven():
			allProven = false
			p.Finish(i, ui.Warned, "configured, not live-tested")
		default:
			p.Finish(i, ui.Done, "proven sealed off")
		}
	}
	switch {
	case !allOK:
		p.Close(ui.Fail("At least one lock failed. Details below."))
	case !allProven:
		p.Close(ui.Warn("Locks are configured, but could not be live-tested here (start Ember, run as root on systemd)."))
	default:
		p.Close(ui.OK("Every lock holds, tested live. Attestation written to the audit log."))
	}
	for _, r := range results {
		mark := ui.Paint(ui.Sage, "■")
		if !r.Pass() {
			mark = ui.Paint(ui.Red, "■")
		} else if !r.Proven() {
			mark = ui.Paint(ui.Amber, "■")
		}
		fmt.Printf("\n  %s %s %s\n", mark, ui.Bold(r.Lock.Path), ui.Dim("("+r.Lock.Kind+")"))
		real := "real contents: "
		if !r.Real.Exists {
			real += "path missing"
		} else if r.Real.Entries > 0 {
			real += fmt.Sprintf("%d entries, fingerprint %s", r.Real.Entries, r.Real.Digest)
		} else {
			real += fmt.Sprintf("%d bytes, fingerprint %s", r.Real.Bytes, r.Real.Digest)
		}
		fmt.Println("    " + ui.Dim(real))
		for _, c := range r.Checks {
			g := ui.Paint(ui.Sage, "✓")
			if c.Skip {
				g = ui.Dim("–")
			} else if !c.Pass {
				g = ui.Paint(ui.Red, "✗")
			}
			fmt.Printf("    %s %s %s\n", g, c.Name, ui.Dim("— "+c.Detail))
		}
	}
	fmt.Println()
	fmt.Println(ui.Dim("  How strong is a lock? Hide-locks are enforced by the kernel for everything Ember runs. At admin/full,"))
	fmt.Println(ui.Dim("  Ember can still change system configuration, so for data that must be provably unreadable use --sealed."))
	if !allOK {
		return fmt.Errorf("lock verification failed")
	}
	return nil
}

func cmdProbe(args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("usage: ember probe PATH")
	}
	return json.NewEncoder(os.Stdout).Encode(broker.Probe(args[0]))
}
