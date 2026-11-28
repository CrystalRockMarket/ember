package ui

import (
	"math"
	"strings"
)

// Mode is what Ember is doing; each mode has its own motion, matching
// the brand kit's SVG states.
type Mode int

const (
	Idle     Mode = iota // static mark
	Thinking             // walls brighten in sequence (2.45s cycle, 110ms stagger)
	Writing              // whole mark pulses gently (1.2s)
	Working              // ring turns around a steady, hot prompt (2.8s/rev)
	Progress             // walls catch fire one by one as work completes
	Ignite               // start-up: walls appear, then the top wall lights
	Alert                // needs a human: top wall throbs red-ember
)

func base(i int) RGB {
	if i == 0 {
		return Accent
	}
	return Ivory
}

func dimmed(c RGB, opacity float64) RGB { return Charcoal.Mix(c, opacity) }

func smooth(t float64) float64 { return t * t * (3 - 2*t) }

// FrameAt computes the ring's appearance at time t (seconds) for a mode.
// progress is 0..1 and only used by Progress.
func FrameAt(m Mode, t, progress float64) Frame {
	f := Frame{Scale: 1, Prompt: Accent}
	for i := range f.Walls {
		f.Walls[i] = base(i)
	}
	switch m {
	case Thinking:
		for i := range f.Walls {
			p := math.Mod(t*1000-float64(i*110-770), 2450) / 2450
			if p < 0 {
				p += 1
			}
			var k float64 // 0 = rest (.46 opacity), 1 = peak (hot, full)
			switch {
			case p < .24:
				k = smooth(p / .24)
			case p < .54:
				k = smooth(1 - (p-.24)/.30)
			}
			col := base(i).Mix(Hot, k)
			f.Walls[i] = dimmed(col, .46+.54*k)
		}
	case Writing:
		k := (math.Sin(t/1.2*2*math.Pi-math.Pi/2) + 1) / 2
		f.Scale = .95 + .085*k
		for i := range f.Walls {
			f.Walls[i] = dimmed(base(i), .74+.26*k)
		}
		f.Prompt = dimmed(Accent, .74+.26*k)
	case Working:
		f.Angle = t / 2.8 * 2 * math.Pi
		f.Prompt = Hot
	case Progress:
		lit := progress * 7
		pulse := (math.Sin(t*2*math.Pi/1.1) + 1) / 2
		for i := range f.Walls {
			switch {
			case float64(i+1) <= lit+1e-9:
				f.Walls[i] = Accent
			case float64(i) < lit:
				frac := lit - float64(i)
				f.Walls[i] = dimmed(Ivory, .35).Mix(Hot, .25+.55*frac*pulse+.2*frac)
			case i == int(lit):
				f.Walls[i] = dimmed(Ivory, .35+.30*pulse)
			default:
				f.Walls[i] = dimmed(Ivory, .30)
			}
		}
		if progress >= 1 {
			f.Prompt = Hot
		}
	case Ignite:
		for i := range f.Walls {
			k := (t - float64(i)*0.11) / 0.30
			if k < 0 {
				k = 0
			}
			if k > 1 {
				k = 1
			}
			f.Walls[i] = dimmed(Ivory, smooth(k))
		}
		if t > 1.0 {
			k := math.Min((t-1.0)/0.35, 1)
			f.Walls[0] = Ivory.Mix(Hot, k*(1-math.Max(0, t-1.35)/0.4)).Mix(Accent, math.Min(math.Max(0, t-1.35)/0.4, 1))
		}
		f.NoPrompt = t < 1.2
		f.Prompt = dimmed(Accent, math.Min(math.Max(0, (t-1.2)/0.3), 1))
	case Alert:
		k := (math.Sin(t*2*math.Pi/0.9) + 1) / 2
		f.Walls[0] = Red.Mix(Hot, k*.5)
		f.Prompt = Red
	}
	return f
}

// Mini renders a one-line, seven-segment version of the ring for inline
// status lines. The same motion language applies.
func Mini(m Mode, t, progress float64) string {
	f := FrameAt(m, t, progress)
	if m == Working {
		// rotation reads better as a travelling highlight on one line
		pos := math.Mod(t/2.8*7, 7)
		for i := range f.Walls {
			d := math.Abs(float64(i) - pos)
			d = math.Min(d, 7-d)
			f.Walls[i] = dimmed(Ivory, .35).Mix(Hot, math.Max(0, 1-d/1.6))
		}
	}
	if !ColorOn {
		if m == Progress {
			n := int(progress*7 + .5)
			return "[" + strings.Repeat("#", n) + strings.Repeat(".", 7-n) + "]"
		}
		return "[ember]"
	}
	var b strings.Builder
	for i := 0; i < 7; i++ {
		b.WriteString(FG(f.Walls[i]) + "▰")
	}
	b.WriteString(Reset)
	return b.String()
}
