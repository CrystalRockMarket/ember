package agent

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"github.com/CrystalRockMarket/ember/internal/monitor"
	"github.com/CrystalRockMarket/ember/internal/paths"
	"github.com/CrystalRockMarket/ember/internal/policy"
)

var storeMu sync.Mutex

func dayFile(t time.Time) string {
	return filepath.Join(paths.EventsDir(), t.Format("2006-01-02")+".jsonl")
}

// SaveEvent appends an event to today's log.
func SaveEvent(e monitor.Event) {
	storeMu.Lock()
	defer storeMu.Unlock()
	os.MkdirAll(paths.EventsDir(), 0o750)
	f, err := os.OpenFile(dayFile(e.Time), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o640)
	if err != nil {
		return
	}
	defer f.Close()
	b, _ := json.Marshal(e)
	f.Write(append(b, '\n'))
	paths.Own(dayFile(e.Time))
}

// EventsOn loads one day's events.
func EventsOn(day time.Time) []monitor.Event {
	f, err := os.Open(dayFile(day))
	if err != nil {
		return nil
	}
	defer f.Close()
	var out []monitor.Event
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		var e monitor.Event
		if json.Unmarshal(sc.Bytes(), &e) == nil {
			out = append(out, e)
		}
	}
	return out
}

// RecentEvents returns up to n events from the last few days, newest last.
func RecentEvents(n int) []monitor.Event {
	var all []monitor.Event
	for d := 6; d >= 0; d-- {
		all = append(all, EventsOn(time.Now().AddDate(0, 0, -d))...)
	}
	if len(all) > n {
		all = all[len(all)-n:]
	}
	return all
}

// ── persistent agent state ────────────────────────────────────────────

type State struct {
	LastReport   string                 `json:"last_report"` // YYYY-MM-DD
	LastPatch    time.Time              `json:"last_patch"`
	LastDeepScan time.Time              `json:"last_deep_scan"`
	LastDrift    time.Time              `json:"last_drift"`
	Seen         map[string]time.Time   `json:"seen"`
	SeenCount    map[string]int         `json:"seen_count"`
	Restarts     map[string][]time.Time `json:"restarts"`
	Started      time.Time              `json:"started"`
}

func LoadState() *State {
	s := &State{Seen: map[string]time.Time{}, SeenCount: map[string]int{}, Restarts: map[string][]time.Time{}}
	if b, err := os.ReadFile(paths.StateFile()); err == nil {
		json.Unmarshal(b, s)
	}
	if s.Seen == nil {
		s.Seen = map[string]time.Time{}
	}
	if s.SeenCount == nil {
		s.SeenCount = map[string]int{}
	}
	if s.Restarts == nil {
		s.Restarts = map[string][]time.Time{}
	}
	return s
}

func (s *State) Save() {
	cut := time.Now().Add(-72 * time.Hour)
	for k, t := range s.Seen {
		if t.Before(cut) {
			delete(s.Seen, k)
			delete(s.SeenCount, k)
		}
	}
	os.MkdirAll(paths.DataDir(), 0o750)
	b, _ := json.MarshalIndent(s, "", " ")
	tmp := paths.StateFile() + ".tmp"
	if os.WriteFile(tmp, b, 0o640) == nil {
		os.Rename(tmp, paths.StateFile())
		paths.Own(paths.StateFile())
	}
}

// ── proposals awaiting human approval ─────────────────────────────────

type Proposal struct {
	ID      int            `json:"id"`
	Time    time.Time      `json:"time"`
	Request policy.Request `json:"request"`
	Why     string         `json:"why"`
	Status  string         `json:"status"` // pending | approved | rejected | done
	Result  string         `json:"result,omitempty"`
}

func LoadProposals() []Proposal {
	var ps []Proposal
	if b, err := os.ReadFile(paths.PendingFile()); err == nil {
		json.Unmarshal(b, &ps)
	}
	return ps
}

func SaveProposals(ps []Proposal) error {
	sort.Slice(ps, func(i, j int) bool { return ps[i].ID < ps[j].ID })
	if len(ps) > 200 {
		ps = ps[len(ps)-200:]
	}
	os.MkdirAll(paths.DataDir(), 0o750)
	b, _ := json.MarshalIndent(ps, "", " ")
	err := os.WriteFile(paths.PendingFile(), b, 0o660)
	paths.Own(paths.PendingFile())
	return err
}

// Propose records a request that needs a human. Duplicate pending
// proposals are merged.
func Propose(r policy.Request, why string) (int, error) {
	storeMu.Lock()
	defer storeMu.Unlock()
	ps := LoadProposals()
	next := 1
	for _, p := range ps {
		if p.Status == "pending" && p.Request.Summary() == r.Summary() {
			return p.ID, nil
		}
		if p.ID >= next {
			next = p.ID + 1
		}
	}
	r.Approved = false
	ps = append(ps, Proposal{ID: next, Time: time.Now(), Request: r, Why: why, Status: "pending"})
	return next, SaveProposals(ps)
}

func PendingCount() int {
	n := 0
	for _, p := range LoadProposals() {
		if p.Status == "pending" {
			n++
		}
	}
	return n
}

func (p Proposal) String() string {
	return fmt.Sprintf("#%d  %s  — %s", p.ID, p.Request.Summary(), p.Request.Reason)
}
