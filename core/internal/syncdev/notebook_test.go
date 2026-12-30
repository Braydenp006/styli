package syncdev

import (
	"compress/gzip"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math/rand/v2"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"styli/core/internal/syncsrv"
	"styli/core/internal/vault"
)

// ---- the app, as far as these tests need one ----

// inkLog is a page log with these records.
func inkLog(records ...string) string {
	var b []byte
	for _, r := range records {
		b = append(binary.AppendUvarint(b, uint64(len(r))), r...)
	}
	return string(b)
}

// nb is one machine's vault, written to as the app writes.
type nb struct {
	t *testing.T
	v *vault.Vault
}

func (w *world) on(v *vault.Vault) nb { return nb{w.t, v} }

func (n nb) path(rel string) string { return filepath.Join(n.v.Root(), filepath.FromSlash(rel)) }

func (n nb) put(rel, content string) {
	n.t.Helper()
	must(0, os.MkdirAll(filepath.Dir(n.path(rel)), 0o755))
	must(0, os.WriteFile(n.path(rel), []byte(content), 0o644))
	must(0, os.Chtimes(n.path(rel), time.Time{}, time.Now())) // the disk's own clock is coarse: a file of the same size written twice in 4 ms looks unchanged (vault.Settle, 0 here, is what covers that)
	n.scan()
}

func (n nb) scan() { n.t.Helper(); must2(n.v.Rescan()) }

func must2[A, B any](_ A, _ B, err error) {
	if err != nil {
		panic(err)
	}
}

// inkPage is a whole page log with this text in it.
func inkPage(text string) string { return inkLog("the header of a page", text) }

func (n nb) deletePage(dir, name string) {
	n.t.Helper()
	must(0, os.MkdirAll(n.path(dir+"/.deleted"), 0o755))
	must(0, os.Rename(n.path(dir+"/"+name), n.path(dir+"/.deleted/"+name)))
	n.scan()
}

func (n nb) undoDelete(dir, name string) {
	n.t.Helper()
	must(0, os.Rename(n.path(dir+"/.deleted/"+name), n.path(dir+"/"+name)))
	n.scan()
}

func (n nb) read(rel string) string {
	b, _ := os.ReadFile(n.path(rel))
	return string(b)
}

// group is the notebook in the folder dir.
func (n nb) group(dir string) vault.Group {
	n.t.Helper()
	for _, g := range must(n.v.List()) {
		if g.Dir == dir {
			return g
		}
	}
	n.t.Fatalf("no notebook %s: %v", dir, must(n.v.List()))
	return vault.Group{}
}

// anywhere is all the bytes a machine still has that a person could get to:
// every file of the folder, deleted pages, trash, versions and candidates.
func anywhere(t *testing.T, root string) string {
	var out strings.Builder
	must(0, filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if rel, _ := filepath.Rel(root, p); rel == filepath.Join(".ids", "sync") {
				return fs.SkipDir // uploads and bases are not copies anyone can open
			}
			return nil
		}
		f := must(os.Open(p))
		defer f.Close()
		if strings.HasSuffix(p, ".gz") {
			io.Copy(&out, must(gzip.NewReader(f)))
		} else {
			io.Copy(&out, f)
		}
		return nil
	}))
	return out.String()
}

// ---- scenarios, with every fault the Markdown ones get ----

func notebook(w *world) {
	n := w.on(w.d1.v)
	n.put("Maths/N.ink/page-001.stylog", inkPage("one"))
	n.put("Maths/N.ink/page-002.stylog", inkPage("two"))
	n.put("Maths/N.ink/page-003.stylog", inkPage("three"))
	n.put("Maths/N.ink/pictures/aa.jpg", "a picture")
	n.put("Maths/N.ink/note.json", `{"name":"N"}`)
}

func lacks(t *testing.T, files map[string]string, ps ...string) {
	t.Helper()
	for _, p := range ps {
		if c, ok := files[p]; ok {
			t.Fatalf("%s is there: %q", p, c)
		}
	}
}

const n2path = "Maths/N.ink/page-002.stylog"

