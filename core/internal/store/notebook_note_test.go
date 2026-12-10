package store

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"styli/core/internal/vault"
)

// A notebook's Markdown is found by its text, and the notebook keeps its folder's name.
func TestNotebookNoteIsSearchedAndKeepsItsTitle(t *testing.T) {
	root := t.TempDir()
	v, err := vault.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	v.SetNotebooks(true)
	page := filepath.Join(root, "Maths", "Algebra.ink", "page-001.stylog")
	os.MkdirAll(filepath.Dir(page), 0o755)
	os.WriteFile(page, []byte("a page that is long enough"), 0o644)
	old := time.Now().Add(-time.Hour)
	os.Chtimes(page, old, old)
	if _, _, err := v.Rescan(); err != nil {
		t.Fatal(err)
	}
	gs, _ := v.List()
	if len(gs) != 1 {
		t.Fatal(gs)
	}
	edited := func() int64 { // a notebook with no Markdown yet was edited when its pages were, not when it was indexed
		s, err := Open(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		if err := s.Reindex(v); err != nil {
			t.Fatal(err)
		}
		hits, err := s.Find(Query{})
		if err != nil || len(hits) != 1 {
			t.Fatal(hits, err)
		}
		return hits[0].Modified.Unix()
	}
	if got := edited(); got != old.Unix() {
		t.Fatalf("edited %d, want %d", got, old.Unix())
	}
	if _, err := v.WriteNotebookNote(gs[0].ID, []byte("# Some heading\n\nquadratic\n"), ""); err != nil {
		t.Fatal(err)
	}
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.Reindex(v); err != nil {
		t.Fatal(err)
	}
	var title, folder string
	if err := s.db.QueryRow(`SELECT title, folder FROM notes_fts WHERE notes_fts MATCH 'quadratic'`).Scan(&title, &folder); err != nil || title != "Algebra" || folder != "Maths" {
		t.Fatalf("%q %q %v", title, folder, err)
	}
}
