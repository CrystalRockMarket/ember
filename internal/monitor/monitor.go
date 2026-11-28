// Package monitor samples the machine and turns what it sees into events:
// runaway processes, memory leaks, full disks, failed services, security
// changes and pending updates.
package monitor

import (
	"bufio"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/CrystalRockMarket/ember/internal/config"
)

type Severity string

const (
	Info     Severity = "info"
	Warn     Severity = "warn"
	High     Severity = "high"
	Critical Severity = "critical"
)

func (s Severity) Rank() int {
	switch s {
	case Warn:
		return 1
	case High:
		return 2
	case Critical:
		return 3
	}
	return 0
}

type Event struct {
	Time     time.Time         `json:"time"`
	Key      string            `json:"key"` // for de-duplication
	Kind     string            `json:"kind"`
	Severity Severity          `json:"severity"`
	Subject  string            `json:"subject"`
	Detail   string            `json:"detail"`
	PID      int               `json:"pid,omitempty"`
	Unit     string            `json:"unit,omitempty"`
	Data     map[string]string `json:"data,omitempty"`
	Outcome  string            `json:"outcome,omitempty"` // what Ember did about it
	Notes    string            `json:"notes,omitempty"`   // the model's analysis
}

type Proc struct {
	PID     int
	Comm    string
	Cmd     string
	UID     int
	Jiffies uint64
	Start   uint64
	RSS     uint64 // bytes
	CPU     float64
	Unit    string
}

type Disk struct {
	Mount      string
	Device     string
	Used, Size uint64
	Pct        float64
}

type Snapshot struct {
	Time                 time.Time
	Load1, Load5, Load15 float64
	Cores                int
	MemTotal, MemAvail   uint64
	SwapTotal, SwapFree  uint64
	Uptime               time.Duration
	Disks                []Disk
	Procs                map[int]*Proc
}

func (s *Snapshot) MemUsedPct() float64 {
	if s.MemTotal == 0 {
		return 0
	}
	return 100 * float64(s.MemTotal-s.MemAvail) / float64(s.MemTotal)
}

// Top returns the n processes with the largest value of f.
func (s *Snapshot) Top(n int, f func(*Proc) float64) []*Proc {
	ps := make([]*Proc, 0, len(s.Procs))
	for _, p := range s.Procs {
		ps = append(ps, p)
	}
	sort.Slice(ps, func(a, b int) bool { return f(ps[a]) > f(ps[b]) })
	if len(ps) > n {
		ps = ps[:n]
	}
	return ps
}

type sample struct {
	t   time.Time
	rss float64 // MB
}

type Monitor struct {
	cfg    *config.Config
	prev   *Snapshot
	hist   map[string][]sample
	hot    map[string]time.Time // runaway since
	clkTck float64
	Peak   Peaks
}

// Peaks are kept for the nightly report.
type Peaks struct {
	Since       time.Time
	MaxLoad1    float64
	MaxMemPct   float64
	MaxDiskPct  float64
	MaxDiskName string
	Samples     int
}

func New(cfg *config.Config) *Monitor {
	return &Monitor{cfg: cfg, hist: map[string][]sample{}, hot: map[string]time.Time{}, clkTck: 100, Peak: Peaks{Since: time.Now()}}
}

func (m *Monitor) ResetPeaks() { m.Peak = Peaks{Since: time.Now()} }

