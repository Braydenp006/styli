package inkdraw

import "math"

// This is the pen's shape as the iPad draws it, in InkRibbon.swift: a filled ribbon whose width follows the pressure.

// pressureWidth is how wide the pen is at pressure p (0 to 1), using a gentle organic curve.
func pressureWidth(width, p float64) float64 {
	return width * (0.45 + 0.55*math.Pow(math.Max(0, math.Min(1, p)), 0.85))
}

// ribbonSmooth is the points without the sensor's shake, and their pressures. Points much closer together than the pen is
// wide say more about the shake than the hand, so they are thinned and then averaged with their neighbours. Far-apart points
// (a fast stroke) say what the hand did and hardly move, and no point moves more than a third of the pen's width, so small
// loops stay open.
func ribbonSmooth(pts []pt, press []float64, width float64) ([]pt, []float64) {
	if len(pts) <= 2 {
		return pts, press
	}
	width = math.Min(width, 60) // the shake is as small with a broad pen or a highlighter
	gap, reach := math.Max(width*0.2, 0.5), width*0.33
	d := func(a, b pt) float64 { return math.Hypot(b[0]-a[0], b[1]-a[1]) }
	kept, ps := []pt{pts[0]}, []float64{press[0]}
	for i := 1; i < len(pts)-1; i++ {
		if d(kept[len(kept)-1], pts[i]) >= gap {
			kept, ps = append(kept, pts[i]), append(ps, press[i])
		}
	}
	end := pts[len(pts)-1]
	if len(kept) > 1 && d(kept[len(kept)-1], end) < gap {
		kept, ps = kept[:len(kept)-1], ps[:len(ps)-1]
	}
	kept, ps = append(kept, end), append(ps, press[len(press)-1])
	if len(kept) <= 2 {
		return kept, ps
	}
	out, op := append([]pt(nil), kept...), append([]float64(nil), ps...)
	for range 4 {
		was, wp := append([]pt(nil), out...), append([]float64(nil), op...)
		for i := 1; i < len(was)-1; i++ {
			a, b, c, k := was[i-1], was[i], was[i+1], kept[i]
			near := math.Min(1, width*1.2/math.Max(d(b, a)+d(c, b), 0.01))
			pull := near * near / 4
			x, y := b[0]+(a[0]+c[0]-2*b[0])*pull, b[1]+(a[1]+c[1]-2*b[1])*pull
			if off := math.Hypot(x-k[0], y-k[1]); off > reach {
				x, y = k[0]+(x-k[0])*reach/off, k[1]+(y-k[1])*reach/off
			}
			out[i], op[i] = pt{x, y}, wp[i-1]*0.25+wp[i]*0.5+wp[i+1]*0.25
		}
	}
	return out, op
}

