package inkdraw

import "math"

// Where a connector goes between its two ends: a port of the tablet's Routes and Shape geometry (Connector.kt, Shape.kt),
// so a line leaves a shape and bends where it does there.

type pt [2]float64

func hyp(a, b pt) float64 { return math.Hypot(b[0]-a[0], b[1]-a[1]) }

func unit(from, to pt) pt {
	d := hyp(from, to)
	if d == 0 {
		return pt{1, 0}
	}
	return pt{(to[0] - from[0]) / d, (to[1] - from[1]) / d}
}

// axis is the nearest of right, left, down and up.
func axis(d pt) pt {
	if math.Abs(d[0]) >= math.Abs(d[1]) {
		if d[0] >= 0 {
			return pt{1, 0}
		}
		return pt{-1, 0}
	}
	if d[1] >= 0 {
		return pt{0, 1}
	}
	return pt{0, -1}
}

const (
	stub       = 300.0
	curveSteps = 48
	legSteps   = 24
)

// route is the line from a to b as a polyline. da and db are the directions it leaves each shape in (nil: towards the other end).
func route(kind int32, a pt, da *pt, b pt, db *pt, bend float64, via []pt) []pt {
	switch {
	case len(via) > 0:
		q := append(append([]pt{a}, via...), b)
		switch kind {
		case 2:
			return curveVia(q, da, db)
		case 1:
			return elbowVia(q, da, db)
		}
		return q
	case kind == 2:
		return curve(a, da, b, db, bend)
	case kind == 1:
		return elbow(a, da, b, db, bend)
	}
	return []pt{a, b}
}

func orUnit(d *pt, from, to pt) pt {
	if d != nil {
		return *d
	}
	return unit(from, to)
}

func curveVia(q []pt, da, db *pt) []pt {
	n := len(q)
	ua, ub := orUnit(da, q[0], q[1]), orUnit(db, q[n-1], q[n-2])
	m := make([]pt, n)
	d0, d1 := hyp(q[0], q[1]), hyp(q[n-2], q[n-1])
	m[0] = pt{ua[0] * 1.2 * d0, ua[1] * 1.2 * d0}
	for i := 1; i < n-1; i++ {
		m[i] = pt{0.5 * (q[i+1][0] - q[i-1][0]), 0.5 * (q[i+1][1] - q[i-1][1])}
	}
	m[n-1] = pt{-ub[0] * 1.2 * d1, -ub[1] * 1.2 * d1}
	out := []pt{q[0]}
	for i := 0; i < n-1; i++ {
		for s := 1; s <= legSteps; s++ {
			t := float64(s) / legSteps
			t2, t3 := t*t, t*t*t
			h00, h10, h01, h11 := 2*t3-3*t2+1, t3-2*t2+t, -2*t3+3*t2, t3-t2
			out = append(out, pt{h00*q[i][0] + h10*m[i][0] + h01*q[i+1][0] + h11*m[i+1][0], h00*q[i][1] + h10*m[i][1] + h01*q[i+1][1] + h11*m[i+1][1]})
		}
	}
	return out
}

func stubOf(from, to pt) float64 { return math.Min(stub, math.Max(hyp(from, to)*0.25, 100)) }

func elbowVia(q []pt, da, db *pt) []pt {
	a, b := q[0], q[len(q)-1]
	qa := axis(orUnit(da, a, q[1]))
	alongX := qa[0] != 0
	s0 := stubOf(a, q[1])
	cur := pt{a[0] + qa[0]*s0, a[1] + qa[1]*s0}
	pts := []pt{a, cur}
	for i := 1; i < len(q)-1; i++ {
		v := q[i]
		if alongX {
			pts = append(pts, pt{v[0], cur[1]})
		} else {
			pts = append(pts, pt{cur[0], v[1]})
		}
		pts = append(pts, v)
		cur = v
	}
	qb := axis(orUnit(db, b, cur))
	s1 := stubOf(cur, b)
	b1 := pt{b[0] + qb[0]*s1, b[1] + qb[1]*s1}
	switch {
	case (qb[0] != 0) != alongX:
		if alongX {
			pts = append(pts, pt{b1[0], cur[1]})
		} else {
			pts = append(pts, pt{cur[0], b1[1]})
		}
	case alongX:
		xm := (cur[0] + b1[0]) / 2
		pts = append(pts, pt{xm, cur[1]}, pt{xm, b1[1]})
	default:
		ym := (cur[1] + b1[1]) / 2
		pts = append(pts, pt{cur[0], ym}, pt{b1[0], ym})
	}
	return tidy(append(pts, b1, b))
}

