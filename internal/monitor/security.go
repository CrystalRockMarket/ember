package monitor

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/CrystalRockMarket/ember/internal/paths"
)

// Runner executes a read-only command (through the broker's sandbox).
type Runner func(cmd string) (string, error)

type Baseline struct {
	Learned time.Time `json:"learned"`
	Ports   []string  `json:"ports"`
	Users   []string  `json:"users"`
	Persist []string  `json:"persist"`
	SUID    []string  `json:"suid"`
}

func LoadBaseline() *Baseline {
	var b Baseline
	if raw, err := os.ReadFile(paths.BaselineFile()); err == nil {
		json.Unmarshal(raw, &b)
	}
	return &b
}

func (b *Baseline) Save() error {
	os.MkdirAll(filepath.Dir(paths.BaselineFile()), 0o750)
	raw, _ := json.MarshalIndent(b, "", "  ")
	err := os.WriteFile(paths.BaselineFile(), raw, 0o640)
	paths.Own(paths.BaselineFile())
	return err
}

// diff returns items added and removed relative to the baseline list.
func diff(old, cur []string) (added, removed []string) {
	o, c := set(old), set(cur)
	for k := range c {
		if !o[k] {
			added = append(added, k)
		}
	}
	for k := range o {
		if !c[k] {
			removed = append(removed, k)
		}
	}
	sort.Strings(added)
	sort.Strings(removed)
	return
}

func set(l []string) map[string]bool {
	m := map[string]bool{}
	for _, s := range l {
		m[s] = true
	}
	return m
}

var ipRe = regexp.MustCompile(`from ([0-9a-fA-F:.]+)`)

// SSHFailures counts failed SSH logins in the last 10 minutes.
func SSHFailures(run Runner, threshold int) []Event {
	out, err := run(`journalctl -u ssh -u sshd --since -10min --no-pager -q -o cat 2>/dev/null`)
	if err != nil {
		return nil
	}
	n := 0
	ips := map[string]int{}
	for _, l := range strings.Split(out, "\n") {
		if strings.Contains(l, "Failed password") || strings.Contains(l, "Invalid user") || strings.Contains(l, "authentication failure") || strings.Contains(l, "maximum authentication attempts") {
			n++
			if m := ipRe.FindStringSubmatch(l); m != nil {
				ips[m[1]]++
			}
		}
	}
	if n < threshold {
		return nil
	}
	type kv struct {
		ip string
		n  int
	}
	var top []kv
	for ip, c := range ips {
		top = append(top, kv{ip, c})
	}
	sort.Slice(top, func(a, b int) bool { return top[a].n > top[b].n })
	var parts []string
	for i, t := range top {
		if i == 5 {
			break
		}
		parts = append(parts, fmt.Sprintf("%s (%d)", t.ip, t.n))
	}
	sev := Warn
	if n >= threshold*4 {
		sev = High
	}
	return []Event{{Time: time.Now(), Key: "ssh:bruteforce", Kind: "security", Severity: sev,
		Subject: fmt.Sprintf("%d failed SSH logins in 10 minutes", n),
		Detail:  "Top sources: " + strings.Join(parts, ", ") + ". Consider fail2ban or key-only auth if not already enabled."}}
}

// Ports lists listening TCP/UDP sockets as "tcp 0.0.0.0:22".
func Ports(run Runner) ([]string, error) {
	out, err := run(`ss -Htlnu 2>/dev/null`)
	if err != nil {
		return nil, err
	}
	var ps []string
	for _, l := range strings.Split(out, "\n") {
		f := strings.Fields(l)
		if len(f) >= 5 {
			ps = append(ps, f[0]+" "+f[4])
		}
	}
	sort.Strings(ps)
	return uniq(ps), nil
}

// Users lists accounts that can log in or have uid 0.
func Users() []string {
	b, err := os.ReadFile("/etc/passwd")
	if err != nil {
		return nil
	}
	var us []string
	for _, l := range strings.Split(string(b), "\n") {
		f := strings.Split(l, ":")
		if len(f) < 7 {
			continue
		}
		shell := f[6]
		if f[2] == "0" || (!strings.HasSuffix(shell, "nologin") && !strings.HasSuffix(shell, "false") && shell != "/bin/sync") {
			us = append(us, f[0]+":"+f[2])
		}
	}
	sort.Strings(us)
	return us
}

// Persistence lists scheduled jobs, unit files and sudo rules.
func Persistence(run Runner) ([]string, error) {
	out, err := run(`find /etc/cron.d /etc/cron.hourly /etc/cron.daily /etc/cron.weekly /etc/cron.monthly /var/spool/cron/crontabs /etc/systemd/system /etc/sudoers.d -maxdepth 1 -type f -printf '%p %s %T@\n' 2>/dev/null; true`)
	if err != nil {
		return nil, err
	}
	var items []string
	for _, l := range strings.Split(strings.TrimSpace(out), "\n") {
		if f := strings.Fields(l); len(f) == 3 {
			mt := f[2]
			if i := strings.Index(mt, "."); i > 0 {
				mt = mt[:i]
			}
			items = append(items, f[0]+" "+f[1]+" "+mt)
		}
	}
	sort.Strings(items)
	return items, nil
}

