package vault

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"math/rand"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"styli/core/internal/atomicfile"
)

// nb is a vault with notebooks on, driven as the tablet app and the sync engine would.
type nb struct {
	*Vault
	t testing.TB
}

func openNb(t testing.TB, root string) *nb {
	t.Helper()
	v, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	v.SetNotebooks(true)
	return &nb{v, t}
}

func newNb(t testing.TB) *nb { return openNb(t, t.TempDir()) }

func (n *nb) p(rel string) string { return filepath.Join(n.root, filepath.FromSlash(rel)) }

// put writes a file as the app would, long enough ago to have settled.
func (n *nb) put(rel, content string) {
	n.t.Helper()
	if err := os.MkdirAll(filepath.Dir(n.p(rel)), 0o755); err != nil {
		n.t.Fatal(err)
	}
	if err := os.WriteFile(n.p(rel), []byte(content), 0o644); err != nil {
		n.t.Fatal(err)
	}
	at := time.Now().Add(-time.Hour + time.Duration(rand.Intn(1e9)))
	os.Chtimes(n.p(rel), at, at)
}

func (n *nb) scan() []Change {
	n.t.Helper()
	ch, _, err := n.Rescan()
	if err != nil {
		n.t.Fatal(err)
	}
	return ch
}

// only returns the one group there is.
func (n *nb) only() Group {
	n.t.Helper()
	gs, err := n.List()
	if err != nil || len(gs) != 1 {
		n.t.Fatalf("want one group, got %+v %v", gs, err)
	}
	return gs[0]
}

func (n *nb) rename(a, b string) {
	n.t.Helper()
	os.MkdirAll(filepath.Dir(n.p(b)), 0o755)
	if err := os.Rename(n.p(a), n.p(b)); err != nil {
		n.t.Fatal(err)
	}
}

func (n *nb) stage(contents ...string) {
	n.t.Helper()
	for _, c := range contents {
		if err := n.StageBlob(hashBytes([]byte(c)), strings.NewReader(c), 1<<30); err != nil {
			n.t.Fatal(err)
		}
	}
}

// want builds a notebook group from name, content pairs, and stages the content.
func (n *nb) want(dir string, pairs ...string) Group {
	g := Group{Dir: dir}
	for i := 0; i < len(pairs); i += 2 {
		n.stage(pairs[i+1])
		g.Files = append(g.Files, File{dir + "/" + pairs[i], hashBytes([]byte(pairs[i+1]))})
	}
	sortFiles(g.Files)
	return g
}

// tree is every file outside .ids, by path.
func (n *nb) tree() map[string]string {
	out := map[string]string{}
	filepath.WalkDir(n.root, func(p string, d fs.DirEntry, err error) error {
		rel, _ := filepath.Rel(n.root, p)
		if rel == idsDir {
			return fs.SkipDir
		}
		if err == nil && !d.IsDir() {
			b, _ := os.ReadFile(p)
			out[filepath.ToSlash(rel)] = string(b)
		}
		return nil
	})
	return out
}

func (n *nb) shows(want map[string]string) {
	n.t.Helper()
	if got := n.tree(); fmt.Sprint(got) != fmt.Sprint(want) {
		n.t.Fatalf("on disk:\n%v\nwant:\n%v", got, want)
	}
}

func names(g Group) string {
	var out []string
	for _, f := range g.Files {
		out = append(out, g.name(f))
	}
	return strings.Join(out, " ")
}

const (
	pg1 = "page one, long enough to be a page"
	pg2 = "page two, long enough to be a page"
	pg3 = "page three, long enough to be a page"
)

// whole puts a notebook with everything one can have.
func (n *nb) whole(dir string) {
	n.put(dir+"/page-001.stylog", pg1)
	n.put(dir+"/page-002-00112233aabbccdd.stylog", pg2)
	n.put(dir+"/pictures/aa.jpg", "a picture")
	n.put(dir+"/source.pdf", "a pdf")
	n.put(dir+"/cover.stylog", "a cover, long enough to be a page")
	n.put(dir+"/note.json", `{"name":"A/B"}`)
	n.put(dir+"/view.json", "where it was scrolled")
	n.put(dir+"/file.json", "pinned")
	n.put(dir+"/.deleted/page-003.stylog", "a deleted page")
}

const wholeNames = "cover.stylog note.json page-001.stylog page-002-00112233aabbccdd.stylog pictures/aa.jpg source.pdf"

func TestNotebookIsOneGroup(t *testing.T) {
	n := newNb(t)
	n.whole("Maths/Algebra.ink")
	n.put("Maths/plain.md", "# hi")
	ch := n.scan()
	if len(ch) != 2 || ch[0].Kind != Added || ch[1].Kind != Added {
		t.Fatal(ch)
	}
	g, _ := n.Get(ch[0].ID)
	if g.Dir != "Maths/Algebra.ink" || g.Note != nil || names(g) != wholeNames {
		t.Fatalf("%q %s", g.Dir, names(g))
	}
	if ch := n.scan(); len(ch) != 0 {
		t.Fatal("scanned again:", ch)
	}
	// What stays on the device never changes the group.
	n.put("Maths/Algebra.ink/view.json", "scrolled on")
	n.put("Maths/Algebra.ink/file.json", "opened")
	n.put("Maths/Algebra.ink/.deleted/page-009.stylog", "another")
	if ch := n.scan(); len(ch) != 0 {
		t.Fatal("local files:", ch)
	}
	// Writing and adding a page does, once.
	n.put("Maths/Algebra.ink/page-001.stylog", pg1+" and more")
	n.put("Maths/Algebra.ink/page-000.stylog", pg3)
	if ch := n.scan(); len(ch) != 1 || ch[0] != (Change{Modified, g.ID}) {
		t.Fatal(ch)
	}
	got, _ := n.Get(g.ID)
	if got.Files[2].Path != "Maths/Algebra.ink/page-000.stylog" || got.Rev <= g.Rev {
		t.Fatal(got)
	}
}

func TestNotebooksAreOffUnlessTurnedOn(t *testing.T) {
	v, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	n := &nb{v, t}
	n.whole("N.ink")
	if ch := n.scan(); len(ch) != 0 {
		t.Fatal(ch)
	}
	// Switched off again after being on, what is a group is still followed, and nothing else becomes one.
	v.SetNotebooks(true)
	n.scan()
	v.SetNotebooks(false)
	n.put("N.ink/page-001.stylog", pg1+"!")
	n.whole("M.ink")
	if ch := n.scan(); len(ch) != 1 || ch[0].Kind != Modified {
		t.Fatal(ch)
	}
}

func TestNotebookFoldersThatAreNotReady(t *testing.T) {
	was := Settle
	Settle = 2 * time.Second
	defer func() { Settle = was }()
	n := newNb(t)
	n.put("Empty.ink/file.json", "x")             // no page yet
	n.put("Trash/.trash/1-Old.ink/p.stylog", pg1) // the app's own trash
	n.put(".ink/p.stylog", pg1)                   // no name
	if ch := n.scan(); len(ch) != 0 {
		t.Fatal(ch)
	}
	// A page being written is left for the next scan; a new notebook waits whole.
	n.put("N.ink/page-001.stylog", pg1)
	n.put("N.ink/page-002.stylog", pg2)
	now := time.Now()
	os.Chtimes(n.p("N.ink/page-002.stylog"), now, now)
	ch, pending, err := n.Rescan()
	if err != nil || !pending || len(ch) != 0 {
		t.Fatal(ch, pending, err)
	}
	n.put("N.ink/page-002.stylog", pg2)
	n.scan()
	g := n.only()
	// Once it is a group, the pages that are still are followed while another is being written.
	n.put("N.ink/page-001.stylog", pg1+"+")
	n.put("N.ink/page-002.stylog", pg2+"+")
	now = time.Now()
	os.Chtimes(n.p("N.ink/page-002.stylog"), now, now)
	ch, pending, err = n.Rescan()
	if err != nil || !pending || len(ch) != 1 {
		t.Fatal(ch, pending, err)
	}
	got := n.only()
	if got.Files[0].Version != hashBytes([]byte(pg1+"+")) || got.Files[1] != g.Files[1] {
		t.Fatal(got)
	}
}

