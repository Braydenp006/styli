package syncdev

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"styli/core/internal/vault"
)

// A note whose file was removed from a device outside the app: GetBack brings
// the atrium's copy back, TrashMissing deletes it everywhere.

// vanish removes the note's file from d's folder behind the vault's back, and
// scans: the note is then missing there.
func vanish(t *testing.T, d *device, g vault.Group) {
	t.Helper()
	if err := os.Remove(filepath.Join(d.v.Root(), g.Note.Path)); err != nil {
		t.Fatal(err)
	}
	must2(d.v.Rescan())
	if !must(d.v.AllMissing(g.ID)) {
		t.Fatal("not missing")
	}
}

func TestGetBack(t *testing.T) {
	ctx := context.Background()
	t.Run("edited elsewhere while missing here", func(t *testing.T) {
		a, d1, d2, g := synced(t)
		vanish(t, d1, g)
		appendTo(t, d2.v, g.ID, "newer\n")
		d2.sync(t)
		if s := d1.sync(t); len(s.Waiting) != 1 {
			t.Fatalf("the pull should wait on the missing file: %+v", s.Waiting)
		}
		if err := d1.e.GetBack(ctx, g.ID); err != nil {
			t.Fatal(err)
		}
		noWaiting(t, d1.sync(t))
		if text(t, d1.v, g.ID) != "n\nnewer\n" || cleared(t, d1, g.ID) || inTrash(t, d1.v, g.ID) || text(t, a.v, g.ID) != "n\nnewer\n" {
			t.Fatal("not brought back")
		}
		appendTo(t, d1.v, g.ID, "from d1\n")
		d1.sync(t)
		if text(t, a.v, g.ID) != "n\nnewer\nfrom d1\n" {
			t.Fatal("an edit after getting it back was not sent")
		}
		settle(t, a, d1, d2)
	})
	t.Run("offline: nothing changes, then it works", func(t *testing.T) {
		a, d1, d2, g := synced(t)
		vanish(t, d1, g)
		d1.net.down = true
		if err := d1.e.GetBack(ctx, g.ID); !errors.Is(err, ErrUnreachable) {
			t.Fatalf("offline: %v", err)
		}
		if !live(d1.v, g.ID) || cleared(t, d1, g.ID) {
			t.Fatal("changed while offline")
		}
		d1.net.down = false
		must(0, d1.e.GetBack(ctx, g.ID))
		noWaiting(t, d1.sync(t))
		if text(t, d1.v, g.ID) != "n\n" {
			t.Fatal("not brought back")
		}
		settle(t, a, d1, d2)
	})
	t.Run("a file still here is refused", func(t *testing.T) {
		_, d1, _, g := synced(t)
		if err := d1.e.GetBack(ctx, g.ID); !errors.Is(err, ErrNotMissingHere) {
			t.Fatalf("got %v", err)
		}
		if text(t, d1.v, g.ID) != "n\n" || cleared(t, d1, g.ID) {
			t.Fatal("changed")
		}
	})
	t.Run("deleted everywhere is refused", func(t *testing.T) {
		_, d1, d2, g := synced(t)
		vanish(t, d1, g)
		must(0, d2.v.Trash(g.ID))
		d2.sync(t)
		if err := d1.e.GetBack(ctx, g.ID); !errors.Is(err, ErrDeletedThere) {
			t.Fatalf("got %v", err)
		}
		if !live(d1.v, g.ID) || cleared(t, d1, g.ID) {
			t.Fatal("changed")
		}
	})
	t.Run("never synced is refused", func(t *testing.T) {
		_, d1, _, _ := synced(t)
		g := must(d1.v.CreateNote("local.md", []byte("x\n")))
		vanish(t, d1, g)
		if err := d1.e.GetBack(ctx, g.ID); !errors.Is(err, ErrNeverSynced) {
			t.Fatalf("got %v", err)
		}
		if !live(d1.v, g.ID) {
			t.Fatal("changed")
		}
	})
	t.Run("a crash after marking the base", func(t *testing.T) {
		// The base says cleared and wanted, the record is still there: a pass
		// sends nothing and deletes nothing, and asking again finishes it.
		a, d1, d2, g := synced(t)
		vanish(t, d1, g)
		b := *must(d1.e.rec.base(g.ID))
		b.Cleared, b.Wanted = true, true
		must(0, d1.e.rec.saveBase(g.ID, b))
		d1.build()
		d1.sync(t)
		if !live(d2.v, g.ID) || text(t, a.v, g.ID) != "n\n" || !live(d1.v, g.ID) {
			t.Fatal("a pass after the crash changed something")
		}
		must(0, d1.e.GetBack(ctx, g.ID))
		noWaiting(t, d1.sync(t))
		if text(t, d1.v, g.ID) != "n\n" || cleared(t, d1, g.ID) {
			t.Fatal("not brought back")
		}
		settle(t, a, d1, d2)
	})
}

func TestTrashMissing(t *testing.T) {
	t.Run("deleted everywhere", func(t *testing.T) {
		a, d1, d2, g := synced(t)
		vanish(t, d1, g)
		must(0, d1.v.TrashMissing(g.ID, must(d1.v.Get(g.ID)).Rev))
		noWaiting(t, d1.sync(t))
		d2.sync(t)
		if live(a.v, g.ID) || live(d2.v, g.ID) || !inTrash(t, a.v, g.ID) {
			t.Fatal("the delete did not reach everywhere")
		}
	})
	t.Run("edited elsewhere meanwhile: the edit is kept", func(t *testing.T) {
		a, d1, d2, g := synced(t)
		vanish(t, d1, g)
		appendTo(t, d2.v, g.ID, "newer\n")
		d2.sync(t)
		must(0, d1.v.TrashMissing(g.ID, must(d1.v.Get(g.ID)).Rev))
		d1.sync(t)
		if !strings.Contains(everything(t, a.v), "newer") {
			t.Fatal("the edit made elsewhere was lost")
		}
	})
	t.Run("a file still here is refused", func(t *testing.T) {
		_, d1, _, g := synced(t)
		if err := d1.v.TrashMissing(g.ID, must(d1.v.Get(g.ID)).Rev); !errors.Is(err, vault.ErrNotMissing) {
			t.Fatalf("got %v", err)
		}
		if err := d1.v.ForgetMissing(g.ID, must(d1.v.Get(g.ID)).Rev); !errors.Is(err, vault.ErrNotMissing) || !live(d1.v, g.ID) {
			t.Fatalf("got %v", err)
		}
	})
}