// Tick samples the system and returns resource events.
func (m *Monitor) Tick() (*Snapshot, []Event) {
	s := Sample()
	var ev []Event
	now := s.Time
	w := m.cfg.Watch

	// CPU% per process from jiffy deltas
	if m.prev != nil {
		dt := s.Time.Sub(m.prev.Time).Seconds()
		for pid, p := range s.Procs {
			if q, ok := m.prev.Procs[pid]; ok && q.Start == p.Start && dt > 0 && p.Jiffies >= q.Jiffies {
				p.CPU = float64(p.Jiffies-q.Jiffies) / m.clkTck / dt * 100
			}
		}
	}

	// peaks
	m.Peak.Samples++
	m.Peak.MaxLoad1 = math.Max(m.Peak.MaxLoad1, s.Load1)
	m.Peak.MaxMemPct = math.Max(m.Peak.MaxMemPct, s.MemUsedPct())
	for _, d := range s.Disks {
		if d.Pct > m.Peak.MaxDiskPct {
			m.Peak.MaxDiskPct, m.Peak.MaxDiskName = d.Pct, d.Mount
		}
	}

	// memory pressure
	if mp := s.MemUsedPct(); mp >= float64(w.MemCriticalPct) {
		top := s.Top(1, func(p *Proc) float64 { return float64(p.RSS) })
		d := fmt.Sprintf("RAM %.0f%% used (%s free of %s).", mp, human(s.MemAvail), human(s.MemTotal))
		if len(top) > 0 {
			d += fmt.Sprintf(" Largest process: %s (pid %d, %s).", top[0].Comm, top[0].PID, human(top[0].RSS))
		}
		ev = append(ev, Event{Time: now, Key: "mem:critical", Kind: "memory", Severity: Critical, Subject: "Memory nearly exhausted", Detail: d})
	}

	// disks
	for _, d := range s.Disks {
		sev := Severity("")
		switch {
		case d.Pct >= float64(w.DiskCriticalPct):
			sev = Critical
		case d.Pct >= float64(w.DiskWarnPct):
			sev = Warn
		}
		if sev != "" {
			ev = append(ev, Event{Time: now, Key: "disk:" + d.Mount + ":" + string(sev), Kind: "disk", Severity: sev,
				Subject: fmt.Sprintf("Disk %s is %.0f%% full", d.Mount, d.Pct),
				Detail:  fmt.Sprintf("%s used of %s on %s (%s).", human(d.Used), human(d.Size), d.Mount, d.Device),
				Data:    map[string]string{"mount": d.Mount}})
		}
	}

	// load
	if s.Cores > 0 && s.Load5/float64(s.Cores) >= w.LoadPerCoreWarn {
		ev = append(ev, Event{Time: now, Key: "load:high", Kind: "load", Severity: Warn,
			Subject: fmt.Sprintf("High load: %.2f on %d cores", s.Load5, s.Cores),
			Detail:  fmt.Sprintf("5-minute load average %.2f (%.1f per core).", s.Load5, s.Load5/float64(s.Cores))})
	}

	ignored := map[string]bool{}
	for _, n := range w.IgnoreProcesses {
		ignored[n] = true
	}
	alive := map[string]bool{}
	window := time.Duration(w.LeakWindowMinutes) * time.Minute
	for _, p := range s.Procs {
		k := fmt.Sprintf("%d:%d", p.PID, p.Start)
		alive[k] = true
		if ignored[p.Comm] {
			continue
		}
		// runaway CPU
		if p.CPU >= w.CPURunawayPercent {
			since, ok := m.hot[k]
			if !ok {
				m.hot[k] = now
			} else if now.Sub(since) >= time.Duration(w.CPURunawayMinutes)*time.Minute {
				ev = append(ev, Event{Time: now, Key: "cpu:" + k, Kind: "runaway", Severity: High, PID: p.PID, Unit: p.Unit,
					Subject: fmt.Sprintf("Runaway process: %s (pid %d) at %.0f%% CPU", p.Comm, p.PID, p.CPU),
					Detail:  fmt.Sprintf("%s has used ≥%.0f%% CPU for %s. Command: %s", p.Comm, w.CPURunawayPercent, now.Sub(since).Round(time.Second), clip(p.Cmd, 160)),
					Data:    map[string]string{"comm": p.Comm}})
			}
		} else {
			delete(m.hot, k)
		}
		// memory leak tracking (only processes above 64 MB are interesting)
		if p.RSS < 64<<20 && len(m.hist[k]) == 0 {
			continue
		}
		h := append(m.hist[k], sample{now, float64(p.RSS) / (1 << 20)})
		for len(h) > 0 && now.Sub(h[0].t) > window+window/5 {
			h = h[1:]
		}
		m.hist[k] = h
		if slope, r2, ok := leakFit(h, window); ok && slope >= w.LeakMBPerHour && r2 >= 0.8 {
			sev := Warn
			if slope >= 4*w.LeakMBPerHour || s.MemUsedPct() >= float64(w.MemCriticalPct)-5 {
				sev = High
			}
			ev = append(ev, Event{Time: now, Key: "leak:" + k, Kind: "leak", Severity: sev, PID: p.PID, Unit: p.Unit,
				Subject: fmt.Sprintf("Possible memory leak: %s (pid %d) +%.0f MB/h", p.Comm, p.PID, slope),
				Detail: fmt.Sprintf("%s grew steadily from %.0f MB to %.0f MB over %s (fit r²=%.2f). Owning unit: %s.",
					p.Comm, h[0].rss, h[len(h)-1].rss, h[len(h)-1].t.Sub(h[0].t).Round(time.Minute), r2, nz(p.Unit, "none")),
				Data: map[string]string{"comm": p.Comm, "slope": fmt.Sprintf("%.1f", slope)}})
		}
	}
	for k := range m.hist {
		if !alive[k] {
			delete(m.hist, k)
		}
	}
	for k := range m.hot {
		if !alive[k] {
			delete(m.hot, k)
		}
	}
	m.prev = s
	return s, ev
}

