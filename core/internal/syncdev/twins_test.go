package syncdev

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"styli/core/internal/vault"
)

// Notes whose names differ only in case ("t1.md", "T1.md"), which most devices
// cannot hold side by side.

func notePaths(t *testing.T, v *vault.Vault) []string {
	t.Helper()
	var out []string
	for _, g := range must(v.List()) {
		out = append(out, g.Note.Path)
	}
	slices.Sort(out)
	return out
}

func TestTwinsMadeOffline(t *testing.T) {
	// Two devices make "a.md" and "A.md" while apart: the second to sync is
	// refused the name and renames its own; both texts reach everyone.
	a := newAtrium(t)
	d1, d2 := a.deviceWith(t, nil), a.deviceWith(t, nil)
	must(d1.v.CreateNote("a.md", []byte("from d1\n")))
	must(d2.v.CreateNote("A.md", []byte("from d2\n")))
	noWaiting(t, d1.sync(t))
	d2.sync(t) // renamed here, sent on the next pass
	noWaiting(t, d2.sync(t))
	d1.sync(t)
	settle(t, a, d1, d2)
	got := notePaths(t, a.v)
	if len(got) != 2 || strings.EqualFold(got[0], got[1]) {
		t.Fatalf("atrium: %v", got)
	}
	all := everything(t, a.v)
	if !strings.Contains(all, "from d1") || !strings.Contains(all, "from d2") {
		t.Fatal("a text was lost")
	}
}

func TestAtriumRenamesTwins(t *testing.T) {
	// The devices have T1.md; a twin t1.md then lands on the atrium (made by an
	// older build), and T1 is edited there. The atrium renames T1, the note
	// changed most recently; a device that edited T1 while away gets the rename
	// and keeps its edit, and a device that holds T1 moves it aside to take t1.
	a := newAtrium(t)
	twin := must(a.v.CreateNote("T1.md", []byte("second\n")))
	d1, d2 := a.deviceWith(t, nil), a.deviceWith(t, nil)
	d1.sync(t)
	d2.sync(t)
	appendTo(t, d2.v, twin.ID, "edited on d2\n") // d2 is away from here on

	if _, err := os.Stat(filepath.Join(a.v.Root(), "t1.md")); err == nil {
		t.Skip("this disk cannot hold names that differ only in case")
	}
	if err := os.WriteFile(filepath.Join(a.v.Root(), "t1.md"), []byte("first\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	must2(a.v.Rescan())
	write(t, a.v, twin.ID, "second\nedited on the atrium\n")
	done := must(a.v.RenameTwins())
	if len(done) != 1 || done[0].ID != twin.ID || done[0].To != "T1-1.md" {
		t.Fatalf("renamed: %+v", done)
	}
	noWaiting(t, d1.sync(t))
	if got := notePaths(t, d1.v); !slices.Equal(got, []string{"T1-1.md", "t1.md"}) {
		t.Fatalf("d1: %v", got)
	}
	d2.sync(t) // t1.md waits while T1, edited here, is in its way; T1 merges and moves
	noWaiting(t, d2.sync(t))
	d1.sync(t)
	settle(t, a, d1, d2)
	got := text(t, a.v, twin.ID)
	if !strings.Contains(got, "edited on d2") || !strings.Contains(got, "edited on the atrium") || must(a.v.Get(twin.ID)).Note.Path != "T1-1.md" {
		t.Fatalf("atrium: %q at %s", got, must(a.v.Get(twin.ID)).Note.Path)
	}
	if !slices.Contains(notePaths(t, d2.v), "t1.md") {
		t.Fatalf("d2: %v", notePaths(t, d2.v))
	}
}
