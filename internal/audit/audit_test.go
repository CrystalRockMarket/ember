package audit

import (
	"os"
	"path/filepath"
	"strings"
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