func curve(a pt, da *pt, b pt, db *pt, bend float64) []pt {
	dist := hyp(a, b)
	if dist == 0 {
		return []pt{a, b}
	}
	ua, ub := orUnit(da, a, b), orUnit(db, b, a)
	k := dist * 0.4
	px, py := -(b[1]-a[1])/dist, (b[0]-a[0])/dist
	h := bend * 4 / 3
	c1 := pt{a[0] + ua[0]*k + px*h, a[1] + ua[1]*k + py*h}
	c2 := pt{b[0] + ub[0]*k + px*h, b[1] + ub[1]*k + py*h}
	out := make([]pt, 0, curveSteps+1)
	for i := 0; i <= curveSteps; i++ {
		t := float64(i) / curveSteps
		u := 1 - t
		w0, w1, w2, w3 := u*u*u, 3*u*u*t, 3*u*t*t, t*t*t
		out = append(out, pt{w0*a[0] + w1*c1[0] + w2*c2[0] + w3*b[0], w0*a[1] + w1*c1[1] + w2*c2[1] + w3*b[1]})
	}
	return out
}

func elbow(a pt, da *pt, b pt, db *pt, bend float64) []pt {
	qa, qb := axis(orUnit(da, a, b)), axis(orUnit(db, b, a))
	st := math.Min(stub, math.Max(hyp(a, b)*0.25, 100))
	a1 := pt{a[0] + qa[0]*st, a[1] + qa[1]*st}
	b1 := pt{b[0] + qb[0]*st, b[1] + qb[1]*st}
	aH, bH := qa[0] != 0, qb[0] != 0
	pts := []pt{a, a1}
	switch {
	case aH && bH:
		base := (a1[0] + b1[0]) / 2
		if qa[0] == qb[0] {
			if qa[0] > 0 {
				base = math.Max(a1[0], b1[0])
			} else {
				base = math.Min(a1[0], b1[0])
			}
		}
		x := base + bend
		pts = append(pts, pt{x, a1[1]}, pt{x, b1[1]})
	case !aH && !bH:
		base := (a1[1] + b1[1]) / 2
		if qa[1] == qb[1] {
			if qa[1] > 0 {
				base = math.Max(a1[1], b1[1])
			} else {
				base = math.Min(a1[1], b1[1])
			}
		}
		y := base + bend
		pts = append(pts, pt{a1[0], y}, pt{b1[0], y})
	default: // one turn
		if aH {
			pts = append(pts, pt{b1[0], a1[1]})
		} else {
			pts = append(pts, pt{a1[0], b1[1]})
		}
	}
	return tidy(append(pts, b1, b))
}

// tidy is p without repeated points or points in the middle of a straight run.
func tidy(p []pt) []pt {
	var out []pt
	for _, q := range p {
		if len(out) == 0 || hyp(q, out[len(out)-1]) > 0.5 {
			out = append(out, q)
		}
	}
	for i := 1; i < len(out)-1; {
		a, b, c := out[i-1], out[i], out[i+1]
		if math.Abs((b[0]-a[0])*(c[1]-b[1])-(b[1]-a[1])*(c[0]-b[0])) < 1 {
			out = append(out[:i], out[i+1:]...)
		} else {
			i++
		}
	}
	return out
}

// shape is a shape's geometry, enough to find where a connector meets it.
type shape struct {
	kind    int32 // 0 rect, 1 ellipse, 2 polygon
	x, y    float64
	w, h    float64
	angle   float64 // radians, clockwise
	corners []pt    // a polygon's corners, as fractions of the box
}