var notebookScenarios = []scenario{
	{
		name: "a new notebook",
		act: func(w *world) {
			notebook(w)
			w.on(w.d1.v).put("Maths/N.ink/source.pdf", string(bigFile(100000)))
		},
		want: func(t *testing.T, f map[string]string) {
			has(t, f, n2path, inkPage("two"))
			has(t, f, "Maths/N.ink/pictures/aa.jpg", "a picture")
			has(t, f, "Maths/N.ink/source.pdf", string(bigFile(100000)))
		},
	},
	{
		name:  "writing on one page and a new page",
		setup: notebook,
		act: func(w *world) {
			n := w.on(w.d2.v)
			n.put(n2path, inkPage("two")+inkLog("more"))
			n.put("Maths/N.ink/page-000.stylog", inkPage("first")) // sorts before the rest: a new position for every file
		},
		want: func(t *testing.T, f map[string]string) {
			has(t, f, n2path, inkPage("two")+inkLog("more"))
			has(t, f, "Maths/N.ink/page-000.stylog", inkPage("first"))
			has(t, f, "Maths/N.ink/page-001.stylog", inkPage("one"))
			has(t, f, "Maths/N.ink/page-003.stylog", inkPage("three"))
		},
	},
	{
		name:  "a page deleted",
		setup: notebook,
		act:   func(w *world) { w.on(w.d1.v).deletePage("Maths/N.ink", "page-002.stylog") },
		want: func(t *testing.T, f map[string]string) {
			lacks(t, f, n2path)
			has(t, f, "Maths/N.ink/page-003.stylog", inkPage("three"))
		},
	},
	{
		name:  "a page deleted and another added, on another device",
		setup: notebook,
		act: func(w *world) {
			n := w.on(w.d2.v)
			n.deletePage("Maths/N.ink", "page-001.stylog")
			n.put("Maths/N.ink/page-004.stylog", inkPage("four"))
		},
		want: func(t *testing.T, f map[string]string) {
			lacks(t, f, "Maths/N.ink/page-001.stylog")
			has(t, f, n2path, inkPage("two"))
			has(t, f, "Maths/N.ink/page-004.stylog", inkPage("four"))
		},
	},
	{
		name: "a deleted page brought back",
		setup: func(w *world) {
			notebook(w)
			w.syncAll()
			w.on(w.d1.v).deletePage("Maths/N.ink", "page-002.stylog")
		},
		act:  func(w *world) { w.on(w.d1.v).undoDelete("Maths/N.ink", "page-002.stylog") },
		want: func(t *testing.T, f map[string]string) { has(t, f, n2path, inkPage("two")) },
	},
	{
		name: "a deleted page brought back elsewhere and written on",
		setup: func(w *world) {
			notebook(w)
			w.syncAll()
			w.on(w.d1.v).deletePage("Maths/N.ink", "page-002.stylog")
		},
		act: func(w *world) {
			n := w.on(w.d2.v)
			n.undoDelete("Maths/N.ink", "page-002.stylog") // moved there by the delete
			n.put(n2path, inkPage("two")+inkLog("since"))
		},
		want: func(t *testing.T, f map[string]string) { has(t, f, n2path, inkPage("two")+inkLog("since")) },
	},
	{
		name:  "the same page deleted on both",
		setup: notebook,
		act: func(w *world) {
			w.on(w.d1.v).deletePage("Maths/N.ink", "page-002.stylog")
			w.on(w.d2.v).deletePage("Maths/N.ink", "page-002.stylog")
		},
		want: func(t *testing.T, f map[string]string) { lacks(t, f, n2path) },
	},
	{
		name:  "every page deleted",
		setup: notebook,
		act: func(w *world) {
			for i := 1; i <= 3; i++ {
				w.on(w.d1.v).deletePage("Maths/N.ink", fmt.Sprintf("page-00%d.stylog", i))
			}
		},
		want: func(t *testing.T, f map[string]string) {
			lacks(t, f, n2path, "Maths/N.ink/page-001.stylog", "Maths/N.ink/page-003.stylog")
			has(t, f, "Maths/N.ink/note.json", `{"name":"N"}`)
		},
	},
	{
		name:  "moved on one device with a page deleted",
		setup: notebook,
		act: func(w *world) {
			n := w.on(w.d1.v)
			n.deletePage("Maths/N.ink", "page-002.stylog")
			must(0, n.v.Move(n.group("Maths/N.ink").ID, "Physics"))
		},
		want: func(t *testing.T, f map[string]string) {
			lacks(t, f, n2path, "Physics/N.ink/page-002.stylog")
			has(t, f, "Physics/N.ink/page-001.stylog", inkPage("one"))
		},
	},
	{
		// The new page has the old one's content and its place in the list, so
		// only its name says it is new.
		name:  "a page deleted and the same page made again",
		setup: notebook,
		act: func(w *world) {
			n := w.on(w.d1.v)
			n.deletePage("Maths/N.ink", "page-001.stylog")
			n.put("Maths/N.ink/page-001a.stylog", inkPage("one"))
		},
		want: func(t *testing.T, f map[string]string) {
			lacks(t, f, "Maths/N.ink/page-001.stylog")
			has(t, f, "Maths/N.ink/page-001a.stylog", inkPage("one"))
		},
	},
	{
		name: "two notebooks swap names",
		setup: func(w *world) {
			w.on(w.d1.v).put("A.ink/page-002.stylog", inkPage("deleted from A"))
			w.on(w.d1.v).put("B.ink/page-002.stylog", inkPage("deleted from B"))
			w.on(w.d1.v).deletePage("A.ink", "page-002.stylog")
			w.on(w.d1.v).deletePage("B.ink", "page-002.stylog")
			w.on(w.d1.v).put("A.ink/page-001.stylog", inkPage("was A"))
			w.on(w.d1.v).put("B.ink/page-001.stylog", inkPage("was B"))
		},
		act: func(w *world) {
			v := w.a.v // a swap made on a device waits, as it does for notes
			a, b := w.on(v).group("A.ink"), w.on(v).group("B.ink")
			a = must(v.Apply(a.ID, a.Rev, a.InDir("tmp.ink")))
			must(v.Apply(b.ID, b.Rev, b.InDir("A.ink")))
			must(v.Apply(a.ID, a.Rev, a.InDir("B.ink")))
		},
		want: func(t *testing.T, f map[string]string) {
			has(t, f, "A.ink/page-001.stylog", inkPage("was B"))
			has(t, f, "B.ink/page-001.stylog", inkPage("was A"))
		},
	},
	{
		name: "two notebooks of one name",
		act: func(w *world) {
			w.on(w.a.v).put("N.ink/page-001.stylog", inkPage("theirs"))
			w.on(w.d1.v).put("N.ink/page-001.stylog", inkPage("mine"))
		},
		want: func(t *testing.T, f map[string]string) {
			has(t, f, "N.ink/page-001.stylog", inkPage("theirs"))
			has(t, f, "N 2.ink/page-001.stylog", inkPage("mine"))
		},
	},
	{
		name: "the same notebook on both before they synced, with a page the atrium deleted",
		act: func(w *world) {
			notebook(w)
			for rel, c := range tree(w.t, w.d1.root) {
				w.on(w.d2.v).put(rel, c)
			}
			w.on(w.d1.v).put("Maths/N.ink/page-009.stylog", inkPage("nine"))
			w.on(w.d1.v).deletePage("Maths/N.ink", "page-009.stylog")
		},
		want: func(t *testing.T, f map[string]string) {
			if len(f) != 5 {
				t.Fatalf("a duplicate: %v", f)
			}
		},
	},
	{
		name:  "deleted everywhere",
		setup: notebook,
		act:   func(w *world) { must(0, w.d1.v.Trash(w.on(w.d1.v).group("Maths/N.ink").ID)) },
		want: func(t *testing.T, f map[string]string) {
			if len(f) != 0 {
				t.Fatal(f)
			}
		},
	},
	{
		name: "restored with a page deleted",
		setup: func(w *world) {
			notebook(w)
			w.syncAll()
			n := w.on(w.d1.v)
			n.deletePage("Maths/N.ink", "page-002.stylog")
			w.syncAll()
			must(0, n.v.Trash(n.group("Maths/N.ink").ID))
		},
		act: func(w *world) {
			for _, e := range must(w.d1.v.ListTrash()) {
				must(0, w.d1.v.Restore(e.Group.ID, ""))
			}
		},
		want: func(t *testing.T, f map[string]string) {
			lacks(t, f, n2path)
			has(t, f, "Maths/N.ink/page-001.stylog", inkPage("one"))
		},
	},
	{
		name:  "deleted everywhere on one, written on the other",
		setup: notebook,
		act: func(w *world) {
			must(0, w.d1.v.Trash(w.on(w.d1.v).group("Maths/N.ink").ID))
			w.on(w.d2.v).put(n2path, inkPage("two")+inkLog("not seen by the delete"))
		},
		want: func(t *testing.T, f map[string]string) { lacks(t, f, n2path) },
	},
}

