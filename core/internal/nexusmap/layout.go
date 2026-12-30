package nexusmap

import (
	"math"
	"slices"
	"sort"
)

// Tuned so a seeded graph settles within about two seconds at 60 steps a second.
const (
	repulsion  = 2e6   // how hard nodes push each other apart
	repelCut   = 300.0 // nodes farther apart than this ignore each other
	spring     = 20.0  // edge stiffness, scaled by the score
	rest       = 60.0  // how far apart two related notes try to sit
	centre     = 0.4   // a weak pull so the graph drifts back on screen
	damping    = 0.86  // the share of velocity kept per 1/60 s
	maxSpeed   = 600.0 // px/s, so a bad start cannot fling nodes away
	gridFrom   = 600   // above this many nodes repulsion goes through a grid
	topicPull  = 1.2   // how hard a note is held toward its topic's centre
	topicSpace = 420.0 // topics closer than this push each other apart
	topicPush  = 3.0   // how hard, scaled by how much closer they are
	farPush    = 800.0 // a gentle push between all notes at any distance
	farTheta   = 0.8   // Barnes-Hut: a cell this small for its distance counts as one point
)

// Node is one note in the layout.
type Node struct {
	X, Y   float64
	VX, VY float64
	Fixed  bool
}

// Spring is one edge as the layout sees it.
type Spring struct {
	A, B  int
	Score float64
	Rest  float64
}

// State is everything a step of the layout reads and writes.
type State struct {
	Nodes  []Node
	Edges  []Spring
	Topics []int
	Heat   float64
}

// InitLayout places count notes on a golden-angle spiral, so the same count,
// edges and seed give the same start and the whole layout is deterministic.
// When topics is one topic index per node (-1 for none), each topic's notes
// start in a tight spiral around that topic's own centre, so a cluster reads
// as one island from the first frame.
func InitLayout(count int, edges []Edge, seed uint32, topics []int) *State {
	rand := Mulberry32(seed)
	var tp []int
	if topics != nil && len(topics) == count {
		tp = append([]int(nil), topics...)
	}
	member := make(map[int]int, count) // how many members of a topic we have placed
	nodes := make([]Node, count)
	for i := 0; i < count; i++ {
		k := -1
		if tp != nil {
			k = tp[i]
		}
		// The spiral position is the one this node would get as the m-th member.
		m := i
		if k >= 0 {
			m = member[k]
			member[k] = m + 1
		}
		cx, cy := 0.0, 0.0
		if k >= 0 {
			// Topic centres sit on a wider golden-angle spiral of their own.
			cr := 160 * math.Sqrt(float64(k)+0.5)
			ca := float64(k) * 2.39996
			cx = cr * math.Cos(ca)
			cy = cr * math.Sin(ca)
		}
		// A golden-angle spiral: even coverage without clumps.
		r := 14 * math.Sqrt(float64(m)+0.5)
		a := float64(m)*2.39996 + (rand()-0.5)*0.6
		nodes[i] = Node{X: cx + r*math.Cos(a), Y: cy + r*math.Sin(a)}
	}
	springs := make([]Spring, 0, len(edges))
	for _, e := range edges {
		score := e.Score
		if math.IsNaN(score) {
			score = 0
		}
		score = math.Min(math.Max(score, 0), 1)
		springs = append(springs, Spring{A: e.A, B: e.B, Score: score, Rest: rest * (1.25 - 0.5*score)})
	}
	return &State{Nodes: nodes, Edges: springs, Topics: tp, Heat: 1}
}

