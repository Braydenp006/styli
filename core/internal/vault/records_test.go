package vault

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

// List keeps the records it read: a caller's changes must not reach them, and a record changed since is read again.
func TestListKeepsNothingStale(t *testing.T) {
	v, dir := open(t)
	on := true
	want := Group{Note: &File{"a.md", hashBytes([]byte("a"))}, Files: []File{{"a.pdf", "x"}}, Gone: []File{{"g", "y"}}, History: &on}
	want.ID = newID()
	v.mu.Lock()
	err := v.save(&want)
	v.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	rec := filepath.Join(dir, ".ids", want.ID)
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(rec, old, old); err != nil {
		t.Fatal(err)
	}
	list := func() Group {
		t.Helper()
		gs, err := v.List()
		if err != nil || len(gs) != 1 {
			t.Fatalf("%v, %v", gs, err)
		}
		return gs[0]
	}
	for range 3 { // read, then remembered
		g := list()
		if !reflect.DeepEqual(g, want) {
			t.Fatalf("got %+v, want %+v", g, want)
		}
		g.Note.Path, g.Files[0].Path, g.Gone[0].Path, *g.History = "z", "z", "z", false
	}
	if len(v.records) != 1 {
		t.Fatal("a record that has been still was not remembered")
	}

	next := want.clone()
	next.Note.Path = "b.md" // the same size
	v.mu.Lock()
	err = v.save(&next)
	v.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(rec, old, old); err != nil {
		t.Fatal(err)
	}
	if g := list(); g.Note.Path != "b.md" {
		t.Fatalf("a changed record was not read again: %+v", g)
	}
	if !v.Has(want.ID) || v.Has(newID()) {
		t.Fatal("Has")
	}
}
