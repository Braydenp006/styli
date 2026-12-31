package inkdraw

import (
	"math"

	"styli/core/internal/ink/inkpb"
)

// The paper behind the ink, as Paper.kt draws it. Sizes are in page units.

const (
	linedTop = 1600.0 // space above the first line of a lined page
	hair     = 15.0   // a ruled line (a pixel on the tablet)
	dotSize  = 35.0
)

func step(t inkpb.Template) float64 {
	switch t {
	case inkpb.Template_TEMPLATE_LINED_NARROW:
		return 600
	case inkpb.Template_TEMPLATE_LINED:
		return 800
	case inkpb.Template_TEMPLATE_LINED_WIDE:
		return 1000
	case inkpb.Template_TEMPLATE_GRID, inkpb.Template_TEMPLATE_DOTS_SMALL:
		return 500
	case inkpb.Template_TEMPLATE_GRID_MEDIUM, inkpb.Template_TEMPLATE_DOTS, inkpb.Template_TEMPLATE_ISO_DOTS:
		return 700
	case inkpb.Template_TEMPLATE_GRID_LARGE:
		return 1000
	}
	return 0
}

func rule(dark bool) Color {
	if dark {
		return ARGB(0xFF2B3850)
	}
	return ARGB(0xFFC3D3EA)
}

func gridColor(dark bool) Color {
	if dark {
		return ARGB(0xFF3A3A3A)
	}
	return ARGB(0xFFD5D5D5)
}

func dotColor(dark bool) Color {
	if dark {
		return ARGB(0xFF5A5A5A)
	}
	return ARGB(0xFFB0B0B0)
}

// maxLines is the most lines of paper one direction gets. A page's size comes
// from its log, and a few damaged bytes could ask for billions.
const maxLines = 20000

// lines are the multiples of step (counted from offset) from from to to.
func lines(from, to, step, offset float64) []float64 {
	if step <= 0 || to < from || !((to-from)/step <= maxLines) || math.Abs(from) > 1e12 { // so far out, i++ no longer changes i
		return nil
	}
	var out []float64
	for i := math.Ceil((from - offset) / step); offset+i*step <= to; i++ {
		out = append(out, offset+i*step)
	}
	return out
}

// drawPaper draws the template of a pageW by pageH page (the whole canvas if infinite) for the part from (vl, vt) to (vr, vb).
func drawPaper(c Canvas, t inkpb.Template, pageW, pageH float64, infinite bool, vl, vt, vr, vb float64, dark bool) {
	if t == inkpb.Template_TEMPLATE_BLANK {
		return
	}
	top, bottom, left, right := vt, vb, vl, vr
	if !infinite {
		top, bottom, left, right = math.Max(vt, 0), math.Min(vb, pageH), math.Max(vl, 0), math.Min(vr, pageW)
	}
	var p Path
	h := func(y, x0, x1 float64) { p.Move(x0, y); p.Line(x1, y) }
	v := func(x, y0, y1 float64) { p.Move(x, y0); p.Line(x, y1) }
	stroke := func(col Color) { c.Path(p, Style{Stroke: col, Width: hair}); p = nil }
	dots := func(pts []pt) {
		for _, q := range pts {
			p.Move(q[0], q[1])
			p.Line(q[0]+0.01, q[1])
		}
		c.Path(p, Style{Stroke: dotColor(dark), Width: dotSize, Round: true})
		p = nil
	}
	st := step(t)
	switch t {
	case inkpb.Template_TEMPLATE_LINED, inkpb.Template_TEMPLATE_LINED_NARROW, inkpb.Template_TEMPLATE_LINED_WIDE:
		first := math.Inf(-1)
		if !infinite {
			first = linedTop
		}
		for _, y := range lines(math.Max(top, first), bottom, st, linedTop) {
			h(y, left, right)
		}
		stroke(rule(dark))
	case inkpb.Template_TEMPLATE_GRID, inkpb.Template_TEMPLATE_GRID_MEDIUM, inkpb.Template_TEMPLATE_GRID_LARGE:
		for _, y := range lines(top, bottom, st, 0) {
			h(y, left, right)
		}
		for _, x := range lines(left, right, st, 0) {
			v(x, top, bottom)
		}
		stroke(gridColor(dark))
	case inkpb.Template_TEMPLATE_DOTS, inkpb.Template_TEMPLATE_DOTS_SMALL:
		ys, xs := lines(top, bottom, st, 0), lines(left, right, st, 0)
		if len(ys)*len(xs) > 20000 {
			break
		}
		var pts []pt
		for _, y := range ys {
			for _, x := range xs {
				pts = append(pts, pt{x, y})
			}
		}
		dots(pts)
	case inkpb.Template_TEMPLATE_ISO_DOTS:
		rowH := st * 0.8660254
		if !((bottom-top)/rowH*((right-left)/st) <= 40000) || math.Abs(top) > 1e12 { // the exact count is checked below
			break
		}
		var pts []pt
		for r := math.Ceil(top / rowH); r <= math.Floor(bottom/rowH); r++ {
			for _, x := range lines(left-st, right, st, 0) {
				px := x
				if int64(r)%2 != 0 {
					px += st / 2
				}
				if px >= left && px <= right {
					pts = append(pts, pt{px, r * rowH})
				}
			}
		}
		if len(pts) <= 20000 {
			dots(pts)
		}
	case inkpb.Template_TEMPLATE_CORNELL:
		if infinite {
			return
		}
		headY, summaryY, cueX := 2500.0, pageH-5000, pageW*0.3
		h(headY, left, right)
		h(summaryY, left, right)
		v(cueX, headY, summaryY)
		for _, y := range lines(math.Max(top, headY), math.Min(bottom, summaryY), 800, 2500) {
			if y != headY {
				h(y, cueX, right)
			}
		}
		stroke(rule(dark))
	case inkpb.Template_TEMPLATE_MUSIC:
		gap, pitch := 180.0, 1700.0
		x0, x1 := left, right
		if !infinite {
			x0, x1 = math.Max(left, 1200), math.Min(right, pageW-1200)
		}
		if !((bottom-top)/pitch <= maxLines/5) || math.Abs(top) > 1e12 { // as lines: five to a stave
			return
		}
		for s := math.Floor((top - 4*gap) / pitch); s <= math.Ceil(bottom/pitch); s++ {
			y0 := 2000 + s*pitch
			if !infinite && (y0 < 1000 || y0+4*gap > pageH-1000) {
				continue
			}
			for k := 0.0; k <= 4; k++ {
				h(y0+k*gap, x0, x1)
			}
		}
		stroke(gridColor(dark))
	case inkpb.Template_TEMPLATE_TODO:
		first := math.Inf(-1)
		if !infinite {
			first = linedTop
		}
		box := 350.0
		for _, y := range lines(math.Max(top, first), bottom, 900, linedTop) {
			h(y, math.Max(left, 1500), right)
			by := y - box - 120
			p.Rect(800, by, box, box)
		}
		stroke(rule(dark))
	}
}
