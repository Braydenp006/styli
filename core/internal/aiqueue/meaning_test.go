package aiqueue

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

// "search by meaning": the words searched for are embedded, and the notes whose stored vectors are closest come
// first. A note too far to score at all is left out.
func TestSearchMeaningIsClosestFirst(t *testing.T) {
	w := newWrig(t, "text")
	e := newEmb(t, []float32{1, 0})
	e.vecs = []marked{
		{mark: "aa", vec: []float32{1, 0}},
		{mark: "bb", vec: []float32{0, 1}},
		{mark: "cc", vec: []float32{0.8, 0.6}},
	}
	w.linker(e)
	for _, n := range []string{"A", "B", "C"} {
		w.put("Inbox/"+n+".md", strings.ToLower(n)+strings.ToLower(n)+"\n")
	}
	a, c := w.groupID("Inbox/A.md"), w.groupID("Inbox/C.md")
	w.link() // the clocks start
	w.advance(21 * time.Minute)
	w.link() // every note embedded
	w.link()
	hits, err := w.q.SearchMeaning(context.Background(), "aa", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) != 2 || hits[0].ID != a || hits[1].ID != c {
		t.Fatalf("want A then C, got %+v", hits)
	}
	if hits[0].Score < hits[1].Score {
		t.Fatalf("not best first: %+v", hits)
	}
}

// A locked note is not one the person wants found back.
func TestSearchMeaningLeavesOutLockedNotes(t *testing.T) {
	w := newWrig(t, "text")
	e := newEmb(t, []float32{1, 0})
	e.vecs = []marked{
		{mark: "aa", vec: []float32{1, 0}},
		{mark: "bb", vec: []float32{0, 1}},
		{mark: "cc", vec: []float32{0.8, 0.6}},
	}
	w.linker(e)
	for _, n := range []string{"A", "B", "C"} {
		w.put("Inbox/"+n+".md", strings.ToLower(n)+strings.ToLower(n)+"\n")
	}
	a, c := w.groupID("Inbox/A.md"), w.groupID("Inbox/C.md")
	w.link()
	w.advance(21 * time.Minute)
	w.link()
	w.link()
	w.q.SetLocked(c, true)
	hits, err := w.q.SearchMeaning(context.Background(), "aa", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) != 1 || hits[0].ID != a {
		t.Fatalf("a locked note is still found: %+v", hits)
	}
	if unhits, err := w.q.SearchMeaning(context.Background(), "", 10); err != nil || unhits != nil {
		t.Fatalf("empty words gave %v %v", unhits, err)
	}
}

// With no linking reader there is no model to embed the words with.
func TestSearchMeaningNeedsALinkingReader(t *testing.T) {
	w := newWrig(t, "text")
	_, err := w.q.SearchMeaning(context.Background(), "aa", 10)
	if !errors.Is(err, ErrNoMeaning) {
		t.Fatalf("want ErrNoMeaning, got %v", err)
	}
}