// leakFit does a least-squares line through RSS samples. ok is false
// until there is enough history; growth must also be real (+20%).
func leakFit(h []sample, window time.Duration) (slopeMBh, r2 float64, ok bool) {
	if len(h) < 8 || h[len(h)-1].t.Sub(h[0].t) < window*6/10 {
		return 0, 0, false
	}
	if h[len(h)-1].rss < h[0].rss*1.2 {
		return 0, 0, false
	}
	t0 := h[0].t
	var sx, sy, sxx, sxy, syy float64
	n := float64(len(h))
	for _, s := range h {
		x := s.t.Sub(t0).Hours()
		sx += x
		sy += s.rss
		sxx += x * x
		sxy += x * s.rss
		syy += s.rss * s.rss
	}
	den := n*sxx - sx*sx
	if den == 0 {
		return 0, 0, false
	}
	slope := (n*sxy - sx*sy) / den
	r := (n*sxy - sx*sy) / math.Sqrt(den*(n*syy-sy*sy))
	return slope, r * r, true
}

// Sample reads /proc and statfs. No commands, no privileges needed.
func Sample() *Snapshot {
	s := &Snapshot{Time: time.Now(), Procs: map[int]*Proc{}}
	if b, err := os.ReadFile("/proc/loadavg"); err == nil {
		fmt.Sscan(string(b), &s.Load1, &s.Load5, &s.Load15)
	}
	if b, err := os.ReadFile("/proc/uptime"); err == nil {
		var up float64
		fmt.Sscan(string(b), &up)
		s.Uptime = time.Duration(up) * time.Second
	}
	if f, err := os.Open("/proc/meminfo"); err == nil {
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			var k string
			var v uint64
			fmt.Sscan(sc.Text(), &k, &v)
			switch k {
			case "MemTotal:":
				s.MemTotal = v * 1024
			case "MemAvailable:":
				s.MemAvail = v * 1024
			case "SwapTotal:":
				s.SwapTotal = v * 1024
			case "SwapFree:":
				s.SwapFree = v * 1024
			}
		}
		f.Close()
	}
	if b, err := os.ReadFile("/proc/cpuinfo"); err == nil {
		s.Cores = strings.Count(string(b), "\nprocessor") + boolInt(strings.HasPrefix(string(b), "processor"))
	}
	if s.Cores == 0 {
		s.Cores = 1
	}
	s.Disks = disks()
	page := uint64(os.Getpagesize())
	ents, _ := os.ReadDir("/proc")
	for _, e := range ents {
		pid, err := strconv.Atoi(e.Name())
		if err != nil {
			continue
		}
		stat, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
		if err != nil {
			continue
		}
		st := string(stat)
		lp, rp := strings.IndexByte(st, '('), strings.LastIndexByte(st, ')')
		if lp < 0 || rp < 0 {
			continue
		}
		f := strings.Fields(st[rp+2:])
		if len(f) < 22 {
			continue
		}
		p := &Proc{PID: pid, Comm: st[lp+1 : rp]}
		ut, _ := strconv.ParseUint(f[11], 10, 64)
		stt, _ := strconv.ParseUint(f[12], 10, 64)
		p.Jiffies = ut + stt
		p.Start, _ = strconv.ParseUint(f[19], 10, 64)
		rssPages, _ := strconv.ParseUint(f[21], 10, 64)
		p.RSS = rssPages * page
		if p.RSS == 0 { // kernel thread
			continue
		}
		if c, err := os.ReadFile(fmt.Sprintf("/proc/%d/cmdline", pid)); err == nil {
			p.Cmd = strings.TrimSpace(strings.ReplaceAll(string(c), "\x00", " "))
		}
		if cg, err := os.ReadFile(fmt.Sprintf("/proc/%d/cgroup", pid)); err == nil {
			p.Unit = unitFromCgroup(string(cg))
		}
		if fi, err := os.Stat(fmt.Sprintf("/proc/%d", pid)); err == nil {
			if st, ok := fi.Sys().(*syscall.Stat_t); ok {
				p.UID = int(st.Uid)
			}
		}
		s.Procs[pid] = p
	}
	return s
}

