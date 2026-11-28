// Package ui draws Ember in the terminal: the seven-wall ring (rendered
// from the real logo geometry), its animated states, inline activity
// indicators and multi-step progress panels.
package ui

import (
	"fmt"
	"os"
	"strings"
	"syscall"
	"unsafe"
)

type RGB struct{ R, G, B uint8 }

func Hex(s string) RGB {
	var r, g, b uint8
	fmt.Sscanf(strings.TrimPrefix(s, "#"), "%02x%02x%02x", &r, &g, &b)
	return RGB{r, g, b}
}

// Mix blends c toward o by t (0 = c, 1 = o).
func (c RGB) Mix(o RGB, t float64) RGB {
	if t < 0 {
		t = 0
	}
	if t > 1 {
		t = 1
	}
	l := func(a, b uint8) uint8 { return uint8(float64(a) + (float64(b)-float64(a))*t + 0.5) }
	return RGB{l(c.R, o.R), l(c.G, o.G), l(c.B, o.B)}
}

// Brand palette (from the Ember brand kit).
var (
	Charcoal = Hex("#171817")
	Slate    = Hex("#20211f")
	Ivory    = Hex("#f4ebe0")
	Muted    = Hex("#c3b8ac")
	Accent   = Hex("#fa805b")
	Hot      = Hex("#ffc29d")
	Deep     = Hex("#b74423")
	Ink      = Hex("#242b28")
	Sage     = Hex("#8fb996")
	Amber    = Hex("#f2c14e")
	Red      = Hex("#ff6b5b")
)

var (
	ColorOn   = true
	Truecolor = true
	AnimOn    = true
	IsTTY     = true
	LightBG   = false
)

// Init inspects the environment once at startup.
func Init(plain bool) {
	IsTTY = isTerminal(os.Stdout.Fd())
	ColorOn = IsTTY && os.Getenv("NO_COLOR") == "" && os.Getenv("TERM") != "dumb" && !plain
	ct := os.Getenv("COLORTERM")
	Truecolor = ct == "truecolor" || ct == "24bit" || os.Getenv("EMBER_TRUECOLOR") == "1" ||
		strings.Contains(os.Getenv("TERM_PROGRAM"), "iTerm") || os.Getenv("WT_SESSION") != ""
	if os.Getenv("EMBER_TRUECOLOR") == "0" {
		Truecolor = false
	}
	AnimOn = ColorOn && os.Getenv("EMBER_NO_ANIM") == "" && os.Getenv("CI") == ""
	LightBG = os.Getenv("EMBER_THEME") == "light"
	if LightBG {
		Ivory, Muted, Accent, Hot, Charcoal = Ink, Hex("#61574d"), Deep, Hex("#e36c46"), Hex("#f5eee4")
	}
}

func isTerminal(fd uintptr) bool {
	var t syscall.Termios
	_, _, e := syscall.Syscall(syscall.SYS_IOCTL, fd, syscall.TCGETS, uintptr(unsafe.Pointer(&t)))
	return e == 0
}

// Width returns the terminal width (default 80).
func Width() int {
	var ws struct{ Row, Col, X, Y uint16 }
	_, _, e := syscall.Syscall(syscall.SYS_IOCTL, os.Stdout.Fd(), syscall.TIOCGWINSZ, uintptr(unsafe.Pointer(&ws)))
	if e != 0 || ws.Col == 0 {
		return 80
	}
	return int(ws.Col)
}

const Reset = "\x1b[0m"

func FG(c RGB) string {
	if !ColorOn {
		return ""
	}
	if Truecolor {
		return fmt.Sprintf("\x1b[38;2;%d;%d;%dm", c.R, c.G, c.B)
	}
	return fmt.Sprintf("\x1b[38;5;%dm", to256(c))
}

func BG(c RGB) string {
	if !ColorOn {
		return ""
	}
	if Truecolor {
		return fmt.Sprintf("\x1b[48;2;%d;%d;%dm", c.R, c.G, c.B)
	}
	return fmt.Sprintf("\x1b[48;5;%dm", to256(c))
}

func to256(c RGB) int {
	q := func(v uint8) int {
		if v < 48 {
			return 0
		}
		if v < 115 {
			return 1
		}
		return int((v-35)/40) % 6
	}
	return 16 + 36*q(c.R) + 6*q(c.G) + q(c.B)
}

func rst() string {
	if !ColorOn {
		return ""
	}
	return Reset
}

// Paint wraps text in a colour.
func Paint(c RGB, s string) string { return FG(c) + s + rst() }

func Bold(s string) string {
	if !ColorOn {
		return s
	}
	return "\x1b[1m" + s + "\x1b[22m"
}

func Dim(s string) string { return Paint(Muted, s) }

func HideCursor() {
	if IsTTY {
		fmt.Print("\x1b[?25l")
	}
}
func ShowCursor() {
	if IsTTY {
		fmt.Print("\x1b[?25h")
	}
}

// VisibleLen counts printable runes, ignoring ANSI escapes.
func VisibleLen(s string) int {
	n, esc := 0, false
	for _, r := range s {
		switch {
		case esc:
			if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') {
				esc = false
			}
		case r == '\x1b':
			esc = true
		default:
			n++
		}
	}
	return n
}

// Status glyphs.
func OK(s string) string   { return Paint(Sage, "✓") + " " + s }
func Warn(s string) string { return Paint(Amber, "!") + " " + s }
func Fail(s string) string { return Paint(Red, "✗") + " " + s }
func Info(s string) string { return Paint(Accent, "›") + " " + s }

// Rule draws a thin divider.
func Rule(n int) string { return Paint(Slate.Mix(Muted, .35), strings.Repeat("─", n)) }
