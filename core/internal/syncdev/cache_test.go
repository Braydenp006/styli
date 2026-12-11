package syncdev

import (
	"context"
	"errors"
	"testing"
	"time"
)

// Cached notes: Engine.Open and trimCache.

// cachedPair makes d1 with notes a and b, and d2 that keeps Markdown
// online-only, has opened both (so both are cached there) and a cache limit
// that holds only one of them.
func cachedPair(t *testing.T) (*atrium, *device, *device, string, string) {
	t.Helper()
	a := newAtrium(t)
	d1, d2 := a.device(t), a.deviceWith(t, nil)
	d2.e.OnlineOnly = map[string]bool{KindMarkdown: true}
	ga := must(d1.v.CreateNote("a.md", []byte("note a\n")))
	gb := must(d1.v.CreateNote("b.md", []byte("note b\n")))
	d1.sync(t)
	d2.sync(t)
	for _, id := range []string{ga.ID, gb.ID} {
		if err := d2.e.Open(context.Background(), id); err != nil {
			t.Fatal(err)
		}
		if !live(d2.v, id) {
			t.Fatal("opening did not bring the note here")
		}
	}
	d2.e.SetCacheLimit(10) // bytes: one note of 7 fits
	return a, d1, d2, ga.ID, gb.ID
}

// openedAgo sets when d's cached note id was last opened.
func openedAgo(t *testing.T, d *device, id string, ago time.Duration) {
	t.Helper()
	m := must(d.e.rec.cached())
	m[id] = time.Now().Add(-ago)
	must(0, d.e.rec.saveCached(m))
}

func TestCache(t *testing.T) {
	ctx := context.Background()
	t.Run("the least recently opened is cleared, and comes back newer", func(t *testing.T) {
		a, d1, d2, ida, idb := cachedPair(t)
		openedAgo(t, d2, ida, 3*time.Hour)
		openedAgo(t, d2, idb, 2*time.Hour)
		must(0, d2.e.trimCache(ctx))
		if live(d2.v, ida) || !cleared(t, d2, ida) || !live(d2.v, idb) {
			t.Fatal("the oldest was not cleared, or the newest was")
		}
		if text(t, a.v, ida) != "note a\n" {
			t.Fatal("the atrium lost the note")
		}
		write(t, d1.v, ida, "newer a\n")
		d1.sync(t)
		d2.sync(t)
		must(0, d2.e.Open(ctx, ida))
		if text(t, d2.v, ida) != "newer a\n" {
			t.Fatalf("reopened: %q", text(t, d2.v, ida))
		}
		if _, ok := must(d2.e.rec.cached())[ida]; !ok {
			t.Fatal("reopened note is not cached")
		}
		settle(t, a, d1, d2)
	})
	t.Run("one opened while the atrium is asked stays", func(t *testing.T) {
		_, _, d2, ida, idb := cachedPair(t)
		openedAgo(t, d2, ida, 3*time.Hour)
		openedAgo(t, d2, idb, 2*time.Hour)
		n := d2.e.openCount(ida)
		must(0, d2.e.Open(ctx, ida)) // opened again, as if during the trim
		if err := d2.e.clear(ctx, ida, func() bool { return d2.e.openCount(ida) == n }); !errors.Is(err, errReopened) {
			t.Fatalf("cleared a note opened meanwhile: %v", err)
		}
		if !live(d2.v, ida) || cleared(t, d2, ida) {
			t.Fatal("the reopened note went")
		}
	})
	t.Run("never the newest, nor one opened within the hour", func(t *testing.T) {
		_, _, d2, ida, idb := cachedPair(t)
		must(0, d2.e.trimCache(ctx)) // both opened just now
		openedAgo(t, d2, ida, 3*time.Hour)
		openedAgo(t, d2, idb, 2*time.Hour)
		d2.e.SetCacheLimit(1) // neither fits; the newest stays anyway
		must(0, d2.e.trimCache(ctx))
		if !live(d2.v, idb) || live(d2.v, ida) {
			t.Fatal("wrong note cleared")
		}
	})
	t.Run("opening a cached note again makes it the newest", func(t *testing.T) {
		_, _, d2, ida, idb := cachedPair(t)
		openedAgo(t, d2, ida, 3*time.Hour)
		openedAgo(t, d2, idb, 2*time.Hour)
		must(0, d2.e.Open(ctx, ida))
		openedAgo(t, d2, ida, 90*time.Minute)
		must(0, d2.e.trimCache(ctx))
		if !live(d2.v, ida) || live(d2.v, idb) {
			t.Fatal("the order did not follow opening")
		}
	})
	t.Run("unsynced changes are never cleared", func(t *testing.T) {
		a, d1, d2, ida, idb := cachedPair(t)
		openedAgo(t, d2, ida, 3*time.Hour)
		openedAgo(t, d2, idb, 2*time.Hour)
		appendTo(t, d2.v, ida, "unsynced\n")
		must(0, d2.e.trimCache(ctx))
		if !live(d2.v, ida) || text(t, d2.v, ida) != "note a\nunsynced\n" {
			t.Fatal("an unsynced cached note was cleared")
		}
		noWaiting(t, d2.sync(t))
		must(0, d2.e.trimCache(ctx))
		if live(d2.v, ida) || text(t, a.v, ida) != "note a\nunsynced\n" {
			t.Fatal("not cleared once synced")
		}
		settle(t, a, d1, d2)
	})
	t.Run("offline: nothing is cleared", func(t *testing.T) {
		_, _, d2, ida, idb := cachedPair(t)
		openedAgo(t, d2, ida, 3*time.Hour)
		openedAgo(t, d2, idb, 2*time.Hour)
		d2.net.down = true
		must(0, d2.e.trimCache(ctx))
		if !live(d2.v, ida) || !live(d2.v, idb) {
			t.Fatal("cleared while the atrium was out of reach")
		}
		d2.net.down = false
		must(0, d2.e.trimCache(ctx))
		if live(d2.v, ida) {
			t.Fatal("not cleared once back online")
		}
	})
	t.Run("opened offline: queued, and cached once here", func(t *testing.T) {
		a := newAtrium(t)
		d1, d2 := a.device(t), a.deviceWith(t, nil)
		d2.e.OnlineOnly = map[string]bool{KindMarkdown: true}
		g := must(d1.v.CreateNote("a.md", []byte("note a\n")))
		d1.sync(t)
		d2.sync(t)
		d2.net.down = true
		if err := d2.e.Open(ctx, g.ID); !errors.Is(err, ErrQueued) {
			t.Fatalf("offline: %v", err)
		}
		d2.net.down = false
		d2.sync(t)
		if !live(d2.v, g.ID) {
			t.Fatal("not downloaded at the next sync")
		}
		if _, ok := must(d2.e.rec.cached())[g.ID]; !ok {
			t.Fatal("not cached")
		}
	})
	t.Run("a download keeps it for good", func(t *testing.T) {
		_, _, d2, ida, idb := cachedPair(t)
		must(0, d2.e.Download(ctx, ida))
		openedAgo(t, d2, idb, 2*time.Hour)
		d2.e.SetCacheLimit(1)
		must(0, d2.e.trimCache(ctx))
		if !live(d2.v, ida) {
			t.Fatal("a downloaded note was cleared")
		}
		if _, ok := must(d2.e.rec.cached())[ida]; ok {
			t.Fatal("still cached")
		}
	})
	t.Run("deleted everywhere or cleared by hand: dropped from the list", func(t *testing.T) {
		a, d1, d2, ida, idb := cachedPair(t)
		must(0, d1.v.Trash(ida))
		d1.sync(t)
		d2.sync(t)
		must(0, d2.e.Clear(ctx, idb))
		must(0, d2.e.trimCache(ctx))
		if m := must(d2.e.rec.cached()); len(m) != 0 {
			t.Fatalf("left: %v", m)
		}
		settle(t, a, d1, d2)
	})
	t.Run("moved on another device while cached", func(t *testing.T) {
		a, d1, d2, ida, idb := cachedPair(t)
		must(0, d1.v.Move(ida, "sub"))
		d1.sync(t)
		d2.sync(t)
		openedAgo(t, d2, ida, 3*time.Hour)
		openedAgo(t, d2, idb, 2*time.Hour)
		must(0, d2.e.trimCache(ctx))
		if live(d2.v, ida) {
			t.Fatal("not cleared after the move")
		}
		must(0, d2.e.Open(ctx, ida))
		if g := must(d2.v.Get(ida)); g.Note.Path != "sub/a.md" {
			t.Fatalf("came back at %s", g.Note.Path)
		}
		settle(t, a, d1, d2)
	})
}

