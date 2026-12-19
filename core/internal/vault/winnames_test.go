package vault

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestPortableName(t *testing.T) {
	for name, ok := range map[string]bool{
		"Notes.md": true, "con.txt.md": false, "CON.md": false, "con": false, "Con .md": false, "NUL.tar.gz": false,
		"COM1.md": false, "lpt9.md": false, "COM¹.md": false, "COM10.md": true, "Console.md": true, "CONx.md": true,
		"Notes.": false, "Notes ": false, "a<b.md": false, `a"b.md`: false, "a|b.md": false, "a?.md": false, "a*.md": false,
		"tab\there.md": false, "café.md": true, ".hidden.md": true, "": false,
		"CONIN$": false, "conout$.md": false, "CONOUT$.txt.md": false, "CONIN.md": true, "$CONOUT.md": true,
	} {
		if portableName(name) != ok {
			t.Errorf("%q: want %v", name, ok)
		}
	}
	for in, want := range map[string]string{"CON.md": "CON-1.md", "nul": "nul-1", "Notes.": "Notes", "a?b.md": "a-b.md", "Con .md": "Con-1.md", "...": "-", "CONOUT$.md": "CONOUT$-1.md"} {
		if got := portableFix(in); got != want || !portableName(got) {
			t.Errorf("fix %q: %q, want %q", in, got, want)
		}
	}
}

// The vault makes no name Windows can't use, on any OS.
func TestVaultRefusesNamesWindowsCannotUse(t *testing.T) {
	v, _ := open(t)
	for _, p := range []string{"CON.md", "aux/n.md", "Notes./n.md", "what?.md"} {
		if _, err := v.CreateNote(p, []byte("x")); !errors.Is(err, ErrNotPortable) || !errors.Is(err, ErrBadPath) {
			t.Errorf("%s: %v", p, err)
		}
	}
	g := must(v.CreateNote("fine.md", []byte("x")))
	if err := v.Move(g.ID, "nul"); !errors.Is(err, ErrNotPortable) {
		t.Fatalf("move: %v", err)
	}
}

// Notes an older build let in (or that were copied in) are renamed at atrium start, and a Windows vault won't touch them.
func TestRenameUnportable(t *testing.T) {
	v, root := open(t)
	for name, body := range map[string]string{"CON.md": "device", "Old./n.md": "trailing dot", "lpt1/inside.md": "in a folder", "lpt1/two.md": "also", "Draft.md ": "a file"} {
		must2(0, 0, os.MkdirAll(filepath.Dir(filepath.Join(root, name)), 0o755))
		must2(0, 0, os.WriteFile(filepath.Join(root, name), []byte(body), 0o600))
	}
	must(v.CreateNote("CON-1.md", []byte("already there")))
	must2(v.Rescan())

	w := must(Open(root))
	w.ActAsWindows()
	if _, err := w.abs("CON.md"); !errors.Is(err, ErrNotPortable) {
		t.Fatalf("a Windows vault read CON.md: %v", err)
	}

	done, err := v.RenameUnportable()
	if err != nil || len(done) != 5 {
		t.Fatalf("%v %+v", err, done)
	}
	var names []string
	for _, g := range must(v.List()) {
		p := g.all()[0].Path
		if g.Note != nil {
			p = g.Note.Path
		}
		names = append(names, p)
		if !portablePath(p) {
			t.Errorf("%s is still there", p)
		}
	}
	slices.Sort(names)
	if !slices.Equal(names, []string{"CON-1-1.md", "CON-1.md", "Draft.md-1", "Old/n.md", "lpt1-1/inside.md", "lpt1-1/two.md"}) {
		t.Fatalf("names: %v", names)
	}
	if again, err := v.RenameUnportable(); err != nil || len(again) != 0 {
		t.Fatalf("second run: %v %+v", err, again)
	}
}