// ribbonOutlines is the closed shapes to fill together (non-zero winding, all turning the same way): the stroke's body, and
// a round join wherever it turns sharply.
func ribbonOutlines(pts []pt, press []float64, width float64) Path {
	if len(pts) == 0 {
		return nil
	}
	ps := make([]float64, len(pts))
	for i := range ps {
		ps[i] = 1 // a point without a pressure was pressed as hard as the pen goes
		if i < len(press) {
			ps[i] = press[i]
		}
	}
	pts, ps = ribbonSmooth(pts, ps, width)
	radius := func(p float64) float64 { return math.Max(0, pressureWidth(width, p)/2) }
	// The middle line: curves between the points' midpoints, cut finely enough that no straight piece can be seen.
	type sample struct{ x, y, r float64 }
	var line []sample
	add := func(x, y, r float64) {
		if n := len(line); n > 0 && math.Hypot(x-line[n-1].x, y-line[n-1].y) < 0.01 {
			return
		}
		line = append(line, sample{x, y, r})
	}
	add(pts[0][0], pts[0][1], radius(ps[0]))
	ax, ay, ap := pts[0][0], pts[0][1], ps[0]
	for i := 1; i < max(len(pts)-1, 1); i++ {
		c, n := pts[i], pts[i+1]
		bx, by, bp := (c[0]+n[0])/2, (c[1]+n[1])/2, (ps[i]+ps[i+1])/2
		ux, uy, vx, vy := c[0]-ax, c[1]-ay, bx-c[0], by-c[1]
		turn := math.Abs(math.Atan2(ux*vy-uy*vx, ux*vx+uy*vy))
		bow := math.Hypot(vx-ux, vy-uy) / 4 // how far the curve strays from a straight line, at the most
		steps := int(math.Min(32, math.Max(1, math.Ceil(math.Max(turn/0.2, math.Sqrt(bow/(0.01*math.Max(width, 1))))))))
		for s := 1; s <= steps; s++ {
			t := float64(s) / float64(steps)
			u := 1 - t
			add(u*u*ax+2*u*t*c[0]+t*t*bx, u*u*ay+2*u*t*c[1]+t*t*by, radius(u*ap+t*bp))
		}
		ax, ay, ap = bx, by, bp
	}
	if e := len(pts) - 1; e > 0 {
		add(pts[e][0], pts[e][1], radius(ps[e]))
	}
	// Part of a circle, clockwise (falling angles), as the body turns.
	arc := func(c sample, from, sweep float64) []pt {
		n := int(math.Max(4, math.Ceil(sweep/0.26)))
		q := make([]pt, 0, n+1)
		for j := 0; j <= n; j++ {
			a := from - sweep*float64(j)/float64(n)
			q = append(q, pt{c.x + math.Cos(a)*c.r, c.y + math.Sin(a)*c.r})
		}
		return q
	}
	n := len(line)
	if n < 2 {
		var p Path
		ring(&p, arc(line[0], 0, 2*math.Pi))
		return p
	}
	var left, right []pt
	var joins [][]pt
	before := 0.0
	for i := range n {
		s := line[i]
		next := before
		if i < n-1 {
			next = math.Atan2(line[i+1].y-s.y, line[i+1].x-s.x)
		}
		if i == 0 {
			before = next
		}
		bend := math.Remainder(next-before, 2*math.Pi)
		// Tighter than the pen is wide: the inner edge folds over itself there, so a whole disc covers the turn.
		room := math.Inf(1)
		if i > 0 && i < n-1 {
			room = math.Min(math.Hypot(s.x-line[i-1].x, s.y-line[i-1].y), math.Hypot(line[i+1].x-s.x, line[i+1].y-s.y))
		}
		if s.r*math.Abs(math.Sin(bend)) > room || math.Abs(bend) > 0.5 {
			joins = append(joins, arc(s, 0, 2*math.Pi))
		}
		// A sharp turn gets an edge for each side of it; a gentle one gets the direction between them.
		dirs := []float64{before + bend/2}
		if math.Abs(bend) > 0.5 {
			dirs = []float64{before, next}
		}
		for _, a := range dirs {
			left = append(left, pt{s.x - math.Sin(a)*s.r, s.y + math.Cos(a)*s.r})
			right = append(right, pt{s.x + math.Sin(a)*s.r, s.y - math.Cos(a)*s.r})
		}
		before = next
	}
	start := math.Atan2(line[1].y-line[0].y, line[1].x-line[0].x)
	body := append([]pt{}, left...)
	body = append(body, arc(line[n-1], before+math.Pi/2, math.Pi)...)
	for i := len(right) - 1; i >= 0; i-- {
		body = append(body, right[i])
	}
	body = append(body, arc(line[0], start-math.Pi/2, math.Pi)...)
	var p Path
	ring(&p, body)
	for _, j := range joins {
		ring(&p, j)
	}
	return p
}

// ring adds one closed ring of points to the path.
func ring(p *Path, q []pt) {
	if len(q) == 0 {
		return
	}
	p.Move(q[0][0], q[0][1])
	for _, v := range q[1:] {
		p.Line(v[0], v[1])
	}
	p.Close()
}
