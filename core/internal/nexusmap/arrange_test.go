package nexusmap

import (
	"math"
	"testing"
)

// Two rings of 10 notes, joined by one link: two topics.
func rings() (int, []Edge) {
	var es []Edge
	for r := 0; r < 2; r++ {
		for i := 0; i < 10; i++ {
			es = append(es, Edge{r*10 + i, r*10 + (i+1)%10, 0.8})
		}
	}
	return 20, append(es, Edge{0, 10, 0.3})
}

func savedAll(m Map) []*Saved {
	out := make([]*Saved, len(m.X))
	for i := range out {
		var tone *float64
		if m.Topics[i] >= 0 {
			t := m.Tones[m.Topics[i]]
			tone = &t
		}
		out[i] = &Saved{m.X[i], m.Y[i], tone}
	}
	return out
}

func TestArrangeAfresh(t *testing.T) {
	n, es := rings()
	m := Arrange(n, es, nil)
	if !m.Changed || len(m.X) != n || len(m.Topics) != n || len(m.Tones) != 2 {
		t.Fatalf("a first map: changed %v, %d positions, %d topics, %d tones", m.Changed, len(m.X), len(m.Topics), len(m.Tones))
	}
	for i := range m.X {
		if math.IsNaN(m.X[i]) || math.IsNaN(m.Y[i]) || math.IsInf(m.X[i], 0) || math.IsInf(m.Y[i], 0) {
			t.Fatalf("note %d at %v, %v", i, m.X[i], m.Y[i])
		}
	}
	if m.Topics[0] == m.Topics[10] || m.Topics[0] != m.Topics[5] {
		t.Fatalf("topics %v", m.Topics)
	}
	again := Arrange(n, es, nil)
	for i := range m.X {
		if m.X[i] != again.X[i] || m.Y[i] != again.Y[i] {
			t.Fatal("the same map arranged twice came out differently")
		}
	}
}

func TestArrangeKeepsTheSavedMap(t *testing.T) {
	n, es := rings()
	first := Arrange(n, es, nil)
	m := Arrange(n, es, savedAll(first))
	if m.Changed {
		t.Fatal("a fully saved map asked to be saved again")
	}
	for i := range m.X {
		if m.X[i] != first.X[i] || m.Y[i] != first.Y[i] {
			t.Fatalf("note %d moved", i)
		}
	}
	// Saved before colours were: the same spots, but it asks to save the tones.
	bare := savedAll(first)
	for _, s := range bare {
		s.Tone = nil
	}
	if !Arrange(n, es, bare).Changed {
		t.Fatal("tones that were never saved are not saved now")
	}
}

func TestArrangePlacesNewNotesBesideTheirLinks(t *testing.T) {
	n, es := rings()
	first := Arrange(n, es, nil)
	// Three new notes (fewer than five, the least that counts as too much), each linked to note 3 of the first ring.
	es2 := append(append([]Edge(nil), es...), Edge{20, 3, 0.9}, Edge{21, 3, 0.9}, Edge{22, 3, 0.9})
	saved := savedAll(first) // 20 saved, the 3 new ones are missing (shorter than the notes: padded)
	m := Arrange(n+3, es2, saved)
	if !m.Changed {
		t.Fatal("new notes were placed but not to be saved")
	}
	for i := 0; i < n; i++ {
		if m.X[i] != first.X[i] || m.Y[i] != first.Y[i] {
			t.Fatalf("saved note %d moved", i)
		}
	}
	for i := n; i < n+3; i++ {
		d := math.Hypot(m.X[i]-first.X[3], m.Y[i]-first.Y[3])
		if d > 250 {
			t.Fatalf("new note %d settled %.0f away from the note it links to", i, d)
		}
	}
	if len(saved) != n {
		t.Fatal("the caller's saved list was changed")
	}
}

func TestArrangeLaysOutAfreshWhenMuchIsNew(t *testing.T) {
	n, es := rings()
	first := Arrange(n, es, nil)
	saved := savedAll(first)
	for _, s := range saved {
		s.X += 500 // saved somewhere else than a fresh layout puts them, so a fresh layout shows
	}
	for i := 0; i < 6; i++ { // 6 of 20 unsaved: more than five and more than a fifth
		saved[i*3] = nil
	}
	m := Arrange(n, es, saved)
	moved := false
	for i := range m.X {
		if saved[i] != nil && m.X[i] != saved[i].X {
			moved = true
		}
	}
	if !m.Changed || !moved {
		t.Fatal("too much was new, but the saved notes were kept pinned")
	}
	if Arrange(0, nil, nil).Changed {
		t.Fatal("an empty map has nothing to save")
	}
}
