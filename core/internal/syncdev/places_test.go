package syncdev

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"styli/core/internal/vault"
)

var bg = context.Background()

func passes(d *device, n int) (err error) {
	for i := 0; i < n; i++ {
		err = d.e.Sync(bg)
	}
	return
}

// Notes whose place on the atrium changed, or whose record there went, while a device had no copy.

// A note removed from this device comes back where the atrium has it now, also when another note has its old name,
// and that is not taken for a rename made here. Stopped or cut off at any point, the next pass ends the same.
func TestDownloadWhereTheAtriumHasIt(t *testing.T) {
	for _, c := range []struct {
		name string
		then func(a *atrium, id string)
		at   []string
	}{
		{"renamed", func(a *atrium, id string) { must(a.v.RenameNote(id, "2026")) }, []string{"2026.md", "a.png", "b.png"}},
		{"moved", func(a *atrium, id string) { must(0, a.v.Move(id, "Old")) }, []string{"Old/n.md", "Old/a.png", "Old/b.png"}},
		{"moved and written on", func(a *atrium, id string) {
			must(0, a.v.Move(id, "Old"))
			write(t, a.v, id, "newer\n")
		}, []string{"Old/n.md", "Old/a.png", "Old/b.png"}},
	} {
		for _, kind := range []string{"stop", "request", "reply"} {
			t.Run(c.name+"/"+kind, func(t *testing.T) {
				for k := 1; ; k++ {
					a, d1, d2, id := attached(t)
					must(0, d1.e.Clear(bg, id))
					c.then(a, id)
					other := must(a.v.CreateNote("n.md", []byte("another\n")))
					d1.sync(t)
					d2.sync(t)
					must(0, d1.e.want(id))
					d1.net.reset()
					switch kind {
					case "stop":
						d1.writes(k)
					case "request":
						d1.net.dropReq = k
					case "reply":
						d1.net.dropReply = k
					}
					stopped, _ := d1.trySync()
					done := kind == "stop" && !stopped || kind != "stop" && d1.net.requests() < k
					settle(t, a, d1, d2)
					want := must(a.v.Get(id))
					var got []string
					for _, f := range allFiles(must(d1.v.Get(id))) {
						got = append(got, f.Path)
					}
					if fmt.Sprint(got) != fmt.Sprint(c.at) || !vault.SameState(want, must(d1.v.Get(id))) || cleared(t, d1, id) {
						t.Fatalf("%s %d: here %v, on the atrium %+v", kind, k, got, want)
					}
					if tree(t, d1.root)["n.md"] != "another\n" || must(a.v.Get(other.ID)).Note.Path != "n.md" {
						t.Fatalf("%s %d: the other note changed: %v", kind, k, tree(t, d1.root))
					}
					if done {
						return
					}
				}
			})
		}
	}
}

// Its new place is taken too, by a note not synced yet: both notes stay whole, that one under another name.
func TestDownloadToATakenPlace(t *testing.T) {
	a, d1, d2, g := synced(t)
	must(0, d1.e.Clear(bg, g.ID))
	must(a.v.RenameNote(g.ID, "2026"))
	d2.sync(t)
	mine := must(d1.v.CreateNote("2026.md", []byte("mine\n")))
	d1.e.Download(bg, g.ID)
	settle(t, a, d1, d2)
	for _, v := range []*vault.Vault{a.v, d1.v, d2.v} {
		s, _, _ := v.ReadNote(g.ID)
		m, _, _ := v.ReadNote(mine.ID)
		if string(s) != "n\n" || string(m) != "mine\n" || must(v.Get(g.ID)).Note.Path != "2026.md" {
			t.Fatalf("%q and %q: %v", s, m, tree(t, v.Root()))
		}
	}
}

// The same for a notebook, moved to another folder meanwhile.
func TestDownloadNotebookWhereTheAtriumHasIt(t *testing.T) {
	withNotebooks(t)
	w := newWorld(t)
	notebook(w)
	settle(t, w.a, w.devices()...)
	id := w.on(w.d1.v).group("Maths/N.ink").ID
	must(0, w.d1.e.Clear(bg, id))
	must(0, w.a.v.Move(id, "Old"))
	w.on(w.d2.v).put("Other/N.ink/page-001.stylog", inkPage("other"))
	settle(t, w.a, w.devices()...)
	must(0, w.d1.e.Download(bg, id))
	settle(t, w.a, w.devices()...)
	for _, v := range []*vault.Vault{w.a.v, w.d1.v, w.d2.v} {
		n := w.on(v)
		if g := n.group("Old/N.ink"); g.ID != id || n.read("Old/N.ink/page-003.stylog") != inkPage("three") {
			t.Fatalf("%+v", tree(t, v.Root()))
		}
	}
}

