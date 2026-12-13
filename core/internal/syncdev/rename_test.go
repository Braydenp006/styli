package syncdev

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A recording's note renamed on one device (Audire's Rename) arrives renamed on the others, with its audio beside it
// under its old name, and an edit made meanwhile on another device is kept.
func TestRenamedNoteTravels(t *testing.T) {
	a := newAtrium(t)
	d1, d2 := a.deviceWith(t, nil), a.deviceWith(t, nil) // the real merge: the two devices change the note at once
	g := must(d1.v.CreateNote("Audire/Dec 13 14.02.md", []byte("one\n")))
	must(d1.v.AddFile(g.ID, "Dec 13 14.02.opus", strings.NewReader("audio")))
	noWaiting(t, d1.sync(t))
	noWaiting(t, d2.sync(t))

	if _, err := d1.v.RenameNote(g.ID, "Team standup"); err != nil {
		t.Fatal(err)
	}
	write(t, d2.v, g.ID, "one\ntwo\n")
	d1.sync(t)
	d2.sync(t)
	d1.sync(t)
	for _, d := range []*device{d1, d2} {
		got := must(d.v.Get(g.ID))
		if got.Note.Path != "Audire/Team standup.md" || len(got.Files) != 1 || got.Files[0].Path != "Audire/Dec 13 14.02.opus" {
			t.Fatalf("%+v", got)
		}
		if s := text(t, d.v, g.ID); s != "one\ntwo\n" {
			t.Fatalf("edit lost: %q", s)
		}
		if _, err := os.Stat(filepath.Join(d.v.Root(), "Audire/Dec 13 14.02.md")); err == nil {
			t.Fatal("old note file left behind")
		}
	}
}
