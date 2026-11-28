// Package audit keeps a tamper-evident, append-only record of every
// action request Ember makes and what happened to it.
//
// Each line is JSON. Each entry's hash covers its own content plus the
// previous entry's hash, so deleting or editing any past line breaks the
// chain, and `ember audit verify` will point at the exact line.
package audit

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/CrystalRockMarket/ember/internal/paths"
)

type Entry struct {
	Seq      int64  `json:"seq"`
	Time     string `json:"time"`
	Actor    string `json:"actor"`
	Kind     string `json:"kind"`
	Summary  string `json:"summary"`
	Reason   string `json:"reason,omitempty"`
	Verdict  string `json:"verdict"`
	Risk     string `json:"risk,omitempty"`
	Why      string `json:"why,omitempty"`
	Exit     *int   `json:"exit,omitempty"`
	Sandbox  string `json:"sandbox,omitempty"`
	OutSHA   string `json:"output_sha256,omitempty"`
	Duration string `json:"duration,omitempty"`
	Prev     string `json:"prev"`
	Hash     string `json:"hash"`
}

type Log struct {
	mu   sync.Mutex
	path string
	seq  int64
	last string
}

const genesis = "ember-genesis"

func Open(path string) (*Log, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return nil, err
	}
	l := &Log{path: path, last: genesis}
	f, err := os.Open(path)
	if err == nil {
		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 1<<20), 1<<20)
		for sc.Scan() {
			var e Entry
			if json.Unmarshal(sc.Bytes(), &e) == nil {
				l.seq, l.last = e.Seq, e.Hash
			}
		}
		f.Close()
	}
	return l, nil
}

func hashEntry(e Entry) string {
	e.Hash = ""
	b, _ := json.Marshal(e)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// Append writes an entry, filling in Seq, Time, Prev and Hash.
func (l *Log) Append(e Entry) (Entry, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.seq++
	e.Seq = l.seq
	if e.Time == "" {
		e.Time = time.Now().Format(time.RFC3339)
	}
	e.Prev = l.last
	e.Hash = hashEntry(e)
	b, _ := json.Marshal(e)
	f, err := os.OpenFile(l.path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o640)
	if err != nil {
		return e, err
	}
	defer f.Close()
	if e.Seq == 1 {
		paths.GroupEmber(l.path) // the agent may read (not write) the trail
	}
	if _, err := f.Write(append(b, '\n')); err != nil {
		return e, err
	}
	l.last = e.Hash
	return e, f.Sync()
}

// HashOutput gives a short fingerprint of command output for the record.
func HashOutput(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:8])
}

// Verify walks the chain. It returns the number of entries checked and,
// on failure, an error that names the first bad line.
func Verify(path string) (int, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	prev, n, line := genesis, 0, 0
	for sc.Scan() {
		line++
		var e Entry
		if err := json.Unmarshal(sc.Bytes(), &e); err != nil {
			return n, fmt.Errorf("line %d: not valid JSON", line)
		}
		if e.Prev != prev {
			return n, fmt.Errorf("line %d (seq %d): chain broken — an entry before it was removed or edited", line, e.Seq)
		}
		if hashEntry(e) != e.Hash {
			return n, fmt.Errorf("line %d (seq %d): contents were modified after writing", line, e.Seq)
		}
		prev = e.Hash
		n++
	}
	return n, sc.Err()
}

// Tail returns the last n entries.
func Tail(path string, n int) ([]Entry, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var all []Entry
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		var e Entry
		if json.Unmarshal(sc.Bytes(), &e) == nil {
			all = append(all, e)
			if len(all) > n*4 && len(all) > 2000 {
				all = all[len(all)-n:]
			}
		}
	}
	if len(all) > n {
		all = all[len(all)-n:]
	}
	return all, nil
}

// Since returns entries newer than t.
func Since(path string, t time.Time) []Entry {
	all, _ := Tail(path, 100000)
	var out []Entry
	for _, e := range all {
		if ts, err := time.Parse(time.RFC3339, e.Time); err == nil && ts.After(t) {
			out = append(out, e)
		}
	}
	return out
}
