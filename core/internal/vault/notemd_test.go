package vault

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
)

func (n *nb) note() string {
	n.t.Helper()
	b, _, err := n.NotebookNote(n.only().ID)
	if err != nil {
		n.t.Fatal(err)
	}
	return string(b)
}

func (n *nb) noteVer() string { g := n.only(); return g.noteVersion() }

func (n *nb) on(rel, want string) {
	n.t.Helper()
	if b, err := os.ReadFile(n.p(rel)); err != nil || string(b) != want {
		n.t.Fatalf("%s: %q %v, want %q", rel, b, err, want)
	}
}

func (n *nb) off(rel string) {
	n.t.Helper()
	if _, err := os.Lstat(n.p(rel)); err == nil {
		n.t.Fatalf("%s is there", rel)
	}
}

// noted is a vault with one notebook, A.ink, with a Markdown.
func noted(t *testing.T) (*nb, string) {
	n := newNb(t)
	n.whole("A.ink")
	n.scan()
	id := n.only().ID
	if _, err := n.WriteNotebookNote(id, []byte("text"), ""); err != nil {
		t.Fatal(err)
	}
	n.settled()
	return n, id
}

// settled makes a scan see what was just written.
func (n *nb) settled() {
	old := Settle
	Settle = 0
	defer func() { Settle = old }()
	n.scan()
}

func TestNotebookNoteReadsAndWrites(t *testing.T) {
	n, id := noted(t)
	n.on("A.ink/A.md", "text")
	n.off("A.ink/note.md")
	g := n.only()
	if g.noteVersion() != hashBytes([]byte("text")) || g.Note != nil {
		t.Fatalf("%+v", g)
	}
	if len(must(n.Missing())) != 0 {
		t.Fatal("missing")
	}
	if _, err := n.Verify(id); err != nil {
		t.Fatal(err)
	}
	if _, err := n.WriteNotebookNote(id, []byte("x"), "0000"); !errors.Is(err, ErrConflict) {
		t.Fatal(err)
	}
	if _, err := n.WriteNotebookNote(id, []byte("x"), ""); !errors.Is(err, ErrConflict) {
		t.Fatal("made a second time:", err)
	}
	ver, err := n.WriteNotebookNote(id, []byte("second"), g.noteVersion())
	if err != nil || n.note() != "second" {
		t.Fatal(err)
	}
	// An edit on disk that no scan has seen is never written over.
	n.put("A.ink/A.md", "by hand")
	if _, err := n.WriteNotebookNote(id, []byte("third"), ver); !errors.Is(err, ErrConflict) {
		t.Fatal(err)
	}
	if _, err := n.WriteNotebookNote(id, []byte("second"), ver); !errors.Is(err, ErrConflict) {
		t.Fatal(err)
	}
	n.on("A.ink/A.md", "by hand")
	n.scan()
	if n.note() != "by hand" || n.noteVer() != hashBytes([]byte("by hand")) {
		t.Fatal("the scan missed the edit")
	}
}

func TestNotebookNoteHistory(t *testing.T) {
	n, id := noted(t)
	n.SetHistoryWindow(0)
	n.WriteNotebookNote(id, []byte("second"), n.noteVer())
	n.put("A.ink/A.md", "by hand")
	n.scan()
	var all []string
	for _, ver := range must(n.History(id)) {
		all = append(all, string(must(n.ReadVersion(id, ver.ID))))
	}
	if got := strings.Join(all, ","); got != "by hand,second,text" {
		t.Fatal(got)
	}
}

func TestNotebookNoteNeverTakesAFile(t *testing.T) {
	n := newNb(t)
	n.whole("A.ink")
	n.scan()
	n.put("A.ink/A.md", "somebody's")
	if _, err := n.WriteNotebookNote(n.only().ID, []byte("x"), ""); !errors.Is(err, ErrExists) {
		t.Fatal(err)
	}
	n.on("A.ink/A.md", "somebody's")
}

func TestNotebookNoteFollowsTheFolder(t *testing.T) {
	for name, edit := range map[string]string{"unchanged": "text", "edited before the scan": "edited"} {
		t.Run(name, func(t *testing.T) {
			n, id := noted(t)
			n.rename("A.ink", "B.ink")
			n.put("B.ink/A.md", edit)
			n.scan()
			if g := n.only(); g.ID != id || g.Dir != "B.ink" || n.note() != edit {
				t.Fatalf("%+v", g)
			}
			n.on("B.ink/B.md", edit)
			n.off("B.ink/A.md")
			if len(n.scan()) != 0 || len(must(n.Missing())) != 0 {
				t.Fatal("not settled")
			}
		})
	}
}

func TestNotebookNoteFollowsAMoveAndACommit(t *testing.T) {
	n, id := noted(t)
	if err := n.Move(id, "Maths"); err != nil {
		t.Fatal(err)
	}
	n.on("Maths/A.ink/A.md", "text")
	g := n.only()
	if _, err := n.Apply(id, g.Rev, g.InDir("Maths/B.ink")); err != nil {
		t.Fatal(err)
	}
	n.on("Maths/B.ink/B.md", "text")
	n.off("Maths/B.ink/A.md")
	if err := n.Trash(id); err != nil {
		t.Fatal(err)
	}
	if err := n.Restore(id, "Other"); err != nil {
		t.Fatal(err)
	}
	n.on("Other/B.ink/B.md", "text")
	n.settled()
	if n.note() != "text" {
		t.Fatal("lost")
	}
}

