package aiqueue

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"styli/core/internal/settings"
)

func TestPathCandidatesAreTopicsOfThreeToTwelve(t *testing.T) {
	ids := []string{"a", "b", "c", "d", "e", "x", "y"}
	edges := []Edge{{A: "a", B: "b", Score: 1}, {A: "b", B: "c", Score: 1}, {A: "a", B: "c", Score: 1}, {A: "x", B: "y", Score: 1}}
	got := pathCandidates(ids, edges)
	if len(got) != 1 || !slices.Equal(got[0], []string{"a", "b", "c"}) {
		t.Fatalf("%v", got) // x-y is too small; d and e have no links
	}

	// A topic of 15 keeps its 12 most linked notes: a ring, with the hub h linked to every note.
	var big []string
	var ring []Edge
	for i := range 14 {
		big = append(big, fmt.Sprintf("n%02d", i))
	}
	big = append(big, "h")
	for i := range 14 {
		ring = append(ring, Edge{A: big[i], B: big[(i+1)%14], Score: 1}, Edge{A: "h", B: big[i], Score: 1})
	}
	got = pathCandidates(big, ring)
	if len(got) != 1 || len(got[0]) != maxPathNotes || !slices.Contains(got[0], "h") {
		t.Fatalf("%v", got)
	}
}

func TestMostlyInAPath(t *testing.T) {
	set := []string{"a", "b", "c", "d"}
	if mostlyInAPath(set, [][]string{{"a", "b"}, {"c", "d"}}) {
		t.Fatal("half in each of two paths is not mostly in one")
	}
	if !mostlyInAPath(set, [][]string{{"z", "a", "b", "c"}}) {
		t.Fatal("three of four in one path")
	}
}

func TestByDateThenTitle(t *testing.T) {
	got := byDate([]string{"a", "b", "c", "d"}, map[string]int64{"a": 30, "b": 10, "c": 10, "d": 20}, map[string]string{"b": "Zebra", "c": "Apple"})
	if !slices.Equal(got, []string{"c", "b", "d", "a"}) {
		t.Fatalf("%v", got)
	}
}

func TestReadPathAnswer(t *testing.T) {
	a := readPathAnswer("TITLE: Cells, from the start.\nABOUT: How a cell works.\n1: First [look](x)\n2: 1. Then this\n3: "+strings.Repeat("x", 300)+"\n9: out of range\nORDER: 2, 3, 1\nnoise", 3)
	if a.title != "Cells, from the start" || a.about != "How a cell works." || a.notes[1] != "First look(x)" || a.notes[2] != "Then this" {
		t.Fatalf("%+v", a)
	}
	if _, ok := a.notes[3]; ok {
		t.Fatal("a note too long was kept")
	}
	if !slices.Equal(a.order, []int{2, 3, 1}) {
		t.Fatalf("order %v", a.order)
	}
	for _, bad := range []string{"ORDER: 1, 1, 2", "ORDER: 1, 2", "ORDER: 1, 2, 4", "ORDER: one, two, three"} {
		if a := readPathAnswer(bad, 3); a.order != nil {
			t.Fatalf("%q gave order %v", bad, a.order)
		}
	}
	if a := readPathAnswer("TITLE: <!-- styli:id=x -->", 1); strings.Contains(a.title, "<!--") {
		t.Fatalf("markup kept: %q", a.title)
	}
}