// A file in a notebook that already has a record of its own (from before) stops the notebook being grouped, and says so.
func TestLooseNotebook(t *testing.T) {
	n := newNb(t)
	n.put("N.ink/page-001.stylog", pg1)
	old := Group{ID: newID(), Files: []File{{"N.ink/page-001.stylog", hashBytes([]byte(pg1))}}}
	n.save(&old)
	n.put("N.ink/page-002.stylog", pg2)
	n.put("OK.ink/page-001.stylog", pg3)
	n.put("Case.ink/page-1.stylog", pg1)
	n.put("Case.ink/PAGE-1.stylog", pg2)
	added := 1
	if _, err := os.Stat(n.p("OK.ink/PAGE-001.stylog")); err == nil { // Case.ink is a sound notebook where case does not count
		added = 2
	}
	if ch := n.scan(); len(ch) != added || ch[0].Kind != Added {
		t.Fatal(ch)
	}
	if got := fmt.Sprint(n.LooseNotebooks()); got != "[Case.ink N.ink]" && got != "[N.ink]" { // one file where case does not count
		t.Fatal(got)
	}
	if g, err := n.Get(old.ID); err != nil || g.Dir != "" || len(g.Files) != 1 {
		t.Fatal(g, err)
	}
}

func TestNotebookRenamed(t *testing.T) {
	for _, c := range []struct {
		name string
		do   func(n *nb)
		want string // where the group is afterwards; "" for nowhere
		more int    // other groups
	}{
		{"renamed", func(n *nb) { n.rename("N.ink", "M.ink") }, "M.ink", 0},
		{"moved", func(n *nb) { n.rename("N.ink", "Deep/er/N.ink") }, "Deep/er/N.ink", 0},
		{"its parent renamed", func(n *nb) { n.rename("N.ink", "A/N.ink"); n.scan(); n.rename("A", "B") }, "B/N.ink", 0},
		{"renamed and written in", func(n *nb) { n.rename("N.ink", "M.ink"); n.put("M.ink/cover.stylog", "new cover") }, "M.ink", 0},
		{"renamed and mostly rewritten", func(n *nb) {
			n.rename("N.ink", "M.ink")
			n.put("M.ink/cover.stylog", "x")
			n.put("M.ink/page-001.stylog", "y")
		}, "", 1},
		{"gone", func(n *nb) { n.rename("N.ink", ".trash/1-N.ink") }, "", 0},
		{"gone, and an unrelated one made", func(n *nb) { n.rename("N.ink", ".trash/N.ink"); n.put("M.ink/page-001.stylog", pg3) }, "", 1},
		{"gone, and another made under its name", func(n *nb) { n.rename("N.ink", ".trash/N.ink"); n.put("N.ink/page-007.stylog", pg3) }, "", 0},
		{"copied", func(n *nb) { copyDir(n, "N.ink", "Copy.ink") }, "N.ink", 1},
		{"two copies and the first gone: which is it?", func(n *nb) {
			copyDir(n, "N.ink", "C1.ink")
			n.rename("N.ink", "C2.ink")
		}, "", 2},
		{"renamed, and another put in its place", func(n *nb) { n.rename("N.ink", "M.ink"); n.put("N.ink/page-009.stylog", pg3) }, "M.ink", 1},
	} {
		n := newNb(t)
		n.whole("N.ink")
		n.scan()
		g := n.only()
		before := n.tree()
		c.do(n)
		n.scan()
		disk := n.tree()
		n.scan() // settled: nothing more to do
		got, err := n.Get(g.ID)
		if err != nil {
			t.Fatalf("%s: the record is gone: %v", c.name, err)
		}
		miss, _ := n.Missing()
		gone := slices.ContainsFunc(miss, func(m MissingGroup) bool { return m.ID == g.ID })
		if (c.want == "") != gone || c.want != "" && got.Dir != c.want {
			t.Errorf("%s: at %q, missing %v", c.name, got.Dir, gone)
		}
		gs, _ := n.List()
		if len(gs) != 1+c.more {
			t.Errorf("%s: %d groups, want %d", c.name, len(gs), 1+c.more)
		}
		if len(disk) < len(before) || fmt.Sprint(disk) != fmt.Sprint(n.tree()) {
			t.Errorf("%s: a scan touched the files", c.name)
		}
	}
}

func copyDir(n *nb, from, to string) {
	for p, c := range n.tree() {
		if rel, ok := strings.CutPrefix(p, from+"/"); ok {
			n.put(to+"/"+rel, c)
		}
	}
}

// Notebooks that trade names, with the plain page names every old notebook has, are told apart.
func TestNotebooksThatTradeNames(t *testing.T) {
	setup := func() (*nb, string, string) {
		n := newNb(t)
		n.put("A.ink/page-001.stylog", pg1)
		n.put("B.ink/page-001.stylog", pg2)
		n.scan()
		gs, _ := n.List()
		sort.Slice(gs, func(i, j int) bool { return gs[i].Dir < gs[j].Dir })
		return n, gs[0].ID, gs[1].ID
	}
	dir := func(n *nb, id string) string { g, _ := n.Get(id); return g.Dir }
	n, a, b := setup()
	n.rename("B.ink", "C.ink") // B moves on and A takes its name
	n.rename("A.ink", "B.ink")
	n.scan()
	if dir(n, a) != "B.ink" || dir(n, b) != "C.ink" {
		t.Fatal(dir(n, a), dir(n, b))
	}
	n, a, b = setup()
	n.rename("A.ink", "T.ink")
	n.rename("B.ink", "A.ink")
	n.rename("T.ink", "B.ink")
	n.scan()
	ga, _ := n.Get(a)
	gb, _ := n.Get(b)
	if ga.Dir == gb.Dir || ga.Files[0].Version != hashBytes([]byte(pg1)) || gb.Files[0].Version != hashBytes([]byte(pg2)) {
		t.Fatalf("a swap was read as edits: %+v %+v", ga, gb)
	}
	n.rename("A.ink", "T.ink") // put back
	n.rename("B.ink", "A.ink")
	n.rename("T.ink", "B.ink")
	n.scan()
	if dir(n, a) != "A.ink" || dir(n, b) != "B.ink" {
		t.Fatal("not settled after they were put back")
	}
}

// A page that vanishes is missing, never dropped: only the app's .deleted says a page was deleted (4b).
func TestMissingPageStaysInTheRecord(t *testing.T) {
	n := newNb(t)
	n.whole("N.ink")
	n.scan()
	g := n.only()
	os.Remove(n.p("N.ink/page-001.stylog"))
	n.scan()
	if got := n.only(); names(got) != names(g) || got.Rev != g.Rev {
		t.Fatal(got)
	}
	if m, _ := n.Missing(); len(m) != 1 || fmt.Sprint(m[0].Paths) != "[N.ink/page-001.stylog]" {
		t.Fatal(m)
	}
}

func TestNotebookTrashAndRestore(t *testing.T) {
	for _, to := range []string{"", "Other", "Maths/Deep"} {
		n := newNb(t)
		n.whole("Maths/N.ink")
		n.put("Maths/keep.txt", "x")
		n.scan()
		gs, _ := n.List()
		g := gs[slices.IndexFunc(gs, func(g Group) bool { return g.Dir != "" })]
		n.put("Maths/N.ink/page-050.stylog", "written a moment ago, not scanned") // comes along
		before := n.tree()
		if err := n.Trash(g.ID); err != nil {
			t.Fatal(err)
		}
		n.shows(map[string]string{"Maths/keep.txt": "x"})
		if tr, _ := n.Trashed(g.ID); tr.Folder != "Maths" || tr.Group.Dir != "Maths/N.ink" {
			t.Fatal(tr)
		}
		n.scan()
		if err := n.Restore(g.ID, to); err != nil {
			t.Fatal(err)
		}
		want := map[string]string{}
		dir := "Maths/N.ink"
		if to != "" {
			dir = to + "/N.ink"
		}
		for p, c := range before {
			if rel, ok := strings.CutPrefix(p, "Maths/N.ink/"); ok {
				p = dir + "/" + rel
			}
			want[p] = c
		}
		n.shows(want)
		got, err := n.Get(g.ID)
		if err != nil || got.Dir != dir || names(got) != wholeNames {
			t.Fatal(got, err)
		}
		if _, err := n.Trashed(g.ID); !errors.Is(err, ErrNotFound) {
			t.Fatal("still in the trash:", err)
		}
	}
}

