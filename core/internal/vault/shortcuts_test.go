package vault

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestWindowsShortcut(t *testing.T) {
	for name, want := range map[string]bool{
		"a.lnk": true, "B.URL": true, "Desktop.ini": true, "x/y/desktop.ini": true, "a.scf": true, "a.lnk.": true, "a.library-ms": true,
		"a.md": false, "lnk": false, "my desktop.ini notes.pdf": false, "url.png": false, "links.pdf": false,
	} {
		if WindowsShortcut(name) != want {
			t.Errorf("%s: want %v", name, want)
		}
	}
}

// A device can't put a Windows shortcut in the vault, beside a note, alone or as a kept copy.
func TestSyncBringsNoWindowsShortcuts(t *testing.T) {
	v, root := open(t)
	id := "aaaaaaaaaaaaaaaaaaaaaaaaaa"
	note, lnk := stage(t, v, "text"), stage(t, v, "[InternetShortcut]\nIconFile=\\\\elsewhere\\x")
	for _, name := range []string{"a.url", "a.LNK", "desktop.ini"} {
		want := Group{Note: &File{"a.md", note}, Files: []File{{name, lnk}}}
		if _, err := v.Apply(id, 0, want); !errors.Is(err, ErrShortcut) || !errors.Is(err, ErrBadPath) {
			t.Fatalf("%s: %v", name, err)
		}
		if _, err := v.AddCandidate(id, want, "dev", EditedAfterDelete); !errors.Is(err, ErrShortcut) {
			t.Fatalf("%s as a kept copy: %v", name, err)
		}
		if err := v.AddReplaced(id, want, "dev"); !errors.Is(err, ErrShortcut) {
			t.Fatalf("%s as a replaced copy: %v", name, err)
		}
	}
	if _, err := v.ImportFile("x.url", strings.NewReader("x")); !errors.Is(err, ErrShortcut) {
		t.Fatalf("imported: %v", err)
	}
	ents, _ := os.ReadDir(root)
	for _, e := range ents {
		if e.Name() != ".ids" {
			t.Fatalf("%s was written", e.Name())
		}
	}
}

// A shortcut a person put in the vault stays where it is and is not taken up as a file of the vault's.
func TestAScanLeavesShortcutsAlone(t *testing.T) {
	v, root := open(t)
	old := time.Now().Add(-time.Hour)
	for _, n := range []string{"site.url", "pic.png"} {
		p := filepath.Join(root, n)
		if err := os.WriteFile(p, []byte(n), 0o600); err != nil {
			t.Fatal(err)
		}
		os.Chtimes(p, old, old)
	}
	if _, _, err := v.Rescan(); err != nil {
		t.Fatal(err)
	}
	gs, _ := v.List()
	if len(gs) != 1 || gs[0].Files[0].Path != "pic.png" || read(t, root, "site.url") != "site.url" {
		t.Fatalf("%+v", gs)
	}
}

// A vault from before may hold one: it can still be renamed, and its note edited and deleted.
func TestAShortcutAlreadyHereStays(t *testing.T) {
	v, _ := open(t)
	g := must(v.CreateNote("a.md", []byte("one")))
	lnk := stage(t, v, "link")
	g.Files = []File{{"a.url", lnk}}
	if err := os.WriteFile(filepath.Join(v.Root(), "a.url"), []byte("link"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := v.save(&g); err != nil {
		t.Fatal(err)
	}
	g, err := v.Apply(g.ID, g.Rev, Group{Note: &File{"b.md", stage(t, v, "two")}, Files: []File{{"b.url", lnk}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := v.Apply(g.ID, g.Rev, Group{Note: g.Note, Files: []File{{"b.url", stage(t, v, "another link")}}}); !errors.Is(err, ErrShortcut) {
		t.Fatalf("its content changed by a device: %v", err)
	}
	if err := v.TrashKeeping(g.ID, 1, "dev"); err != nil {
		t.Fatal(err)
	}
	if cs, _ := v.ListCandidates(); len(cs) != 1 {
		t.Fatalf("%d kept copies", len(cs))
	}
}
