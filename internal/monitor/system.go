package monitor

import (
	"bufio"
	"fmt"
	"os"
	"strings"
	"time"
)

type Updates struct {
	Total, Security int
	SecurityPkgs    []string
	RebootRequired  bool
	RebootPkgs      []string
}

func PendingUpdates(run Runner) (Updates, error) {
	var u Updates
	out, err := run(`apt list --upgradable 2>/dev/null`)
	if err != nil {
		return u, err
	}
	for _, l := range strings.Split(out, "\n") {
		if !strings.Contains(l, "upgradable from") {
			continue
		}
		u.Total++
		if strings.Contains(l, "-security") {
			u.Security++
			if name, _, ok := strings.Cut(l, "/"); ok {
				u.SecurityPkgs = append(u.SecurityPkgs, name)
			}
		}
	}
	if _, err := os.Stat("/var/run/reboot-required"); err == nil {
		u.RebootRequired = true
		if b, err := os.ReadFile("/var/run/reboot-required.pkgs"); err == nil {
			u.RebootPkgs = strings.Fields(string(b))
		}
	}
	return u, nil
}

func (u Updates) Events() []Event {
	now := time.Now()
	var ev []Event
	if u.Security > 0 {
		show := u.SecurityPkgs
		if len(show) > 12 {
			show = append(show[:12:12], fmt.Sprintf("… +%d more", len(u.SecurityPkgs)-12))
		}
		ev = append(ev, Event{Time: now, Key: fmt.Sprintf("updates:security:%d", u.Security), Kind: "updates", Severity: Warn,
			Subject: fmt.Sprintf("%d security update(s) pending", u.Security), Detail: strings.Join(show, ", ")})
	}
	if u.RebootRequired {
		ev = append(ev, Event{Time: now, Key: "reboot-required", Kind: "updates", Severity: Warn, Subject: "Reboot required to finish updates",
			Detail: "Packages: " + strings.Join(u.RebootPkgs, ", ")})
	}
	return ev
}

func FailedUnits(run Runner) ([]string, error) {
	out, err := run(`systemctl --failed --no-legend --plain --no-pager`)
	if err != nil {
		return nil, err
	}
	var us []string
	for _, l := range strings.Split(out, "\n") {
		if f := strings.Fields(l); len(f) > 0 && strings.Contains(f[0], ".") {
			us = append(us, f[0])
		}
	}
	return us, nil
}

func FailedUnitEvents(us []string) []Event {
	var ev []Event
	for _, u := range us {
		ev = append(ev, Event{Time: time.Now(), Key: "failed:" + u, Kind: "service", Severity: High, Unit: u,
			Subject: "Service failed: " + u, Detail: "systemd reports " + u + " in a failed state."})
	}
	return ev
}

// AptHistory returns package changes from /var/log/apt/history.log since t.
type PkgChange struct {
	Time   time.Time
	Action string // Upgrade, Install, Remove...
	Pkg    string
	From   string
	To     string
	By     string
}

func AptHistory(since time.Time) []PkgChange {
	f, err := os.Open("/var/log/apt/history.log")
	if err != nil {
		return nil
	}
	defer f.Close()
	var out []PkgChange
	var start time.Time
	by := ""
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 4<<20)
	for sc.Scan() {
		l := sc.Text()
		switch {
		case strings.HasPrefix(l, "Start-Date:"):
			start, _ = time.ParseInLocation("2006-01-02  15:04:05", strings.TrimSpace(l[11:]), time.Local)
			by = ""
		case strings.HasPrefix(l, "Requested-By:"):
			by = strings.TrimSpace(l[13:])
		case strings.HasPrefix(l, "Commandline:") && by == "":
			by = strings.TrimSpace(l[12:])
		default:
			act, rest, ok := strings.Cut(l, ": ")
			if !ok || start.Before(since) || !in(act, "Install", "Upgrade", "Remove", "Purge", "Downgrade") {
				continue
			}
			for _, item := range splitPkgs(rest) {
				name, vers, _ := strings.Cut(item, " (")
				vers = strings.TrimSuffix(vers, ")")
				from, to := "", vers
				if a, b, ok := strings.Cut(vers, ", "); ok {
					from, to = a, b
				}
				if i := strings.Index(name, ":"); i > 0 {
					name = name[:i]
				}
				out = append(out, PkgChange{start, act, strings.TrimSpace(name), from, strings.TrimSuffix(to, ", automatic"), by})
			}
		}
	}
	return out
}

func splitPkgs(s string) []string {
	var out []string
	depth, st := 0, 0
	for i, r := range s {
		switch r {
		case '(':
			depth++
		case ')':
			depth--
		case ',':
			if depth == 0 {
				out = append(out, strings.TrimSpace(s[st:i]))
				st = i + 1
			}
		}
	}
	return append(out, strings.TrimSpace(s[st:]))
}

func in(s string, set ...string) bool {
	for _, x := range set {
		if s == x {
			return true
		}
	}
	return false
}