// StepLayout is one step of the simulation: repulsion between all nodes,
// springs along edges, the topic grouping forces (a pull to each topic's
// centre and a push between topics that sit too close), a weak pull to the
// centre, damping. For big graphs the exact O(n*n) repulsion is too slow, so
// above gridFrom nodes it goes through a uniform grid: each node is pushed
// only by the nodes in nearby cells (about a 3x3 block). Anything tied down
// (fixed) does not move, but still pulls on others; the pushes on it are not
// worked out, which is most of the work when a few new notes join a big map.
func StepLayout(s *State, dt float64) {
	nodes := s.Nodes
	n := len(nodes)
	if n == 0 {
		return
	}
	dt = math.Min(math.Max(dt, 0), 0.05)
	if dt <= 0 {
		return
	}
	fx := make([]float64, n)
	fy := make([]float64, n)

	push := func(i, j int) {
		a := &nodes[i]
		b := &nodes[j]
		dx := a.X - b.X
		dy := a.Y - b.Y
		d2 := dx*dx + dy*dy
		if d2 > repelCut*repelCut {
			return
		}
		if d2 < 1 {
			// Stacked nodes: nudge apart a deterministic amount instead of dividing by zero.
			dx = float64(i - j)
			if dx == 0 {
				dx = 0.5
			}
			dy = float64((i*7)%5 - 2)
			if dy == 0 {
				dy = 0.5
			}
			d2 = dx*dx + dy*dy
		}
		d := math.Sqrt(d2)
		f := repulsion / (d2 * d) // force per unit of direction
		dx /= d
		dy /= d
		fx[i] += dx * f
		fy[i] += dy * f
		fx[j] -= dx * f
		fy[j] -= dy * f
	}

	if n <= gridFrom {
		for i := 0; i < n; i++ {
			for j := i + 1; j < n; j++ {
				if !nodes[i].Fixed || !nodes[j].Fixed {
					push(i, j)
				}
			}
		}
	} else {
		cell := repelCut
		grid := make(map[cellKey][]int, n)
		pinned := slices.ContainsFunc(nodes, func(nd Node) bool { return nd.Fixed })
		free := map[cellKey][]int{} // the nodes that can move in and around each cell
		for i := 0; i < n; i++ {
			k := keyOf(math.Floor(nodes[i].X/cell), math.Floor(nodes[i].Y/cell))
			grid[k] = append(grid[k], i)
			if pinned && !nodes[i].Fixed {
				for gx := k.gx - 1; gx <= k.gx+1; gx++ {
					for gy := k.gy - 1; gy <= k.gy+1; gy++ {
						c := cellKey{gx, gy}
						free[c] = append(free[c], i)
					}
				}
			}
		}
		for i := 0; i < n; i++ {
			cx := math.Floor(nodes[i].X / cell)
			cy := math.Floor(nodes[i].Y / cell)
			if nodes[i].Fixed {
				for _, j := range free[keyOf(cx, cy)] {
					if j > i {
						push(i, j)
					}
				}
				continue
			}
			for gx := cx - 1; gx <= cx+1; gx++ {
				for gy := cy - 1; gy <= cy+1; gy++ {
					for _, j := range grid[keyOf(gx, gy)] {
						if j > i { // push moves both, so each pair once, as in the exact loop
							push(i, j)
						}
					}
				}
			}
		}
	}

	RepelQuad(nodes, farPush, farTheta, fx, fy)

	for _, e := range s.Edges {
		if e.A < 0 || e.A >= n || e.B < 0 || e.B >= n || e.A == e.B {
			continue
		}
		a := &nodes[e.A]
		b := &nodes[e.B]
		dx := b.X - a.X
		dy := b.Y - a.Y
		d := math.Max(math.Hypot(dx, dy), 0.01)
		f := spring * (0.5 + 0.5*e.Score) * (d - e.Rest) // a strong score is a stiffer spring
		ux := (dx / d) * f
		uy := (dy / d) * f
		fx[e.A] += ux
		fy[e.A] += uy
		fx[e.B] -= ux
		fy[e.B] -= uy
	}

	if tp := s.Topics; tp != nil && len(tp) == n {
		// Each topic's centroid, over its members (fixed ones included: they
		// still say where the cluster is, they just never move).
		sx := make(map[int]float64, n)
		sy := make(map[int]float64, n)
		cnt := make(map[int]int, n)
		for i := 0; i < n; i++ {
			k := tp[i]
			if k < 0 {
				continue
			}
			sx[k] += nodes[i].X
			sy[k] += nodes[i].Y
			cnt[k]++
		}
		keys := make([]int, 0, len(cnt))
		for k := range cnt {
			keys = append(keys, k)
		}
		sort.Ints(keys)
		cx := make(map[int]float64, len(keys))
		cy := make(map[int]float64, len(keys))
		for _, k := range keys {
			cx[k] = sx[k] / float64(cnt[k])
			cy[k] = sy[k] / float64(cnt[k])
		}

		// Hold each note near its own topic's centre, so a cluster stays one blob.
		for i := 0; i < n; i++ {
			k := tp[i]
			if k < 0 {
				continue
			}
			fx[i] += topicPull * (cx[k] - nodes[i].X)
			fy[i] += topicPull * (cy[k] - nodes[i].Y)
		}

		// And shove apart any two topics whose centres drifted too close together.
		tfx := make(map[int]float64, len(keys))
		tfy := make(map[int]float64, len(keys))
		for a := 0; a < len(keys); a++ {
			for b := a + 1; b < len(keys); b++ {
				ka := keys[a]
				kb := keys[b]
				dx := cx[kb] - cx[ka]
				dy := cy[kb] - cy[ka]
				d := math.Hypot(dx, dy)
				if d >= topicSpace {
					continue
				}
				if d < 1 {
					// Coincident centres: push along a fixed direction instead of dividing by zero.
					dx = 1
					dy = 0
					d = 1
				} else {
					dx /= d
					dy /= d
				}
				m := topicPush * (topicSpace - d)
				tfx[ka] -= dx * m
				tfy[ka] -= dy * m
				tfx[kb] += dx * m
				tfy[kb] += dy * m
			}
		}
		// Each topic's push, added up above, goes to each of its notes: topics² + notes, not topics² × notes.
		for i := 0; i < n; i++ {
			k := tp[i]
			if k < 0 {
				continue
			}
			fx[i] += tfx[k]
			fy[i] += tfy[k]
		}
	}

	damp := math.Pow(damping, dt*60)
	heat := s.Heat // 1 moves freely; a cooled settle lowers it to 0 so the layout glides to a stop
	for i := 0; i < n; i++ {
		nd := &nodes[i]
		if nd.Fixed {
			nd.VX = 0
			nd.VY = 0
			continue
		}
		vx := (nd.VX + (fx[i]-centre*nd.X)*dt) * damp
		vy := (nd.VY + (fy[i]-centre*nd.Y)*dt) * damp
		speed := math.Hypot(vx, vy)
		if speed > maxSpeed {
			vx = (vx / speed) * maxSpeed
			vy = (vy / speed) * maxSpeed
		}
		nd.VX = vx
		nd.VY = vy
		nd.X += vx * dt * heat
		nd.Y += vy * dt * heat
	}
}

// SettleSteps is how many 1/60 s steps a first settle takes: 2.4 s, plus up to
// 2.6 s more for a big map.
func SettleSteps(count int) int {
	return int(math.Round(60 * (2.4 + math.Min(2.6, float64(count)/600))))
}

// SettleSome runs steps from..to of a cooled settle: free at first, ever
// stiller, standing still at the end.
func SettleSome(s *State, from, to, total int) {
	for k := from; k < to; k++ {
		frac := 1 - float64(k)/float64(total)
		s.Heat = frac * frac
		StepLayout(s, 1.0/60)
	}
	if to >= total {
		s.Heat = 1 // settled: a later drag moves freely again
	}
}

// cellKey is a grid cell, one repelCut wide.
type cellKey struct{ gx, gy int }

func keyOf(gx, gy float64) cellKey {
	return cellKey{gx: int(gx), gy: int(gy)}
}
