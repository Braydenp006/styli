package syncdev

import (
	"testing"

	"styli/core/internal/vault"
)

// Online-only: notes of the kinds a device chose arrive as cleared, unfetched.

func TestKind(t *testing.T) {
	f := func(p string) []vault.File { return []vault.File{{Path: p, Version: "v"}} }
	for _, c := range []struct {
		g    vault.Group
		want string
	}{
		{vault.Group{Note: &vault.File{Path: "a.md"}, Files: f("a/photo.png")}, KindMarkdown},
		{vault.Group{Note: &vault.File{Path: "a.md"}, Files: f("a/source.PDF")}, KindMarkdown}, // converted: its Markdown is the note
		{vault.Group{Files: f("scan.pdf")}, KindPDF},
		{vault.Group{Dir: "N.ink", Files: f("N.ink/page-001.stylog")}, KindInk},
		{vault.Group{Dir: "N.ink", Files: f("N.ink/source.pdf")}, KindPDF},
	} {
		if got := Kind(c.g); got != c.want {
			t.Errorf("%+v: %s, want %s", c.g, got, c.want)
		}
	}
}

func TestOnlineOnlyArrivals(t *testing.T) {
	a := newAtrium(t)
	d1, d2 := a.device(t), a.device(t)
	d2.e.OnlineOnly = map[string]bool{KindMarkdown: true}
	old := must(d1.v.CreateNote("old.md", []byte("old\n")))
	d1.sync(t)
	d2.e.OnlineOnly = nil
	d2.sync(t) // held before the choice: stays a full copy
	d2.e.OnlineOnly = map[string]bool{KindMarkdown: true}

	g := must(d1.v.CreateNote("new.md", []byte("new\n")))
	mine := must(d2.v.CreateNote("mine.md", []byte("mine\n")))
	d1.sync(t)
	noWaiting(t, d2.sync(t))
	b := must(d2.e.rec.base(g.ID))
	if live(d2.v, g.ID) || b == nil || !b.Cleared || !b.OnlineOnly || b.Note.Path != "new.md" {
		t.Fatalf("not online-only: %+v", b)
	}
	if text(t, a.v, mine.ID) != "mine\n" || !live(d2.v, mine.ID) {
		t.Fatal("a note made here was not kept and sent")
	}

	write(t, d1.v, g.ID, "edited\n")
	write(t, d1.v, old.ID, "old, edited\n")
	d1.sync(t)
	noWaiting(t, d2.sync(t))
	if text(t, d2.v, old.ID) != "old, edited\n" {
		t.Fatal("a note already here stopped syncing")
	}
	b = must(d2.e.rec.base(g.ID))
	if live(d2.v, g.ID) || b.There == nil || b.There.Rev <= b.Rev {
		t.Fatalf("the atrium's edit was not noted: %+v", b.There)
	}

	d1.v.Trash(g.ID)
	d1.sync(t)
	noWaiting(t, d2.sync(t))
	if b := must(d2.e.rec.base(g.ID)); b.There == nil || !b.There.Deleted || inTrash(t, d2.v, g.ID) {
		t.Fatal("the delete everywhere was not noted, or reached a trash with no copy")
	}
	noWaiting(t, d1.sync(t))
}

func TestOnlineOnlyOtherKindsStillArrive(t *testing.T) {
	a := newAtrium(t)
	d1, d2 := a.device(t), a.device(t)
	d2.e.OnlineOnly = map[string]bool{KindInk: true, KindPDF: true}
	g := must(d1.v.CreateNote("n.md", []byte("n\n")))
	d1.sync(t)
	noWaiting(t, d2.sync(t))
	if text(t, d2.v, g.ID) != "n\n" {
		t.Fatal("a Markdown note was not pulled")
	}
}

// A never-synced copy of the same note (a vault copied before joining) is
// adopted as before, not left beside an online-only entry and sent twice.
func TestOnlineOnlyAdoptsACopyHere(t *testing.T) {
	a := newAtrium(t)
	d1, d2 := a.device(t), a.device(t)
	g := must(d1.v.CreateNote("same.md", []byte("same\n")))
	d1.sync(t)
	copyHere := must(d2.v.CreateNote("same.md", []byte("same\n")))
	d2.e.OnlineOnly = map[string]bool{KindMarkdown: true}
	noWaiting(t, d2.sync(t))
	if live(d2.v, copyHere.ID) || text(t, d2.v, g.ID) != "same\n" {
		t.Fatal("the copy here was not adopted")
	}
	if n := len(must(a.v.List())); n != 1 {
		t.Fatalf("the atrium holds %d notes", n)
	}
}
