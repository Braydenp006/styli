package syncdev

import (
	"context"
	"errors"
	"testing"

	"styli/core/internal/atomicfile"
)

// Engine.Download: bringing a note that is not on this device here.

// onlineOnly makes an atrium and two devices; d2 keeps Markdown online-only,
// so the note d1 made is not on d2.
func onlineOnly(t *testing.T) (*atrium, *device, *device, string) {
	t.Helper()
	a := newAtrium(t)
	d1, d2 := a.device(t), a.deviceWith(t, nil)
	d2.e.OnlineOnly = map[string]bool{KindMarkdown: true}
	g := must(d1.v.CreateNote("n.md", []byte("n\n")))
	d1.sync(t)
	d2.sync(t)
	if live(d2.v, g.ID) {
		t.Fatal("pulled")
	}
	return a, d1, d2, g.ID
}

func TestDownload(t *testing.T) {
	t.Run("online-only, then syncs both ways", func(t *testing.T) {
		a, d1, d2, id := onlineOnly(t)
		write(t, d1.v, id, "newer\n")
		d1.sync(t)
		d2.sync(t)
		if err := d2.e.Download(context.Background(), id); err != nil {
			t.Fatal(err)
		}
		if text(t, d2.v, id) != "newer\n" || cleared(t, d2, id) {
			t.Fatal("not downloaded")
		}
		appendTo(t, d2.v, id, "from d2\n")
		noWaiting(t, d2.sync(t))
		if text(t, a.v, id) != "newer\nfrom d2\n" {
			t.Fatal("an edit after downloading was not sent")
		}
		if err := d2.e.Download(context.Background(), id); err != nil {
			t.Fatal("asking again:", err)
		}
		settle(t, a, d1, d2)
	})
	t.Run("cleared from here, edited there", func(t *testing.T) {
		// The copy in this device's trash comes back and the newer version is
		// pulled over it: nothing is deleted, and nothing old is sent.
		a, d1, d2, g := synced(t)
		must(0, d1.e.Clear(context.Background(), g.ID))
		appendTo(t, d2.v, g.ID, "newer\n")
		d2.sync(t)
		d1.sync(t)
		if err := d1.e.Download(context.Background(), g.ID); err != nil {
			t.Fatal(err)
		}
		if text(t, d1.v, g.ID) != "n\nnewer\n" || text(t, a.v, g.ID) != "n\nnewer\n" || inTrash(t, d1.v, g.ID) || cleared(t, d1, g.ID) {
			t.Fatalf("here %q, atrium %q", text(t, d1.v, g.ID), text(t, a.v, g.ID))
		}
		settle(t, a, d1, d2)
	})
	t.Run("queued while offline", func(t *testing.T) {
		a, d1, d2, id := onlineOnly(t)
		d2.net.down = true
		if err := d2.e.Download(context.Background(), id); !errors.Is(err, ErrQueued) {
			t.Fatalf("offline: %v", err)
		}
		if live(d2.v, id) || !must(d2.e.rec.base(id)).Wanted {
			t.Fatal("not queued")
		}
		write(t, d1.v, id, "meanwhile\n")
		d1.sync(t)
		d2.build() // a restart keeps the queue
		d2.net.down = false
		d2.e.OnlineOnly = map[string]bool{KindMarkdown: true}
		noWaiting(t, d2.sync(t))
		if text(t, d2.v, id) != "meanwhile\n" {
			t.Fatal("the queued download did not run")
		}
		settle(t, a, d1, d2)
	})
	t.Run("deleted everywhere", func(t *testing.T) {
		_, d1, d2, id := onlineOnly(t)
		d1.v.Trash(id)
		d1.sync(t)
		d2.sync(t)
		if err := d2.e.Download(context.Background(), id); err == nil || errors.Is(err, ErrQueued) {
			t.Fatalf("a deleted note: %v", err)
		}
		if live(d2.v, id) || inTrash(t, d2.v, id) {
			t.Fatal("brought here")
		}
	})
	t.Run("deleted while queued", func(t *testing.T) {
		_, d1, d2, id := onlineOnly(t)
		d2.net.down = true
		must(0, func() error {
			if err := d2.e.Download(context.Background(), id); !errors.Is(err, ErrQueued) {
				return err
			}
			return nil
		}())
		d1.v.Trash(id)
		d1.sync(t)
		d2.net.down = false
		d2.sync(t)
		d2.sync(t)
		b := must(d2.e.rec.base(id))
		if live(d2.v, id) || b.Wanted || b.There == nil || !b.There.Deleted {
			t.Fatalf("base %+v", b)
		}
	})
	t.Run("not a note here", func(t *testing.T) {
		_, _, d2, _ := onlineOnly(t)
		if err := d2.e.Download(context.Background(), "nope"); err == nil {
			t.Fatal("an unknown ID was accepted")
		}
	})
}

// A crash at any write of a download leaves it queued or done, never lost:
// after the restart, the next pass finishes it.
func TestDownloadCrashes(t *testing.T) {
	for k := 1; ; k++ {
		a, d1, d2, id := onlineOnly(t)
		var crashedNow bool
		func() {
			defer func() {
				atomicfile.SetBeforeWrite(nil)
				if r := recover(); r != nil {
					if _, ok := r.(crashed); !ok {
						panic(r)
					}
					crashedNow = true
				}
			}()
			d2.writes(k)
			if err := d2.e.Download(context.Background(), id); err != nil {
				t.Fatalf("crash point %d: %v", k, err)
			}
		}()
		if !crashedNow {
			if k == 1 {
				t.Fatal("Download wrote nothing")
			}
			t.Logf("%d crash points", k-1)
			return
		}
		d2.build()
		if b := must(d2.e.rec.base(id)); !live(d2.v, id) && !b.Wanted {
			// Died before the wish was saved: nothing was asked for, so it is asked again.
			if !b.Cleared {
				t.Fatalf("crash point %d: the note is neither here nor cleared", k)
			}
			must(0, d2.e.Download(context.Background(), id))
		}
		noWaiting(t, d2.sync(t))
		if text(t, d2.v, id) != "n\n" || cleared(t, d2, id) {
			t.Fatalf("crash point %d: not downloaded after the restart", k)
		}
		settle(t, a, d1, d2)
	}
}

// An ink notebook made on another device arrives online-only and downloads whole.
func TestDownloadNotebook(t *testing.T) {
	withNotebooks(t)
	a := newAtrium(t)
	d1, d2 := a.device(t), a.deviceWith(t, nil)
	d2.e.OnlineOnly = map[string]bool{KindInk: true}
	n1, n2 := nb{t, d1.v}, nb{t, d2.v}
	n1.put("N.ink/page-001.stylog", inkPage("first page"))
	id := n1.group("N.ink").ID
	d1.sync(t)
	noWaiting(t, d2.sync(t))
	if live(d2.v, id) || !must(d2.e.rec.base(id)).OnlineOnly {
		t.Fatal("not online-only")
	}
	if err := d2.e.Download(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	if n2.read("N.ink/page-001.stylog") != inkPage("first page") {
		t.Fatal("not downloaded")
	}
	settle(t, a, d1, d2)
}
