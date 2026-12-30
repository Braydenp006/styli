package vault

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Names that differ only in case ("t1.md", "T1.md") are refused, and twins
// made before that are renamed "Name-1.md" by the atrium.

func TestTwinNamesAreRefused(t *testing.T) {
	v, root := open(t)
	a := must(v.CreateNote("Folder/t1.md", []byte("a")))
	if _, err := v.CreateNote("Folder/T1.md", []byte("b")); !errors.Is(err, ErrExists) {
		t.Fatalf("create: %v", err)
	}
	must(v.ImportFile("Folder/doc.pdf", strings.NewReader("x")))
	if _, err := v.ImportFile("Folder/Doc.PDF", strings.NewReader("y")); !errors.Is(err, ErrExists) {
		t.Fatalf("import: %v", err)
	}
	// Moving another note into a folder with its twin.
	b := must(v.CreateNote("T1.md", []byte("b")))
	if err := v.Move(b.ID, "Folder"); !errors.Is(err, ErrExists) {
		t.Fatalf("move: %v", err)
	}
	// Renaming another note to a twin name.
	want := b
	want.Note = &File{"Folder/T1.md", b.Note.Version}
	if _, err := v.Apply(b.ID, b.Rev, want); !errors.Is(err, ErrExists) {
		t.Fatalf("rename: %v", err)
	}
	if foldsCase(t, root) {
		return // the rest needs a disk that keeps names differing in case apart
	}
	// Changing only the case of its own name is fine.
	a = must(v.Get(a.ID))
	want = a
	want.Note = &File{"Folder/T1.md", a.Note.Version}
	if _, err := v.Apply(a.ID, a.Rev, want); err != nil {
		t.Fatalf("own case: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "Folder", "T1.md")); err != nil {
		t.Fatal(err)
	}
}

func TestRenameTwins(t *testing.T) {
	v, root := open(t)
	if foldsCase(t, root) {
		t.Skip("twins cannot be made on a disk that ignores case")
	}
	first := must(v.CreateNote("t1.md", []byte("first")))
	// Twins made outside the vault, as an older atrium let them in.
	for name, body := range map[string]string{"T1.md": "second", "t1.MD": "third"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	must(v.CreateNote("T1-1.md", []byte("already there")))
	must2(v.Rescan())

	done, err := v.RenameTwins()
	if err != nil || len(done) != 2 {
		t.Fatalf("%v %+v", err, done)
	}
	var names []string
	for _, g := range must(v.List()) {
		names = append(names, g.Note.Path)
	}
	slices.Sort(names)
	if !slices.Equal(names, []string{"T1-1.md", "T1-2.md", "t1-3.MD", "t1.md"}) && !slices.Equal(names, []string{"T1-1.md", "T1-3.md", "t1-2.MD", "t1.md"}) {
		t.Fatalf("names: %v", names)
	}
	if text, _, _ := v.ReadNote(first.ID); string(text) != "first" || must(v.Get(first.ID)).Note.Path != "t1.md" {
		t.Fatal("the oldest note did not keep its name")
	}
	var bodies []string
	for _, n := range names {
		bodies = append(bodies, string(must(os.ReadFile(filepath.Join(root, n)))))
	}
	slices.Sort(bodies)
	if !slices.Equal(bodies, []string{"already there", "first", "second", "third"}) {
		t.Fatalf("texts: %v", bodies)
	}
	// Running again (a restart, or one after a crash part way) changes nothing more.
	if done, err := v.RenameTwins(); err != nil || len(done) != 0 {
		t.Fatalf("again: %v %+v", err, done)
	}
}

// Two files of one note, as an older atrium let them in.
func TestRenameTwinsInOneNote(t *testing.T) {
	v, root := open(t)
	if foldsCase(t, root) {
		t.Skip("twins cannot be made on a disk that ignores case")
	}
	g := must(v.CreateNote("n.md", []byte("x")))
	must(v.AddFile(g.ID, "p.png", strings.NewReader("one")))
	must(v.AddFile(g.ID, "q.png", strings.NewReader("two, longer")))
	if err := os.Rename(filepath.Join(root, "q.png"), filepath.Join(root, "P.png")); err != nil {
		t.Fatal(err)
	}
	must2(v.Rescan())
	if !must(v.Get(g.ID)).HasTwins() {
		t.Fatal("no twins to begin with")
	}
	if done, err := v.RenameTwins(); err != nil || len(done) != 1 || done[0] != (Twin{g.ID, "P.png", "P-1.png"}) {
		t.Fatalf("%v %+v", err, done)
	}
	if g := must(v.Get(g.ID)); g.HasTwins() || g.Files[0].Path != "p.png" || string(must(os.ReadFile(filepath.Join(root, "P-1.png")))) != "two, longer" {
		t.Fatalf("%+v", g.Files)
	}
}

func must2[A, B any](a A, b B, err error) {
	if err != nil {
		panic(err)
	}
}

func TestRenamedOnlyInCaseOutsideTheApp(t *testing.T) {
	// On a disk that ignores case (Android, Windows, macOS) asking for t1.md
	// finds T1.md: the scan must still see a rename, not a note still there
	// beside a new one at T1.md.
	v, root := open(t)
	g := must(v.CreateNote("t1.md", []byte("text")))
	if err := os.Rename(filepath.Join(root, "t1.md"), filepath.Join(root, "T1.md")); err != nil {
		t.Fatal(err)
	}
	if foldsCase(t, root) {
		t.Skip("a rename that only changes case does nothing on this disk")
	}
	must2(v.Rescan())
	gs := must(v.List())
	if len(gs) != 1 || gs[0].ID != g.ID || gs[0].Note.Path != "T1.md" {
		t.Fatalf("after the rename: %+v", gs)
	}
	if ms := must(v.Missing()); len(ms) != 0 {
		t.Fatalf("missing: %+v", ms)
	}
}

// foldsCase says whether the disk at dir treats names differing only in case
// as one (Android's shared storage, Windows, macOS).
func foldsCase(t *testing.T, dir string) bool {
	t.Helper()
	p := filepath.Join(dir, ".case-probe")
	if err := os.WriteFile(p, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	defer os.Remove(p)
	_, err := os.Stat(filepath.Join(dir, ".CASE-PROBE"))
	return err == nil
}

// A push that only changes the case of a name goes through on a disk that takes both names for one file (a Mac's,
// Windows'), and never where they are two.
func TestApplyChangesOnlyTheCase(t *testing.T) {
	v, root := open(t)
	g := must(v.CreateNote("plan.md", []byte("x")))
	want := g
	want.Note = &File{"Plan.md", g.Note.Version}
	_, err := os.Lstat(filepath.Join(root, "PLAN.md"))
	oneName := err == nil
	if !oneName { // a second name for the same file is still another name here
		must(0, os.Link(filepath.Join(root, "plan.md"), filepath.Join(root, "Plan.md")))
		if _, err := v.Apply(g.ID, g.Rev, want); !errors.Is(err, ErrExists) {
			t.Fatalf("took a name in use: %v", err)
		}
		must(0, os.Remove(filepath.Join(root, "Plan.md")))
	}
	got, err := v.Apply(g.ID, g.Rev, want)
	if err != nil {
		t.Fatal(err)
	}
	es := must(os.ReadDir(root))
	var names []string
	for _, e := range es {
		if e.Name() != idsDir {
			names = append(names, e.Name())
		}
	}
	if len(names) != 1 || names[0] != "Plan.md" || got.Note.Path != "Plan.md" {
		t.Fatalf("one name for both %v: %v, record %+v", oneName, names, got.Note)
	}
	if ch := rescan(t, v); len(ch) != 0 {
		t.Fatalf("the scan found %+v", ch)
	}
}