func (s *shape) toPage(lx, ly float64) pt {
	sn, c := math.Sincos(s.angle)
	return pt{s.x + lx*c - ly*sn, s.y + lx*sn + ly*c}
}

func (s *shape) toLocal(px, py float64) (float64, float64) {
	sn, c := math.Sincos(s.angle)
	dx, dy := px-s.x, py-s.y
	return dx*c + dy*sn, -dx*sn + dy*c
}

func (s *shape) local() []pt {
	out := make([]pt, len(s.corners))
	for i, v := range s.corners {
		out[i] = pt{v[0] * s.w, v[1] * s.h}
	}
	return out
}

func (s *shape) center() pt { return s.toPage(s.w/2, s.h/2) }

func (s *shape) spot(fx, fy float64) pt { return s.toPage(fx*s.w, fy*s.h) }

func inside(ring []pt, x, y float64) bool {
	in := false
	for i, j := 0, len(ring)-1; i < len(ring); j, i = i, i+1 {
		if (ring[i][1] > y) != (ring[j][1] > y) && x < (ring[j][0]-ring[i][0])*(y-ring[i][1])/(ring[j][1]-ring[i][1])+ring[i][0] {
			in = !in
		}
	}
	return in
}

func (s *shape) outlineToward(tx, ty float64) pt {
	cp := s.center()
	lx, ly := s.toLocal(tx, ty)
	hw, hh := s.w/2, s.h/2
	dx, dy := lx-hw, ly-hh
	if dx == 0 && dy == 0 {
		return cp
	}
	var t float64
	switch s.kind {
	case 0:
		t = 1 / math.Max(math.Abs(dx)/hw, math.Abs(dy)/hh)
	case 1:
		t = 1 / math.Sqrt((dx/hw)*(dx/hw)+(dy/hh)*(dy/hh))
	default:
		best, ok := 0.0, false
		pts := s.local()
		for i := range pts {
			a, b := pts[i], pts[(i+1)%len(pts)]
			ex, ey := b[0]-a[0], b[1]-a[1]
			den := dx*ey - dy*ex
			if den == 0 {
				continue
			}
			tt := ((a[0]-hw)*ey - (a[1]-hh)*ex) / den
			u := ((a[0]-hw)*dy - (a[1]-hh)*dx) / den
			if tt > 0 && u >= 0 && u <= 1 && (!ok || tt > best) {
				best, ok = tt, true
			}
		}
		if !ok {
			return cp
		}
		t = best
	}
	return s.toPage(hw+dx*t, hh+dy*t)
}

func (s *shape) nearestLocal(lx, ly float64) pt {
	w, h := s.w, s.h
	switch s.kind {
	case 0:
		cx, cy := math.Min(math.Max(lx, 0), w), math.Min(math.Max(ly, 0), h)
		if cx != lx || cy != ly {
			return pt{cx, cy}
		}
		d := [4]float64{lx, w - lx, ly, h - ly}
		i := 0
		for j := range d {
			if d[j] < d[i] {
				i = j
			}
		}
		return [4]pt{{0, ly}, {w, ly}, {lx, 0}, {lx, h}}[i]
	case 1:
		dx, dy := lx-w/2, ly-h/2
		k := math.Sqrt((dx/(w/2))*(dx/(w/2)) + (dy/(h/2))*(dy/(h/2)))
		if k == 0 {
			return pt{w / 2, 0}
		}
		return pt{w/2 + dx/k, h/2 + dy/k}
	}
	pts := s.local()
	if len(pts) == 0 {
		return pt{w / 2, h / 2}
	}
	best, bd := pts[0], math.MaxFloat64
	for i := range pts {
		a, b := pts[i], pts[(i+1)%len(pts)]
		dx, dy := b[0]-a[0], b[1]-a[1]
		l2 := dx*dx + dy*dy
		t := 0.0
		if l2 != 0 {
			t = math.Min(math.Max(((lx-a[0])*dx+(ly-a[1])*dy)/l2, 0), 1)
		}
		qx, qy := a[0]+t*dx, a[1]+t*dy
		if d := (qx-lx)*(qx-lx) + (qy-ly)*(qy-ly); d < bd {
			bd, best = d, pt{qx, qy}
		}
	}
	return best
}

