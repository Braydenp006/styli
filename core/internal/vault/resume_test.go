package vault

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"styli/core/internal/atomicfile"
)

type crashedHere struct{}

// crashApply runs an Apply that dies just before write n. It says whether it
// got that far.
func crashApply(root string, n int, apply func()) (crashed bool) {
	count := 0
	atomicfile.SetBeforeWrite(func(dst string) {
		if strings.HasPrefix(dst, root) {
			if count++; count == n {
				panic(crashedHere{})
			}
		}
	})
	defer func() {
		atomicfile.SetBeforeWrite(nil)
		if r := recover(); r != nil {
			if _, ok := r.(crashedHere); !ok {
				panic(r)
			}
			crashed = true
		}
	}()
	apply()
	return false
}

// foundIn reports whether text is in a file of the vault folder.
func foundIn(root, text string) bool {
	ok := false
	filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err == nil && d.IsDir() && d.Name() == idsDir {
			return filepath.SkipDir
		}
		if err == nil && d.Type().IsRegular() {
			b, _ := os.ReadFile(p)
			ok = ok || string(b) == text
		}
		return nil
	})
	return ok
}

// A commit that a crash cut short never writes over what someone wrote since,
// wherever the crash came and whatever the commit does; its ID stays with the
// edited file, and the device's change can be sent again.
func TestResumedCommitKeepsAnEditMadeSince(t *testing.T) {
	defer func(s time.Duration) { Settle = s }(Settle)
	Settle = 0
	for _, history := range []bool{true, false} {
		for name, note := range map[string]string{"replace": "a.md", "rename and replace": "b.md", "move and replace": "x/a.md"} {
			for n := 1; ; n++ {
				v, root := open(t)
				v.SetHistoryDefault(history)
				g := must(v.CreateNote("a.md", []byte("one")))
				g = must(v.AddFile(g.ID, "pic.png", strings.NewReader("old")))
				two, pic := stage(t, v, "two"), stage(t, v, "new")
				dir := ""
				if i := strings.LastIndex(note, "/"); i >= 0 {
					dir = note[:i+1]
				}
				want := Group{Note: &File{note, two}, Files: []File{{dir + "pic.png", pic}}}
				if !crashApply(root, n, func() { v.Apply(g.ID, g.Rev, want) }) {
					if n < 4 {
						t.Fatalf("%s: only %d writes", name, n)
					}
					break
				}
				for _, f := range []string{"a.md", note, "pic.png", dir + "pic.png"} {
					p := filepath.Join(root, f)
					if _, err := os.Stat(p); err == nil {
						os.WriteFile(p, []byte("typed since in "+filepath.Ext(f)), 0o600)
					}
				}
				v2 := must(Open(root))
				v2.SetHistoryDefault(history)
				if _, _, err := v2.Rescan(); err != nil {
					t.Fatal(err)
				}
				for _, text := range []string{"typed since in .md", "typed since in .png"} {
					if !foundIn(root, text) {
						t.Fatalf("%s, history %v, crash at write %d: %q was lost", name, history, n, text)
					}
				}
				if gs := must(v2.List()); len(gs) != 1 || gs[0].ID != g.ID {
					t.Fatalf("%s, crash at write %d: the edit lost its ID: %+v", name, n, gs)
				}
				if m := must(v2.Missing()); len(m) != 0 {
					t.Fatalf("%s, crash at write %d: missing %+v", name, n, m)
				}
				cur, err := v2.Apply(g.ID, g.Rev, want) // the device sends it again
				if !errors.Is(err, ErrConflict) || cur.Note == nil || cur.Rev == 0 {
					t.Fatalf("%s, crash at write %d: the resend must be merged, got %v %+v", name, n, err, cur)
				}
			}
		}
	}
}

// Nobody edited anything: the commit is finished, at every crash.
func TestResumedCommitIsFinishedIfNothingChanged(t *testing.T) {
	for n := 1; ; n++ {
		v, root := open(t)
		g := must(v.CreateNote("a.md", []byte("one")))
		g = must(v.AddFile(g.ID, "pic.png", strings.NewReader("old")))
		want := Group{Note: &File{"x/b.md", stage(t, v, "two")}, Files: []File{{"x/pic.png", stage(t, v, "new")}}}
		if !crashApply(root, n, func() { v.Apply(g.ID, g.Rev, want) }) {
			break
		}
		v2 := must(Open(root))
		stage(t, v2, "two") // the device's retry uploads again
		stage(t, v2, "new")
		if _, err := v2.Apply(g.ID, g.Rev, want); err != nil {
			t.Fatalf("crash at write %d: %v", n, err)
		}
		if read(t, root, "x/b.md") != "two" || read(t, root, "x/pic.png") != "new" {
			t.Fatalf("crash at write %d: not finished", n)
		}
		if f := must(v2.FailedCommits()); len(f) != 0 {
			t.Fatalf("crash at write %d: set aside %+v", n, f)
		}
	}
}

// half leaves g with a journal for want, as if the app died right after writing it.
func half(t *testing.T, v *Vault, g Group, note File) {
	t.Helper()
	writeJSONFile(t, v.pendingPath(g.ID), pendingApply{ID: g.ID, Group: Group{Note: &note, Files: []File{}}, Steps: []applyStep{
		{Src: g.Note.Path, Dst: note.Path, Ver: note.Version, Content: note.Version != g.Note.Version, Was: g.Note.Version},
	}})
}

