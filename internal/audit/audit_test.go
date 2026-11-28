package audit

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestChain(t *testing.T) {
	p := filepath.Join(t.TempDir(), "a.jsonl")
	l, _ := Open(p)
	for _, s := range []string{"one", "two", "three"} {
		if _, err := l.Append(Entry{Actor: "t", Kind: "exec", Summary: s, Verdict: "allow"}); err != nil {
			t.Fatal(err)
		}
	}
	if n, err := Verify(p); err != nil || n != 3 {
		t.Fatalf("verify: %d %v", n, err)
	}
	// reopen continues the chain
	l2, _ := Open(p)
	l2.Append(Entry{Summary: "four"})
	if n, err := Verify(p); err != nil || n != 4 {
		t.Fatalf("after reopen: %d %v", n, err)
	}
	b, _ := os.ReadFile(p)
	os.WriteFile(p, []byte(strings.Replace(string(b), "two", "TWO", 1)), 0o600)
	if _, err := Verify(p); err == nil || !strings.Contains(err.Error(), "modified") {
		t.Fatalf("tamper not detected: %v", err)
	}
	lines := strings.SplitN(string(b), "\n", 2)
	os.WriteFile(p, []byte(lines[1]), 0o600) // delete first entry
	if _, err := Verify(p); err == nil {
		t.Fatal("deletion not detected")
	}
}

// TestDuplicatePrevDistinguished proves a forked record (same prev, valid
// hash) is reported as a duplicate rather than as a tampered chain.
func TestDuplicatePrevDistinguished(t *testing.T) {
	p := filepath.Join(t.TempDir(), "a.jsonl")
	l, _ := Open(p)
	e1, err := l.Append(Entry{Summary: "one"})
	if err != nil {
		t.Fatal(err)
	}
	fork := Entry{Seq: e1.Seq + 1, Time: e1.Time, Actor: "t", Kind: "exec", Summary: "fork", Verdict: "allow", Prev: e1.Prev}
	fork.Hash = hashEntry(fork)
	b, _ := json.Marshal(fork)
	f, err := os.OpenFile(p, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	f.Write(append(b, '\n'))
	f.Close()

	if _, err := Verify(p); err == nil || !strings.Contains(err.Error(), "duplicate prev") {
		t.Fatalf("want duplicate-prev diagnosis, got %v", err)
	}
}

// TestConcurrentAppend simulates the root CLI and the broker appending at the
// same time through separate Log values (and therefore separate fds).
func TestConcurrentAppend(t *testing.T) {
	p := filepath.Join(t.TempDir(), "a.jsonl")
	const writers, each = 4, 25
	var wg sync.WaitGroup
	for w := 0; w < writers; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			l, err := Open(p)
			if err != nil {
				t.Error(err)
				return
			}
			for i := 0; i < each; i++ {
				if _, err := l.Append(Entry{Actor: "t", Kind: "exec", Summary: fmt.Sprintf("%d-%d", w, i), Verdict: "allow"}); err != nil {
					t.Error(err)
					return
				}
			}
		}(w)
	}
	wg.Wait()
	n, err := Verify(p)
	if err != nil {
		t.Fatalf("verify after concurrent append: %v", err)
	}
	if n != writers*each {
		t.Fatalf("got %d entries, want %d", n, writers*each)
	}
	all, err := Tail(p, writers*each)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[int64]bool{}
	for _, e := range all {
		if seen[e.Seq] {
			t.Fatalf("duplicate seq %d", e.Seq)
		}
		seen[e.Seq] = true
	}
}