func TestNotebookRestoreRefused(t *testing.T) {
	n := newNb(t)
	n.whole("N.ink")
	n.scan()
	g := n.only()
	n.Trash(g.ID)
	n.put("N.ink/page-001.stylog", "somebody else's")
	n.put("M.ink/page-001.stylog", pg3)
	before := n.tree()
	if err := n.Restore(g.ID, ""); !errors.Is(err, ErrExists) {
		t.Fatal(err)
	}
	if err := n.Restore(g.ID, "M.ink"); !errors.Is(err, ErrBadPath) {
		t.Fatal("into another notebook:", err)
	}
	if err := n.Restore(g.ID, "../out"); !errors.Is(err, ErrBadPath) {
		t.Fatal(err)
	}
	n.shows(before)
	if err := n.Restore(g.ID, "Else"); err != nil {
		t.Fatal(err)
	}
	if err := n.Trash(g.ID); err != nil { // again, after a restore
		t.Fatal(err)
	}
	if _, _, err := n.Purge(time.Now().Add(time.Hour), false); err != nil {
		t.Fatal(err)
	}
	n.shows(before)
	if ents, _ := os.ReadDir(n.p(".ids/trash")); len(ents) != 0 {
		t.Fatal(ents)
	}
}

func TestNotebookTrashVerified(t *testing.T) {
	n := newNb(t)
	n.whole("N.ink")
	n.scan()
	g := n.only()
	for name, do := range map[string]func(){
		"a page written in": func() { n.put("N.ink/page-001.stylog", pg1+"+") },
		"a page added":      func() { n.put("N.ink/page-005.stylog", pg3) },
		"a page gone":       func() { os.Remove(n.p("N.ink/page-001.stylog")) },
		"one gone, one added": func() {
			os.Remove(n.p("N.ink/page-001.stylog"))
			n.put("N.ink/page-005.stylog", pg1)
		},
	} {
		do()
		if err := n.TrashEverywhereIfVerified(g.ID, g.Rev); !errors.Is(err, ErrConflict) {
			t.Errorf("%s: %v", name, err)
		}
		os.Remove(n.p("N.ink/page-005.stylog"))
		n.put("N.ink/page-001.stylog", pg1)
	}
	n.put("N.ink/view.json", "scrolled") // local files do not matter
	if err := n.TrashIfVerified(g.ID, g.Rev); err != nil {
		t.Fatal(err)
	}
}

// A notebook already gone from its folder can be trashed (and restored: nothing to move).
func TestTrashMissingNotebook(t *testing.T) {
	n := newNb(t)
	n.whole("N.ink")
	n.scan()
	g := n.only()
	n.rename("N.ink", ".trash/N.ink")
	if err := n.Trash(g.ID); err != nil {
		t.Fatal(err)
	}
	if err := n.Restore(g.ID, ""); err != nil {
		t.Fatal(err)
	}
	if n.only().Dir != "N.ink" {
		t.Fatal("not back")
	}
}

func TestNotebookMove(t *testing.T) {
	n := newNb(t)
	n.whole("N.ink")
	n.put("note.md", "x")
	n.put("M.ink/page-001.stylog", pg3)
	n.scan()
	gs, _ := n.List()
	var g, md Group
	for _, x := range gs {
		if x.Dir == "N.ink" {
			g = x
		} else if x.Note != nil {
			md = x
		}
	}
	for _, id := range []string{g.ID, md.ID} {
		if err := n.Move(id, "M.ink"); !errors.Is(err, ErrBadPath) {
			t.Fatal("into a notebook:", err)
		}
	}
	if _, err := n.CreateNote("M.ink/a.md", nil); !errors.Is(err, ErrBadPath) {
		t.Fatal("made in a notebook:", err)
	}
	if _, err := n.AddFile(g.ID, "x.png", strings.NewReader("x")); !errors.Is(err, ErrBadPath) {
		t.Fatal(err)
	}
	if _, err := n.SetNote(g.ID, "x.md", nil); !errors.Is(err, ErrBadPath) {
		t.Fatal(err)
	}
	if err := n.Move(g.ID, "."); err != nil {
		t.Fatal(err)
	}
	n.put("There/N.ink/page-001.stylog", pg2)
	if err := n.Move(g.ID, "There"); !errors.Is(err, ErrExists) {
		t.Fatal(err)
	}
	if err := n.Move(g.ID, "Else/where"); err != nil {
		t.Fatal(err)
	}
	got, _ := n.Get(g.ID)
	if got.Dir != "Else/where/N.ink" || names(got) != wholeNames || n.tree()["Else/where/N.ink/.deleted/page-003.stylog"] == "" {
		t.Fatal(got, n.tree())
	}
	n.scan()
	if m, _ := n.Missing(); len(m) != 0 {
		t.Fatal(m)
	}
}

func TestApplyNotebook(t *testing.T) {
	n := newNb(t)
	id := newID()
	g, err := n.Apply(id, 0, n.want("A/N.ink", "page-001.stylog", pg1, "pictures/p.png", "pic", "note.json", "{}"))
	if err != nil {
		t.Fatal(err)
	}
	n.shows(map[string]string{"A/N.ink/page-001.stylog": pg1, "A/N.ink/pictures/p.png": "pic", "A/N.ink/note.json": "{}"})
	// The reply was lost: the same again changes nothing.
	if again, err := n.Apply(id, 0, n.want("A/N.ink", "page-001.stylog", pg1, "pictures/p.png", "pic", "note.json", "{}")); err != nil || again.Rev != g.Rev {
		t.Fatal(again, err)
	}
	// A page written in, one added that sorts before it, and the folder moved, all in one; local files come along.
	n.put("A/N.ink/view.json", "v")
	n.put("A/N.ink/.deleted/page-009.stylog", "d")
	g2, err := n.Apply(id, g.Rev, n.want("B/M.ink", "page-001.stylog", pg1+" more", "page-000.stylog", pg2, "pictures/p.png", "pic", "note.json", "{}"))
	if err != nil {
		t.Fatal(err)
	}
	n.shows(map[string]string{"B/M.ink/page-001.stylog": pg1 + " more", "B/M.ink/page-000.stylog": pg2, "B/M.ink/pictures/p.png": "pic", "B/M.ink/note.json": "{}",
		"B/M.ink/view.json": "v", "B/M.ink/.deleted/page-009.stylog": "d"})
	if cur, err := n.Apply(id, g.Rev, n.want("B/M.ink", "page-001.stylog", pg3)); !errors.Is(err, ErrConflict) || cur.Rev != g2.Rev {
		t.Fatal(cur, err)
	}
	if ch := n.scan(); len(ch) != 0 {
		t.Fatal("a scan after a commit found", ch)
	}
	if ents, _ := os.ReadDir(n.p(".ids/sync/pending")); len(ents) != 0 {
		t.Fatal(ents)
	}
}