func TestNotebooksDroppedRequestsAndLostReplies(t *testing.T) {
	withNotebooks(t)
	for _, sc := range notebookScenarios {
		t.Run(sc.name, func(t *testing.T) {
			for target := 0; target < 2; target++ {
				n := sc.run(t, target, dropRequest, 0)
				for _, kind := range []faultKind{dropRequest, dropReply, cutReply} {
					for _, k := range points(n) {
						t.Run(fmt.Sprintf("device %d, %s, request %d of %d", target+1, kind, k, n), func(t *testing.T) {
							sc.run(t, target, kind, k)
						})
					}
				}
			}
		})
	}
}

func TestNotebooksCrashBeforeEveryWrite(t *testing.T) {
	withNotebooks(t)
	for _, sc := range notebookScenarios {
		t.Run(sc.name, func(t *testing.T) {
			for target := 0; target < 2; target++ {
				n := sc.run(t, target, crash, 0)
				for _, k := range points(n) {
					t.Run(fmt.Sprintf("device %d, crash before write %d of %d", target+1, k, n), func(t *testing.T) {
						sc.run(t, target, crash, k)
					})
				}
			}
		})
	}
}

// ---- what each machine is left with ----

// A delete reaches the others as a move to .deleted, and never as anything
// else: a page that vanished is not deleted anywhere.
func TestDeletedPageIsMovedAsideEverywhere(t *testing.T) {
	withNotebooks(t)
	w := newWorld(t)
	notebook(w)
	settle(t, w.a, w.devices()...)
	w.on(w.d1.v).deletePage("Maths/N.ink", "page-002.stylog")
	settle(t, w.a, w.devices()...)
	for _, v := range []*vault.Vault{w.a.v, w.d1.v, w.d2.v} {
		if w.on(v).read("Maths/N.ink/.deleted/page-002.stylog") != inkPage("two") {
			t.Fatalf("not in .deleted of %s", v.Root())
		}
		if g := w.on(v).group("Maths/N.ink"); len(g.Gone) != 1 || len(g.Files) != 4 {
			t.Fatalf("%+v", g)
		}
	}
	must(0, os.Remove(w.on(w.d1.v).path("Maths/N.ink/page-001.stylog")))
	w.on(w.d1.v).scan()
	for _, d := range w.devices() {
		noWaiting(t, d.sync(t))
	}
	for _, v := range []*vault.Vault{w.a.v, w.d2.v} {
		if w.on(v).read("Maths/N.ink/page-001.stylog") != inkPage("one") {
			t.Fatal("a page that went missing on one device was taken off another")
		}
	}
}