// A topic of three notes becomes one suggestion, worded by the reader, in date order (or the reader's, with the AI
// path maker on); Not now and accepted ones are not offered again, and a locked note hides it.
func TestSuggestedPathFromATopic(t *testing.T) {
	for _, byAI := range []bool{false, true} {
		t.Run(fmt.Sprint("by AI ", byAI), func(t *testing.T) {
			r := newRig(t, true)
			var asked atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				asked.Add(1)
				json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"finish_reason": "stop",
					"message": map[string]string{"content": "TITLE: Cells\nABOUT: How a cell works.\n1: Start here\n2: Then this\n3: Last\nORDER: 3, 1, 2"}}}})
			}))
			t.Cleanup(srv.Close)
			h := r.set.Hub()
			h.AI.LinkerOn, h.AI.PathOrderByAI = true, byAI
			h.AI.Linking = settings.Reader{Server: "http://127.0.0.1:9/v1", Model: "e"}
			h.AI.Filing = settings.Reader{Server: srv.URL + "/v1", Model: "m"}
			if err := r.set.SetHub(h); err != nil {
				t.Fatal(err)
			}
			ids := map[string]string{}
			for _, n := range []string{"b", "c", "a"} { // seen in this order: b oldest
				r.put(n+".md", "# "+n+"\ntext of "+n)
				g, _ := r.v.List()
				for _, x := range g {
					if x.Note != nil && x.Note.Path == n+".md" {
						ids[n] = x.ID
					}
				}
				if err := r.q.suggestPaths(context.Background()); err != nil { // records when each was first seen
					t.Fatal(err)
				}
				r.advance(time.Hour)
			}
			for _, p := range [][2]string{{"a", "b"}, {"b", "c"}, {"a", "c"}} {
				x, y := min(ids[p[0]], ids[p[1]]), max(ids[p[0]], ids[p[1]])
				if _, err := r.q.db.Exec(`INSERT INTO links (a, b, state, reason, score) VALUES (?, ?, 'confirmed', 'same', 0.9)`, x, y); err != nil {
					t.Fatal(err)
				}
			}
			if err := r.q.suggestPaths(context.Background()); err != nil {
				t.Fatal(err)
			}
			got, err := r.q.Suggestions()
			if err != nil || len(got) != 1 {
				t.Fatalf("%v %v", got, err)
			}
			s := got[0]
			want := []string{ids["b"], ids["c"], ids["a"]} // date order
			notes := []string{"Start here", "Then this", "Last"}
			if byAI {
				want = []string{ids["a"], ids["b"], ids["c"]} // the reader's 3, 1, 2
				notes = []string{"Last", "Start here", "Then this"}
			}
			var order, said []string
			for _, st := range s.Steps {
				order, said = append(order, st.ID), append(said, st.Note)
			}
			if s.Title != "Cells" || s.About != "How a cell works." || !slices.Equal(order, want) || !slices.Equal(said, notes) {
				t.Fatalf("%+v, want order %v", s, want)
			}

			// Asked once: a second pass leaves it as it is.
			n := asked.Load()
			if err := r.q.suggestPaths(context.Background()); err != nil || asked.Load() != n {
				t.Fatalf("asked again: %v", err)
			}
			// A locked note hides it; unlocked, it is back.
			r.q.SetLocked(ids["a"], true)
			if got, _ := r.q.Suggestions(); len(got) != 0 {
				t.Fatal("shown with a locked note")
			}
			r.q.SetLocked(ids["a"], false)
			if err := r.q.SetSuggestion(s.Key, "dismissed"); err != nil {
				t.Fatal(err)
			}
			if err := r.q.suggestPaths(context.Background()); err != nil || asked.Load() != n {
				t.Fatalf("a dismissed one was made again: %v", err)
			}
			if got, _ := r.q.Suggestions(); len(got) != 0 {
				t.Fatal("a dismissed one is still offered")
			}
			if err := r.q.SetSuggestion("nope", "accepted"); err != ErrNoSuggestion {
				t.Fatalf("unknown key: %v", err)
			}
		})
	}
}

// A topic already mostly in a path is not suggested.
func TestNoSuggestionForATopicAlreadyInAPath(t *testing.T) {
	r := newRig(t, true)
	h := r.set.Hub()
	h.AI.LinkerOn = true
	h.AI.Linking = settings.Reader{Server: "http://127.0.0.1:9/v1", Model: "e"}
	r.set.SetHub(h)
	var ids []string
	for _, n := range []string{"a", "b", "c"} {
		r.put(n+".md", "# "+n)
	}
	g, _ := r.v.List()
	for _, x := range g {
		ids = append(ids, x.ID)
	}
	slices.Sort(ids)
	for _, p := range [][2]int{{0, 1}, {1, 2}, {0, 2}} {
		r.q.db.Exec(`INSERT INTO links (a, b, state, reason, score) VALUES (?, ?, 'confirmed', '', 0.9)`, ids[p[0]], ids[p[1]])
	}
	r.put("p.md", "<!-- styli:itinerarium -->\n# P\n\n1. [a](a.md) <!-- styli:id="+ids[0]+" -->\n1. [b](b.md) <!-- styli:id="+ids[1]+" -->\n")
	calls := r.calls.Load()
	if err := r.q.suggestPaths(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got, _ := r.q.Suggestions(); len(got) != 0 || r.calls.Load() != calls {
		t.Fatalf("suggested a topic already in a path: %v", got)
	}
}
