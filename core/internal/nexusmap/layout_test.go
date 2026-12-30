package nexusmap

import (
	"math"
	"testing"
)

// ringEdges is a closed loop of score-1 edges over size nodes starting at offset.
func ringEdges(size, offset int) []Edge {
	es := make([]Edge, 0, size)
	for i := 0; i < size; i++ {
		es = append(es, Edge{A: offset + i, B: offset + (i+1)%size, Score: 1})
	}
	return es
}

func sameNodes(a, b []Node) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestStepLayoutSmallAndStill(t *testing.T) {
	StepLayout(&State{}, 1.0/60) // no nodes: no panic, nothing to move

	// A lone fixed node cannot move at all, whatever the forces.
	pinned := &State{Nodes: []Node{{X: 30, Y: -20, Fixed: true}}, Heat: 1}
	StepLayout(pinned, 1.0/60)
	if pinned.Nodes[0].X != 30 || pinned.Nodes[0].Y != -20 || pinned.Nodes[0].VX != 0 || pinned.Nodes[0].VY != 0 {
		t.Fatalf("a lone fixed node moved: %+v", pinned.Nodes[0])
	}

	// A free lone node has nothing to push it: only the weak centre pull
	// (0.4 per unit of x) nudges it, a fraction of a pixel a step.
	one := InitLayout(1, nil, 1, nil)
	before := one.Nodes[0]
	StepLayout(one, 1.0/60)
	if d := math.Hypot(one.Nodes[0].X-before.X, one.Nodes[0].Y-before.Y); d > 0.01 {
		t.Fatalf("a lone free node jumped %v in one step: %+v -> %+v", d, before, one.Nodes[0])
	}

	edges := ringEdges(6, 0)
	s := InitLayout(6, edges, 2, nil)
	start := append([]Node(nil), s.Nodes...)
	StepLayout(s, 0)
	StepLayout(s, -1)
	if !sameNodes(s.Nodes, start) {
		t.Fatal("dt <= 0 moved the nodes")
	}
}

func TestStepLayoutCapsDT(t *testing.T) {
	edges := ringEdges(8, 0)
	capped := InitLayout(8, edges, 3, nil)
	huge := InitLayout(8, edges, 3, nil)
	StepLayout(capped, 0.05)
	StepLayout(huge, 5)
	if !sameNodes(capped.Nodes, huge.Nodes) {
		t.Fatal("dt was not capped at 0.05")
	}
}

func TestStepLayoutDeterministic(t *testing.T) {
	edges := append(ringEdges(12, 0), ringEdges(12, 12)...)
	edges = append(edges, Edge{A: 0, B: 12, Score: 0.5})
	a := InitLayout(24, edges, 9, nil)
	b := InitLayout(24, edges, 9, nil)
	for k := 0; k < 300; k++ {
		StepLayout(a, 1.0/60)
		StepLayout(b, 1.0/60)
	}
	if !sameNodes(a.Nodes, b.Nodes) {
		t.Fatal("the same input twice gave different positions")
	}
}

func TestStepLayoutFixedNodeStays(t *testing.T) {
	edges := ringEdges(10, 0)
	s := InitLayout(10, edges, 4, nil)
	s.Nodes[0].Fixed = true
	pinned := s.Nodes[0]
	for k := 0; k < 120; k++ {
		StepLayout(s, 1.0/60)
	}
	if s.Nodes[0].X != pinned.X || s.Nodes[0].Y != pinned.Y {
		t.Fatalf("a fixed node moved: %+v -> %+v", pinned, s.Nodes[0])
	}
	if s.Nodes[0].VX != 0 || s.Nodes[0].VY != 0 {
		t.Fatalf("a fixed node kept velocity: %+v", s.Nodes[0])
	}
	moved := false
	for _, nd := range s.Nodes[1:] {
		if nd.X != pinned.X || nd.Y != pinned.Y {
			moved = true
		}
	}
	if !moved {
		t.Fatal("the free nodes did not move")
	}
}

// twoRingState is 2*per nodes in two rings of per, with no edge between them.
func twoRingState(per int, seed uint32, topics []int) *State {
	edges := append(ringEdges(per, 0), ringEdges(per, per)...)
	return InitLayout(2*per, edges, seed, topics)
}

func TestSettleTwoRings(t *testing.T) {
	const per = 20
	s := twoRingState(per, 11, nil)
	total := SettleSteps(2 * per)
	SettleSome(s, 0, total, total)

	for _, nd := range s.Nodes {
		for _, v := range []float64{nd.X, nd.Y, nd.VX, nd.VY} {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				t.Fatalf("settled to a non-finite value: %+v", nd)
			}
		}
	}
	if s.Heat != 1 {
		t.Fatalf("heat after a full settle is %v, want 1", s.Heat)
	}

	// The cooled settle freezes after SettleSteps(n), long before two rings
	// that start interleaved in one spiral have drifted apart, so the ring
	// separation the layout is for needs free steps.
	for k := 0; k < 1200; k++ {
		StepLayout(s, 1.0/60)
	}
	linked, cross := ringDistances(s, per)
	if !(linked < cross) {
		t.Fatalf("linked neighbours are not closer: linked %v, cross %v", linked, cross)
	}
}

// ringDistances is the mean distance over the edges and over the pairs from
// different rings, for two rings of per nodes.
func ringDistances(s *State, per int) (linked, cross float64) {
	var linkedN, crossN int
	for i := 0; i < 2*per; i++ {
		for j := i + 1; j < 2*per; j++ {
			if (i < per) == (j < per) {
				continue
			}
			cross += math.Hypot(s.Nodes[i].X-s.Nodes[j].X, s.Nodes[i].Y-s.Nodes[j].Y)
			crossN++
		}
	}
	for _, e := range s.Edges {
		linked += math.Hypot(s.Nodes[e.A].X-s.Nodes[e.B].X, s.Nodes[e.A].Y-s.Nodes[e.B].Y)
		linkedN++
	}
	return linked / float64(linkedN), cross / float64(crossN)
}

