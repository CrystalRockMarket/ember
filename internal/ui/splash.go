package ui

import (
	"fmt"
	"os"
	"strings"
	"time"
	"unicode/utf8"
)

// Splash plays the ignite animation with the wordmark beside it.
// info lines are printed to the right under the wordmark.
func Splash(version string, info []string) {
	ring := NewRing(22)
	word := []string{
		"",
		"",
		Bold(Paint(Ivory, "E M B E R")),
		Paint(Muted, "B Y   K I T U W A"),
		"",
		Dim("AI systems administrator for Ubuntu Server"),
		Dim("v" + version + " · open source"),
		"",
	}
	word = append(word, info...)
	compose := func(rl []string, showWord float64) []string {
		out := make([]string, 0, len(rl))
		for i, l := range rl {
			r := ""
			if i < len(word) && showWord > 0 {
				r = word[i]
				if showWord < 1 {
					r = typeOut(r, showWord)
				}
			}
			out = append(out, "  "+l+"   "+r)
		}
		return out
	}
	if !ColorOn {
		fmt.Println("Ember by Kituwa · v" + version + " (beta)")
		for _, l := range info {
			fmt.Println(l)
		}
		return
	}
	if !AnimOn {
		for _, l := range compose(ring.Render(FrameAt(Idle, 0, 0)), 1) {
			fmt.Println(l)
		}
		return
	}
	HideCursor()
	defer ShowCursor()
	start := time.Now()
	drawn := 0
	for {
		t := time.Since(start).Seconds()
		var lines []string
		if t < 1.9 {
			lines = compose(ring.Render(FrameAt(Ignite, t, 0)), (t-1.0)/0.8)
		} else {
			lines = compose(ring.Render(FrameAt(Idle, 0, 0)), 1)
		}
		var b strings.Builder
		if drawn > 0 {
			fmt.Fprintf(&b, "\x1b[%dA", drawn)
		}
		for _, l := range lines {
			b.WriteString("\r\x1b[2K" + l + "\n")
		}
		drawn = len(lines)
		fmt.Print(b.String())
		if t >= 1.9 {
			return
		}
		time.Sleep(33 * time.Millisecond)
	}
}

// typeOut reveals a coloured string progressively (by visible runes).
func typeOut(s string, frac float64) string {
	if frac <= 0 {
		return ""
	}
	n := int(float64(VisibleLen(s)) * frac)
	return TruncateVisibleNoEllipsis(s, n)
}

func TruncateVisibleNoEllipsis(s string, n int) string {
	var b strings.Builder
	vis, esc := 0, false
	for _, r := range s {
		if esc {
			b.WriteRune(r)
			if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') {
				esc = false
			}
			continue
		}
		if r == '\x1b' {
			esc = true
			b.WriteRune(r)
			continue
		}
		if vis >= n {
			break
		}
		b.WriteRune(r)
		vis++
	}
	return b.String() + rst()
}

// Say prints Ember's reply with a short "speaking" pulse: the mini ring
// pulses (Writing mode) while the text types out quickly.
func Say(name, text string) {
	text = strings.TrimSpace(text)
	if !AnimOn {
		fmt.Println(Paint(Accent, name+" ›") + " " + text)
		return
	}
	prefix := Paint(Accent, "▰") + " " + Bold(Paint(Accent, name)) + "\n"
	fmt.Print(prefix)
	total := utf8.RuneCountInString(text)
	// Aim for ~1.2s max regardless of length, at least ~400 chars/s.
	perTick := max(3, total/40)
	runes := []rune(text)
	HideCursor()
	start := time.Now()
	for i := 0; i < len(runes); i += perTick {
		end := min(len(runes), i+perTick)
		fmt.Print(Paint(Ivory, string(runes[i:end])))
		fmt.Fprint(os.Stderr, "")
		time.Sleep(time.Duration(max(4, 30-int(time.Since(start).Milliseconds()/100))) * time.Millisecond)
	}
	ShowCursor()
	fmt.Println()
}