func TestNotHereAndFullSync(t *testing.T) {
	ctx := context.Background()
	a, d1, d2, id := onlineOnly(t)
	gone := must(d1.v.CreateNote("sub/gone.md", []byte("g\n")))
	d1.sync(t)
	d2.sync(t)
	list := must(d2.e.NotHereList())
	if len(list) != 2 || list[0].ID != id || list[0].Path != "n.md" || list[0].Kind != KindMarkdown || list[0].Downloading {
		t.Fatalf("%+v", list)
	}
	// Moved and deleted elsewhere: the list follows the atrium.
	must(0, d1.v.Move(id, "moved"))
	must(0, d1.v.Trash(gone.ID))
	d1.sync(t)
	d2.sync(t)
	list = must(d2.e.NotHereList())
	if len(list) != 1 || list[0].Path != "moved/n.md" {
		t.Fatalf("after a move and a delete: %+v", list)
	}
	// Full sync, chosen offline: everything not here comes at the next pass.
	d2.net.down = true
	d2.e.SetOnlineOnly(map[string]bool{})
	must(0, d2.e.WantAll())
	if l := must(d2.e.NotHereList()); len(l) != 1 || !l[0].Downloading {
		t.Fatalf("not queued: %+v", l)
	}
	d2.net.down = false
	noWaiting(t, d2.sync(t))
	if !live(d2.v, id) || len(must(d2.e.NotHereList())) != 0 {
		t.Fatal("Full sync left a note on the atrium only")
	}
	if _, ok := must(d2.e.rec.cached())[id]; ok {
		t.Fatal("Full sync left a note cached")
	}
	// New notes now arrive whole.
	g := must(d1.v.CreateNote("new.md", []byte("new\n")))
	d1.sync(t)
	d2.sync(t)
	if !live(d2.v, g.ID) {
		t.Fatal("a new note stayed online-only after Full sync")
	}
	if _, err := d2.e.Search(ctx, "new"); err == nil {
		t.Fatal("an atrium with no search index answered a search")
	}
	settle(t, a, d1, d2)
}
