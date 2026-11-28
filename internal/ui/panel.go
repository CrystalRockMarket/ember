package ui

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"time"
)

type StepState int

const (
	Pending StepState = iota
	Running
	Done
	Warned
	Failed
	Skipped
)

type step struct {
	name  string
	state StepState
	note  string
}

// Panel is the big progress view: the ring on the left catches fire wall
// by wall as steps complete; the right side lists steps, counts, the
// current detail and an ETA.
//
//	 ▄▄████▄▄    Ember · security sweep
//	██▀    ▀██   ━━━━━━━━━━━━━━━━━━───────────  5/9 checks · 55%
//	██  >_  ██   › checking listening ports
//	...          ✓ packages  ✓ services  ✓ disks  ✓ memory
//	             elapsed 0:07 · ~0:06 left
type Panel struct {
	mu     sync.Mutex
	title  string
	steps  []step
	detail string
	sub    float64 // progress within the running step, 0..1
	start  time.Time
	ring   *Ring
	drawn  int
	stop   chan struct{}
	wg     sync.WaitGroup
	alert  bool
}

func NewPanel(title string, names ...string) *Panel {
	p := &Panel{title: title, start: time.Now(), ring: NewRing(22), stop: make(chan struct{})}
	for _, n := range names {
		p.steps = append(p.steps, step{name: n})
	}
	if !AnimOn {
		fmt.Fprintln(os.Stderr, Bold(title))
		return p
	}
	HideCursor()
	p.wg.Add(1)
	go func() {
		defer p.wg.Done()
		tk := time.NewTicker(90 * time.Millisecond)
		defer tk.Stop()
		for {
			p.draw()
			select {
			case <-p.stop:
				return
			case <-tk.C:
			}
		}
	}()
	return p
}

func (p *Panel) Begin(i int, detail string) {
	p.mu.Lock()
	p.steps[i].state, p.detail, p.sub = Running, detail, 0
	p.mu.Unlock()
	if !AnimOn {
		fmt.Fprintln(os.Stderr, "  "+Info(p.steps[i].name+"…"))
	}
}

func (p *Panel) Detail(s string, sub float64) {
	p.mu.Lock()
	p.detail, p.sub = s, sub
	p.mu.Unlock()
}

func (p *Panel) Finish(i int, st StepState, note string) {
	p.mu.Lock()
	p.steps[i].state, p.steps[i].note, p.sub = st, note, 0
	if st == Failed {
		p.alert = true
	}
	p.mu.Unlock()
	if !AnimOn {
		fmt.Fprintln(os.Stderr, "  "+glyph(st)+" "+p.steps[i].name+noteStr(note))
	}
}

func noteStr(n string) string {
	if n == "" {
		return ""
	}
	return Dim(" — " + n)
}

func glyph(s StepState) string {
	switch s {
	case Running:
		return Paint(Hot, "›")
	case Done:
		return Paint(Sage, "✓")
	case Warned:
		return Paint(Amber, "!")
	case Failed:
		return Paint(Red, "✗")
	case Skipped:
		return Dim("–")
	}
	return Dim("·")
}

func (p *Panel) fraction() (float64, int) {
	done := 0
	for _, s := range p.steps {
		if s.state >= Done {
			done++
		}
	}
	f := (float64(done) + p.sub) / float64(max(1, len(p.steps)))
	return f, done
}

func (p *Panel) render() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	el := time.Since(p.start)
	frac, done := p.fraction()
	mode := Progress
	if p.alert {
		mode = Alert
	}
	ringLines := p.ring.Render(FrameAt(mode, el.Seconds(), frac))
	w := Width()
	right := []string{
		Bold(Paint(Ivory, "Ember")) + Dim(" · ") + Paint(Ivory, p.title),
		"",
		bar(frac, min(34, max(10, w-p.ring.Cols-30))) + "  " + Dim(fmt.Sprintf("%d/%d · %d%%", done, len(p.steps), int(frac*100))),
	}
	if p.detail != "" {
		right = append(right, Paint(Hot, "› ")+Paint(Muted, p.detail))
	} else {
		right = append(right, "")
	}
	right = append(right, "")
	// step list, windowed around the running step
	room := p.ring.Rows - len(right) - 2
	cur := 0
	for i, s := range p.steps {
		if s.state == Running {
			cur = i
			break
		}
		if s.state >= Done {
			cur = i + 1
		}
	}
	lo := max(0, min(cur-room/2, len(p.steps)-room))
	for i := lo; i < len(p.steps) && i < lo+room; i++ {
		s := p.steps[i]
		name := s.name
		if s.state == Running {
			name = Bold(Paint(Ivory, name))
		} else if s.state == Pending {
			name = Dim(name)
		}
		right = append(right, glyph(s.state)+" "+name+noteStr(s.note))
	}
	for len(right) < p.ring.Rows-1 {
		right = append(right, "")
	}
	eta := ETA(el, frac)
	tail := "elapsed " + Clock(el)
	if eta != "" {
		tail += " · ~" + eta + " left"
	}
	right = append(right, Dim(tail))

	out := make([]string, 0, p.ring.Rows)
	for i := 0; i < p.ring.Rows; i++ {
		r := ""
		if i < len(right) {
			r = right[i]
		}
		line := " " + ringLines[i] + "   " + r
		if VisibleLen(line) > w-1 {
			line = TruncateVisible(line, w-1)
		}
		out = append(out, line)
	}
	return out
}

func (p *Panel) draw() {
	lines := p.render()
	var b strings.Builder
	if p.drawn > 0 {
		fmt.Fprintf(&b, "\x1b[%dA", p.drawn)
	}
	for _, l := range lines {
		b.WriteString("\r\x1b[2K" + l + "\n")
	}
	p.drawn = len(lines)
	fmt.Fprint(os.Stderr, b.String())
}

// Close draws the final state and releases the terminal.
func (p *Panel) Close(summary string) {
	if AnimOn {
		close(p.stop)
		p.wg.Wait()
		p.mu.Lock()
		p.detail = ""
		p.mu.Unlock()
		p.draw()
		ShowCursor()
		// every step at a glance, since the panel only had room for a window
		var row []string
		for _, st := range p.steps {
			row = append(row, glyph(st.state)+" "+Paint(Muted, st.name))
		}
		w, line := Width()-2, " "
		for _, cell := range row {
			if VisibleLen(line)+VisibleLen(cell)+3 > w {
				fmt.Fprintln(os.Stderr, line)
				line = " "
			}
			line += " " + cell + "  "
		}
		fmt.Fprintln(os.Stderr, line)
		fmt.Fprintln(os.Stderr)
	}
	if summary != "" {
		fmt.Fprintln(os.Stderr, summary)
	}
}

func bar(frac float64, width int) string {
	n := int(frac*float64(width) + .5)
	if n > width {
		n = width
	}
	return Paint(Accent, strings.Repeat("━", n)) + Paint(Slate.Mix(Muted, .3), strings.Repeat("─", width-n))
}
