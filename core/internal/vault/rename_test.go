package vault

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRenameNoteKeepsAttachedFiles(t *testing.T) {
	v, root := open(t)
	g := must(v.CreateNote("Audire/Dec 13 14.02.md", []byte("note")))
	must(v.AddFile(g.ID, "Dec 13 14.02.opus", strings.NewReader("audio")))
	p, err := v.RenameNote(g.ID, "  Team standup.md ")
	if err != nil || p != "Audire/Team standup.md" {
		t.Fatalf("got %q, %v", p, err)
	}
	for _, f := range []string{"Audire/Team standup.md", "Audire/Dec 13 14.02.opus"} {
		if _, err := os.Stat(filepath.Join(root, f)); err != nil {
			t.Errorf("%s missing: %v", f, err)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "Audire/Dec 13 14.02.md")); err == nil {
		t.Error("old note file left behind")
	}
	b, _, err := v.ReadNote(g.ID)
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != "note" {
		t.Errorf("note reads %q", b)
	}
	v2, err := Open(root) // the record holds the new path
	if err != nil {
		t.Fatal(err)
	}
	gs := must(v2.List())
	if len(gs) != 1 || gs[0].Note.Path != "Audire/Team standup.md" || len(gs[0].Files) != 1 {
		t.Fatalf("after reopening: %+v", gs)
	}
}

func TestRenameNoteRefusals(t *testing.T) {
	v, root := open(t)
	g := must(v.CreateNote("a/n.md", []byte("note")))
	must(v.CreateNote("a/taken.md", []byte("other")))
	for _, name := range []string{"", "  ", "x/y", `a:b`, ".hidden", "trailing."} {
		if _, err := v.RenameNote(g.ID, name); !errors.Is(err, ErrBadPath) {
			t.Errorf("%q: want ErrBadPath, got %v", name, err)
		}
	}
	if _, err := v.RenameNote(g.ID, "taken"); !errors.Is(err, ErrExists) {
		t.Fatalf("want ErrExists, got %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "a/n.md")); err != nil {
		t.Fatal("note moved even though the rename was refused")
	}
	if p, err := v.RenameNote(g.ID, "n"); err != nil || p != "a/n.md" {
		t.Fatalf("same name: %q, %v", p, err)
	}
	if _, err := v.RenameNote("nope", "x"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
}