func TestApplyNotebookRefused(t *testing.T) {
	n := newNb(t)
	id := newID()
	g, err := n.Apply(id, 0, n.want("N.ink", "page-001.stylog", pg1, "page-002.stylog", pg2))
	if err != nil {
		t.Fatal(err)
	}
	n.put("Taken.ink/page-001.stylog", pg3)
	n.put("N.ink/page-007.stylog", "a new page not scanned yet")
	md, _ := n.CreateNote("md.md", []byte("x"))
	two := []string{"page-001.stylog", pg1, "page-002.stylog", pg2}
	with := func(dir string, more ...string) Group { return n.want(dir, append(slices.Clone(two), more...)...) }
	before := n.tree()
	raw := func(dir string, paths ...string) Group {
		g := with(dir)
		for _, p := range paths {
			g.Files = append(g.Files, File{p, hashBytes([]byte(pg1))})
		}
		return g
	}
	noBlob := with("N.ink")
	noBlob.Files = append(noBlob.Files, File{"N.ink/page-003.stylog", hashBytes([]byte("never sent"))})
	badHash := with("N.ink")
	badHash.Files[0].Version = "x"
	withNote := with("N.ink")
	withNote.Note = &File{"N.ink/a.md", hashBytes([]byte(pg1))}
	plain := Group{Files: with("N.ink").Files}
	for _, c := range []struct {
		name string
		id   string
		rev  uint64
		want Group
		err  error
	}{
		{"a page dropped", id, g.Rev, n.want("N.ink", "page-002.stylog", pg2), ErrBadGroup},
		{"a page swapped for an unrelated one", id, g.Rev, n.want("N.ink", "page-002.stylog", pg2, "page-003.stylog", pg3), ErrBadGroup},
		{"a name taken by a page not scanned", id, g.Rev, with("N.ink", "page-007.stylog", pg3), ErrExists},
		{"moved onto another", id, g.Rev, with("Taken.ink"), ErrExists},
		{"moved into another", id, g.Rev, with("Taken.ink/N.ink"), ErrBadGroup},
		{"moved into itself", id, g.Rev, with("N.ink/N.ink"), ErrBadGroup},
		{"moved to a plain folder", id, g.Rev, with("N"), ErrBadGroup},
		{"moved out of the vault", id, g.Rev, with("../N.ink"), ErrBadGroup},
		{"moved into .ids", id, g.Rev, with(".ids/N.ink"), ErrBadPath},
		{"a file outside its folder", id, g.Rev, raw("N.ink", "Other/page-003.stylog"), ErrBadGroup},
		{"a file above its folder", id, g.Rev, raw("N.ink", "N.ink/../x.stylog"), ErrBadPath},
		{"view.json", id, g.Rev, with("N.ink", "view.json", "x"), ErrBadPath},
		{"File.JSON", id, g.Rev, with("N.ink", "File.JSON", "x"), ErrBadPath},
		{"something hidden", id, g.Rev, with("N.ink", ".deleted/page-009.stylog", "x"), ErrBadPath},
		{"the restoring mark", id, g.Rev, with("N.ink", restoringMark, "x"), ErrBadPath},
		{"two names alike but for case", id, g.Rev, with("N.ink", "PAGE-001.stylog", "x"), ErrBadGroup},
		{"the same name twice", id, g.Rev, raw("N.ink", "N.ink/page-001.stylog"), ErrBadGroup},
		{"a file that is also a folder", id, g.Rev, with("N.ink", "page-001.stylog/x", "x"), ErrBadGroup},
		{"a bad hash", id, g.Rev, badHash, ErrBadGroup},
		{"a Markdown note in it", id, g.Rev, withNote, ErrBadGroup},
		{"turned into a plain group", id, g.Rev, plain, ErrBadGroup},
		{"content never sent", id, g.Rev, noBlob, ErrMissingBlob},
		{"no pages", newID(), 0, n.want("New.ink", "note.json", "{}"), ErrBadGroup},
		{"no files", newID(), 0, Group{Dir: "New.ink"}, ErrBadGroup},
		{"a new one on a taken name", newID(), 0, n.want("Taken.ink", "page-001.stylog", pg1), ErrExists},
		{"a Markdown note turned into one", md.ID, md.Rev, n.want("New.ink", "page-001.stylog", pg1), ErrBadGroup},
		{"a Markdown group inside one", newID(), 0, Group{Note: &File{"N.ink/a.md", hashBytes([]byte(pg1))}}, ErrBadGroup},
	} {
		if _, err := n.Apply(c.id, c.rev, c.want); !errors.Is(err, c.err) && !(c.err == ErrBadGroup && errors.Is(err, ErrBadPath)) {
			t.Errorf("%s: %v, want %v", c.name, err, c.err)
		}
	}
	n.shows(before)
	// What is on disk is not what the record says: never overwritten.
	n.put("N.ink/page-001.stylog", "an edit not scanned yet, long enough")
	if _, err := n.Apply(id, g.Rev, n.want("N.ink", "page-001.stylog", pg1+"+", "page-002.stylog", pg2)); !errors.Is(err, ErrConflict) {
		t.Fatal(err)
	}
	os.Remove(n.p("N.ink/page-001.stylog"))
	if _, err := n.Apply(id, g.Rev, n.want("N.ink", "page-001.stylog", pg1+"+", "page-002.stylog", pg2)); !errors.Is(err, ErrMissingFile) {
		t.Fatal(err)
	}
}

// A push based on a delete restores the notebook, then changes it.
func TestApplyRestoresNotebook(t *testing.T) {
	n := newNb(t)
	n.whole("N.ink")
	n.scan()
	g := n.only()
	n.Trash(g.ID)
	tr, _ := n.Trashed(g.ID)
	want := tr.Group
	n.stage(pg1 + "+")
	want.Files = slices.Clone(want.Files)
	want.Files[2].Version = hashBytes([]byte(pg1 + "+"))
	if _, err := n.Apply(g.ID, tr.DeletedRev-1, want); !errors.Is(err, ErrTrashed) {
		t.Fatal(err)
	}
	if _, err := n.Apply(g.ID, tr.DeletedRev, want); err != nil {
		t.Fatal(err)
	}
	if n.tree()["N.ink/page-001.stylog"] != pg1+"+" || n.tree()["N.ink/view.json"] == "" {
		t.Fatal(n.tree())
	}
}

func TestAdoptNotebook(t *testing.T) {
	n := newNb(t)
	n.whole("N.ink")
	n.scan()
	g := n.only()
	id := newID()
	want := g
	want.Dir = "Other.ink"
	if _, err := n.Adopt(g.ID, id, want); !errors.Is(err, ErrConflict) {
		t.Fatal(err)
	}
	if _, err := n.Adopt(g.ID, id, g); err != nil {
		t.Fatal(err)
	}
	if got := n.only(); got.ID != id || got.Dir != "N.ink" || names(got) != wholeNames {
		t.Fatal(got)
	}
}

func (n *nb) versions(id, name string) []string {
	n.t.Helper()
	vs, err := n.FileHistory(id, name)
	if err != nil {
		n.t.Fatal(err)
	}
	var out []string
	for _, v := range vs {
		b, err := n.ReadFileVersion(id, name, v.ID)
		if err != nil {
			n.t.Fatal(err)
		}
		out = append(out, string(b))
	}
	return out
}

func TestPageVersions(t *testing.T) {
	n := newNb(t)
	id := newID()
	pairs := map[string]string{"page-001.stylog": "a", "page-002.stylog": "b", "cover.stylog": "c", "note.json": "{}"}
	var rev uint64
	apply := func(keep bool, name, content string) {
		t.Helper()
		pairs[name] = content
		var l []string
		for k, c := range pairs {
			l = append(l, k, c)
		}
		f := n.Apply
		if keep {
			f = n.ApplyKeeping
		}
		g, err := f(id, rev, n.want("N.ink", l...))
		if err != nil {
			t.Fatal(err)
		}
		rev = g.Rev
	}
	is := func(name string, want ...string) {
		t.Helper()
		if got := n.versions(id, name); fmt.Sprint(got) != fmt.Sprint(want) {
			t.Fatalf("%s has versions %v, want %v", name, got, want)
		}
	}
	apply(false, "note.json", "{}")
	apply(false, "page-001.stylog", "a and more") // it only grew: nothing to keep
	is("page-001.stylog")
	apply(false, "page-001.stylog", "replaced")
	is("page-001.stylog", "a and more")
	apply(false, "cover.stylog", "another cover")
	is("cover.stylog", "c")
	apply(false, "note.json", `{"name":"x"}`)
	is("note.json")
	// A merge keeps what was there even where it only grew.
	apply(true, "page-001.stylog", "replaced and merged")
	is("page-001.stylog", "replaced", "a and more")
	// Off: ordinary changes keep nothing, a merge still does.
	off := false
	n.SetHistory(id, &off)
	g, _ := n.Get(id)
	rev = g.Rev
	set := func(keep bool, name, content string) {
		t.Helper()
		pairs[name] = content
		var l []string
		for k, c := range pairs {
			l = append(l, k, c)
		}
		w := n.want("N.ink", l...)
		w.History = &off
		f := n.Apply
		if keep {
			f = n.ApplyKeeping
		}
		g, err := f(id, rev, w)
		if err != nil {
			t.Fatal(err)
		}
		rev = g.Rev
	}
	set(false, "page-002.stylog", "gone for good, history is off")
	is("page-002.stylog")
	set(true, "page-002.stylog", "merged")
	is("page-002.stylog", "gone for good, history is off")
	if _, err := n.ReadFileVersion(id, "page-002.stylog", "../../x"); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	if _, err := n.ReadFileVersion(id, "page-002.stylog", "0000000000001"); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	// Deleted forever, they go.
	n.Trash(id)
	if err := n.DeleteForever(id); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(n.historyPath(id)); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
}