// Deleted everywhere while removed here: the download says so, as before.
func TestDownloadOfADeletedNote(t *testing.T) {
	a, d1, d2, g := synced(t)
	must(0, d1.e.Clear(bg, g.ID))
	trashOrFail(t, d2.v, g.ID)
	d2.sync(t)
	must(a.v.CreateNote("n.md", []byte("another\n")))
	if err := d1.e.Download(bg, g.ID); err == nil {
		t.Fatal("downloaded")
	}
	settle(t, a, d1, d2)
	if live(d1.v, g.ID) || live(a.v, g.ID) || tree(t, d1.root)["n.md"] != "another\n" {
		t.Fatal(tree(t, d1.root))
	}
}

// A note restored here into another folder comes back on the atrium there, though its old name is in use.
func TestRestoreElsewhereReachesTheAtrium(t *testing.T) {
	a, d1, d2, id := attached(t)
	trashOrFail(t, d2.v, id)
	settle(t, a, d1, d2)
	other := must(a.v.CreateNote("n.md", []byte("another\n")))
	must(0, d1.v.Restore(id, "Archive"))
	settle(t, a, d1, d2)
	for _, v := range []*vault.Vault{a.v, d1.v, d2.v} {
		holdsAll(t, v.Root(), v.Root(), "n\n", "A", "B", "another\n")
		if must(v.Get(id)).Note.Path != "Archive/n.md" || must(v.Get(other.ID)).Note.Path != "n.md" {
			t.Fatal(tree(t, v.Root()))
		}
	}
}

// A note that was never here, only on an atrium since rolled back: with nothing to defend here, the device takes over
// what the atrium has, and the note can be downloaded. Another device's newer version still gets its question.
func TestOnlineOnlyAfterRollback(t *testing.T) {
	only := map[string]bool{KindMarkdown: true}
	for _, keep := range []string{vault.KeepDevices, vault.KeepAtrium} {
		for _, gone := range []bool{false, true} { // the backup is older than the note
			t.Run(fmt.Sprintf("%s, gone %v", keep, gone), func(t *testing.T) {
				w := rollWorld(t)
				dir := w.a.backup(t)
				id, was := w.id, "line one\n"
				if gone {
					id, was = must(w.d1.v.CreateNote("New.md", []byte("newer\n"))).ID, ""
				} else {
					write(t, w.d1.v, id, "newer\n")
				}
				settle(t, w.a, w.devices()...)
				d3 := w.a.deviceWith(t, nil)
				start := func() { d3.build(); d3.e.OnlineOnly = only }
				d3.e.OnlineOnly = only
				d3.sync(t)
				w.rollTo(dir)
				start()
				passes(d3, 2)
				b := must(d3.e.rec.base(id))
				if b == nil || !b.Cleared || d3.e.doubts(b) || (b.There != nil && b.There.Deleted) != gone {
					t.Fatalf("%+v", b)
				}
				if r := w.report(d3); r != (vault.Differs{}) {
					t.Fatalf("a note with no copy here is no question: %+v", r)
				}
				passes(w.d1, 1)
				if w.report(w.d1) == (vault.Differs{}) {
					t.Fatal("the device with the newer version was not asked")
				}
				must(0, w.a.v.Choose(keep))
				for range 3 {
					w.syncAll()
					d3.sync(t)
				}
				want := was
				if keep == vault.KeepDevices {
					want = "newer\n"
				}
				err := d3.e.Download(bg, id)
				if want == "" {
					if err == nil || live(d3.v, id) {
						t.Fatalf("downloaded a note that is not there: %v", err)
					}
					return
				}
				if err != nil {
					t.Fatal(err)
				}
				if s, _, _ := d3.v.ReadNote(id); string(s) != want {
					t.Fatalf("%q, want %q", s, want)
				}
			})
		}
	}
}

// Asked for right after the rollback, before any pass.
func TestDownloadRightAfterRollback(t *testing.T) {
	w := rollWorld(t)
	dir := w.a.backup(t)
	write(t, w.d1.v, w.id, "newer\n")
	settle(t, w.a, w.devices()...)
	d3 := w.a.deviceWith(t, nil)
	d3.e.OnlineOnly = map[string]bool{KindMarkdown: true}
	d3.sync(t)
	w.rollTo(dir)
	d3.build()
	if err := d3.e.Download(bg, w.id); err != nil {
		t.Fatal(err)
	}
	if s, _, _ := d3.v.ReadNote(w.id); string(s) != "line one\n" {
		t.Fatalf("%q", s)
	}
}

