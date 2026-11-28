package rag

import (
	"context"
	"strings"
	"testing"
)

func TestSearch(t *testing.T) {
	idx, err := Build(context.Background(), []string{"/tmp/ragt"}, "", "", nil)
	if err != nil {
		t.Skip("fixture missing:", err)
	}
	cases := map[string]string{
		"list listening ports":     "ss.md",
		"change owner recursively": "chown.md",
		"ss -tlnp":                 "ss.md",
	}
	for q, want := range cases {
		h := idx.Search(context.Background(), q, 1, "")
		if len(h) == 0 || !strings.HasSuffix(h[0].Source, want) {
			t.Errorf("%q: got %+v", q, h)
		}
	}
}

func TestManToText(t *testing.T) {
	out := manToText(".\\\" comment\n.TH LS 1\n.SH NAME\nls \\- list\n.B \\-l\nlong format\n")
	if strings.Contains(out, "comment") || !strings.Contains(out, "# NAME") || !strings.Contains(out, "-l") {
		t.Errorf("bad conversion: %q", out)
	}
}