// The limits count for each page: a busy one does not push out another's versions.
func TestPageVersionLimits(t *testing.T) {
	n := newNb(t)
	n.SetHistoryPolicy(HistoryPolicy{MaxVersions: 3})
	id := newID()
	g, err := n.Apply(id, 0, n.want("N.ink", "a.stylog", "quiet 0", "b.stylog", "busy 0"))
	if err != nil {
		t.Fatal(err)
	}
	g, err = n.Apply(id, g.Rev, n.want("N.ink", "a.stylog", "QUIET 1", "b.stylog", "busy 0"))
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 8; i++ {
		if g, err = n.Apply(id, g.Rev, n.want("N.ink", "a.stylog", "QUIET 1", "b.stylog", fmt.Sprintf("%d busy", i))); err != nil {
			t.Fatal(err)
		}
	}
	if got := n.versions(id, "a.stylog"); fmt.Sprint(got) != "[quiet 0]" {
		t.Fatal(got)
	}
	if got := n.versions(id, "b.stylog"); fmt.Sprint(got) != "[7 busy 6 busy 5 busy]" {
		t.Fatal(got)
	}
	// The maid's pruning reaches them, never the newest.
	n.SetHistoryPolicy(HistoryPolicy{MaxAge: time.Hour})
	if del, total, err := n.PruneHistory(time.Now().Add(48*time.Hour), true); del != 2 || total != 4 || err != nil {
		t.Fatal(del, total, err)
	}
	n.PruneHistory(time.Now().Add(48*time.Hour), false)
	if len(n.versions(id, "a.stylog")) != 1 || len(n.versions(id, "b.stylog")) != 1 {
		t.Fatal("pruned wrongly")
	}
	if b, _ := os.ReadFile(filepath.Join(n.fileHistory(id, "b.stylog"), "name")); string(b) != "b.stylog" {
		t.Fatalf("%q", b)
	}
}

func TestBegins(t *testing.T) {
	big := bytes.Repeat([]byte("x"), 200_000)
	for _, c := range []struct {
		a, b []byte
		want bool
	}{
		{nil, nil, true}, {[]byte("a"), nil, true}, {nil, []byte("a"), false}, {[]byte("ab"), []byte("a"), true}, {[]byte("a"), []byte("ab"), false},
		{big, big, true}, {big[:64<<10], big[:64<<10], true}, {append(slices.Clone(big), 'y'), big, true}, {big, append(slices.Clone(big), 'y'), false},
		{append([]byte("y"), big...), big, false}, {big[:65<<10], big[:66<<10], false},
	} {
		if got, err := begins(bytes.NewReader(c.a), bytes.NewReader(c.b)); got != c.want || err != nil {
			t.Errorf("%d against %d bytes: %v %v", len(c.a), len(c.b), got, err)
		}
	}
}

func TestNotebookCandidates(t *testing.T) {
	for _, state := range []string{"live", "trashed", "purged"} {
		for _, to := range []string{"", "Else"} {
			n := newNb(t)
			n.whole("N.ink")
			n.scan()
			g := n.only()
			want := g
			want.Files = slices.Clone(g.Files)
			for i, f := range want.Files {
				b, _ := os.ReadFile(n.p(f.Path))
				n.stage(string(b))
				if n.only(); want.name(f) == "page-001.stylog" {
					n.stage("edited elsewhere")
					want.Files[i].Version = hashBytes([]byte("edited elsewhere"))
				}
			}
			n.Trash(g.ID)
			c, err := n.AddCandidate(g.ID, want, "dev", EditedAfterDelete)
			if err != nil {
				t.Fatal(err)
			}
			switch state {
			case "live":
				n.Restore(g.ID, "")
				n.put("N.ink/page-099.stylog", pg3)
				n.scan()
			case "purged":
				n.DeleteForever(g.ID)
			}
			got, err := n.RestoreCandidate(c.Key, to)
			if err != nil {
				t.Fatal(state, to, err)
			}
			dir := path.Join(to, "N.ink")
			tree := n.tree()
			if got.Dir != dir || tree[dir+"/page-001.stylog"] != "edited elsewhere" || tree[dir+"/pictures/aa.jpg"] != "a picture" {
				t.Fatal(state, to, got, tree)
			}
			if state == "live" && tree[dir+"/page-099.stylog"] != pg3 {
				t.Fatal("a page the candidate lacks was dropped")
			}
			if state != "purged" && (tree[dir+"/view.json"] == "" || tree[dir+"/.deleted/page-003.stylog"] == "") {
				t.Fatal(state, to, "local files lost", tree)
			}
			if state != "purged" && fmt.Sprint(n.versions(g.ID, "page-001.stylog")) != "["+pg1+"]" {
				t.Fatal("the page it replaced was not kept")
			}
			if cs, _ := n.ListCandidates(); len(cs) != 0 {
				t.Fatal(cs)
			}
		}
	}
	// A taken name refuses, and nothing moves.
	n := newNb(t)
	n.whole("N.ink")
	n.scan()
	g := n.only()
	for _, f := range g.Files {
		b, _ := os.ReadFile(n.p(f.Path))
		n.stage(string(b))
	}
	n.Trash(g.ID)
	c, _ := n.AddCandidate(g.ID, g, "dev", EditedAfterDelete)
	n.put("N.ink/page-001.stylog", pg3)
	before := n.tree()
	if _, err := n.RestoreCandidate(c.Key, ""); !errors.Is(err, ErrExists) {
		t.Fatal(err)
	}
	n.shows(before)
}

// A delete of a version that has changed here keeps this one as a candidate first.
func TestTrashKeepingNotebook(t *testing.T) {
	n := newNb(t)
	n.whole("N.ink")
	n.scan()
	g := n.only()
	n.put("N.ink/page-001.stylog", "changed here since")
	n.scan()
	if err := n.TrashKeeping(g.ID, g.Rev, "dev"); err != nil {
		t.Fatal(err)
	}
	cs, _ := n.ListCandidates()
	if len(cs) != 1 || cs[0].Group.Dir != "N.ink" || names(cs[0].Group) != wholeNames {
		t.Fatal(cs)
	}
}

// keeps says whether content can still be got back from somewhere in the vault:
// a file as it is, the start of a log that grew, the trash, a candidate or a version.
func (n *nb) keeps(content string) bool {
	found := false
	filepath.WalkDir(n.root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || found {
			return nil
		}
		rel, _ := filepath.Rel(n.root, p)
		if strings.HasPrefix(filepath.ToSlash(rel), ".ids/sync/blobs/") {
			return nil // an upload is only a spare copy
		}
		var b []byte
		if strings.HasSuffix(p, ".gz") {
			b, _ = readGz(p)
		} else {
			b, _ = os.ReadFile(p)
		}
		found = strings.HasPrefix(string(b), content)
		return nil
	})
	return found
}

// attempt runs f, stopping it just before its crashAt-th write, move or removal as if the process had died there.
func attempt(crashAt int, f func()) (crashed bool) {
	defer atomicfile.SetBeforeWrite(nil)
	defer atomicfile.SetBeforeChange(nil)
	defer func() {
		if r := recover(); r != nil {
			if r != "crash" {
				panic(r)
			}
			crashed = true
		}
	}()
	k := 0
	stop := func(string) {
		if k++; k == crashAt {
			panic("crash")
		}
	}
	atomicfile.SetBeforeWrite(stop)
	atomicfile.SetBeforeChange(stop)
	f()
	return false
}

