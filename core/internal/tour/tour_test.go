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
