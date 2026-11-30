package syncdev

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"styli/core/internal/atomicfile"
	"styli/core/internal/vault"
)

// app stands in for the tablet app: it has some notebooks open.
type app struct {
	d        *device
	open     map[string]bool
	held     map[string]bool
	released []string
}

func newApp(d *device) *app { return &app{d: d, open: map[string]bool{}, held: map[string]bool{}} }

func (a *app) Free(dir string) bool { return !a.open[dir] }

func (a *app) Hold(dir string) bool {
	if a.held[dir] {
		a.d.t.Errorf("%s was asked for twice", dir)
	}
	if a.open[dir] {
		return false
	}
	a.held[dir] = true
	return true
}

func (a *app) Release(from, to string) {
	for _, dir := range []string{from, to} {
		if dir != "" && !a.held[dir] {
			a.d.t.Errorf("%s was given back and never taken", dir)
		}
		delete(a.held, dir)
	}
	a.released = append(a.released, from+" > "+to)
}

func (a *app) opens(dir string) {
	if len(a.held) > 0 {
		a.d.t.Errorf("never given back: %v", a.held)
	}
	if _, err := os.Stat(filepath.Join(a.d.root, dir)); err == nil {
		a.open[dir] = true
	}
}

func (a *app) closeAll() { a.open = map[string]bool{} }

// shown is everything in the folders of the open notebooks.
func (a *app) shown() string {
	var out []string
	for dir := range a.open {
		filepath.Walk(filepath.Join(a.d.root, dir), func(p string, fi os.FileInfo, err error) error {
			if err == nil && !fi.IsDir() {
				out = append(out, p+": "+string(must(os.ReadFile(p))))
			} else if err != nil {
				out = append(out, p+": gone")
			}
			return nil
		})
	}
	slices.Sort(out)
	return strings.Join(out, "\n")
}

const inDir = "Maths/N.ink"
const page1 = inDir + "/page-001.stylog"

// withApp is a world with an app on its first device, and a notebook all have.
func withApp(t *testing.T) (*world, *app) {
	withNotebooks(t)
	w := newWorld(t)
	w.d1.app = newApp(w.d1)
	w.d1.build()
	realNotebook(w)
	w.syncAll()
	w.syncAll()
	return w, w.d1.app
}

func waits(t *testing.T, s Status) {
	t.Helper()
	if len(s.Waiting) != 1 || !strings.Contains(s.Waiting[0].Reason, "open on this device") {
		t.Fatalf("waiting: %+v", s.Waiting)
	}
}

func TestOpenNotebookPushesAndWaitsForTheRest(t *testing.T) {
	stroke1, stroke2 := strokeAt("ours", 0), strokeAt("theirs", 4000)
	for _, c := range []struct {
		name  string
		there func(n nb)
		here  bool // written on here too
		want  func(t *testing.T, f map[string]string)
	}{
		{"pull", func(n nb) { n.add(page1, stroke2) }, false,
			func(t *testing.T, f map[string]string) { contains(t, f, page1, stroke2) }},
		{"merge", func(n nb) { n.add(page1, stroke2) }, true,
			func(t *testing.T, f map[string]string) { contains(t, f, page1, stroke1, stroke2) }},
		{"page deleted", func(n nb) { n.deletePage(inDir, "page-001.stylog") }, false,
			func(t *testing.T, f map[string]string) { lacks(t, f, page1) }},
		{"moved", func(n nb) { must(0, n.v.Move(n.group(inDir).ID, "Physics")) }, false,
			func(t *testing.T, f map[string]string) {
				lacks(t, f, page1)
				contains(t, f, "Physics/N.ink/page-001.stylog")
			}},
		{"moved and written on", func(n nb) { must(0, n.v.Move(n.group(inDir).ID, "Physics")) }, true,
			func(t *testing.T, f map[string]string) { contains(t, f, "Physics/N.ink/page-001.stylog", stroke1) }},
		{"deleted", func(n nb) { must(0, n.v.Trash(n.group(inDir).ID)) }, false,
			func(t *testing.T, f map[string]string) { lacks(t, f, page1) }},
		{"deleted and written on", func(n nb) { must(0, n.v.Trash(n.group(inDir).ID)) }, true,
			func(t *testing.T, f map[string]string) { lacks(t, f, page1) }},
	} {
		t.Run(c.name, func(t *testing.T) {
			w, ap := withApp(t)
			ap.opens(inDir)
			c.there(w.on(w.d2.v))
			w.d2.sync(t)
			if c.here {
				w.on(w.d1.v).add(page1, stroke1)
			}
			before := ap.shown()
			for range 3 {
				waits(t, w.d1.sync(t))
			}
			if ap.shown() != before {
				t.Fatal("the open notebook was changed")
			}
			if n := len(must(w.a.v.ListCandidates())); n != 0 {
				t.Fatalf("%d candidates while it is open", n)
			}
			ap.closeAll()
			ap.released = nil
			noWaiting(t, w.d1.sync(t))
			if len(ap.released) == 0 {
				t.Fatal("the app was not told")
			}
			settle(t, w.a, w.devices()...)
			c.want(t, tree(t, w.d1.root))
			if c.here && !strings.Contains(anywhere(t, w.a.v.Root()), stroke1) {
				t.Fatal("what was written here never reached the atrium")
			}
		})
	}
}

