package ui

import (
	"math"
	"strconv"
	"strings"
)

// The seven walls of the Ember mark, copied from the brand kit's
// ember-motion.svg (viewBox 0 0 1254 1254), wall 0 at the top, then
// clockwise. They are rasterised at run time so the terminal avatar is
// the real logo, not an approximation.
var wallPaths = [7]string{
	"M432 98 Q627 32 821 98 Q844 108 831 136 L765 280 Q756 301 735 301 H519 Q497 301 487 279 L422 137 Q408 108 432 98Z",
	"M878 161 Q893 135 919 151 Q1063 253 1140 426 Q1151 457 1121 467 L961 513 Q940 519 925 502 L802 336 Q790 320 801 299Z",
	"M970 549 L1138 514 Q1169 508 1173 539 Q1192 729 1094 900 Q1079 924 1056 911 L909 806 Q891 794 896 773 L945 574 Q951 554 970 549Z",
	"M847 834 Q867 823 884 838 L1023 950 Q1043 970 1026 991 Q888 1134 681 1174 Q650 1179 650 1152 L647 961 Q647 945 663 936Z",
	"M407 835 L592 936 Q609 945 609 964 L605 1151 Q602 1178 575 1174 Q368 1138 226 991 Q210 972 227 951 L366 838 Q387 823 407 835Z",
	"M116 514 L285 549 Q303 553 308 573 L357 773 Q362 794 344 807 L203 910 Q178 923 162 899 Q65 730 81 541 Q84 509 116 514Z",
	"M335 152 Q361 135 375 160 L453 299 Q464 319 452 337 L326 503 Q313 520 291 513 L131 467 Q101 458 113 426 Q194 255 335 152Z",
}

const viewBox = 1254.0

type pt struct{ x, y float64 }

type poly struct {
	p                      []pt
	minX, minY, maxX, maxY float64
}

func parsePath(d string) []pt {
	// tokenise: commands and numbers
	var toks []string
	cur := strings.Builder{}
	flush := func() {
		if cur.Len() > 0 {
			toks = append(toks, cur.String())
			cur.Reset()
		}
	}
	for _, r := range d {
		switch {
		case r == ' ' || r == ',':
			flush()
		case strings.ContainsRune("MLHVQZ", r):
			flush()
			toks = append(toks, string(r))
		default:
			cur.WriteRune(r)
		}
	}
	flush()
	var out []pt
	var p pt
	num := func(i int) float64 { v, _ := strconv.ParseFloat(toks[i], 64); return v }
	for i := 0; i < len(toks); {
		switch toks[i] {
		case "M", "L":
			p = pt{num(i + 1), num(i + 2)}
			out = append(out, p)
			i += 3
		case "H":
			p = pt{num(i + 1), p.y}
			out = append(out, p)
			i += 2
		case "V":
			p = pt{p.x, num(i + 1)}
			out = append(out, p)
			i += 2
		case "Q":
			c, e := pt{num(i + 1), num(i + 2)}, pt{num(i + 3), num(i + 4)}
			for s := 1; s <= 10; s++ {
				t := float64(s) / 10
				u := 1 - t
				out = append(out, pt{u*u*p.x + 2*u*t*c.x + t*t*e.x, u*u*p.y + 2*u*t*c.y + t*t*e.y})
			}
			p = e
			i += 5
		default: // Z
			i++
		}
	}
	return out
}

// shrink pulls a polygon toward its centroid so the gaps between walls
// stay visible at terminal resolution.
func shrink(in []pt, f float64) poly {
	var cx, cy float64
	for _, q := range in {
		cx += q.x
		cy += q.y
	}
	cx /= float64(len(in))
	cy /= float64(len(in))
	o := poly{minX: math.Inf(1), minY: math.Inf(1), maxX: math.Inf(-1), maxY: math.Inf(-1)}
	for _, q := range in {
		n := pt{cx + (q.x-cx)*f, cy + (q.y-cy)*f}
		o.p = append(o.p, n)
		o.minX, o.minY = math.Min(o.minX, n.x), math.Min(o.minY, n.y)
		o.maxX, o.maxY = math.Max(o.maxX, n.x), math.Max(o.maxY, n.y)
	}
	return o
}

