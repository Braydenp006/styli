package nexusmap

// Arrange works out a Nexus map the way the web page does when it loads one (views/nexus.js: load, placeSaved,
// settleFresh), so the atrium can hand a device a map that is ready to draw: the topics, each topic's colour, and where
// every note sits. Notes the map has settled before stay exactly where they were saved.

// Saved is where a note settled last time, and its topic's tone then (nil for none).
type Saved struct {
	X, Y float64
	Tone *float64
}

// Map is an arranged map. Changed is true when positions or tones were worked out that were not saved yet, so the
// caller should save them.
type Map struct {
	X, Y    []float64
	Topics  []int     // one per note, -1 for none
	Tones   []float64 // one per topic: where along the palette its colour sits, 0..1
	Changed bool
}

const placeSteps = 150 // how long new notes settle into a saved map, in 1/60 s steps (the web's PLACE_STEPS)

// Arrange lays out count notes linked by edges. saved has one entry per note, nil for a note with no saved spot.
func Arrange(count int, edges []Edge, saved []*Saved) Map {
	if len(saved) < count {
		saved = append(saved[:len(saved):len(saved)], make([]*Saved, count-len(saved))...) // a copy: the caller's is left alone
	}
	topics := FindTopics(count, edges, 1)
	tonesSaved := make([]*float64, count)
	fresh := 0
	for i := 0; i < count; i++ {
		if saved[i] != nil {
			tonesSaved[i] = saved[i].Tone
		} else {
			fresh++
		}
	}
	m := Map{Topics: topics, Tones: KeepTones(topics, tonesSaved, OrderTopics(topics, edges)), X: make([]float64, count), Y: make([]float64, count)}
	s := InitLayout(count, edges, 1, topics)

	switch {
	case count == 0:
	case fresh == 0: // nothing new: the saved map as it was
		for i := range s.Nodes {
			s.Nodes[i].X, s.Nodes[i].Y = saved[i].X, saved[i].Y
			if topics[i] >= 0 && saved[i].Tone == nil {
				m.Changed = true // saved before colours were: keep them now
			}
		}
	case fresh == count || float64(fresh) > max(5, float64(count)*0.2): // too much is new: the whole map afresh
		total := SettleSteps(count)
		SettleSome(s, 0, total, total)
		m.Changed = true
	default: // saved notes pinned where they were; a new one starts beside the saved notes it links to, then settles
		adj := make([][]int, count)
		for _, e := range s.Edges {
			if e.A < 0 || e.A >= count || e.B < 0 || e.B >= count || e.A == e.B {
				continue
			}
			adj[e.A] = append(adj[e.A], e.B)
			adj[e.B] = append(adj[e.B], e.A)
		}
		rand := Mulberry32(1)
		for i := range s.Nodes {
			nd := &s.Nodes[i]
			if saved[i] != nil {
				nd.X, nd.Y, nd.Fixed = saved[i].X, saved[i].Y, true
				continue
			}
			var sx, sy float64
			near := 0
			for _, j := range adj[i] {
				if saved[j] != nil {
					sx += saved[j].X
					sy += saved[j].Y
					near++
				}
			}
			if near == 0 {
				continue // no saved neighbour: its start from InitLayout
			}
			nd.X = sx/float64(near) + (rand()-0.5)*60
			nd.Y = sy/float64(near) + (rand()-0.5)*60
		}
		SettleSome(s, 0, placeSteps, placeSteps)
		m.Changed = true
	}
	for i, nd := range s.Nodes {
		m.X[i], m.Y[i] = nd.X, nd.Y
	}
	return m
}