// A crash at every write of every operation: nothing is lost, and the vault ends with the
// whole notebook in one place, as before or as after, also once the operation is tried again.
func TestNotebookCrashes(t *testing.T) {
	type op struct {
		name string
		prep func(n *nb, g Group)
		do   func(n *nb, g Group) error
	}
	bigger := func(n *nb, dir string) Group {
		var l []string
		l = append(l, "page-001.stylog", "replaced by something else", "page-002-00112233aabbccdd.stylog", pg2+" more", "page-004.stylog", pg3,
			"pictures/aa.jpg", "a picture", "source.pdf", "a pdf", "cover.stylog", "a new cover", "note.json", `{"name":"C"}`)
		return n.want(dir, l...)
	}
	none := func(*nb, Group) {}
	trash := func(n *nb, g Group) {
		if err := n.Trash(g.ID); err != nil {
			t.Fatal(err)
		}
	}
	for _, o := range []op{
		{"trash", none, func(n *nb, g Group) error { return n.Trash(g.ID) }},
		{"restore", trash, func(n *nb, g Group) error { return n.Restore(g.ID, "") }},
		{"restore elsewhere", trash, func(n *nb, g Group) error { return n.Restore(g.ID, "Else") }},
		{"move", none, func(n *nb, g Group) error { return n.Move(g.ID, "Else") }},
		{"apply", func(n *nb, g Group) { bigger(n, "N.ink") }, func(n *nb, g Group) error { _, err := n.Apply(g.ID, g.Rev, bigger2("N.ink")); return err }},
		{"apply and move", func(n *nb, g Group) { bigger(n, "X/M.ink") }, func(n *nb, g Group) error { _, err := n.ApplyKeeping(g.ID, g.Rev, bigger2("X/M.ink")); return err }},
		{"apply a new one", func(n *nb, g Group) { bigger(n, "New.ink") }, func(n *nb, g Group) error {
			_, err := n.Apply(strings.Repeat("b", 26), 0, bigger2("New.ink"))
			return err
		}},
		{"adopt", none, func(n *nb, g Group) error { _, err := n.Adopt(g.ID, strings.Repeat("a", 26), g); return err }},
		{"scan a rename", func(n *nb, g Group) { n.rename("N.ink", "R.ink") }, func(n *nb, g Group) error { _, _, err := n.Rescan(); return err }},
	} {
		for crashAt := 1; ; crashAt++ {
			n := newNb(t)
			n.whole("N.ink")
			n.scan()
			g := n.only()
			o.prep(n, g)
			all := []string{pg1, pg2, "a picture", "a pdf", "a cover, long enough to be a page", "where it was scrolled", "pinned", "a deleted page"}
			crashed := attempt(crashAt, func() {
				if err := o.do(n, g); err != nil {
					t.Fatalf("%s: %v", o.name, err)
				}
			})
			at := fmt.Sprintf("%s, crash at write %d", o.name, crashAt)
			check := func(when string) {
				t.Helper()
				for _, c := range all {
					if !n.keeps(c) {
						t.Fatalf("%s, %s: %q is lost", at, when, c)
					}
				}
			}
			check("at once")
			n = openNb(t, n.root)
			check("opened")
			n.scan()
			n.scan()
			check("scanned")
			// One record each, all pointing at folders of their own, and what is live is whole.
			gs, _ := n.List()
			dirs := map[string]bool{}
			for _, x := range gs {
				if dirs[x.Dir] {
					t.Fatalf("%s: two records for %s", at, x.Dir)
				}
				dirs[x.Dir] = true
			}
			if o.name != "apply a new one" && len(gs) > 1 {
				t.Fatalf("%s: %d records", at, len(gs))
			}
			if m, _ := n.Missing(); len(m) != 0 && !strings.Contains(o.name, "trash") {
				t.Fatalf("%s: missing %v", at, m)
			}
			for p := range n.tree() {
				if d := notebookOf(p); d != "" && path.Base(p) == restoringMark {
					t.Fatalf("%s: the mark was left", at)
				}
			}
			// Tried again, it is done, or says it has been.
			switch o.name {
			case "trash":
				n.Trash(g.ID)
				if _, err := n.Trashed(g.ID); err != nil || len(n.tree()) != 0 {
					t.Fatal(at, err, n.tree())
				}
				if err := n.Restore(g.ID, ""); err != nil {
					t.Fatal(at, err)
				}
			case "restore", "restore elsewhere":
				n.Restore(g.ID, "")
				if x := n.only(); names(x) != wholeNames {
					t.Fatal(at, x)
				}
			case "apply", "apply and move":
				cur, _ := n.Get(g.ID)
				bigger(n, "x.ink")
				dir := map[string]string{"apply": "N.ink", "apply and move": "X/M.ink"}[o.name]
				if _, err := n.Apply(g.ID, cur.Rev, bigger2(dir)); err != nil {
					t.Fatal(at, err)
				}
				if fmt.Sprint(n.versions(g.ID, "page-001.stylog")) != "["+pg1+"]" {
					t.Fatalf("%s: versions %v", at, n.versions(g.ID, "page-001.stylog"))
				}
			}
			check("tried again")
			if !crashed {
				break
			}
			if crashAt > 60 {
				t.Fatal("never finishes")
			}
		}
	}
}

// bigger2 is the group TestNotebookCrashes applies, without staging anything (that would count as writes).
func bigger2(dir string) Group {
	g := Group{Dir: dir}
	for name, c := range map[string]string{"page-001.stylog": "replaced by something else", "page-002-00112233aabbccdd.stylog": pg2 + " more", "page-004.stylog": pg3,
		"pictures/aa.jpg": "a picture", "source.pdf": "a pdf", "cover.stylog": "a new cover", "note.json": `{"name":"C"}`} {
		g.Files = append(g.Files, File{dir + "/" + name, hashBytes([]byte(c))})
	}
	sortFiles(g.Files)
	return g
}

// Anything in any order, with crashes: whatever was ever on a page can still be got back, no two
// records share a folder, and no page is in a notebook it was not written in.
func TestNotebookRandom(t *testing.T) {
	for seed := int64(0); seed < 400; seed++ {
		r := rand.New(rand.NewSource(seed))
		n := newNb(t)
		var ever []string
		count := 0
		text := func(nbk string) string {
			count++
			s := fmt.Sprintf("<%s %d> long enough to be a page", nbk, count)
			ever = append(ever, s)
			return s
		}
		made := 0
		var trace []string
		for step := 0; step < 40; step++ {
			gs, _ := n.List()
			var live []Group
			for _, g := range gs {
				if _, err := os.Stat(n.p(g.Dir)); err == nil && g.Dir != "" {
					live = append(live, g)
				}
			}
			crashAt := 0
			if r.Intn(4) == 0 {
				crashAt = 1 + r.Intn(8)
			}
			sort.Slice(live, func(i, j int) bool { return live[i].Dir < live[j].Dir }) // not by ID, so a seed always gives the same run
			k := r.Intn(12)
			if len(live) == 0 {
				k = 0
			}
			folder := []string{"", "A", "B"}[r.Intn(3)]
			var g Group
			if len(live) > 0 {
				g = live[r.Intn(len(live))]
			}
			trace = append(trace, fmt.Sprintf("%d on %s crash %d", k, g.Dir, crashAt))
			crashed := attempt(crashAt, func() {
				switch k {
				case 0:
					made++
					d := path.Join(folder, fmt.Sprintf("N%d.ink", made))
					n.put(d+"/page-001.stylog", text(fmt.Sprint("n", made)))
				case 1, 2: // write in a page, or add one
					f := g.Files[r.Intn(len(g.Files))]
					b, err := os.ReadFile(n.p(f.Path))
					if err != nil {
						return
					}
					owner, _, _ := strings.Cut(string(b)[1:], " ")
					if r.Intn(2) == 0 {
						s := string(b) + fmt.Sprintf("+%d", step)
						ever = append(ever, s)
						n.put(f.Path, s)
					} else {
						n.put(fmt.Sprintf("%s/page-%03d.stylog", g.Dir, 100+step), text(owner))
					}
				case 3:
					to := path.Join(folder, fmt.Sprintf("R%d.ink", r.Intn(6)))
					if _, err := os.Stat(n.p(to)); err != nil {
						n.rename(g.Dir, to)
					}
				case 4:
					n.Trash(g.ID)
				case 5, 6:
					if ts, _ := n.ListTrash(); len(ts) > 0 {
						sort.Slice(ts, func(i, j int) bool { return ts[i].DeletedRev < ts[j].DeletedRev })
						n.Restore(ts[r.Intn(len(ts))].Group.ID, folder)
					}
				case 7:
					n.Move(g.ID, folder)
				case 8, 9: // a commit: one page replaced, one added
					want := g
					want.Files = slices.Clone(g.Files)
					b, err := os.ReadFile(n.p(g.Files[0].Path))
					if err != nil {
						return
					}
					owner, _, _ := strings.Cut(string(b)[1:], " ")
					a, c := text(owner), text(owner)
					n.stage(a, c)
					i := r.Intn(len(want.Files))
					was := len(ever)
					want.Files[i].Version = hashBytes([]byte(a))
					want.Files = append(want.Files, File{fmt.Sprintf("%s/page-%03d.stylog", g.Dir, 500+step), hashBytes([]byte(c))})
					if _, err := n.Apply(g.ID, g.Rev, want); err != nil {
						ever = ever[:was-2] // refused: these never arrived
					}
				case 10:
					n.TrashKeeping(g.ID, g.Rev-1, "dev")
				case 11:
					if cs, _ := n.ListCandidates(); len(cs) > 0 {
						n.RestoreCandidate(cs[r.Intn(len(cs))].Key, folder)
					}
				}
			})
			if crashed {
				if k == 8 || k == 9 { // it may not have arrived; what was replaced still must be there
					ever = ever[:len(ever)-2]
				}
				v, err := Open(n.root)
				if err != nil {
					t.Fatalf("seed %d: %v\n%s", seed, err, strings.Join(trace, "\n"))
				}
				v.SetNotebooks(true)
				n = &nb{v, t}
			}
			if r.Intn(2) == 0 || crashed {
				n.scan()
			}
		}
		n.scan()
		for _, c := range ever {
			if !n.keeps(c) {
				t.Fatalf("seed %d: %q is lost\n%s", seed, c, strings.Join(trace, "\n"))
			}
		}
		gs, _ := n.List()
		dirs := map[string]bool{}
		for _, g := range gs {
			if dirs[g.Dir] {
				t.Fatalf("seed %d: two records for %s\n%s", seed, g.Dir, strings.Join(trace, "\n"))
			}
			dirs[g.Dir] = true
		}
		of := map[string]string{}
		for p, c := range n.tree() {
			d := notebookOf(p)
			if d == "" || !isPage(p) {
				continue
			}
			owner, _, _ := strings.Cut(c, " ")
			if of[d] != "" && of[d] != owner {
				t.Fatalf("seed %d: %s has pages of %s and %s\n%s", seed, d, of[d], owner, strings.Join(trace, "\n"))
			}
			of[d] = owner
		}
	}
}

