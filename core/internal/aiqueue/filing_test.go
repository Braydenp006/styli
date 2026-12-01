package aiqueue

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func notebookID(t *testing.T, w *wrig) string {
	t.Helper()
	gs, _ := w.v.List()
	for _, g := range gs {
		if g.Dir == "N.ink" {
			return g.ID
		}
	}
	t.Fatal("no notebook")
	return ""
}

func TestPutRecordsAndUndoPins(t *testing.T) {
	w := newWrig(t, "text")
	w.put(page, pageLog(t, false, 1))
	id := notebookID(t, w)
	if err := os.MkdirAll(filepath.Join(w.root, "Maths"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := w.q.Put(id, "Maths"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(w.root, "Maths/N.ink")); err != nil {
		t.Fatal(err)
	}
	ms, _ := w.q.Moves(10)
	if len(ms) != 1 || ms[0].From != "." || ms[0].To != "Maths" {
		t.Fatal(ms)
	}
	// Nothing moved it, so it is not pinned.
	w.q.TrackMoves()
	if p, _ := w.q.Pinned(id); p {
		t.Fatal("pinned")
	}
	if err := w.q.Undo(ms[0].ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(w.root, "N.ink")); err != nil {
		t.Fatal(err)
	}
	if p, _ := w.q.Pinned(id); !p {
		t.Fatal("an undone move is pinned")
	}
	if !errors.Is(w.q.Undo(ms[0].ID), ErrKept) || !errors.Is(w.q.Put(id, "Maths"), ErrKept) {
		t.Fatal("pinned or undone must be refused")
	}
}

func TestMovedByHandIsPinned(t *testing.T) {
	w := newWrig(t, "text")
	w.put(page, pageLog(t, false, 1))
	id := notebookID(t, w)
	os.MkdirAll(filepath.Join(w.root, "Maths"), 0o755)
	os.MkdirAll(filepath.Join(w.root, "Art"), 0o755)
	if err := w.q.Put(id, "Maths"); err != nil {
		t.Fatal(err)
	}
	if err := w.v.Move(id, "Art"); err != nil { // the person, here or on another device
		t.Fatal(err)
	}
	ms, _ := w.q.Moves(10)
	if !errors.Is(w.q.Undo(ms[0].ID), ErrKept) { // it is not where the AI put it any more
		t.Fatal("undo must refuse")
	}
	if err := w.q.TrackMoves(); err != nil {
		t.Fatal(err)
	}
	if p, _ := w.q.Pinned(id); !p {
		t.Fatal("not pinned")
	}
	if !errors.Is(w.q.Put(id, "."), ErrKept) {
		t.Fatal("the AI moved a pinned note")
	}
	w.q.SetPinned(id, false) // handed back
	if err := w.q.Put(id, "."); err != nil {
		t.Fatal(err)
	}
}

func TestLockedNoteIsNotMoved(t *testing.T) {
	w := newWrig(t, "text")
	w.put(page, pageLog(t, false, 1))
	id := notebookID(t, w)
	os.MkdirAll(filepath.Join(w.root, "Maths"), 0o755)
	w.q.SetLocked(id, true)
	if !errors.Is(w.q.Put(id, "Maths"), ErrKept) {
		t.Fatal("moved")
	}
}
