package store

import (
	"errors"
	"reflect"
	"testing"

	"styli/core/internal/vault"
)

const itinerarium = "<!-- styli:itinerarium -->"

func TestItinerariaListsFlaggedNotes(t *testing.T) {
	s := newStore(t)
	put(t, s, note("a", "a.md"), itinerarium+"\n# A", at(1))
	put(t, s, note("b", "b.md"), "# B", at(2))
	hits, err := s.Itineraria()
	if err != nil {
		t.Fatal(err)
	}
	if got, want := ids(hits), []string{"a"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("Itineraria() = %v, want %v", got, want)
	}
	if hits[0].Title != "A" || hits[0].Path != "a.md" {
		t.Fatalf("hit = %+v, want title A and path a.md", hits[0])
	}
}

func TestItinerariaIgnoresMarkerAfterOtherText(t *testing.T) {
	s := newStore(t)
	put(t, s, note("a", "a.md"), "# A\n\n"+itinerarium, at(1))
	hits, err := s.Itineraria()
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) != 0 {
		t.Fatalf("Itineraria() = %v, want none", ids(hits))
	}
}

func TestItinerariaDropsNoteWhenMarkerIsRemoved(t *testing.T) {
	s := newStore(t)
	put(t, s, note("a", "a.md"), itinerarium+"\n# A", at(1))
	put(t, s, note("a", "a.md"), "# A", at(2))
	hits, err := s.Itineraria()
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) != 0 {
		t.Fatalf("Itineraria() = %v, want none", ids(hits))
	}
}

func TestItinerariaOfEmptyStoreIsEmptySlice(t *testing.T) {
	s := newStore(t)
	hits, err := s.Itineraria()
	if err != nil {
		t.Fatal(err)
	}
	if hits == nil || len(hits) != 0 {
		t.Fatalf("Itineraria() = %#v, want empty slice", hits)
	}
}

func TestIDByPath(t *testing.T) {
	s := newStore(t)
	put(t, s, note("a", "one/a.md"), itinerarium+"\n# A", at(1))
	put(t, s, vault.Group{ID: "p", Files: []vault.File{{Path: "a/x.pdf"}}}, "", at(2))

	if id, err := s.IDByPath("one/a.md"); err != nil || id != "a" {
		t.Fatalf(`IDByPath("one/a.md") = %q, %v, want "a"`, id, err)
	}
	if id, err := s.IDByPath("a/x.pdf"); err != nil || id != "p" {
		t.Fatalf(`IDByPath("a/x.pdf") = %q, %v, want "p"`, id, err)
	}
	if _, err := s.IDByPath("nope.md"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("IDByPath(nope.md) err = %v, want ErrNotFound", err)
	}
}

func TestItinerariaSurvivesReopen(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	put(t, s, note("a", "a.md"), itinerarium+"\n# A", at(1))
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	s, err = Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	hits, err := s.Itineraria()
	if err != nil {
		t.Fatal(err)
	}
	if got, want := ids(hits), []string{"a"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("Itineraria() after reopen = %v, want %v", got, want)
	}
}
