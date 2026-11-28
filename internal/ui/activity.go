package ui

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"time"
)

// Activity is a single animated status line:
//
//	▰▰▰▰▰▰▰ Ember is thinking · reading journal for nginx · 0:04
//	▰▰▰▰▱▱▱ Indexing docs · 412/980 files · 42% · ~0:09 left
type Activity struct {
	mu          sync.Mutex
	mode        Mode
	label, note string
	done, total int
	start       time.Time
	stop        chan struct{}
	wg          sync.WaitGroup
	lastPlain   string
}

func StartActivity(mode Mode, label string) *Activity {
	a := &Activity{mode: mode, label: label, start: time.Now(), stop: make(chan struct{})}
	if !AnimOn {
		fmt.Fprintln(os.Stderr, Info(label+"…"))
		a.lastPlain = label
		return a
	}
	HideCursor()
	a.wg.Add(1)
	go a.loop()
	return a
}

func (a *Activity) loop() {
	defer a.wg.Done()
	tk := time.NewTicker(80 * time.Millisecond)
	defer tk.Stop()
	for {
		a.draw()
		select {
		case <-a.stop:
			return
		case <-tk.C:
		}
	}
}

func (a *Activity) Set(mode Mode, label string) {
	a.mu.Lock()
	a.mode, a.label = mode, label
	a.mu.Unlock()
	a.plain(label)
}

func (a *Activity) Note(note string) {
	a.mu.Lock()
	a.note = note
	a.mu.Unlock()
}

// Step updates counted progress (switches to Progress mode).
func (a *Activity) Step(done, total int, note string) {
	a.mu.Lock()
	a.mode, a.done, a.total, a.note = Progress, done, total, note
	a.mu.Unlock()
}

func (a *Activity) plain(s string) {
	if !AnimOn && s != a.lastPlain {
		fmt.Fprintln(os.Stderr, Info(s+"…"))
		a.lastPlain = s
	}
}

func (a *Activity) line() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	el := time.Since(a.start)
	p := 0.0
	if a.total > 0 {
		p = float64(a.done) / float64(a.total)
	}
	parts := []string{Mini(a.mode, el.Seconds(), p), Bold(Paint(Ivory, a.label))}
	if a.note != "" {
		parts = append(parts, Dim("· "+a.note))
	}
	if a.total > 0 {
		parts = append(parts, Dim(fmt.Sprintf("· %d/%d · %d%%", a.done, a.total, int(p*100))))
		if eta := ETA(el, p); eta != "" {
			parts = append(parts, Dim("· ~"+eta+" left"))
		}
	} else {
		parts = append(parts, Dim("· "+Clock(el)))
	}
	s := strings.Join(parts, " ")
	if w := Width() - 1; VisibleLen(s) > w {
		s = TruncateVisible(s, w)
	}
	return s
}

func (a *Activity) draw() { fmt.Fprint(os.Stderr, "\r\x1b[2K"+a.line()) }

// Stop ends the animation and prints a final line.
func (a *Activity) Stop(final string) {
	if AnimOn {
		close(a.stop)
		a.wg.Wait()
		fmt.Fprint(os.Stderr, "\r\x1b[2K")
		ShowCursor()
	}
	if final != "" {
		fmt.Fprintln(os.Stderr, final)
	}
}

func Clock(d time.Duration) string {
	s := int(d.Seconds())
	if s >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", s/3600, s/60%60, s%60)
	}
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

// ETA estimates remaining time from elapsed time and fraction complete.
func ETA(elapsed time.Duration, frac float64) string {
	if frac <= 0.02 || frac >= 1 || elapsed < 700*time.Millisecond {
		return ""
	}
	rem := time.Duration(float64(elapsed) * (1 - frac) / frac)
	return Clock(rem + time.Second/2)
}

// TruncateVisible cuts a coloured string to n visible cells.
func TruncateVisible(s string, n int) string {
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
		if vis >= n-1 {
			b.WriteString("…")
			break
		}
		b.WriteRune(r)
		vis++
	}
	return b.String() + rst()
}
