package syncdev

import (
	"context"
	"testing"
)

// Base.There: what the atrium holds now for a note cleared from this device,
// kept for showing it, while the base stays where it was cleared.

func TestClearedKeepsWhatTheAtriumHolds(t *testing.T) {
	t.Run("renamed and edited there", func(t *testing.T) {
		a, d1, d2, g := synced(t)
		must(0, d1.e.Clear(context.Background(), g.ID))
		was := *must(d1.e.rec.base(g.ID))
		appendTo(t, d2.v, g.ID, "from d2\n")
		d2.sync(t)
		renameOnAtrium(t, a.v, g.ID, "renamed.md")
		noWaiting(t, d1.sync(t))
		b := must(d1.e.rec.base(g.ID))
		if b.There == nil || b.There.Note.Path != "renamed.md" || b.There.Deleted || b.There.Rev <= was.Rev {
			t.Fatalf("there: %+v", b.There)
		}
		if b.Rev != was.Rev || b.Note.Path != "n.md" || string(b.Text) != string(was.Text) || !b.Cleared || live(d1.v, g.ID) {
			t.Fatal("the base moved, or the note was pulled")
		}
		settle(t, a, d1, d2)
	})
	t.Run("deleted everywhere", func(t *testing.T) {
		a, d1, d2, g := synced(t)
		must(0, d1.e.Clear(context.Background(), g.ID))
		d2.v.Trash(g.ID)
		d2.sync(t)
		noWaiting(t, d1.sync(t))
		if b := must(d1.e.rec.base(g.ID)); b.There == nil || !b.There.Deleted || !b.Cleared {
			t.Fatalf("there: %+v", b.There)
		}
		settle(t, a, d1, d2)
	})
	t.Run("deleted and emptied while away", func(t *testing.T) {
		a, d1, _, g := synced(t)
		must(0, d1.e.Clear(context.Background(), g.ID))
		renameOnAtrium(t, a.v, g.ID, "renamed.md")
		a.v.Trash(g.ID)
		a.v.DeleteForever(g.ID) // forgotten: d1 never sees the delete, only the full check
		noWaiting(t, d1.sync(t))
		if b := must(d1.e.rec.base(g.ID)); b.There == nil || !b.There.Deleted || !b.Cleared {
			t.Fatalf("there: %+v", b.There)
		}
		noWaiting(t, d1.sync(t)) // and stays so, without writing it again
	})
	t.Run("copy back from the trash", func(t *testing.T) {
		// The old copy merges from the base it was cleared at, so the atrium's
		// newer text is pulled, never overwritten by the old copy.
		a, d1, d2, g := synced(t)
		must(0, d1.e.Clear(context.Background(), g.ID))
		appendTo(t, d2.v, g.ID, "newer\n")
		d2.sync(t)
		d1.sync(t)
		if must(d1.e.rec.base(g.ID)).There == nil {
			t.Fatal("the atrium's edit was not noted")
		}
		must(0, d1.v.Restore(g.ID, ""))
		noWaiting(t, d1.sync(t))
		if text(t, d1.v, g.ID) != "n\nnewer\n" || text(t, a.v, g.ID) != "n\nnewer\n" {
			t.Fatalf("here %q, atrium %q", text(t, d1.v, g.ID), text(t, a.v, g.ID))
		}
		if b := must(d1.e.rec.base(g.ID)); b.Cleared || b.There != nil {
			t.Fatalf("still marked: %+v", b)
		}
		settle(t, a, d1, d2)
	})
}