func (s *shape) outwardAt(px, py float64) pt {
	l0x, l0y := s.toLocal(px, py)
	n := s.nearestLocal(l0x, l0y)
	lx, ly := n[0], n[1]
	w, h := s.w, s.h
	var nx, ny float64
	switch s.kind {
	case 0:
		d := [4]float64{lx, w - lx, ly, h - ly}
		i := 0
		for j := range d {
			if math.Abs(d[j]) < math.Abs(d[i]) {
				i = j
			}
		}
		nx, ny = [4][2]float64{{-1, 0}, {1, 0}, {0, -1}, {0, 1}}[i][0], [4][2]float64{{-1, 0}, {1, 0}, {0, -1}, {0, 1}}[i][1]
	case 1:
		nx, ny = (lx-w/2)/((w/2)*(w/2)), (ly-h/2)/((h/2)*(h/2))
	default:
		pts := s.local()
		nx, ny = 0, -1
		bd := math.MaxFloat64
		for i := range pts {
			a, b := pts[i], pts[(i+1)%len(pts)]
			dx, dy := b[0]-a[0], b[1]-a[1]
			l2 := dx*dx + dy*dy
			if l2 == 0 {
				continue
			}
			t := math.Min(math.Max(((lx-a[0])*dx+(ly-a[1])*dy)/l2, 0), 1)
			d := (a[0]+t*dx-lx)*(a[0]+t*dx-lx) + (a[1]+t*dy-ly)*(a[1]+t*dy-ly)
			if d >= bd {
				continue
			}
			bd = d
			l := math.Sqrt(l2)
			ex, ey := dy/l, -dx/l
			if inside(pts, lx+ex*2, ly+ey*2) {
				ex, ey = -ex, -ey
			}
			nx, ny = ex, ey
		}
	}
	l := math.Hypot(nx, ny)
	if l == 0 {
		return pt{0, -1}
	}
	nx, ny = nx/l, ny/l
	sn, c := math.Sincos(s.angle)
	return pt{nx*c - ny*sn, nx*sn + ny*c}
}

// anchorPoint is where a connector end with anchor 1 to 4 (top, right, bottom, left) sits; ok is false for any other.
func (s *shape) anchorPoint(anchor uint32) (pt, bool) {
	var m pt
	switch anchor {
	case 1:
		m = s.toPage(s.w/2, 0)
	case 2:
		m = s.toPage(s.w, s.h/2)
	case 3:
		m = s.toPage(s.w/2, s.h)
	case 4:
		m = s.toPage(0, s.h/2)
	default:
		return pt{}, false
	}
	return s.outlineToward(m[0], m[1]), true
}

// end is one end of a connector: its shape (nil if free), the anchor, and the point it was written at.
type end struct {
	s      *shape
	anchor uint32
	x, y   float64
	fx, fy float64
}

// ends are where the two ends are on the page, and the directions they leave their shapes in.
func ends(a, b end) (pa, pb pt, da, db *pt) {
	fixed := func(e end) (pt, bool) {
		switch {
		case e.s == nil:
			return pt{e.x, e.y}, true
		case e.anchor == 5:
			return e.s.spot(e.fx, e.fy), true
		}
		return e.s.anchorPoint(e.anchor)
	}
	fa, oka := fixed(a)
	fb, okb := fixed(b)
	aimA, aimB := fa, fb
	if !oka {
		aimA = a.s.center()
	}
	if !okb {
		aimB = b.s.center()
	}
	pa, pb = fa, fb
	if !oka {
		pa = a.s.outlineToward(aimB[0], aimB[1])
	}
	if !okb {
		pb = b.s.outlineToward(aimA[0], aimA[1])
	}
	if a.s != nil {
		d := a.s.outwardAt(pa[0], pa[1])
		da = &d
	}
	if b.s != nil {
		d := b.s.outwardAt(pb[0], pb[1])
		db = &d
	}
	return
}