func TestSettleTwoTopics(t *testing.T) {
	const per = 20
	topics := make([]int, 2*per)
	for i := range topics {
		if i >= per {
			topics[i] = 1
		}
	}
	s := twoRingState(per, 11, topics)
	total := SettleSteps(2 * per)
	SettleSome(s, 0, total, total)

	centroid := func(k int) (float64, float64) {
		var sx, sy float64
		var n int
		for i, tp := range topics {
			if tp != k {
				continue
			}
			sx += s.Nodes[i].X
			sy += s.Nodes[i].Y
			n++
		}
		return sx / float64(n), sy / float64(n)
	}
	c0x, c0y := centroid(0)
	c1x, c1y := centroid(1)
	for i, nd := range s.Nodes {
		ownX, ownY, otherX, otherY := c1x, c1y, c0x, c0y
		if topics[i] == 0 {
			ownX, ownY, otherX, otherY = c0x, c0y, c1x, c1y
		}
		own := math.Hypot(nd.X-ownX, nd.Y-ownY)
		other := math.Hypot(nd.X-otherX, nd.Y-otherY)
		if !(own < other) {
			t.Fatalf("node %d sits nearer the other topic: own %v, other %v", i, own, other)
		}
	}
}

func TestStepLayoutGridPathStaysFinite(t *testing.T) {
	rand := Mulberry32(3)
	const n = 700
	nodes := make([]Node, n)
	for i := range nodes {
		nodes[i] = Node{X: (rand() - 0.5) * 4000, Y: (rand() - 0.5) * 4000}
	}
	s := &State{Nodes: nodes, Heat: 1}
	StepLayout(s, 1.0/60)
	for _, nd := range s.Nodes {
		if math.IsNaN(nd.X) || math.IsInf(nd.X, 0) || math.IsNaN(nd.Y) || math.IsInf(nd.Y, 0) {
			t.Fatalf("grid step left a non-finite position: %+v", nd)
		}
		if math.IsNaN(nd.VX) || math.IsInf(nd.VX, 0) || math.IsNaN(nd.VY) || math.IsInf(nd.VY, 0) {
			t.Fatalf("grid step left a non-finite velocity: %+v", nd)
		}
	}
}

func TestRepelQuadMatchesExact(t *testing.T) {
	rand := Mulberry32(5)
	const n = 50
	nodes := make([]Node, n)
	for i := range nodes {
		nodes[i] = Node{X: (rand() - 0.5) * 1000, Y: (rand() - 0.5) * 1000}
	}
	const strength = 800.0

	ex := make([]float64, n)
	ey := make([]float64, n)
	RepelExact(nodes, strength, ex, ey)

	qx := make([]float64, n)
	qy := make([]float64, n)
	RepelQuad(nodes, strength, 0, qx, qy)
	for i := 0; i < n; i++ {
		if math.Abs(qx[i]-ex[i]) > 1e-9 || math.Abs(qy[i]-ey[i]) > 1e-9 {
			t.Fatalf("theta 0 differs at node %d: %v/%v vs %v/%v", i, qx[i], qy[i], ex[i], ey[i])
		}
	}

	approx := make([]float64, n)
	approxY := make([]float64, n)
	RepelQuad(nodes, strength, 0.8, approx, approxY)
	var exactSize, approxSize float64
	for i := 0; i < n; i++ {
		exactSize += math.Hypot(ex[i], ey[i])
		approxSize += math.Hypot(approx[i], approxY[i])
	}
	if math.Abs(approxSize-exactSize)/exactSize > 0.05 {
		t.Fatalf("theta 0.8 is off by more than 5%%: %v vs %v", approxSize, exactSize)
	}

	ax := make([]float64, n)
	ay := make([]float64, n)
	for i := 0; i < n; i++ {
		ax[i] = 7
		ay[i] = -3
	}
	RepelQuad(nodes, strength, 0.8, ax, ay)
	for i := 0; i < n; i++ {
		if math.Abs(ax[i]-7-approx[i]) > 1e-12 || math.Abs(ay[i]+3-approxY[i]) > 1e-12 {
			t.Fatalf("node %d: the force was not added to fx/fy", i)
		}
	}
}

func TestSettleSteps(t *testing.T) {
	cases := map[int]int{0: 144, 600: 204, 5000: 300}
	for count, want := range cases {
		if got := SettleSteps(count); got != want {
			t.Fatalf("SettleSteps(%d) = %d, want %d", count, got, want)
		}
	}
}

// What pushes a note does not depend on whether the others can move: a pinned note only gets no force itself.
func TestStepLayoutPinnedNotesStillPush(t *testing.T) {
	for _, n := range []int{40, 700} { // every pair, and through the grid
		edges, topics := ringEdges(n, 0), make([]int, n)
		for i := range topics {
			topics[i] = i % 4
		}
		free := InitLayout(n, edges, 5, topics)
		StepLayout(free, 1.0/60)
		for _, only := range []int{0, n / 2, n - 1} {
			s := InitLayout(n, edges, 5, topics)
			for i := range s.Nodes {
				s.Nodes[i].Fixed = i != only
			}
			StepLayout(s, 1.0/60)
			if s.Nodes[only] != free.Nodes[only] {
				t.Fatalf("%d notes: note %d went to %+v among pinned ones, %+v among free ones", n, only, s.Nodes[only], free.Nodes[only])
			}
		}
	}
}
