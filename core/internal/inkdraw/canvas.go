// Package inkdraw draws a notebook's pages as SVG (for the screen) and PDF (to export). A page is drawn once, onto a
// Canvas in page units (0.01 mm, y down); each output only writes down what it is told.
package inkdraw

import (
	"fmt"
	"math"
)

// Color is a colour with alpha. A zero Color (alpha 0) is none.
type Color struct{ R, G, B, A uint8 }

// ARGB is a colour as the format stores it: 0xAARRGGBB.
func ARGB(c uint32) Color { return Color{uint8(c >> 16), uint8(c >> 8), uint8(c), uint8(c >> 24)} }

func (c Color) None() bool { return c.A == 0 }

func (c Color) hex() string { return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B) }

func (c Color) opacity() float64 { return float64(c.A) / 255 }

// Seg is one step of a path: 'M' move, 'L' line, 'C' cubic curve, 'Z' close. P holds x, y pairs (C uses all three).
type Seg struct {
	Op byte
	P  [6]float64
}

type Path []Seg

func (p *Path) Move(x, y float64) { *p = append(*p, Seg{'M', [6]float64{x, y}}) }
func (p *Path) Line(x, y float64) { *p = append(*p, Seg{'L', [6]float64{x, y}}) }
func (p *Path) Cubic(a, b, c, d, e, f float64) {
	*p = append(*p, Seg{'C', [6]float64{a, b, c, d, e, f}})
}
func (p *Path) Close() { *p = append(*p, Seg{Op: 'Z'}) }

// Quad is a quadratic curve from the current point, as the cubic that draws the same line.
func (p *Path) Quad(cx, cy, x, y float64) {
	var x0, y0 float64
	for i := len(*p) - 1; i >= 0; i-- {
		s := (*p)[i]
		switch s.Op {
		case 'M', 'L':
			x0, y0 = s.P[0], s.P[1]
		case 'C':
			x0, y0 = s.P[4], s.P[5]
		default:
			continue
		}
		break
	}
	p.Cubic(x0+2*(cx-x0)/3, y0+2*(cy-y0)/3, x+2*(cx-x)/3, y+2*(cy-y)/3, x, y)
}

func (p *Path) Rect(x, y, w, h float64) {
	p.Move(x, y)
	p.Line(x+w, y)
	p.Line(x+w, y+h)
	p.Line(x, y+h)
	p.Close()
}

// RoundRect is a rectangle with corners of radius r (never more than half a side).
func (p *Path) RoundRect(x, y, w, h, r float64) {
	r = math.Max(0, math.Min(r, math.Min(w, h)/2))
	if r == 0 {
		p.Rect(x, y, w, h)
		return
	}
	k := r * 0.5522847498
	p.Move(x+r, y)
	p.Line(x+w-r, y)
	p.Cubic(x+w-r+k, y, x+w, y+r-k, x+w, y+r)
	p.Line(x+w, y+h-r)
	p.Cubic(x+w, y+h-r+k, x+w-r+k, y+h, x+w-r, y+h)
	p.Line(x+r, y+h)
	p.Cubic(x+r-k, y+h, x, y+h-r+k, x, y+h-r)
	p.Line(x, y+r)
	p.Cubic(x, y+r-k, x+r-k, y, x+r, y)
	p.Close()
}

func (p *Path) Ellipse(x, y, w, h float64) {
	rx, ry := w/2, h/2
	cx, cy := x+rx, y+ry
	kx, ky := rx*0.5522847498, ry*0.5522847498
	p.Move(cx+rx, cy)
	p.Cubic(cx+rx, cy+ky, cx+kx, cy+ry, cx, cy+ry)
	p.Cubic(cx-kx, cy+ry, cx-rx, cy+ky, cx-rx, cy)
	p.Cubic(cx-rx, cy-ky, cx-kx, cy-ry, cx, cy-ry)
	p.Cubic(cx+kx, cy-ry, cx+rx, cy-ky, cx+rx, cy)
	p.Close()
}

// Style is how a path is painted. Stroke or Fill with alpha 0 is not painted.
type Style struct {
	Fill, Stroke Color
	Width        float64
	Dash         []float64
	Round        bool   // round caps and joins; otherwise butt and miter
	EvenOdd      bool   // the fill rule
	Blend        string // "" or "darken"
}

// Matrix is x' = A*x + C*y + E, y' = B*x + D*y + F.
type Matrix struct{ A, B, C, D, E, F float64 }

func Translate(x, y float64) Matrix { return Matrix{1, 0, 0, 1, x, y} }

// Rotate turns clockwise on the page (y is down) by deg degrees about the origin.
func Rotate(deg float64) Matrix {
	s, c := math.Sincos(deg * math.Pi / 180)
	return Matrix{c, s, -s, c, 0, 0}
}

// Image is a picture's bytes, as the file was picked: JPEG or PNG.
type Image struct {
	Key  string // names the file, so a picture used twice is written once
	Data []byte
}

// Canvas is what a page is drawn on. Everything is in page units.
type Canvas interface {
	Save()
	Restore()
	Transform(m Matrix)
	Clip(x, y, w, h float64)
	Path(p Path, s Style)
	// Text draws one line with its baseline at y; align 0 starts at x, 1 is centred on x, 2 ends at x.
	Text(x, y float64, s string, size float64, c Color, bold bool, align int)
	// Image draws img so that the part of it from (cx, cy) with size (cw, ch), as fractions, fills the box (0, 0, w, h).
	// It reports false if the picture cannot be drawn.
	Image(img Image, w, h, cx, cy, cw, ch float64) bool
}

// Arc adds an elliptical arc about (cx, cy), from startDeg clockwise (on the page, y down) by sweepDeg, as Android's Path.arcTo:
// it begins with a move if move, else with a line from where the path is.
func (p *Path) Arc(cx, cy, rx, ry, startDeg, sweepDeg float64, move bool) {
	n := int(math.Ceil(math.Abs(sweepDeg) / 90))
	if n == 0 {
		n = 1
	}
	step := sweepDeg / float64(n) * math.Pi / 180
	a := startDeg * math.Pi / 180
	sx, sy := cx+rx*math.Cos(a), cy+ry*math.Sin(a)
	if move {
		p.Move(sx, sy)
	} else {
		p.Line(sx, sy)
	}
	k := 4.0 / 3 * math.Tan(step/4)
	for range n {
		b := a + step
		c1x, c1y := cx+rx*(math.Cos(a)-k*math.Sin(a)), cy+ry*(math.Sin(a)+k*math.Cos(a))
		c2x, c2y := cx+rx*(math.Cos(b)+k*math.Sin(b)), cy+ry*(math.Sin(b)-k*math.Cos(b))
		p.Cubic(c1x, c1y, c2x, c2y, cx+rx*math.Cos(b), cy+ry*math.Sin(b))
		a = b
	}
}
