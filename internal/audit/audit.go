// Package audit keeps a tamper-evident, append-only record of every
// action request Ember makes and what happened to it.
//
// Each line is JSON. Each entry's hash covers its own content plus the
// previous entry's hash, so deleting or editing any past line breaks the
// chain, and `ember audit verify` will point at the exact line.
package audit

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"syscall"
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
//
// The broker and the root CLI are separate processes, so an in-process mutex
// is not enough: two writers could otherwise read the same tail and emit the
// same seq/prev pair. We hold an exclusive flock across read-last, append and
// fsync, and recompute seq/prev from the file while the lock is held. The
// in-memory fields on Log are only a cache.
func (l *Log) Append(e Entry) (Entry, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	f, err := os.OpenFile(l.path, os.O_RDWR|os.O_CREATE, 0o640)
	if err != nil {
		return e, err
	}
	defer f.Close()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		return e, fmt.Errorf("lock audit log: %w", err)
	}
	defer syscall.Flock(int(f.Fd()), syscall.LOCK_UN)

	lastSeq, lastHash, err := readLast(f)
	if err != nil {
		return e, err
	}
	e.Seq = lastSeq + 1
	if e.Time == "" {
		e.Time = time.Now().Format(time.RFC3339)
	}
	e.Prev = lastHash
	e.Hash = hashEntry(e)
	b, _ := json.Marshal(e)
	if e.Seq == 1 {
		paths.GroupEmber(l.path) // the agent may read (not write) the trail
	}
	if _, err := f.Seek(0, io.SeekEnd); err != nil {
		return e, err
	}
	if _, err := f.Write(append(b, '\n')); err != nil {
		return e, err
	}
	if err := f.Sync(); err != nil {
		return e, err
	}
	l.seq, l.last = e.Seq, e.Hash
	return e, nil
}

// readLast returns the seq and hash of the final entry in f. It reads
// backwards in chunks so appending stays O(entry), not O(log).
func readLast(f *os.File) (int64, string, error) {
	st, err := f.Stat()
	if err != nil {
		return 0, "", err
	}
	size := st.Size()
	if size == 0 {
		return 0, genesis, nil
	}
	const chunk = 64 * 1024
	var buf []byte
	off := size
	for {
		n := int64(chunk)
		if off < n {
			n = off
		}
		off -= n
		part := make([]byte, n)
		if _, err := f.ReadAt(part, off); err != nil && err != io.EOF {
			return 0, "", err
		}
		buf = append(part, buf...)
		trimmed := bytes.TrimRight(buf, "\n")
		if i := bytes.LastIndexByte(trimmed, '\n'); i >= 0 || off == 0 {
			line := trimmed
			if i >= 0 {
				line = trimmed[i+1:]
			}
			if len(line) == 0 {
				return 0, "", fmt.Errorf("audit log ends with an empty record")
			}
			var e Entry
			if err := json.Unmarshal(line, &e); err != nil {
				return 0, "", fmt.Errorf("audit log ends with an unreadable record: %w", err)
			}
			if e.Seq < 1 || e.Hash == "" {
				return 0, "", fmt.Errorf("audit log ends with an incomplete record")
			}
			return e.Seq, e.Hash, nil
		}
		if off == 0 {
			break
		}
	}
	return 0, "", fmt.Errorf("audit log has no readable record")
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
	seenSeq := map[int64]int{}
	seenPrev := map[string]int{genesis: 0}
	for sc.Scan() {
		line++
		var e Entry
		if err := json.Unmarshal(sc.Bytes(), &e); err != nil {
			return n, fmt.Errorf("line %d: not valid JSON", line)
		}
		// Integrity first: a modified record must be named as tampering even
		// if its prev pointer was edited too.
		if hashEntry(e) != e.Hash {
			return n, fmt.Errorf("line %d (seq %d): contents were modified after writing", line, e.Seq)
		}
		if first, ok := seenSeq[e.Seq]; ok {
			return n, fmt.Errorf("line %d (seq %d): duplicate sequence number (first seen at line %d) — a copied entry or a concurrent writer collision, not a broken hash chain", line, e.Seq, first)
		}
		seenSeq[e.Seq] = line
		if e.Prev != prev {
			if first, ok := seenPrev[e.Prev]; ok {
				return n, fmt.Errorf("line %d (seq %d): duplicate prev hash (first used at line %d) — an entry was forked or appended twice, not evidence that an earlier entry was edited", line, e.Seq, first)
			}
			return n, fmt.Errorf("line %d (seq %d): chain broken — an entry before it was removed or edited", line, e.Seq)
		}
		seenPrev[e.Prev] = line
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