// forgottenThere is a device that found a note deleted so long ago that the atrium has forgotten the delete.
func forgottenThere(t *testing.T) (*world, string) {
	w := rollWorld(t)
	dir := w.a.backup(t)
	trashOrFail(t, w.a.v, w.id)
	must(0, w.a.v.DeleteForever(w.id))
	must(w.a.v.CreateNote("Later.md", nil))
	c := must(w.d1.e.rec.cursor())
	c.Since = 0 // away so long that the feed no longer has it: a full check
	must(0, w.d1.e.rec.saveCursor(c))
	passes(w.d1, 2)
	if live(w.d1.v, w.id) {
		t.Fatal("still here")
	}
	return w, dir
}

// After a rollback brings such a note back, the person is asked, as with any other delete.
func TestForgottenDeleteAfterRollback(t *testing.T) {
	for _, keep := range []string{vault.KeepDevices, vault.KeepAtrium} {
		t.Run(keep, func(t *testing.T) {
			w, dir := forgottenThere(t)
			w.rollTo(dir)
			passes(w.d1, 2)
			if live(w.d1.v, w.id) || w.report(w.d1).Back != 1 {
				t.Fatalf("back here %v, report %+v", live(w.d1.v, w.id), w.report(w.d1))
			}
			must(0, w.a.v.Choose(keep))
			for range 3 {
				passes(w.d1, 1)
			}
			if back := keep == vault.KeepAtrium; live(w.d1.v, w.id) != back || live(w.a.v, w.id) != back {
				t.Fatalf("here %v, on the atrium %v", live(w.d1.v, w.id), live(w.a.v, w.id))
			}
		})
	}
}

// Without a rollback nothing is asked, whatever makes the device check everything again.
func TestForgottenDeleteIsNotAsked(t *testing.T) {
	w, _ := forgottenThere(t)
	for range 2 {
		c := must(w.d1.e.rec.cursor())
		c.Since = 0
		must(0, w.d1.e.rec.saveCursor(c))
		w.d1.build()
		passes(w.d1, 2)
		if r := w.report(w.d1); r != (vault.Differs{}) || live(w.d1.v, w.id) || w.d1.e.doubts(must(w.d1.e.rec.base(w.id))) {
			t.Fatalf("%+v", r)
		}
	}
}

// A base from before the number was kept still works as it did.
func TestForgottenDeleteOfAnOlderBuild(t *testing.T) {
	w, dir := forgottenThere(t)
	b := must(w.d1.e.rec.base(w.id))
	b.SeenAt = 0
	must(0, w.d1.e.rec.saveBase(w.id, *b))
	w.rollTo(dir)
	passes(w.d1, 3)
	for _, n := range w.d1.e.Status().Waiting {
		if n.ID == w.id {
			t.Fatalf("%+v", n)
		}
	}
}

// A crash at the last step of removing a note from this device only: it stays removed, and still follows the atrium.
func TestStoppedLateInClear(t *testing.T) {
	a, d1, d2, g := synced(t)
	rec := filepath.Join(d1.root, ".ids", g.ID)
	b := must(os.ReadFile(rec))
	must(0, d1.e.Clear(bg, g.ID))
	must(0, os.WriteFile(rec, b, 0o600))
	d1.build()
	appendTo(t, d2.v, g.ID, "after\n")
	settle(t, a, d1, d2)
	if live(d1.v, g.ID) || !cleared(t, d1, g.ID) || !inTrash(t, d1.v, g.ID) || !live(a.v, g.ID) {
		t.Fatal("not removed from this device only")
	}
	must(0, d1.e.Download(bg, g.ID))
	if s, _, _ := d1.v.ReadNote(g.ID); string(s) != "n\nafter\n" {
		t.Fatalf("%q", s)
	}
}

// A note moved by another program without its picture, on a device or on the atrium, syncs with the picture.
func TestMovedWithoutItsPicture(t *testing.T) {
	for _, there := range []bool{false, true} {
		for _, edited := range []bool{false, true} { // on the other device meanwhile
			a, d1, d2, id := attached(t)
			v, root := d1.v, d1.root
			if there {
				v, root = a.v, a.v.Root()
			}
			must(0, os.MkdirAll(filepath.Join(root, "b"), 0o700))
			must(0, os.Rename(filepath.Join(root, "n.md"), filepath.Join(root, "b", "n.md")))
			if edited {
				appendTo(t, d2.v, id, "more\n")
			}
			must2(v.Rescan())
			settle(t, a, d1, d2)
			for _, at := range []string{a.v.Root(), d1.root, d2.root} {
				f := tree(t, at)
				if len(f) != 3 || f["b/a.png"] != "A" || f["b/b.png"] != "B" || (f["b/n.md"] == "n\nmore\n") != edited {
					t.Fatalf("on the atrium %v, edited %v: %v", there, edited, f)
				}
			}
		}
	}
}