// How long a scan, trash and restore of a big notebook take.
func TestBigNotebook(t *testing.T) {
	if testing.Short() {
		t.Skip()
	}
	n := newNb(t)
	for i := 0; i < 300; i++ {
		n.put(fmt.Sprintf("N.ink/page-%03d.stylog", i), fmt.Sprint(i)+strings.Repeat("s", 200<<10))
	}
	n.put("N.ink/source.pdf", strings.Repeat("p", 200<<20))
	start := time.Now()
	n.scan()
	first := time.Since(start)
	t.Logf("first scan: %v", first)
	start = time.Now()
	n.scan()
	t.Logf("nothing changed: %v", time.Since(start))
	g := n.only()
	n.put("N.ink/page-007.stylog", "7"+strings.Repeat("s", 200<<10)+"more")
	start = time.Now()
	n.scan()
	t.Logf("one page changed: %v", time.Since(start))
	start = time.Now()
	if err := n.Trash(g.ID); err != nil {
		t.Fatal(err)
	}
	if err := n.Restore(g.ID, ""); err != nil {
		t.Fatal(err)
	}
	took := time.Since(start)
	t.Logf("trash and restore: %v", took)
	if took > max(5*time.Second, 2*first) { // a slow disk takes long to read it all, too
		t.Error("the folder was copied, not moved?")
	}
}

func TestApplyNotebookFileThatIsAlsoAFolder(t *testing.T) {
	n := newNb(t)
	if _, err := n.Apply(newID(), 0, n.want("N.ink", "page-001.stylog", pg1, "page-001.stylog/x", pg2)); !errors.Is(err, ErrBadGroup) {
		t.Fatal(err)
	}
	n.shows(map[string]string{})
}

// Two lost notebooks one folder could be, and pages too small to tell: never guessed.
func TestRenameNotGuessed(t *testing.T) {
	n := newNb(t)
	n.put("A.ink/page-001.stylog", pg1)
	n.put("B.ink/page-001.stylog", pg1)
	n.scan()
	gs, _ := n.List()
	n.rename("A.ink", "C.ink")
	n.rename("B.ink", ".trash/B.ink")
	n.scan()
	for _, g := range gs {
		if got, _ := n.Get(g.ID); got.Dir != g.Dir {
			t.Fatalf("%s became %s", g.Dir, got.Dir)
		}
	}
	if gs, _ := n.List(); len(gs) != 3 {
		t.Fatal(gs)
	}

	n = newNb(t)
	n.put("A.ink/page-001.stylog", "blank")
	n.scan()
	g := n.only()
	n.rename("A.ink", "B.ink")
	n.scan()
	if got, _ := n.Get(g.ID); got.Dir != "A.ink" {
		t.Fatal("a blank page was taken for proof:", got)
	}
}

// Two that swapped names wait as they are: at no write does a record point at the other's folder.
func TestSwapWaits(t *testing.T) {
	n := newNb(t)
	n.put("A.ink/page-00a.stylog", pg1)
	n.put("B.ink/page-00b.stylog", pg2)
	n.scan()
	gs, _ := n.List()
	n.rename("A.ink", "T.ink")
	n.rename("B.ink", "A.ink")
	n.rename("T.ink", "B.ink")
	n.scan()
	for _, g := range gs {
		if got, _ := n.Get(g.ID); got.Dir != g.Dir || got.Rev != g.Rev {
			t.Fatal(got)
		}
	}
	if m, _ := n.Missing(); len(m) != 2 {
		t.Fatal(m)
	}
}

// An empty folder at its name is still someone's.
func TestRestoreNotebookOntoEmptyFolder(t *testing.T) {
	n := newNb(t)
	n.whole("N.ink")
	n.scan()
	g := n.only()
	n.Trash(g.ID)
	os.Mkdir(n.p("N.ink"), 0o755)
	if err := n.Restore(g.ID, ""); !errors.Is(err, ErrExists) {
		t.Fatal(err)
	}
	if err := n.Move(g.ID, "x"); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
}

// half leaves a restore of g to folder as a crash would: noted in the trash, its folder moved by do.
func (n *nb) half(g Group, folder string, do func(inTrash string)) {
	rec, err := n.readTrash(g.ID)
	if err != nil {
		n.t.Fatal(err)
	}
	rec.Restoring = &folder
	n.writeTrashRecord(g.ID, rec)
	do(filepath.Join(n.trashPath(g.ID), "files", path.Base(g.Dir)))
}

func TestHalfRestoredNotebook(t *testing.T) {
	start := func() (*nb, Group) {
		n := newNb(t)
		n.whole("N.ink")
		n.scan()
		g := n.only()
		n.Trash(g.ID)
		return n, g
	}
	for _, folder := range []string{"", "Else"} {
		at := path.Join(folder, "N.ink")
		// Moved, its mark in it: finished on open, the mark gone.
		n, g := start()
		n.half(g, folder, func(in string) {
			os.WriteFile(filepath.Join(in, restoringMark), []byte(g.ID), 0o644)
			os.MkdirAll(n.p(folder), 0o755)
			os.Rename(in, n.p(at))
		})
		if ch := n.scan(); len(ch) != 0 {
			t.Fatal("taken for a new notebook before it was finished:", ch)
		}
		n = openNb(t, n.root)
		if got := n.only(); got.ID != g.ID || got.Dir != at || names(got) != wholeNames || n.tree()[at+"/"+restoringMark] != "" {
			t.Fatal(got, n.tree())
		}
		// Its folder is gone and a stranger's is at its name: never claimed, and not adopted while that is unsettled.
		n, g = start()
		n.half(g, folder, func(in string) {
			os.Rename(in, filepath.Join(n.root, ".elsewhere-for-now"))
			n.put(at+"/page-001.stylog", pg1)
		})
		n = openNb(t, n.root)
		if ch := n.scan(); len(ch) != 0 {
			t.Fatal(ch)
		}
		if err := n.Restore(g.ID, ""); !errors.Is(err, ErrExists) {
			t.Fatal(err)
		}
	}
	// The record was saved, only the trash entry and the mark were left.
	n, g := start()
	rec, _ := n.readTrash(g.ID)
	n.Restore(g.ID, "")
	empty := ""
	rec.Restoring = &empty
	n.writeTrashRecord(g.ID, rec)
	n.put("N.ink/"+restoringMark, g.ID)
	n = openNb(t, n.root)
	if _, ok := n.tree()["N.ink/"+restoringMark]; ok {
		t.Fatal("the mark was left")
	}
	if _, err := n.Trashed(g.ID); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
}

// A commit that has not finished is nobody else's business: a scan neither adopts its folder nor touches its record.
func TestScanLeavesUnfinishedCommitAlone(t *testing.T) {
	n := newNb(t)
	n.whole("N.ink")
	n.scan()
	g := n.only()
	for _, p := range []pendingApply{
		{ID: newID(), Group: Group{Dir: "New.ink"}},
		{ID: g.ID, Group: Group{Dir: "Moved.ink"}, DirFrom: "N.ink"},
	} {
		b := fmt.Sprintf(`{"id":%q,"group":{"dir":%q,"files":[]},"steps":[],"dir_from":%q}`, p.ID, p.Group.Dir, p.DirFrom)
		if _, err := writeAtomic(n.pendingPath(p.ID), strings.NewReader(b), true); err != nil {
			t.Fatal(err)
		}
	}
	n.put("New.ink/page-001.stylog", pg1)
	n.put("N.ink/page-001.stylog", "written in")
	if ch := n.scan(); len(ch) != 0 {
		t.Fatal(ch)
	}
	if got := n.only(); got.Rev != g.Rev {
		t.Fatal(got)
	}
	n.rename("N.ink", "Moved.ink") // the commit's own move, half way
	n.put("Moved.ink/page-001.stylog", pg1)
	if ch := n.scan(); slices.ContainsFunc(ch, func(c Change) bool { return c.Kind != WentMissing }) {
		t.Fatal(ch)
	}
	if got := n.only(); got.Dir != "N.ink" {
		t.Fatal(got)
	}
}