func (pl *poly) contains(x, y float64) bool {
	if x < pl.minX || x > pl.maxX || y < pl.minY || y > pl.maxY {
		return false
	}
	in := false
	p := pl.p
	for i, j := 0, len(p)-1; i < len(p); j, i = i, i+1 {
		if (p[i].y > y) != (p[j].y > y) && x < (p[j].x-p[i].x)*(y-p[i].y)/(p[j].y-p[i].y)+p[i].x {
			in = !in
		}
	}
	return in
}

// Frame describes how the ring should look at one instant.
type Frame struct {
	Walls    [7]RGB
	Angle    float64 // radians, clockwise
	Scale    float64 // 1 = normal
	Prompt   RGB
	NoPrompt bool
}

// Ring renders the mark into a block of terminal lines using half-block
// characters (two "pixels" per cell, so cells come out square).
type Ring struct {
	Cols, Rows int
	polys      [7]poly
}

func NewRing(cols int) *Ring {
	if cols < 8 {
		cols = 8
	}
	r := &Ring{Cols: cols, Rows: (cols + 1) / 2}
	f := 0.80 + math.Min(float64(cols), 40)/40*0.12 // smaller rings get wider gaps
	for i, d := range wallPaths {
		r.polys[i] = shrink(parsePath(d), f)
	}
	return r
}

func (r *Ring) pixels(f Frame) [][]int {
	w, h := r.Cols, r.Rows*2
	scale := f.Scale
	if scale == 0 {
		scale = 1
	}
	sin, cos := math.Sin(-f.Angle), math.Cos(-f.Angle)
	const ss = 3
	need := ss * ss * 45 / 100
	pix := make([][]int, h)
	for y := 0; y < h; y++ {
		pix[y] = make([]int, w)
		for x := 0; x < w; x++ {
			var hits [7]int
			for sy := 0; sy < ss; sy++ {
				for sx := 0; sx < ss; sx++ {
					X := (float64(x)+(float64(sx)+.5)/ss)/float64(w)*viewBox - viewBox/2
					Y := (float64(y)+(float64(sy)+.5)/ss)/float64(h)*viewBox - viewBox/2
					X, Y = X/scale, Y/scale
					X, Y = X*cos-Y*sin+viewBox/2, X*sin+Y*cos+viewBox/2
					for i := range r.polys {
						if r.polys[i].contains(X, Y) {
							hits[i]++
							break
						}
					}
				}
			}
			best, bi := 0, -1
			for i, n := range hits {
				if n > best {
					best, bi = n, i
				}
			}
			if best < need {
				bi = -1
			}
			pix[y][x] = bi
		}
	}
	return pix
}

// Render returns Rows lines, each exactly Cols visible cells wide.
func (r *Ring) Render(f Frame) []string {
	pix := r.pixels(f)
	lines := make([]string, r.Rows)
	promptRow := r.Rows / 2
	pc := r.Cols/2 - 1
	for row := 0; row < r.Rows; row++ {
		var b strings.Builder
		for x := 0; x < r.Cols; x++ {
			if !f.NoPrompt && row == promptRow && r.Cols >= 12 && (x == pc || x == pc+1) {
				ch := ">"
				if x == pc+1 {
					ch = "_"
				}
				b.WriteString(FG(f.Prompt) + Bold(ch) + rst())
				continue
			}
			top, bot := pix[row*2][x], pix[row*2+1][x]
			switch {
			case top < 0 && bot < 0:
				b.WriteByte(' ')
			case top >= 0 && bot < 0:
				b.WriteString(FG(f.Walls[top]) + "▀" + rst())
			case top < 0 && bot >= 0:
				b.WriteString(FG(f.Walls[bot]) + "▄" + rst())
			case f.Walls[top] == f.Walls[bot]:
				b.WriteString(FG(f.Walls[top]) + "█" + rst())
			default:
				b.WriteString(FG(f.Walls[top]) + BG(f.Walls[bot]) + "▀" + rst())
			}
		}
		lines[row] = b.String()
	}
	return lines
}