// An atrium restored from a backup that lacks the notebook is sent it again,
// its deleted pages still deleted.
func TestNotebookNotOnTheRestoredAtrium(t *testing.T) {
	withNotebooks(t)
	w := newWorld(t)
	notebook(w)
	w.on(w.d1.v).deletePage("Maths/N.ink", "page-002.stylog")
	settle(t, w.a, w.devices()...)
	before := w.on(w.d1.v).group("Maths/N.ink")
	must(0, w.a.v.Trash(before.ID))
	must(0, w.a.v.DeleteForever(before.ID))
	for _, d := range w.devices() {
		must(0, d.e.rec.saveCursor(Cursor{Epoch: "before", Since: 999}))
	}
	settle(t, w.a, w.devices()...)
	if got := w.on(w.a.v).group("Maths/N.ink"); got.ID != before.ID || !vault.SameState(got, before) {
		t.Fatalf("%+v", got)
	}
}

// Clearing treats a notebook as it treats a note.
func TestNotebookCleared(t *testing.T) {
	withNotebooks(t)
	w := newWorld(t)
	notebook(w)
	settle(t, w.a, w.devices()...)
	id := w.on(w.d1.v).group("Maths/N.ink").ID
	w.on(w.d1.v).deletePage("Maths/N.ink", "page-002.stylog")
	if err := w.d1.e.Clear(context.Background(), id); !errors.Is(err, ErrUnsynced) {
		t.Fatal("cleared with an unsent page delete:", err)
	}
	settle(t, w.a, w.devices()...)
	// A page the atrium has lost is not confirmed, so nothing is cleared.
	must(0, os.Rename(w.on(w.a.v).path("Maths/N.ink/page-003.stylog"), w.on(w.a.v).path("aside")))
	if err := w.d1.e.Clear(context.Background(), id); !errors.Is(err, ErrAtriumDiffers) {
		t.Fatal(err)
	}
	must(0, os.Rename(w.on(w.a.v).path("aside"), w.on(w.a.v).path("Maths/N.ink/page-003.stylog")))
	if err := w.d1.e.Clear(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	if len(tree(t, w.d1.root)) != 0 || !strings.Contains(anywhere(t, w.d1.root), inkPage("two")) {
		t.Fatal("not in this device's trash whole")
	}
	settle(t, w.a, w.devices()...)
	if w.on(w.a.v).read("Maths/N.ink/page-003.stylog") != inkPage("three") {
		t.Fatal("clearing a device reached the atrium")
	}
}

// ---- protocol 1 and 2 ----

// A device without notebooks syncs its notes with an atrium that has them, is
// shown none, and can do nothing to one. Turned on, it gets them all, though
// its cursor is long past them.
func TestOldDeviceIsNotShownNotebooks(t *testing.T) {
	withNotebooks(t)
	w := newWorld(t)
	notebook(w)
	w.d2.old = true
	w.d2.build()
	must(w.d1.v.CreateNote("Plan.md", []byte("plan")))
	w.d1.sync(t)
	noWaiting(t, w.d2.sync(t))
	if got := tree(t, w.d2.root); len(got) != 1 || got["Plan.md"] != "plan" {
		t.Fatalf("%v", got)
	}
	if c := must(w.d2.e.rec.cursor()); c.Since != w.a.v.Seq() || c.Protocol != 1 {
		t.Fatalf("%+v", c)
	}
	// Trashed and emptied notebooks are not shown either.
	gone := w.on(w.d1.v)
	gone.put("Gone.ink/page-001.stylog", inkPage("gone"))
	must(0, w.d1.v.Trash(gone.group("Gone.ink").ID))
	gone.put("Gone2.ink/page-001.stylog", inkPage("gone2"))
	w.d1.sync(t)
	must(0, w.d1.v.Trash(gone.group("Gone2.ink").ID))
	w.d1.sync(t)
	noWaiting(t, w.d2.sync(t))
	// Its own notebook folder stays as it is, unsent.
	w.on(w.d2.v).put("Own.ink/page-001.stylog", inkPage("own"))
	write(t, w.d2.v, must(w.d2.v.List())[0].ID, "plan two")
	noWaiting(t, w.d2.sync(t))

	w.d2.old = false
	w.d2.build()
	settle(t, w.a, w.devices()...)
	f := tree(t, w.a.v.Root())
	has(t, f, n2path, inkPage("two"))
	has(t, f, "Own.ink/page-001.stylog", inkPage("own"))
	has(t, f, "Plan.md", "plan two")
	if c := must(w.d2.e.rec.cursor()); c.Protocol != 2 {
		t.Fatalf("%+v", c)
	}
	// Off again: it stops syncing them and takes nothing for deleted.
	w.d2.old = true
	w.d2.build()
	noWaiting(t, w.d2.sync(t)) // with nothing new to read
	if c := must(w.d2.e.rec.cursor()); c.Protocol != 1 {
		t.Fatalf("%+v", c)
	}
	w.on(w.d1.v).put(n2path, inkPage("two")+inkLog("later"))
	w.d1.sync(t)
	must(0, w.d2.e.rec.saveCursor(Cursor{})) // even in a full check
	noWaiting(t, w.d2.sync(t))
	if w.on(w.d2.v).read(n2path) != inkPage("two") || w.on(w.a.v).read(n2path) != inkPage("two")+inkLog("later") {
		t.Fatal("touched while off")
	}
	must(0, w.d2.v.Trash(w.on(w.d2.v).group("Own.ink").ID))
	noWaiting(t, w.d2.sync(t))
	if w.on(w.a.v).read("Own.ink/page-001.stylog") != inkPage("own") {
		t.Fatal("a delete made while off was sent")
	}
	w.d2.old = false
	w.d2.build()
	settle(t, w.a, w.devices()...)
	lacks(t, tree(t, w.a.v.Root()), "Own.ink/page-001.stylog")
	has(t, tree(t, w.d2.root), n2path, inkPage("two")+inkLog("later"))
}

// An old device that asks about a notebook by its ID is refused, whatever it asks.
func TestOldDeviceIsRefusedANotebook(t *testing.T) {
	withNotebooks(t)
	w := newWorld(t)
	notebook(w)
	w.d1.sync(t)
	g := w.on(w.a.v).group("Maths/N.ink")
	ver := g.Files[0].Version
	ask := func(proto string) {
		w.d2.e.c.protocol = nil
		for _, c := range [][2]string{
			{"GET", ""}, {"GET", "/note?version=" + ver}, {"GET", "/files/0?version=" + ver},
			{"PUT", ""}, {"DELETE", "?base=" + fmt.Sprint(g.Rev)}, {"POST", "/recovery"},
		} {
			hdr := http.Header{}
			if proto != "" {
				hdr.Set(syncsrv.ProtocolHeader, proto)
			}
			body := fmt.Sprintf(`{"note":null,"files":[{"path":"Maths/x.png","version":%q}]}`, ver)
			_, err := w.d2.e.c.doWith(context.Background(), c[0], "/sync/v1/groups/"+g.ID+c[1], strings.NewReader(body), int64(len(body)), hdr)
			var ae *apiError
			if !errors.As(err, &ae) || ae.Code != "update" {
				t.Errorf("protocol %q: %s %s: %v", proto, c[0], c[1], err)
			}
		}
	}
	ask("")
	ask("1")
	ask("nonsense")
	must(0, w.a.v.Trash(g.ID))
	ask("")
	must(0, w.a.v.Restore(g.ID, ""))
	if got := w.on(w.a.v).group("Maths/N.ink"); !vault.SameState(got, g) {
		t.Fatalf("%+v", got)
	}
	// With notebooks off on the atrium, no device may.
	w.a.v.SetNotebooks(false)
	ask("2")
	w.a.v.SetNotebooks(true)
	// Nor may it make one.
	hdr := http.Header{syncsrv.ProtocolHeader: {"1"}}
	for _, p := range []string{"", "/recovery"} {
		body := fmt.Sprintf(`{"dir":"X.ink","files":[{"path":"X.ink/page-001.stylog","version":%q}]}`, ver)
		_, err := w.d2.e.c.doWith(context.Background(), map[string]string{"": "PUT", "/recovery": "POST"}[p], "/sync/v1/groups/"+strings.Repeat("a", 26)+p, strings.NewReader(body), int64(len(body)), hdr)
		var ae *apiError
		if !errors.As(err, &ae) || ae.Code != "update" {
			t.Errorf("made a notebook: %v", err)
		}
	}
}

// A device with notebooks pauses with an atrium that has none, sending nothing.
func TestNotebooksNeedTheAtriumToo(t *testing.T) {
	a := newAtrium(t)
	withNotebooks(t)
	d := a.deviceWith(t, nil)
	nb{t, d.v}.put("N.ink/page-001.stylog", inkPage("one"))
	if err := d.e.Sync(context.Background()); !errors.Is(err, ErrNewerDevice) {
		t.Fatal(err)
	}
	a.v.SetNotebooks(true)
	settle(t, a, d)
	has(t, tree(t, a.v.Root()), "N.ink/page-001.stylog", inkPage("one"))
}

// A note from a device with notebooks off goes to the old atrium exactly as it
// always did: it refuses fields it does not know.
func TestNoteCommitHasNoNotebookFields(t *testing.T) {
	m := body(vault.Group{Note: &vault.File{Path: "a.md"}})
	if len(m) != 4 {
		t.Fatalf("%v", m)
	}
}

// The long poll does not answer for changes a device is not shown, and does not
// hold one it is shown.
func TestLongPollSkipsNotebooks(t *testing.T) {
	withNotebooks(t)
	w := newWorld(t)
	notebook(w)
	w.d1.sync(t)
	w.d2.old = true
	w.d2.build()
	old := syncsrv.MaxWait
	syncsrv.MaxWait = 300 * time.Millisecond
	defer func() { syncsrv.MaxWait = old }()
	start := time.Now()
	pg := must(w.d2.e.c.changes(context.Background(), 0, 1))
	if len(pg.Groups) != 0 || pg.Next != w.a.v.Seq() || time.Since(start) < 250*time.Millisecond {
		t.Fatalf("%+v after %s", pg, time.Since(start))
	}
	// A page of nothing but hidden changes does not hide what comes after.
	w.on(w.a.v).put("More.ink/page-001.stylog", inkPage("more"))
	note := must(w.a.v.CreateNote("Behind.md", []byte("behind")))
	size := syncsrv.DefaultPage
	syncsrv.DefaultPage = 1
	pg = must(w.d2.e.c.changes(context.Background(), 0, 1))
	syncsrv.DefaultPage = size
	if len(pg.Groups) != 1 || pg.Groups[0].ID != note.ID {
		t.Fatalf("%+v", pg)
	}
	syncsrv.MaxWait = 20 * time.Second
	go func() {
		time.Sleep(50 * time.Millisecond)
		w.a.v.CreateNote("Plan.md", []byte("plan"))
	}()
	start = time.Now()
	pg = must(w.d2.e.c.changes(context.Background(), note.Rev, 20))
	if len(pg.Groups) != 1 || time.Since(start) > 5*time.Second {
		t.Fatalf("%+v after %s", pg, time.Since(start))
	}
}

// ---- random runs ----

// Three devices and the atrium write, delete, undo, move, rename, trash, go
// offline, drop requests and crash. Then everyone syncs: every machine must hold
// the same, nothing waiting, and nothing anyone wrote may be gone from every
// machine. Every notebook with a conflict copy must be flagged.
func TestNotebooksRandomised(t *testing.T) {
	withNotebooks(t)
	seeds := uint64(40)
	if !everyPoint {
		seeds = 8
	}
	for seed := uint64(1); seed <= seeds; seed++ {
		t.Run(fmt.Sprintf("seed_%d", seed), func(t *testing.T) { notebooksRun(t, seed, 100, false, false) })
	}
}

// The same, with an app on every device that opens and closes notebooks. What
// is open changes only by the app's own hand.
func TestNotebooksRandomisedWithTheApp(t *testing.T) {
	withNotebooks(t)
	seeds := uint64(40)
	if !everyPoint {
		seeds = 8
	}
	for seed := uint64(1); seed <= seeds; seed++ {
		t.Run(fmt.Sprintf("seed_%d", seed), func(t *testing.T) { notebooksRun(t, seed, 140, false, true) })
	}
}

func notebooksRun(t *testing.T, seed uint64, steps int, restore, apps bool) {
	rng := rand.New(rand.NewPCG(seed, 7))
	a := newAtrium(t)
	devs := []*device{a.deviceWith(t, nil), a.deviceWith(t, nil), a.deviceWith(t, nil)}
	if apps {
		for _, d := range devs {
			d.app = newApp(d)
			d.build()
		}
	}
	machine := func(m int) nb {
		if m == 3 {
			return nb{t, a.v}
		}
		return nb{t, devs[m].v}
	}
	var saved []string
	k := 0
	token := func() string {
		k++
		tok := fmt.Sprintf("<seed%d-token%d>", seed, k)
		saved = append(saved, tok)
		return tok
	}
	pages := func(n nb) (out []string) {
		for rel := range tree(t, n.v.Root()) {
			if strings.HasSuffix(rel, ".stylog") {
				out = append(out, rel)
			}
		}
		// Map order is random; the runs must not be.
		for i := range out {
			for j := i; j > 0 && out[j] < out[j-1]; j-- {
				out[j], out[j-1] = out[j-1], out[j]
			}
		}
		return out
	}
	dir := ""
	for step := 0; step < steps; step++ {
		if restore && step == steps/3 {
			dir = a.backup(t)
		}
		if restore && step == steps*2/3 {
			held := anywhere(t, dir)
			for _, d := range devs {
				held += anywhere(t, d.root)
			}
			saved = surviving(saved, held)
			a.restoreFrom(t, dir, true, devs)
		}
		m := rng.IntN(4)
		n := machine(m)
		ps := pages(n)
		var p string
		if len(ps) > 0 {
			p = ps[rng.IntN(len(ps))]
		}
		gs := must(n.v.List())
		if apps && m < 3 && rng.IntN(3) == 0 {
			if ap := devs[m].app; len(ap.open) > 0 && rng.IntN(2) == 0 {
				ap.closeAll()
			} else if len(gs) > 0 {
				ap.opens(gs[rng.IntN(len(gs))].Dir)
			}
			continue
		}
		before := ""
		if apps && m < 3 {
			before = devs[m].app.shown()
		}
		core := false
		switch op := rng.IntN(16); {
		case op == 0: // a new notebook, unique names so no clashes here
			n.put(fmt.Sprintf("n%d.ink/page-001.stylog", step), realPage()+strokeAt(token(), 0))
		case op < 3 && p != "": // a new page
			n.put(fmt.Sprintf("%s/page-%03d.stylog", filepath.ToSlash(filepath.Dir(p)), step+2), realPage()+strokeAt(token(), 0))
		case op < 5 && p != "": // writing
			n.put(p, n.read(p)+strokeAt(token(), rng.IntN(20)*200))
		case op == 5 && p != "":
			n.deletePage(filepath.ToSlash(filepath.Dir(p)), filepath.Base(p))
		case op == 6 && p != "": // written on and deleted before any scan
			must(0, os.WriteFile(n.path(p), []byte(n.read(p)+strokeAt(token(), rng.IntN(20)*200)), 0o644))
			n.deletePage(filepath.ToSlash(filepath.Dir(p)), filepath.Base(p))
		case op == 7: // undo a delete
			found, _ := filepath.Glob(filepath.Join(n.v.Root(), "*", ".deleted", "*.stylog"))
			more, _ := filepath.Glob(filepath.Join(n.v.Root(), "*", "*", ".deleted", "*.stylog"))
			if found = append(found, more...); len(found) > 0 {
				f := found[rng.IntN(len(found))]
				to := filepath.Join(filepath.Dir(filepath.Dir(f)), filepath.Base(f))
				if _, err := os.Stat(to); err != nil {
					must(0, os.Rename(f, to))
					n.scan()
				}
			}
		case op == 8 && len(gs) > 0:
			core = true
			if err := n.v.Move(gs[rng.IntN(len(gs))].ID, []string{"", "A", "B"}[rng.IntN(3)]); err != nil && !errors.Is(err, vault.ErrExists) && !errors.Is(err, fs.ErrNotExist) && !errors.Is(err, vault.ErrInUse) {
				t.Fatalf("step %d: move: %v", step, err)
			}
		case op == 9 && len(gs) > 0 && rng.IntN(2) == 0:
			core = true
			if err := n.v.Trash(gs[rng.IntN(len(gs))].ID); err != nil && !errors.Is(err, vault.ErrInUse) {
				t.Fatal(err)
			}
		case op == 10:
			if ts := must(n.v.ListTrash()); len(ts) > 0 {
				n.v.Restore(ts[rng.IntN(len(ts))].Group.ID, "")
			}
		case op == 11 && m < 3:
			devs[m].net.down = !devs[m].net.down
		default:
			if m == 3 {
				continue
			}
			core = true
			d := devs[m]
			switch rng.IntN(6) {
			case 0:
				d.net.dropReq = 1 + rng.IntN(10)
			case 1:
				d.net.dropReply = 1 + rng.IntN(10)
			case 2:
				d.writes(1 + rng.IntN(10))
			case 3:
				d.net.cutReply = 1 + rng.IntN(10)
			}
			d.trySync()
			d.net.reset()
		}
		if core && apps && m < 3 {
			if now := devs[m].app.shown(); now != before {
				t.Fatalf("step %d: an open notebook changed:\n%s\nnow:\n%s", step, before, now)
			}
		}
	}
	if apps {
		for _, d := range devs {
			d.app.closeAll()
			must2(d.v.Rescan())
		}
	}
	settle(t, a, devs...)
	var all strings.Builder
	for m := 0; m < 4; m++ {
		all.WriteString(anywhere(t, machine(m).v.Root()))
	}
	for _, tok := range saved {
		if !strings.Contains(all.String(), tok) {
			t.Fatalf("%s is gone from every machine", tok)
		}
	}
	live := map[string]bool{}
	for m := 0; m < 4; m++ {
		for _, g := range must(machine(m).v.List()) {
			live[g.ID] = true
		}
	}
	merged, contested := 0, 0
	for id := range live {
		want := must(a.v.Get(id))
		for i, d := range devs {
			if got := must(d.v.Get(id)); !vault.SameState(got, want) {
				t.Fatalf("device %d differs on %s:\n%+v\n%+v", i+1, id, got, want)
			}
		}
		if want.Contested() {
			contested++
			if !want.Conflict {
				t.Fatalf("%s has conflict copies and no flag", want.Dir)
			}
		}
		merged++
	}
	t.Logf("%d notebooks, %d with conflicts, %d tokens", merged, contested, len(saved))
}

// Only a notebook has deleted pages.
func TestNoteWithDeletedPagesIsRefused(t *testing.T) {
	withNotebooks(t)
	w := newWorld(t)
	h := strings.Repeat("a", 64)
	b := fmt.Sprintf(`{"note":{"path":"a.md","version":%q},"files":[],"gone":[{"path":"x/page-001.stylog","version":%q}]}`, h, h)
	_, err := w.d1.e.c.do(context.Background(), "PUT", "/sync/v1/groups/"+strings.Repeat("a", 26), strings.NewReader(b), int64(len(b)))
	var ae *apiError
	if !errors.As(err, &ae) || ae.Code != "bad_request" {
		t.Fatal(err)
	}
}