func unitFromCgroup(cg string) string {
	for _, line := range strings.Split(cg, "\n") {
		i := strings.LastIndex(line, ":")
		if i < 0 {
			continue
		}
		path := line[i+1:]
		for _, part := range strings.Split(path, "/") {
			if strings.HasSuffix(part, ".service") && !strings.HasPrefix(part, "user@") {
				return part
			}
		}
	}
	return ""
}

var realFS = map[string]bool{"ext2": true, "ext3": true, "ext4": true, "xfs": true, "btrfs": true, "zfs": true, "f2fs": true, "jfs": true, "vfat": true, "reiserfs": true}

func disks() []Disk {
	f, err := os.Open("/proc/mounts")
	if err != nil {
		return nil
	}
	defer f.Close()
	var out []Disk
	seen := map[string]bool{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fs := strings.Fields(sc.Text())
		if len(fs) < 3 || !realFS[fs[2]] || seen[fs[0]] {
			continue
		}
		if strings.HasPrefix(fs[1], "/snap/") || strings.HasPrefix(fs[1], "/var/lib/docker") {
			continue
		}
		var st syscall.Statfs_t
		if syscall.Statfs(fs[1], &st) != nil || st.Blocks == 0 {
			continue
		}
		seen[fs[0]] = true
		size := st.Blocks * uint64(st.Bsize)
		used := (st.Blocks - st.Bfree) * uint64(st.Bsize)
		avail := st.Bavail * uint64(st.Bsize)
		pct := 100 * float64(used) / float64(used+avail)
		out = append(out, Disk{Mount: fs[1], Device: filepath.Base(fs[0]), Used: used, Size: size, Pct: pct})
	}
	return out
}

func human(b uint64) string {
	const u = 1024
	if b < u {
		return fmt.Sprintf("%d B", b)
	}
	div, exp := uint64(u), 0
	for n := b / u; n >= u; n /= u {
		div *= u
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(b)/float64(div), "KMGTPE"[exp])
}

// Human formats bytes for display.
func Human(b uint64) string { return human(b) }

func clip(s string, n int) string {
	if len(s) > n {
		return s[:n] + "…"
	}
	return s
}

func nz(s, d string) string {
	if s == "" {
		return d
	}
	return s
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