func SUID(run Runner) ([]string, error) {
	out, err := run(`find / -xdev \( -perm -4000 -o -perm -2000 \) -type f 2>/dev/null; true`)
	if err != nil {
		return nil, err
	}
	var l []string
	for _, s := range strings.Split(strings.TrimSpace(out), "\n") {
		if s != "" {
			l = append(l, s)
		}
	}
	sort.Strings(l)
	return l, nil
}

// Drift compares the system against the learned baseline. On the first
// run it learns the baseline and reports nothing. deep=true includes the
// (slow) SUID scan.
func Drift(run Runner, b *Baseline, deep bool) []Event {
	now := time.Now()
	var ev []Event
	first := b.Learned.IsZero()
	ports, perr := Ports(run)
	users := Users()
	persist, cerr := Persistence(run)
	var suid []string
	var serr error
	if deep || first {
		suid, serr = SUID(run)
	}
	if first {
		b.Learned, b.Ports, b.Users, b.Persist, b.SUID = now, ports, users, persist, suid
		b.Save()
		return []Event{{Time: now, Key: "baseline", Kind: "security", Severity: Info, Subject: "Learned this machine's security baseline",
			Detail: fmt.Sprintf("%d listening sockets, %d login accounts, %d scheduled jobs/units/sudo rules, %d setuid/setgid files.", len(ports), len(users), len(persist), len(suid))}}
	}
	if perr == nil {
		add, rem := diff(b.Ports, ports)
		for _, p := range add {
			ev = append(ev, Event{Time: now, Key: "port+" + p, Kind: "security", Severity: Warn, Subject: "New listening socket: " + p,
				Detail: "A service started listening on " + p + " since the baseline. Expected if you just deployed something."})
		}
		for _, p := range rem {
			ev = append(ev, Event{Time: now, Key: "port-" + p, Kind: "security", Severity: Info, Subject: "Socket closed: " + p, Detail: "No longer listening."})
		}
		b.Ports = ports
	}
	add, _ := diff(b.Users, users)
	for _, u := range add {
		sev := High
		if strings.HasSuffix(u, ":0") {
			sev = Critical
		}
		ev = append(ev, Event{Time: now, Key: "user+" + u, Kind: "security", Severity: sev, Subject: "New login-capable account: " + u,
			Detail: "An account that can log in (or has uid 0) appeared. If you did not create it, treat this as a possible compromise."})
	}
	b.Users = users
	if cerr == nil {
		add, _ := diff(b.Persist, persist)
		for _, p := range add {
			f := strings.Fields(p)
			ev = append(ev, Event{Time: now, Key: "persist+" + p, Kind: "security", Severity: Warn, Subject: "New or changed: " + f[0],
				Detail: "A scheduled job, systemd unit or sudo rule was added or modified. These are common persistence points; confirm it was intended."})
		}
		b.Persist = persist
	}
	if serr == nil && suid != nil {
		add, _ := diff(b.SUID, suid)
		for _, p := range add {
			ev = append(ev, Event{Time: now, Key: "suid+" + p, Kind: "security", Severity: High, Subject: "New setuid/setgid file: " + p,
				Detail: "New privileged executables are a classic escalation path. Package updates can add these legitimately; check with: dpkg -S " + p})
		}
		b.SUID = suid
	}
	b.Save()
	return ev
}

// SSHDAdvice reports risky sshd settings (for the report, not alerts).
func SSHDAdvice(run Runner) []string {
	out, err := run(`sshd -T 2>/dev/null | grep -Ei '^(permitrootlogin|passwordauthentication|permitemptypasswords|x11forwarding) '`)
	if err != nil || strings.TrimSpace(out) == "" {
		return nil
	}
	var adv []string
	for _, l := range strings.Split(strings.TrimSpace(out), "\n") {
		f := strings.Fields(strings.ToLower(l))
		if len(f) < 2 {
			continue
		}
		switch {
		case f[0] == "permitrootlogin" && f[1] == "yes":
			adv = append(adv, "SSH allows root login with a password (PermitRootLogin yes). Prefer prohibit-password or no.")
		case f[0] == "passwordauthentication" && f[1] == "yes":
			adv = append(adv, "SSH accepts passwords. Key-only auth stops brute-force attempts entirely.")
		case f[0] == "permitemptypasswords" && f[1] == "yes":
			adv = append(adv, "SSH permits empty passwords. Turn this off now.")
		}
	}
	return adv
}

func uniq(s []string) []string {
	out := s[:0]
	for i, v := range s {
		if i == 0 || v != s[i-1] {
			out = append(out, v)
		}
	}
	return out
}