// A candidate whose place is taken is refused before its note leaves the trash.
func TestCandidateRefusedBeforeTrashMoves(t *testing.T) {
	n := newNb(t)
	n.whole("N.ink")
	n.scan()
	g := n.only()
	n.Trash(g.ID)
	want := n.want("B/M.ink", "page-001.stylog", pg1)
	c, err := n.AddCandidate(g.ID, want, "dev", EditedAfterDelete)
	if err != nil {
		t.Fatal(err)
	}
	os.MkdirAll(n.p("B/M.ink"), 0o755)
	if _, err := n.RestoreCandidate(c.Key, ""); !errors.Is(err, ErrExists) {
		t.Fatal(err)
	}
	if _, err := n.Trashed(g.ID); err != nil {
		t.Fatal("it left the trash:", err)
	}
}

// A page that has grown since its newest version is not that version: it is kept too.
func TestGrownPageIsKeptAgain(t *testing.T) {
	n := newNb(t)
	id := newID()
	var rev uint64
	for _, c := range []string{"first", "other", "first", "first and more", "other again"} {
		g, err := n.Apply(id, rev, n.want("N.ink", "page-001.stylog", c))
		if err != nil {
			t.Fatal(err)
		}
		rev = g.Rev
	}
	n2 := n.versions(id, "page-001.stylog")
	if fmt.Sprint(n2) != "[first and more other first]" {
		t.Fatal(n2)
	}
	id = newID()
	rev = 0
	for _, c := range []string{"aaa", "bbb", "bbb+", "ccc"} {
		g, err := n.ApplyKeeping(id, rev, n.want("K.ink", "page-001.stylog", c))
		if err != nil {
			t.Fatal(err)
		}
		rev = g.Rev
	}
	if got := n.versions(id, "page-001.stylog"); fmt.Sprint(got) != "[bbb+ bbb aaa]" {
		t.Fatal(got)
	}
}

func TestNotebookNeverTurnsIntoLooseFiles(t *testing.T) {
	n := newNb(t)
	id := newID()
	g, err := n.Apply(id, 0, n.want("N.ink", "page-001.stylog", pg1))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := n.Apply(id, g.Rev, Group{Files: []File{{"Else/page-001.stylog", hashBytes([]byte(pg1))}}}); !errors.Is(err, ErrBadGroup) {
		t.Fatal(err)
	}
	n.put("Empty.ink/note.json", "{}")
	n.scan()
	if l := n.LooseNotebooks(); len(l) != 0 {
		t.Fatal("one with no pages yet is reported:", l)
	}
}

// A name another notebook's record still has (its folder was renamed, and no scan has seen it) is taken.
func TestNameAnotherRecordHas(t *testing.T) {
	n := newNb(t)
	n.put("A.ink/page-001.stylog", pg1)
	n.put("x/A.ink/page-001.stylog", pg2)
	n.put("T/A.ink/page-001.stylog", pg3)
	n.scan()
	gs, _ := n.List()
	by := map[string]Group{}
	for _, g := range gs {
		by[g.Dir] = g
	}
	n.Trash(by["T/A.ink"].ID)
	n.rename("A.ink", "Renamed.ink")
	if err := n.Move(by["x/A.ink"].ID, "."); !errors.Is(err, ErrExists) {
		t.Error("move:", err)
	}
	if err := n.Restore(by["T/A.ink"].ID, "."); !errors.Is(err, ErrExists) {
		t.Error("restore:", err)
	}
	if _, err := n.Apply(newID(), 0, n.want("A.ink", "page-001.stylog", pg3)); !errors.Is(err, ErrExists) {
		t.Error("new:", err)
	}
	cur, _ := n.Get(by["x/A.ink"].ID)
	if _, err := n.Apply(cur.ID, cur.Rev, n.want("A.ink", "page-001.stylog", pg2)); !errors.Is(err, ErrExists) {
		t.Error("moved by a commit:", err)
	}
	n.scan() // now the rename is known, and the name is free
	if err := n.Move(by["x/A.ink"].ID, "."); err != nil {
		t.Error(err)
	}
	if g, _ := n.Get(by["A.ink"].ID); g.Dir != "Renamed.ink" {
		t.Error(g)
	}
	// A name an unfinished commit will take is taken too.
	p := `{"id":"` + strings.Repeat("c", 26) + `","group":{"dir":"Soon/A.ink","files":[]},"steps":[]}`
	writeAtomic(n.pendingPath(strings.Repeat("c", 26)), strings.NewReader(p), true)
	if err := n.Move(by["x/A.ink"].ID, "Soon"); !errors.Is(err, ErrExists) {
		t.Error("onto an unfinished commit:", err)
	}
}

// A commit a crash interrupted never writes over what was written since: not a page it changes, not
// one it adds, and not in a folder someone else made.
func TestResumedCommitNeverOverwrites(t *testing.T) {
	for crashAt := 1; crashAt < 30; crashAt++ {
		for _, fresh := range []bool{false, true} {
			n := newNb(t)
			id := newID()
			var rev uint64
			if !fresh {
				g, err := n.Apply(id, 0, n.want("N.ink", "cover.stylog", "c", "page-001.stylog", pg1))
				if err != nil {
					t.Fatal(err)
				}
				rev = g.Rev
			}
			want := n.want("N.ink", "cover.stylog", "c2", "page-001.stylog", "replaced", "page-002.stylog", pg2)
			crashed := attempt(crashAt, func() { n.Apply(id, rev, want) })
			for _, name := range []string{"cover.stylog", "page-001.stylog", "page-002.stylog"} {
				n.put("N.ink/"+name, "written since the crash: "+name)
			}
			before := n.tree()
			for i := 0; i < 3; i++ {
				n = openNb(t, n.root)
				n.scan()
			}
			for p, c := range before {
				if n.tree()[p] != c {
					t.Fatalf("crash at %d, new %v: %s was overwritten with %q", crashAt, fresh, p, n.tree()[p])
				}
			}
			if !crashed {
				break
			}
		}
	}
}

func TestNotebookRenamedOnlyInCase(t *testing.T) {
	n := newNb(t)
	id := newID()
	g, err := n.Apply(id, 0, n.want("Maths.ink", "page-001.stylog", pg1))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := n.Apply(id, g.Rev, n.want("maths.ink", "page-001.stylog", pg1)); err != nil {
		t.Fatal(err)
	}
	n.shows(map[string]string{"maths.ink/page-001.stylog": pg1})
}

// A page the app deleted after the crash is not put back by the resumed commit.
func TestResumedCommitLeavesADeletedPage(t *testing.T) {
	n := newNb(t)
	id := newID()
	g, err := n.Apply(id, 0, n.want("N.ink", "page-001.stylog", pg1, "page-002.stylog", pg2))
	if err != nil {
		t.Fatal(err)
	}
	want := n.want("N.ink", "page-001.stylog", pg1+"+", "page-002.stylog", pg2)
	// Stopped at the page's own write: the journal is there, the page is not written yet.
	hit := false
	func() {
		defer atomicfile.SetBeforeWrite(nil)
		defer func() { hit = recover() != nil }()
		atomicfile.SetBeforeWrite(func(dst string) {
			if strings.HasSuffix(dst, "page-001.stylog") {
				panic("crash")
			}
		})
		n.Apply(id, g.Rev, want)
	}()
	if !hit {
		t.Fatal("did not stop at the page")
	}
	n.rename("N.ink/page-001.stylog", "N.ink/.deleted/page-001.stylog")
	for i := 0; i < 3; i++ {
		n = openNb(t, n.root)
		n.scan()
	}
	n.shows(map[string]string{"N.ink/page-002.stylog": pg2, "N.ink/.deleted/page-001.stylog": pg1})
}