func TestResumedCommitLeavesWhatItDoesNotKnow(t *testing.T) {
	t.Run("a stranger at the new name", func(t *testing.T) {
		for _, text := range []string{"one", "two"} { // a plain rename, and a rename with new text
			v, root := open(t)
			g := must(v.CreateNote("a.md", []byte("one")))
			half(t, v, g, File{"b.md", stage(t, v, text)})
			os.WriteFile(filepath.Join(root, "b.md"), []byte("a stranger"), 0o600)
			v2 := must(Open(root))
			if read(t, root, "b.md") != "a stranger" || read(t, root, "a.md") != "one" {
				t.Fatal("a file was written over")
			}
			if got := must(v2.Get(g.ID)); got.Note.Path != "a.md" {
				t.Fatalf("the record took the stranger's name: %+v", got.Note)
			}
		}
	})
	t.Run("deleted since", func(t *testing.T) {
		v, root := open(t)
		g := must(v.CreateNote("a.md", []byte("one")))
		half(t, v, g, File{"a.md", stage(t, v, "two")})
		os.Remove(filepath.Join(root, "a.md"))
		must(Open(root))
		if foundIn(root, "two") {
			t.Fatal("a file removed since came back")
		}
	})
	t.Run("in the trash since", func(t *testing.T) {
		v, root := open(t)
		g := must(v.CreateNote("a.md", []byte("one")))
		half(t, v, g, File{"a.md", stage(t, v, "two")})
		v.Trash(g.ID)
		v2 := must(Open(root))
		if _, err := v2.Get(g.ID); !errors.Is(err, ErrNotFound) || must(v2.Trashed(g.ID)).Group.Note.Version != g.Note.Version {
			t.Fatalf("a trashed note came back: %v", err)
		}
	})
	t.Run("a rename of one in the trash since", func(t *testing.T) {
		v, root := open(t)
		g := must(v.CreateNote("a.md", []byte("one")))
		half(t, v, g, File{"b.md", g.Note.Version})
		v.Trash(g.ID)
		if v2 := must(Open(root)); len(must(v2.List())) != 0 {
			t.Fatal("a trashed note has a record again")
		}
	})
	t.Run("a journal from before versions were noted", func(t *testing.T) {
		v, root := open(t)
		g := must(v.CreateNote("a.md", []byte("one")))
		two := stage(t, v, "two")
		writeJSONFile(t, v.pendingPath(g.ID), pendingApply{ID: g.ID, Group: Group{Note: &File{"a.md", two}, Files: []File{}},
			Steps: []applyStep{{Src: "a.md", Dst: "a.md", Ver: two, Content: true}}})
		must(Open(root))
		if read(t, root, "a.md") != "one" {
			t.Fatal("written over without knowing what was there")
		}
	})
	// The record was saved and only the journal's removal was missed: what came
	// after the commit stands, and nothing is moved back.
	t.Run("a finished commit's journal", func(t *testing.T) {
		v, root := open(t)
		g := must(v.CreateNote("a.md", []byte("one")))
		two := stage(t, v, "two")
		must(v.Apply(g.ID, g.Rev, Group{Note: &File{"b.md", two}, Files: []File{}}))
		must(v.WriteNote(g.ID, []byte("three"), two))
		stage(t, v, "two")
		half(t, v, g, File{"b.md", two})
		v2 := must(Open(root))
		if got := must(v2.Get(g.ID)); got.Note.Path != "b.md" || read(t, root, "b.md") != "three" {
			t.Fatalf("%+v", got.Note)
		}
	})
}

// In the running app (no restart): the next push finds the unfinished commit,
// sets it aside and is answered with the group as it is, so the device merges.
func TestUnfinishedCommitIsSetAsideByTheNextPush(t *testing.T) {
	defer func(s time.Duration) { Settle = s }(Settle)
	Settle = 0
	v, root := open(t)
	g := must(v.CreateNote("a.md", []byte("one")))
	want := Group{Note: &File{"a.md", stage(t, v, "two")}, Files: []File{}}
	half(t, v, g, *want.Note)
	os.WriteFile(filepath.Join(root, "a.md"), []byte("typed since"), 0o600)
	for i := 0; i < 2; i++ { // before the scan has seen the edit, and after
		cur, err := v.Apply(g.ID, g.Rev, want)
		if !errors.Is(err, ErrConflict) || cur.Note == nil {
			t.Fatalf("got %v %+v", err, cur)
		}
		if _, _, err := v.Rescan(); err != nil {
			t.Fatal(err)
		}
	}
	if f := must(v.FailedCommits()); len(f) != 1 || f[0].NotePath != "a.md" {
		t.Fatalf("%+v", f)
	}
	if read(t, root, "a.md") != "typed since" {
		t.Fatal("the edit was written over")
	}
}

// One file of two has changed: neither is touched.
func TestResumedCommitIsAllOrNothing(t *testing.T) {
	v, root := open(t)
	g := must(v.CreateNote("a.md", []byte("one")))
	g = must(v.AddFile(g.ID, "pic.png", strings.NewReader("old")))
	two, pic := stage(t, v, "two"), stage(t, v, "new")
	writeJSONFile(t, v.pendingPath(g.ID), pendingApply{ID: g.ID, Group: Group{Note: &File{"a.md", two}, Files: []File{{"pic.png", pic}}}, Steps: []applyStep{
		{Src: "a.md", Dst: "a.md", Ver: two, Content: true, Was: g.Note.Version},
		{Src: "pic.png", Dst: "pic.png", Ver: pic, Content: true, Was: g.Files[0].Version},
	}})
	os.WriteFile(filepath.Join(root, "pic.png"), []byte("drawn since"), 0o600)
	must(Open(root))
	if read(t, root, "a.md") != "one" || read(t, root, "pic.png") != "drawn since" {
		t.Fatal("half of it was applied")
	}
}
