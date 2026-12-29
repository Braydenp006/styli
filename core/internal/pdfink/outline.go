package pdfink

import (
	"math"
	"sort"
)

// Handwriting drawn as a filled outline (phase E4): many apps write a stroke
// of a fountain pen, a brush or a pressure pen as the shape of the ink, its
// left edge one way and its right edge back. The stroke is the line down the
// middle of that shape: find its two tips, walk both edges from one tip to the
// other, and take the points halfway across.
//
// Only an outline that really is one band of ink gets a middle: the two edges
// must stay about one width apart all the way, and the band must be long for
// its width. Letters of a font drawn as shapes, boxes, blobs and rings fail
// that, and stay on the page.

const (
	outlineMinPieces = 12   // a subpath of fewer lines and curves is a glyph or a shape, not a pen's outline
	outlineMaxWidth  = 12.0 // points: wider is no pen
	outlineMinLength = 3.0  // the middle line is at least this many widths long
)

// centerline is the middle of one closed outline (page space), its width in
// points, and whether the outline is a band of ink at all.
func centerline(outline []pt) ([]pt, float64, bool) {
	ring := resample(closeRing(outline), 0)
	n := len(ring)
	if n < 24 {
		return nil, 0, false
	}
	tips := tipCandidates(ring)
	best, bi, bj := math.Inf(1), -1, -1
	for a := 0; a < len(tips); a++ {
		for b := a + 1; b < len(tips); b++ {
			if c := pairCost(ring, tips[a], tips[b]); c < best {
				best, bi, bj = c, tips[a], tips[b]
			}
		}
	}
	if bi < 0 {
		return nil, 0, false
	}
	one, two := edges(ring, bi, bj)
	l1, l2 := length(one), length(two)
	if l1 == 0 || l2 == 0 || math.Abs(l1-l2) > 0.5*math.Max(l1, l2) {
		return nil, 0, false // the edges differ too much in length: not one band
	}
	m := int(math.Max(8, math.Min(400, (l1+l2)/2/0.75)))
	e1, e2 := resampleN(one, m), resampleN(two, m)
	mid := make([]pt, m)
	ds := make([]float64, m)
	for k := range mid {
		mid[k] = pt{(e1[k].x + e2[k].x) / 2, (e1[k].y + e2[k].y) / 2}
		ds[k] = math.Hypot(e1[k].x-e2[k].x, e1[k].y-e2[k].y)
	}
	// The width is what the middle of the band holds: its ends narrow to the tips.
	inner := append([]float64(nil), ds[m/10:m-m/10]...)
	sort.Float64s(inner)
	w := inner[len(inner)/2]
	if w <= 0.05 || w > outlineMaxWidth || inner[len(inner)-1] > 3*w+1 {
		return nil, 0, false // a hairline, too wide, or swelling to a blob somewhere
	}
	if a := area(ring); length(mid) > 0 {
		w = a / length(mid) // a band's area over its length is its width, steadier than the edges' distance on bends
	}
	if w <= 0.05 || length(mid) < outlineMinLength*w {
		return nil, 0, false
	}
	return mid, w, true
}

// closeRing is the outline without its closing point.
func closeRing(p []pt) []pt {
	if n := len(p); n > 1 && math.Abs(p[0].x-p[n-1].x) < 1e-6 && math.Abs(p[0].y-p[n-1].y) < 1e-6 {
		return p[:n-1]
	}
	return p
}

// resample spaces a closed ring's points evenly along it (0: about two
// points per point of length, between 48 and 480).
func resample(ring []pt, n int) []pt {
	if len(ring) < 3 {
		return nil
	}
	closed := append(append([]pt(nil), ring...), ring[0])
	if l := length(closed); math.IsNaN(l) || math.IsInf(l, 0) {
		return nil // numbers too big to measure
	}
	if n == 0 {
		n = int(math.Max(48, math.Min(480, length(closed)*2)))
	}
	out := resampleN(closed, n+1)
	return out[:n]
}

// resampleN is n points evenly spaced along an open line, its ends included.
func resampleN(line []pt, n int) []pt {
	total := length(line)
	out := make([]pt, 0, n)
	if total == 0 || n < 2 {
		for i := 0; i < n; i++ {
			out = append(out, line[0])
		}
		return out
	}
	step := total / float64(n-1)
	seg, done := 0, 0.0
	for k := 0; k < n; k++ {
		want := float64(k) * step
		for seg < len(line)-2 && done+dist(line[seg], line[seg+1]) < want {
			done += dist(line[seg], line[seg+1])
			seg++
		}
		d := dist(line[seg], line[seg+1])
		t := 0.0
		if d > 0 {
			t = math.Max(0, math.Min(1, (want-done)/d))
		}
		out = append(out, pt{line[seg].x + t*(line[seg+1].x-line[seg].x), line[seg].y + t*(line[seg+1].y-line[seg].y)})
	}
	return out
}

func dist(a, b pt) float64 { return math.Hypot(a.x-b.x, a.y-b.y) }

func length(line []pt) float64 {
	l := 0.0
	for i := 1; i < len(line); i++ {
		l += dist(line[i-1], line[i])
	}
	return l
}

// tipCandidates are the places where the outline turns most sharply (a
// stroke's ends turn round), at most ten, kept apart from each other.
func tipCandidates(ring []pt) []int {
	n := len(ring)
	k := max(2, n/40)
	turn := make([]float64, n)
	for i := range ring {
		a, b, c := ring[(i-k+n)%n], ring[i], ring[(i+k)%n]
		a1 := math.Atan2(b.y-a.y, b.x-a.x)
		a2 := math.Atan2(c.y-b.y, c.x-b.x)
		d := math.Abs(math.Remainder(a2-a1, 2*math.Pi))
		turn[i] = d
	}
	order := make([]int, n)
	for i := range order {
		order[i] = i
	}
	sort.Slice(order, func(a, b int) bool { return turn[order[a]] > turn[order[b]] })
	gap := max(2, n/20)
	var out []int
	for _, i := range order {
		near := false
		for _, j := range out {
			if d := abs(i - j); min(d, n-d) < gap {
				near = true
				break
			}
		}
		if !near {
			out = append(out, i)
			if len(out) == 10 {
				break
			}
		}
	}
	return out
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// edges are the two ways round the ring from tip i to tip j.
func edges(ring []pt, i, j int) ([]pt, []pt) {
	n := len(ring)
	var one, two []pt
	for k := i; ; k = (k + 1) % n {
		one = append(one, ring[k])
		if k == j {
			break
		}
	}
	for k := i; ; k = (k - 1 + n) % n {
		two = append(two, ring[k])
		if k == j {
			break
		}
	}
	return one, two
}

// pairCost is how far apart the two edges between tips i and j stay, on
// average (the narrowest band wins), made worse by edges of unlike length.
func pairCost(ring []pt, i, j int) float64 {
	one, two := edges(ring, i, j)
	l1, l2 := length(one), length(two)
	if l1 == 0 || l2 == 0 {
		return math.Inf(1)
	}
	e1, e2 := resampleN(one, 32), resampleN(two, 32)
	sum := 0.0
	for k := range e1 {
		sum += dist(e1[k], e2[k])
	}
	return sum / 32 * (1 + math.Abs(l1-l2)/math.Max(l1, l2))
}

// area is the area a closed ring encloses.
func area(ring []pt) float64 {
	a := 0.0
	for i := range ring {
		j := (i + 1) % len(ring)
		a += ring[i].x*ring[j].y - ring[j].x*ring[i].y
	}
	return math.Abs(a) / 2
}
