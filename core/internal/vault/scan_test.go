package vault

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func write(t *testing.T, root, rel, content string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func rescan(t *testing.T, v *Vault) []Change {
	t.Helper()
	c, _, err := v.Rescan()
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestRescanModified(t *testing.T) {
	v, root := open(t)
	g := must(v.CreateNote("n.md", []byte("one")))
	if c := rescan(t, v); len(c) != 0 {
		t.Fatalf("app's own write looked like a change: %+v", c)
	}
	write(t, root, "n.md", "edited elsewhere")
	if c := rescan(t, v); !reflect.DeepEqual(c, []Change{{Modified, g.ID}}) {
		t.Fatalf("got %+v", c)
	}
	b, ver, _ := v.ReadNote(g.ID)
	if got := must(v.Get(g.ID)); string(b) != "edited elsewhere" || got.Note.Version != ver {
		t.Fatalf("record not updated: %+v", got)
	}
	if c := rescan(t, v); len(c) != 0 {
		t.Fatalf("second scan: %+v", c)
	}
}

func TestFreshVaultInstanceFindsNothingToDo(t *testing.T) {
	v, root := open(t)
	must(v.CreateNote("n.md", []byte("one")))
	must(v.ImportFile("p.pdf", strings.NewReader("pdf")))
	v2 := must(Open(root))
	if c := rescan(t, v2); len(c) != 0 {
		t.Fatalf("got %+v", c)
	}
}

func TestRescanMovedFileAndFolder(t *testing.T) {
	v, root := open(t)
	g := must(v.CreateNote("a/n.md", []byte("note")))
	must(v.AddFile(g.ID, "src.pdf", strings.NewReader("pdf")))
	h := must(v.CreateNote("x.md", []byte("loose")))

	if err := os.Rename(filepath.Join(root, "a"), filepath.Join(root, "renamed")); err != nil { // whole folder
		t.Fatal(err)
	}
	os.MkdirAll(filepath.Join(root, "y"), 0o755)
	if err := os.Rename(filepath.Join(root, "x.md"), filepath.Join(root, "y/x2.md")); err != nil { // one file, new name
		t.Fatal(err)
	}
	c := rescan(t, v)
	if !reflect.DeepEqual(c, []Change{{Moved, g.ID}, {Moved, h.ID}}) && !reflect.DeepEqual(c, []Change{{Moved, h.ID}, {Moved, g.ID}}) {
		t.Fatalf("got %+v", c)
	}
	got := must(v.Get(g.ID))
	if got.Note.Path != "renamed/n.md" || got.Files[0].Path != "renamed/src.pdf" {
		t.Fatalf("%+v", got)
	}
	if must(v.Get(h.ID)).Note.Path != "y/x2.md" {
		t.Fatal("renamed file lost its ID")
	}
	if len(must(v.List())) != 2 {
		t.Fatal("a move created a new group")
	}
}

func TestRescanMissingKeepsRecord(t *testing.T) {
	v, root := open(t)
	g := must(v.CreateNote("n.md", []byte("precious")))
	if err := os.Remove(filepath.Join(root, "n.md")); err != nil {
		t.Fatal(err)
	}
	if c := rescan(t, v); !reflect.DeepEqual(c, []Change{{WentMissing, g.ID}}) {
		t.Fatalf("got %+v", c)
	}
	if c := rescan(t, v); len(c) != 0 {
		t.Fatalf("reported twice: %+v", c)
	}
	m := must(v.Missing())
	if !reflect.DeepEqual(m, []MissingGroup{{g.ID, []string{"n.md"}}}) {
		t.Fatalf("got %+v", m)
	}
	if _, err := v.Get(g.ID); err != nil {
		t.Fatal("record was deleted")
	}
	write(t, root, "n.md", "precious") // restored
	if c := rescan(t, v); len(c) != 0 {
		t.Fatalf("restored file: %+v", c)
	}
	if m := must(v.Missing()); len(m) != 0 {
		t.Fatalf("still missing: %+v", m)
	}
}

func TestMissingIsReportedAgainAfterRestart(t *testing.T) {
	v, root := open(t)
	g := must(v.CreateNote("n.md", []byte("x")))
	os.Remove(filepath.Join(root, "n.md"))
	v2 := must(Open(root))
	if c := rescan(t, v2); !reflect.DeepEqual(c, []Change{{WentMissing, g.ID}}) {
		t.Fatalf("got %+v", c)
	}
}

func TestRescanAdoptsNewFilesAndIgnoresNoise(t *testing.T) {
	v, root := open(t)
	outside := t.TempDir()
	write(t, root, "Notes/new.md", "hello")
	write(t, root, "Notes/slides.pdf", "%PDF")
	write(t, root, "Notes/.hidden.md", "no")
	write(t, root, "Notes/backup.md~", "no")
	write(t, root, "Notes/x.md.swp", "no")
	write(t, root, ".git/config", "no")
	write(t, root, "Notes/.styli-tmp-123", "no")
	write(t, outside, "real.md", "no")
	if err := os.Symlink(filepath.Join(outside, "real.md"), filepath.Join(root, "link.md")); err != nil {
		t.Skip("symlinks unavailable:", err)
	}
	c := rescan(t, v)
	if len(c) != 2 || c[0].Kind != Added || c[1].Kind != Added {
		t.Fatalf("got %+v", c)
	}
	gs := must(v.List())
	var notes, pdfs int
	for _, g := range gs {
		if g.Note != nil && g.Note.Path == "Notes/new.md" {
			notes++
		}
		if g.Note == nil && len(g.Files) == 1 && g.Files[0].Path == "Notes/slides.pdf" {
			pdfs++
		}
	}
	if notes != 1 || pdfs != 1 || len(gs) != 2 {
		t.Fatalf("groups: %+v", gs)
	}
	if c := rescan(t, v); len(c) != 0 {
		t.Fatalf("second scan: %+v", c)
	}
}

func TestRescanSkipsFreshFiles(t *testing.T) {
	old := Settle
	Settle = time.Hour
	defer func() { Settle = old }()
	v, root := open(t)
	write(t, root, "new.md", "half writ")
	c, pending, err := v.Rescan()
	if err != nil || len(c) != 0 || !pending {
		t.Fatalf("changes %+v pending %v err %v", c, pending, err)
	}
	Settle = 0
	if c := rescan(t, v); len(c) != 1 || c[0].Kind != Added {
		t.Fatalf("got %+v", c)
	}
}

func TestEmptyFilesAreNeverMatchedAsMoves(t *testing.T) {
	v, root := open(t)
	g := must(v.CreateNote("a.md", nil))
	os.Remove(filepath.Join(root, "a.md"))
	write(t, root, "b.md", "") // a different empty file
	c := rescan(t, v)
	if len(c) != 2 || c[0].Kind != Added || c[1] != (Change{WentMissing, g.ID}) {
		t.Fatalf("got %+v", c)
	}
	if must(v.Get(g.ID)).Note.Path != "a.md" {
		t.Fatal("record moved onto an unrelated empty file")
	}
}

func TestIdenticalContentDoesNotShareAnID(t *testing.T) {
	v, root := open(t)
	g := must(v.CreateNote("orig.md", []byte("same text")))
	os.Remove(filepath.Join(root, "orig.md"))
	write(t, root, "copy1.md", "same text")
	write(t, root, "copy2.md", "same text")
	c := rescan(t, v)
	var moved, added int
	for _, ch := range c {
		switch ch.Kind {
		case Moved:
			moved++
			if ch.ID != g.ID {
				t.Error("moved the wrong group")
			}
		case Added:
			added++
		}
	}
	if moved != 1 || added != 1 || len(must(v.List())) != 2 {
		t.Fatalf("got %+v", c)
	}
}

func TestRescanLeavesInkNotebookFilesAlone(t *testing.T) {
	v, root := open(t)
	// The tablet app's layout: a notebook is a folder of page logs, a file.json and pictures.
	write(t, root, "Maths/Algebra.ink/page-001.stylog", "log1")
	write(t, root, "Maths/Algebra.ink/page-002.stylog", "log2")
	write(t, root, "Maths/Algebra.ink/pictures/abc.png", "png")
	write(t, root, "Maths/Algebra.ink/file.json", "{}")
	write(t, root, "Plain.md", "a note")
	write(t, root, "UPPER.INK/page-001.stylog", "log")
	c := rescan(t, v)
	if len(c) != 1 || c[0].Kind != Added {
		t.Fatalf("only the plain note should be adopted, got %+v", c)
	}
	if gs, _ := v.List(); len(gs) != 1 || gs[0].Note == nil || gs[0].Note.Path != "Plain.md" {
		t.Fatalf("groups: %+v", gs)
	}
	// Ink changing is no change to any group.
	write(t, root, "Maths/Algebra.ink/page-001.stylog", "log1 and more")
	if c := rescan(t, v); len(c) != 0 {
		t.Fatalf("ink writes counted as changes: %+v", c)
	}
}

func TestRescanStillFollowsRecordedFilesInsideAnInkFolder(t *testing.T) {
	v, root := open(t)
	g := must(v.ImportFile("Old.ink/source.pdf", strings.NewReader("pdf v1"))) // recorded before the folder rule existed
	write(t, root, "Old.ink/source.pdf", "pdf v2")
	if c := rescan(t, v); !reflect.DeepEqual(c, []Change{{Modified, g.ID}}) {
		t.Fatalf("a recorded file in an ink folder must still be tracked, got %+v", c)
	}
	os.Remove(filepath.Join(root, "Old.ink", "source.pdf"))
	rescan(t, v)
	if m, _ := v.Missing(); len(m) != 1 {
		t.Fatalf("a recorded file that vanished must still be reported, got %+v", m)
	}
}

// movedOutside moves files as another program does: from, to pairs.
func movedOutside(t *testing.T, root string, pairs ...string) {
	t.Helper()
	for i := 0; i < len(pairs); i += 2 {
		to := filepath.Join(root, pairs[i+1])
		must(0, os.MkdirAll(filepath.Dir(to), 0o755))
		must(0, os.Rename(filepath.Join(root, pairs[i]), to))
	}
}

func paths(g Group) (out []string) {
	for _, f := range g.all() {
		out = append(out, f.Path)
	}
	return out
}

func TestMovedNoteKeepsItsFiles(t *testing.T) {
	for _, c := range []struct {
		name   string
		moves  []string
		put    map[string]string // files another program made
		want   []string          // the note's paths afterwards
		notes  int
		absent []string
	}{
		{"the picture left behind", []string{"a/n.md", "b/n.md"}, nil, []string{"b/n.md", "b/src.pdf"}, 1, []string{"a/src.pdf"}},
		{"both moved", []string{"a/n.md", "b/n.md", "a/src.pdf", "b/src.pdf"}, nil, []string{"b/n.md", "b/src.pdf"}, 1, nil},
		{"both moved and renamed", []string{"a/n.md", "b/m.md", "a/src.pdf", "b/other.pdf"}, nil, []string{"b/m.md", "b/other.pdf"}, 1, nil},
		{"the picture moved alone", []string{"a/src.pdf", "b/src.pdf"}, nil, []string{"a/n.md", "a/src.pdf"}, 2, nil},
		{"the name taken there", []string{"a/n.md", "b/n.md"}, map[string]string{"b/src.pdf": "another"}, []string{"a/n.md", "a/src.pdf"}, 3, nil},
		{"copied, the first picture still there", []string{"a/n.md", "b/n.md"}, map[string]string{"b/src.pdf": "%PDF-sample"}, []string{"b/n.md", "b/src.pdf"}, 1, nil},
		{"into different folders", []string{"a/n.md", "b/n.md", "a/src.pdf", "c/src.pdf"}, nil, []string{"b/n.md", "b/src.pdf"}, 2, nil},
		{"renamed in its folder", []string{"a/n.md", "a/m.md"}, nil, []string{"a/m.md", "a/src.pdf"}, 1, nil},
		{"the text as another kind of file", []string{"a/n.md", "a/n.txt"}, nil, []string{"a/n.md", "a/src.pdf"}, 2, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			v, root := open(t)
			g := group(t, v)
			movedOutside(t, root, c.moves...)
			for p, s := range c.put {
				must(0, os.MkdirAll(filepath.Dir(filepath.Join(root, p)), 0o755))
				must(0, os.WriteFile(filepath.Join(root, p), []byte(s), 0o600))
			}
			total := len(c.put) + 2
			rescan(t, v)
			got := must(v.Get(g.ID))
			if fmt.Sprint(paths(got)) != fmt.Sprint(c.want) || len(must(v.List())) != c.notes {
				t.Fatalf("%v, want %v; notes %+v", paths(got), c.want, must(v.List()))
			}
			for _, p := range c.absent {
				if exists(root, p) {
					t.Fatalf("%s is still there", p)
				}
			}
			n := 0
			for _, d := range []string{"a", "b", "c"} {
				es, _ := os.ReadDir(filepath.Join(root, d))
				n += len(es)
			}
			if n != total {
				t.Fatalf("%d files, had %d", n, total)
			}
			if err := v.checkShape(got, got); err != nil {
				t.Fatalf("sync refuses it: %v", err)
			}
			rescan(t, v)
			if ch := rescan(t, v); len(ch) != 0 {
				t.Fatalf("not settled: %+v", ch)
			}
		})
	}
}

// A file manager moves one file at a time: a scan in between waits for the rest.
func TestMovedNoteWaitsForItsFiles(t *testing.T) {
	v, root := open(t)
	g := group(t, v)
	for _, p := range []string{"a/n.md", "a/src.pdf"} {
		old := time.Now().Add(-time.Hour)
		must(0, os.Chtimes(filepath.Join(root, p), old, old))
	}
	was := Settle
	Settle = 300 * time.Millisecond
	defer func() { Settle = was }()
	movedOutside(t, root, "a/n.md", "b/n.md")
	ch, pending, err := v.Rescan()
	if err != nil || len(ch) != 0 || !pending || !exists(root, "a/src.pdf") || len(must(v.List())) != 1 {
		t.Fatalf("%+v, pending %v, %v", ch, pending, err)
	}
	movedOutside(t, root, "a/src.pdf", "b/src.pdf")
	if ch := rescan(t, v); len(ch) != 1 || ch[0] != (Change{Moved, g.ID}) {
		t.Fatalf("%+v", ch)
	}
	movedOutside(t, root, "b/n.md", "c/n.md")
	rescan(t, v)
	time.Sleep(Settle)
	rescan(t, v)
	if p := fmt.Sprint(paths(must(v.Get(g.ID)))); p != "[c/n.md c/src.pdf]" || !exists(root, "c/src.pdf") {
		t.Fatal(p)
	}
}

// A record an older version left with its files in two folders is put together again.
func TestSplitRecordIsRepaired(t *testing.T) {
	for _, taken := range []bool{false, true} {
		v, root := open(t)
		g := group(t, v)
		movedOutside(t, root, "a/n.md", "b/n.md")
		g.Note.Path = "b/n.md"
		must(0, v.save(&g))
		want := "b/src.pdf"
		if taken {
			must(0, os.WriteFile(filepath.Join(root, want), []byte("another"), 0o600))
			want = "b/src 2.pdf"
		}
		rescan(t, v)
		if b, err := os.ReadFile(filepath.Join(root, want)); err != nil || string(b) != "%PDF-sample" || must(v.Get(g.ID)).Files[0].Path != want {
			t.Fatalf("%v %v", paths(must(v.Get(g.ID))), err)
		}
	}
}

// Stopped before any step of bringing the picture along, the next scan ends in the same place.
func TestMovedNoteCrashes(t *testing.T) {
	for k := 1; ; k++ {
		v, root := open(t)
		g := group(t, v)
		movedOutside(t, root, "a/n.md", "b/n.md")
		crashed := attempt(k, func() { v.Rescan() })
		v2 := must(Open(root))
		rescan(t, v2)
		if p := fmt.Sprint(paths(must(v2.Get(g.ID)))); p != "[b/n.md b/src.pdf]" || !exists(root, "b/src.pdf") || len(must(v2.List())) != 1 {
			t.Fatalf("step %d: %s", k, p)
		}
		if !crashed {
			return
		}
	}
}

// Two files of the same size and time that swap names, as another app can do.
func TestRescanSeesLookAlikesSwap(t *testing.T) {
	v, root := open(t)
	g := must(v.CreateNote("n.md", []byte("x")))
	must(v.AddFile(g.ID, "p.png", strings.NewReader("one")))
	must(v.AddFile(g.ID, "q.png", strings.NewReader("two")))
	at := time.Now().Add(-time.Hour)
	p, q := filepath.Join(root, "p.png"), filepath.Join(root, "q.png")
	for _, f := range []string{p, q} {
		if err := os.Chtimes(f, at, at); err != nil {
			t.Fatal(err)
		}
	}
	rescan := func() []Change {
		v.WarmScan()
		cs, _, err := v.Rescan()
		if err != nil {
			t.Fatal(err)
		}
		return cs
	}
	rescan()
	for _, r := range [][2]string{{p, p + "x"}, {q, p}, {p + "x", q}} {
		if err := os.Rename(r[0], r[1]); err != nil {
			t.Fatal(err)
		}
	}
	if cs := rescan(); len(cs) != 1 || cs[0] != (Change{Modified, g.ID}) {
		t.Fatalf("got %v", cs)
	}
	if fs := must(v.Get(g.ID)).Files; fs[0].Version != hashBytes([]byte("two")) || fs[1].Version != hashBytes([]byte("one")) {
		t.Fatalf("%+v", fs)
	}
	if cs := rescan(); len(cs) != 0 {
		t.Fatalf("again: %v", cs)
	}
}