// Both names are there: the old one is the Markdown, and the other file keeps its text.
func TestNotebookNoteBothNames(t *testing.T) {
	n, _ := noted(t)
	n.rename("A.ink", "B.ink")
	n.put("B.ink/B.md", "another file")
	n.scan()
	n.on("B.ink/B.md", "text")
	n.on("B.ink/B 2.md", "another file")
	n.scan()
	if _, ok := byName(n.only())["B 2.md"]; !ok || n.note() != "text" {
		t.Fatal(names(n.only()))
	}
}

func byName(g Group) map[string]File { return g.byName() }

// A file of the folder's name that is an attachment keeps it, and no two files share a place.
func TestNotebookNoteBesideAnAttachment(t *testing.T) {
	n, id := noted(t)
	n.put("A.ink/B.md", "attached")
	n.scan()
	g := n.only()
	if _, err := n.Apply(id, g.Rev, g.InDir("B.ink")); err != nil {
		t.Fatal(err)
	}
	n.on("B.ink/B.md", "attached")
	n.on("B.ink/note.md", "text")
	n.settled()
	g = n.only()
	if n.note() != "text" || g.byName()["B.md"].Version != hashBytes([]byte("attached")) {
		t.Fatal(names(g))
	}
	n.rename("B.ink", "C.ink") // by hand
	n.settled()
	n.on("C.ink/C.md", "text")
	n.on("C.ink/B.md", "attached")
}

// An older build called it note.md on disk.
func TestNotebookNoteFromAnOlderBuild(t *testing.T) {
	n, id := noted(t)
	n.rename("A.ink/A.md", "A.ink/note.md")
	n.scan()
	n.on("A.ink/A.md", "text")
	n.put("A.ink/note.md", "another file")
	if _, err := n.Verify(id); !errors.Is(err, ErrConflict) {
		t.Fatal("it could be cleared with a file nobody has:", err)
	}
	n.scan()
	n.on("A.ink/A.md", "text")
	n.on("A.ink/note 2.md", "another file")
}

type busy map[string]bool

func (b busy) Free(dir string) bool { return !b[dir] }
func (b busy) Hold(dir string) bool { return !b[dir] }
func (b busy) Release(_, _ string)  {}

// While the app has the notebook nothing of it is renamed or written.
func TestNotebookNoteWaitsForTheApp(t *testing.T) {
	n, id := noted(t)
	b := busy{"A.ink": true, "B.ink": true}
	n.keeper, n.held = b, map[string]bool{}
	if _, err := n.WriteNotebookNote(id, []byte("x"), n.noteVer()); !errors.Is(err, ErrInUse) {
		t.Fatal(err)
	}
	n.rename("A.ink", "B.ink")
	if _, pending, err := n.Rescan(); err != nil || !pending {
		t.Fatal(pending, err)
	}
	n.on("B.ink/A.md", "text")
	if g := n.only(); g.ID != id || g.Dir != "A.ink" {
		t.Fatalf("%+v", g)
	}
	delete(b, "B.ink")
	n.scan()
	n.on("B.ink/B.md", "text")
	if g := n.only(); g.ID != id || g.Dir != "B.ink" {
		t.Fatalf("%+v", g)
	}
}

// A crash between the folder's rename and its Markdown's is finished on open,
// and by a scan if it was no commit but a move.
func TestNotebookNoteCrashBetweenTheRenames(t *testing.T) {
	n, id := noted(t)
	g := n.only()
	want := g.InDir("B.ink")
	p := pendingApply{ID: id, Group: want, Steps: []applyStep{}, DirFrom: "A.ink", NoteFrom: "A.md"}
	b, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := writeAtomic(n.pendingPath(id), bytes.NewReader(b), true); err != nil {
		t.Fatal(err)
	}
	n.rename("A.ink", "B.ink")
	re := openNb(t, n.root)
	re.on("B.ink/B.md", "text")
	re.off("B.ink/A.md")
	if g := re.only(); g.ID != id || g.Dir != "B.ink" || re.note() != "text" {
		t.Fatalf("%+v", g)
	}
}

// What a merge replaces is kept, with history off too.
func TestNotebookNoteHistoryOffKeepsWhatAMergeReplaces(t *testing.T) {
	n := newNb(t)
	n.SetHistoryDefault(false)
	n.whole("A.ink")
	n.put("A.ink/A.md", "typed by hand")
	n.scan()
	g := n.only()
	n.stage("merged")
	want := g
	want.Files = nil
	for _, f := range g.Files {
		if g.name(f) == NoteMD {
			f.Version = hashBytes([]byte("merged"))
		}
		want.Files = append(want.Files, f)
	}
	if _, err := n.ApplyKeeping(g.ID, g.Rev, want); err != nil {
		t.Fatal(err)
	}
	n.on("A.ink/A.md", "merged")
	for _, ver := range must(n.History(g.ID)) {
		if string(must(n.ReadVersion(g.ID, ver.ID))) == "typed by hand" {
			return
		}
	}
	t.Fatal("the text the merge replaced is gone")
}

// An edit soon after the reader wrote is a version of its own: the reading stays to go back to. Later edits fold as ever.
func TestNotebookNoteReadingIsNotFoldedInto(t *testing.T) {
	n := newNb(t)
	n.whole("A.ink")
	n.scan()
	id := n.only().ID
	ver, err := n.WriteNotebookNoteKeeping(id, []byte("the reading"), "", nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{"an edit", "and another"} {
		if ver, err = n.WriteNotebookNote(id, []byte(text), ver); err != nil {
			t.Fatal(err)
		}
	}
	var all []string
	for _, x := range must(n.History(id)) {
		all = append(all, string(must(n.ReadVersion(id, x.ID))))
	}
	if got := strings.Join(all, ","); got != "and another,the reading" {
		t.Fatal(got)
	}
	if _, _, err := n.PruneHistory(n.now(), false); err != nil {
		t.Fatal(err)
	}
}
