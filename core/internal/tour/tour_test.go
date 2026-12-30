package tour

import (
	"encoding/json"
	"testing"
	"time"
)

func TestSampleIsWholeAndSteady(t *testing.T) {
	b, err := Sample(time.Unix(1_800_000_000, 0))
	if err != nil {
		t.Fatal(err)
	}
	var s struct {
		Library []struct {
			Folder string
			Notes  []struct{ Name, Kind string }
		}
		Trash  []struct{ Name, Kind, From string }
		Audire struct{ Recordings []struct{ Title string } }
		Nexus  Map
		Path   []int
	}
	if err := json.Unmarshal(b, &s); err != nil {
		t.Fatal(err)
	}
	if len(s.Library) != 4 || len(s.Trash) != 3 || len(s.Audire.Recordings) != 2 {
		t.Fatalf("library %d, trash %d, audire %d", len(s.Library), len(s.Trash), len(s.Audire.Recordings))
	}
	m := s.Nexus
	if len(m.Nodes) < 1000 || len(m.Topics) != len(shapes) {
		t.Fatalf("%d notes in %d topics", len(m.Nodes), len(m.Topics))
	}
	linked := map[[2]int]bool{}
	for _, e := range m.Edges {
		if e.A < 0 || e.B < 0 || e.A >= len(m.Nodes) || e.B >= len(m.Nodes) || e.A == e.B {
			t.Fatalf("bad link %+v", e)
		}
		linked[[2]int{e.A, e.B}], linked[[2]int{e.B, e.A}] = true, true
	}
	for k := 1; k < len(s.Path); k++ {
		if !linked[[2]int{s.Path[k-1], s.Path[k]}] {
			t.Fatalf("path leg %d is not a link", k)
		}
	}
	// The same seed, the same map: the tour looks the same each time and on every device.
	again, _ := Nexus(7)
	if again.Nodes[500] != m.Nodes[500] || len(again.Edges) != len(m.Edges) {
		t.Fatal("the map changed between two makes")
	}
}

// Every stroke and word of the syncing pictures stays on the 342 by 452 grid the apps draw them on.
func TestCharts(t *testing.T) {
	all := Charts()
	if len(all) != 3 {
		t.Fatalf("%d charts, want one for each point after the first", len(all))
	}
	for i, c := range all {
		if c.Alt == "" || len(c.Labels) == 0 {
			t.Errorf("chart %d says nothing", i)
		}
		for _, s := range c.Strokes {
			if len(s.Pts) < 4 || len(s.Pts)%2 != 0 {
				t.Fatalf("chart %d: a stroke of %d numbers", i, len(s.Pts))
			}
			for k := 0; k < len(s.Pts); k += 2 {
				if x, y := s.Pts[k], s.Pts[k+1]; x < 0 || x > 342 || y < 0 || y > 452 {
					t.Errorf("chart %d: (%.0f, %.0f) is off the page", i, x, y)
				}
			}
		}
	}
}