func TestOpenNotebookPushes(t *testing.T) {
	w, ap := withApp(t)
	ap.opens(inDir)
	s := strokeAt("ours", 0)
	w.on(w.d1.v).add(page1, s)
	noWaiting(t, w.d1.sync(t))
	contains(t, tree(t, w.a.v.Root()), page1, s)
}

// The app is told what became of the folders.
func TestAppIsToldWhatHappened(t *testing.T) {
	w, ap := withApp(t)
	n := w.on(w.d2.v)
	told := func(want string) {
		t.Helper()
		ap.released = nil
		w.d2.sync(t)
		w.d1.sync(t)
		if fmt.Sprint(ap.released) != "["+want+"]" {
			t.Fatalf("told %q, want %q", ap.released, want)
		}
	}
	id := n.group(inDir).ID
	n.add(page1, strokeAt("theirs", 0))
	told(inDir + " > ")
	must(0, n.v.Move(id, "Physics"))
	told(inDir + " > Physics/N.ink")
	must(0, n.v.Trash(id))
	told("Physics/N.ink > ")
	must(0, n.v.Restore(id, ""))
	told("Physics/N.ink > ")
	n.put("New.ink/page-001.stylog", realPage())
	told(" > New.ink")
}

// A person's own delete and clear are refused too, and change nothing.
func TestOpenNotebookIsNotDeleted(t *testing.T) {
	w, ap := withApp(t)
	g := w.on(w.d1.v).group(inDir)
	ap.opens(inDir)
	before := ap.shown()
	for name, err := range map[string]error{
		"trash":      w.d1.v.Trash(g.ID),
		"everywhere": w.d1.v.TrashEverywhereIfVerified(g.ID, g.Rev),
		"clear":      w.d1.e.Clear(context.Background(), g.ID),
		"move":       w.d1.v.Move(g.ID, "Physics"),
	} {
		if !errors.Is(err, vault.ErrInUse) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if ap.shown() != before {
		t.Fatal("it was changed")
	}
	ap.closeAll()
	noWaiting(t, w.d1.sync(t))
	contains(t, tree(t, w.d1.root), page1)
}

// A delete that comes just after the last strokes, before a scan has seen them.
func TestDeleteWaitsForStrokesNotScanned(t *testing.T) {
	w, _ := withApp(t)
	n := w.on(w.d1.v)
	must(0, w.d2.v.Trash(n.group(inDir).ID))
	w.d2.sync(t)
	s := strokeAt("ours", 0)
	must(0, os.WriteFile(n.path(page1), []byte(n.read(page1)+s), 0o644))
	if st := w.d1.sync(t); len(st.Waiting) != 1 {
		t.Fatalf("waiting: %+v", st.Waiting)
	}
	contains(t, tree(t, w.d1.root), page1, s)
	n.scan()
	noWaiting(t, w.d1.sync(t))
	if len(must(w.a.v.ListCandidates())) != 1 || !strings.Contains(anywhere(t, w.a.v.Root()), s) {
		t.Fatal("the strokes are not on the atrium to be reviewed")
	}
}

// A crash at every write of a pull, and the person opens the notebook before
// the vault can finish it: nothing in it changes, however often it restarts,
// until it is closed.
func TestCrashThenOpened(t *testing.T) {
	refused := 0
	for k := 1; ; k++ {
		w, ap := withApp(t)
		n := w.on(w.d2.v)
		s := strokeAt("theirs", 0)
		n.add(page1, s)
		n.put(inDir+"/page-009.stylog", realPage())
		must(0, n.v.Move(n.group(inDir).ID, "Physics"))
		w.d2.sync(t)

		w.d1.writes(k)
		done := func() (done bool) {
			defer func() { atomicfile.SetBeforeWrite(nil); recover() }()
			w.d1.e.Sync(context.Background())
			return true
		}()
		if done {
			if refused == 0 {
				t.Fatal("no crash left anything to finish")
			}
			t.Logf("%d places to crash, %d left a commit to finish", k-1, refused)
			return
		}
		at := inDir
		if _, err := os.Stat(filepath.Join(w.d1.root, at)); err != nil {
			at = "Physics/N.ink"
		}
		ap.opens(at)
		before := ap.shown()
		for range 3 { // more than the attempts a commit gets
			w.d1.build()
			w.d1.trySync()
		}
		if ap.shown() != before {
			t.Fatalf("write %d: the open notebook was changed", k)
		}
		if ents, _ := os.ReadDir(filepath.Join(w.d1.root, ".ids", "sync", "pending")); len(ents) > 0 {
			refused++
			if err := w.d1.v.Trash(must(w.d1.v.List())[0].ID); !errors.Is(err, vault.ErrInUse) {
				t.Fatalf("trashed with a commit to finish: %v", err)
			}
		}
		ap.closeAll()
		w.on(w.d1.v).scan()
		if ents, _ := os.ReadDir(filepath.Join(w.d1.root, ".ids", "sync", "pending")); len(ents) > 0 {
			t.Fatalf("write %d: closed, and the scan did not finish the commit", k)
		}
		settle(t, w.a, w.devices()...)
		contains(t, tree(t, w.d1.root), "Physics/N.ink/page-001.stylog", s)
		if fs := must(w.d1.v.FailedCommits()); len(fs) != 0 {
			t.Fatalf("write %d: set aside: %+v", k, fs)
		}
	}
}

// Drawn on and renamed before any scan: the same notebook, or a second one would
// reach every device beside the first.
func TestDrawnOnThenRenamedIsTheSameNotebook(t *testing.T) {
	for _, c := range []struct {
		name  string
		after func(n nb)
		same  bool
	}{
		{"one page", func(n nb) {}, true},
		{"and a new page", func(n nb) { must(0, os.WriteFile(n.path("Maths/M.ink/page-009.stylog"), []byte(realPage()), 0o644)) }, true},
		{"and deleted", func(n nb) {
			must(0, os.MkdirAll(n.path("Maths/M.ink/.deleted"), 0o755))
			must(0, os.Rename(n.path("Maths/M.ink/page-001.stylog"), n.path("Maths/M.ink/.deleted/page-001.stylog")))
		}, true},
		{"another page under its name", func(n nb) {
			must(0, os.WriteFile(n.path("Maths/M.ink/page-001.stylog"), []byte(strokeAt("other", 1)+strokeAt("other", 2)), 0o644))
		}, false},
		{"and copied: which it is cannot be told", func(n nb) {
			must(0, os.MkdirAll(n.path("Copy.ink"), 0o755))
			must(0, os.WriteFile(n.path("Copy.ink/page-001.stylog"), []byte(n.read("Maths/M.ink/page-001.stylog")), 0o644))
		}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			withNotebooks(t)
			w := newWorld(t)
			n := w.on(w.d1.v)
			n.put(page1, blank)
			w.syncAll()
			id := n.group(inDir).ID
			must(0, os.WriteFile(n.path(page1), []byte(n.read(page1)+strokeAt("ours", 0)), 0o644))
			must(0, os.Rename(n.path(inDir), n.path("Maths/M.ink")))
			c.after(n)
			n.scan()
			g := n.group("Maths/M.ink")
			if same := g.ID == id; same != c.same {
				t.Fatalf("the same notebook: %v, want %v", same, c.same)
			}
			if c.same {
				settle(t, w.a, w.devices()...)
				if gs := must(w.d2.v.List()); len(gs) != 1 || gs[0].Dir != "Maths/M.ink" || gs[0].ID != id {
					t.Fatalf("on the other device: %+v", gs)
				}
			}
		})
	}
}
