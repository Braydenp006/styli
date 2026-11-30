package syncdev

import (
	"context"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"styli/core/internal/syncsrv"
	"styli/core/internal/vault"
)

// The atrium restored from an older backup (see "Restored atrium" in DESIGN.md):
// nothing a device holds may be lost to it.

// backup copies the atrium's vault folder, as a backup would.
func (a *atrium) backup(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	must(0, os.CopyFS(dir, os.DirFS(a.v.Root())))
	return dir
}

// restoreFrom starts the atrium again from a backup, and the devices with it.
// newEpoch is what the atrium's own check does when it sees the restore.
func (w *world) restoreFrom(dir string, newEpoch bool) {
	w.t.Helper()
	w.a.restoreFrom(w.t, dir, newEpoch, w.devices())
}

func (a *atrium) restoreFrom(t *testing.T, dir string, newEpoch bool, devs []*device) {
	t.Helper()
	v := must(vault.Open(dir))
	mirror := filepath.Join(t.TempDir(), "seq") // not there, as on a rebuilt machine
	if v.Seq() == 0 {
		must(0, os.WriteFile(mirror, []byte("1000"), 0o600)) // an empty backup cannot be told from a new vault
	}
	if newEpoch && !must(v.SetSeqMirror(mirror)) {
		t.Fatal("the atrium did not see that it was restored")
	}
	v.SetNotebooks(notebooksOn)
	v.SetHistoryWindow(0)
	must2(v.Rescan())
	ln := must(net.Listen("tcp", "127.0.0.1:0"))
	s := syncsrv.NewServer(syncsrv.Deps{Vault: v, Logf: t.Logf, Version: "test"}, a.key, a.devs)
	go s.Serve(ln)
	t.Cleanup(func() { s.Shutdown(context.Background()) })
	a.v, a.addr = v, ln.Addr().String()
	for _, d := range devs {
		d.build()
	}
}

func (w *world) vaults() []*vault.Vault { return []*vault.Vault{w.a.v, w.d1.v, w.d2.v} }

func (w *world) historyOff() {
	for _, v := range w.vaults() {
		v.SetHistoryDefault(false)
	}
}

// restoreCases: before runs, everyone syncs and the backup is made; after runs
// and everyone syncs; then apart happens, unsynced, and the backup is restored.
// Each of kept must still be somewhere a person can get to.
var restoreCases = []struct {
	name                 string
	before, after, apart func(w *world)
	onAtrium             func(w *world) // after the restore, before any device has synced
	kept                 []string
	want                 func(t *testing.T, w *world, f map[string]string)
}{
	{
		name:  "a note written on since the backup",
		after: func(w *world) { write(w.t, w.d1.v, w.id, "much newer\n") },
		kept:  []string{"much newer", "line one"},
		want: func(t *testing.T, w *world, f map[string]string) {
			contains(t, f, "Plan.md", "much newer", "line one")
			if strings.Count(f["Plan.md"], "<<<<<<<") != 1 {
				t.Fatalf("not both copies once: %q", f["Plan.md"])
			}
			flagOn(t, w.id, w.vaults()...)
		},
	},
	{
		name:  "written on since, and again while apart",
		after: func(w *world) { write(w.t, w.d1.v, w.id, "much newer\n") },
		apart: func(w *world) { write(w.t, w.d2.v, w.id, "newest of all\n") },
		kept:  []string{"much newer", "newest of all"},
	},
	{
		name:  "nothing since the backup, edited while apart",
		apart: func(w *world) { write(w.t, w.d2.v, w.id, "line one\nmore\n") },
		kept:  []string{"more"},
		want: func(t *testing.T, w *world, f map[string]string) {
			// The base is on both sides, so no conflict, unless the other device
			// comes after the edit and cannot know the atrium's text is newer.
			contains(t, f, "Plan.md", "line one\nmore\n")
		},
	},
	{
		name:     "written on since, and on the restored atrium before any sync",
		after:    func(w *world) { write(w.t, w.d1.v, w.id, "much newer\n") },
		onAtrium: func(w *world) { write(w.t, w.a.v, w.id, "from the old text\n") },
		kept:     []string{"much newer", "from the old text"},
	},
	{
		name:  "made since the backup",
		after: func(w *world) { must(w.d1.v.CreateNote("New.md", []byte("made since"))) },
		kept:  []string{"made since"},
		want:  func(t *testing.T, w *world, f map[string]string) { has(t, f, "New.md", "made since") },
	},
	{
		name: "an attached file changed since",
		before: func(w *world) {
			must(w.d1.v.AddFile(w.id, "pic.png", strings.NewReader("old picture")))
		},
		after: func(w *world) {
			must(0, os.WriteFile(filepath.Join(w.d1.root, "pic.png"), []byte("new picture"), 0o600))
			must2(w.d1.v.Rescan())
		},
		kept: []string{"new picture", "old picture"},
		want: func(t *testing.T, w *world, f map[string]string) {
			if len(f) != 3 {
				t.Fatalf("not each once: %v", f)
			}
		},
	},
	{
		name:  "deleted since the backup, after more writing",
		after: func(w *world) { write(w.t, w.d1.v, w.id, "much newer\n"); w.syncAll(); trashOrFail(w.t, w.d1.v, w.id) },
		kept:  []string{"much newer", "line one"},
	},
	{
		name:  "deleted since the backup, unchanged",
		after: func(w *world) { trashOrFail(w.t, w.d1.v, w.id) },
		kept:  []string{"line one"},
		want:  func(t *testing.T, w *world, f map[string]string) { has(t, f, "Plan.md", "line one\n") },
	},
	{
		name:  "deleted while apart, the atrium's text an older one",
		after: func(w *world) { write(w.t, w.d1.v, w.id, "much newer\n") },
		apart: func(w *world) { trashOrFail(w.t, w.d2.v, w.id) },
		kept:  []string{"much newer", "line one"},
	},
	{
		name:   "in the backup's trash, restored and written on since",
		before: func(w *world) { w.syncAll(); trashOrFail(w.t, w.d1.v, w.id) },
		after: func(w *world) {
			must(0, w.d1.v.Restore(w.id, ""))
			write(w.t, w.d1.v, w.id, "much newer\n")
		},
		kept: []string{"much newer"},
		want: func(t *testing.T, w *world, f map[string]string) {
			if txt, _ := candidate(t, w.a); !strings.Contains(txt, "much newer") {
				t.Fatalf("not kept for review: %q", txt)
			}
		},
	},
	{
		name:   "in the backup's trash, restored here while apart",
		before: func(w *world) { w.syncAll(); trashOrFail(w.t, w.d1.v, w.id) },
		apart:  func(w *world) { must(0, w.d1.v.Restore(w.id, "")) },
		kept:   []string{"line one"},
		want:   func(t *testing.T, w *world, f map[string]string) { has(t, f, "Plan.md", "line one\n") },
	},
	{
		name:  "cleared from a device since, then put back there",
		after: func(w *world) { write(w.t, w.d1.v, w.id, "much newer\n") },
		apart: func(w *world) {
			must(0, w.d2.e.Clear(context.Background(), w.id))
			must(0, w.d1.e.Clear(context.Background(), w.id))
			must(0, w.d2.v.Restore(w.id, ""))
		},
		kept: []string{"much newer", "line one"},
	},
	{
		name:  "cleared from every device since, when the atrium held the newest",
		after: func(w *world) { write(w.t, w.d1.v, w.id, "much newer\n") },
		apart: func(w *world) {
			must(0, w.d2.e.Clear(context.Background(), w.id))
			must(0, w.d1.e.Clear(context.Background(), w.id))
		},
		kept: []string{"much newer", "line one"},
		want: func(t *testing.T, w *world, f map[string]string) { contains(t, f, "Plan.md", "much newer", "line one") },
	},
	{
		name:  "made and cleared since the backup",
		after: func(w *world) { must(w.d1.v.CreateNote("New.md", []byte("made since"))) },
		apart: func(w *world) {
			for _, d := range w.devices() {
				for _, g := range must(d.v.List()) {
					must(0, d.e.Clear(context.Background(), g.ID))
				}
			}
		},
		kept: []string{"made since", "line one"},
		want: func(t *testing.T, w *world, f map[string]string) { has(t, f, "New.md", "made since") },
	},
}

// runRestore plays one case; legacy makes the bases ones an older build wrote.
func runRestore(t *testing.T, i int, legacy bool, target int, kind faultKind, k int) int {
	c := restoreCases[i]
	w := newWorld(t)
	w.historyOff()
	plan(w)
	if c.before != nil {
		c.before(w)
	}
	settle(t, w.a, w.devices()...)
	dir := w.a.backup(t)
	if c.after != nil {
		c.after(w)
	}
	settle(t, w.a, w.devices()...)
	if c.apart != nil {
		c.apart(w)
	}
	if legacy {
		for _, d := range w.devices() {
			for _, id := range must(d.e.rec.baseIDs()) {
				b := must(d.e.rec.base(id))
				b.Epoch = ""
				must(0, d.e.rec.saveBase(id, *b))
			}
		}
	}
	w.restoreFrom(dir, true)
	w.historyOff()
	if c.onAtrium != nil {
		c.onAtrium(w)
	}
	count := 0
	if kind != "" {
		for j, d := range w.devices() {
			if j != target {
				d.sync(t)
				continue
			}
			n := d.writes(0)
			switch kind {
			case dropRequest:
				d.net.dropReq = k
			case dropReply:
				d.net.dropReply = k
			case crash:
				n = d.writes(k)
			}
			d.trySync()
			d.v.SetHistoryDefault(false)
			count = d.net.requests()
			if kind == crash {
				count = int(n.Load())
			}
			d.net.reset()
		}
	}
	settle(t, w.a, w.devices()...)
	all := ""
	for _, v := range w.vaults() {
		all += anywhere(t, v.Root())
	}
	for _, s := range c.kept {
		if !strings.Contains(all, s) {
			t.Fatalf("%q is gone from every machine: %v", s, tree(t, w.a.v.Root()))
		}
	}
	if c.want != nil {
		c.want(t, w, tree(t, w.a.v.Root()))
	}
	return count
}

func TestRestoredBackupLosesNothing(t *testing.T) {
	for i, c := range restoreCases {
		for name, o := range map[string]bool{"": false, ", bases of an older build": true} {
			t.Run(c.name+name, func(t *testing.T) { runRestore(t, i, o, 0, "", 0) })
		}
	}
}

func TestRestoredBackupWithFaults(t *testing.T) {
	for i, c := range restoreCases {
		t.Run(c.name, func(t *testing.T) {
			for target := 0; target < 2; target++ {
				for _, kind := range []faultKind{dropRequest, dropReply, crash} {
					n := runRestore(t, i, target == 1, target, kind, 0)
					for _, k := range points(n) {
						runRestore(t, i, target == 1, target, kind, k)
					}
				}
			}
		})
	}
}

// The atrium could not tell it was restored (its own copy of the counter is the
// backup's too): its counter being behind the device's is enough.
func TestRestoredBackupWithTheSameEpoch(t *testing.T) {
	w := newWorld(t)
	w.historyOff()
	plan(w)
	settle(t, w.a, w.devices()...)
	dir := w.a.backup(t)
	write(t, w.d1.v, w.id, "much newer\n")
	settle(t, w.a, w.devices()...)
	w.restoreFrom(dir, false)
	w.historyOff()
	settle(t, w.a, w.d1)
	contains(t, tree(t, w.a.v.Root()), "Plan.md", "much newer", "line one")
}

// Numbers of two epochs must never be compared. Here the restored atrium has
// given the number of the device's base to another text.
func TestRestoredBackupWithAnEqualNumber(t *testing.T) {
	for _, act := range []string{"written", "deleted"} {
		t.Run(act, func(t *testing.T) {
			w := newWorld(t)
			w.historyOff()
			plan(w)
			settle(t, w.a, w.devices()...)
			dir := w.a.backup(t)
			write(t, w.d1.v, w.id, "much newer\n")
			settle(t, w.a, w.devices()...)
			w.restoreFrom(dir, true)
			w.historyOff()
			write(t, w.a.v, w.id, "from the old text\n")
			if r, b := must(w.a.v.Get(w.id)).Rev, must(w.d1.e.rec.base(w.id)).Rev; r != b {
				t.Fatalf("the test does not test it: %d, %d", r, b)
			}
			if act == "written" {
				write(t, w.d1.v, w.id, "written here\n")
			} else {
				trashOrFail(t, w.d1.v, w.id)
			}
			settle(t, w.a, w.devices()...)
			all := anywhere(t, w.a.v.Root()) + anywhere(t, w.d1.root) + anywhere(t, w.d2.root)
			if !strings.Contains(all, "from the old text") || !strings.Contains(all, "much newer") {
				t.Fatal("lost")
			}
			if act == "deleted" {
				found := false
				for _, c := range must(w.a.v.ListCandidates()) {
					b, _ := os.ReadFile(filepath.Join(w.a.v.Root(), ".ids", "recovery", c.Key, "files", c.Group.Note.Version))
					found = found || strings.Contains(string(b), "from the old text")
				}
				if !found {
					t.Fatal("the atrium's text was deleted unseen")
				}
			}
		})
	}
}

// A group that had to wait in the pass that saw the restore is still doubted in
// the next, when the cursor is past it.
func TestRestoredBackupDoubtOutlivesThePass(t *testing.T) {
	for _, legacy := range []bool{false, true} {
		w := newWorld(t)
		w.historyOff()
		plan(w)
		settle(t, w.a, w.devices()...)
		dir := w.a.backup(t)
		write(t, w.d1.v, w.id, "much newer\n")
		settle(t, w.a, w.devices()...)
		if legacy {
			b := must(w.d1.e.rec.base(w.id))
			b.Epoch = ""
			must(0, w.d1.e.rec.saveBase(w.id, *b))
		}
		w.restoreFrom(dir, true)
		w.historyOff()
		w.d1.e.Merge = nil // so it waits
		if s := w.d1.sync(t); len(s.Waiting) != 1 {
			t.Fatalf("%+v", s)
		}
		if c := must(w.d1.e.rec.cursor()); c.Epoch != w.a.v.Epoch() {
			t.Fatal("the test does not test it")
		}
		w.d1.e.Merge = w.d1.e.mergeGroup
		// Even if the feed does not list it again.
		must(0, w.d1.e.rec.saveCursor(Cursor{Epoch: w.a.v.Epoch(), Since: w.a.v.Seq()}))
		write(t, w.d1.v, w.id, "newest\n")
		settle(t, w.a, w.d1)
		contains(t, tree(t, w.a.v.Root()), "Plan.md", "newest", "line one")
	}
}

// Once both sides have agreed after the restore, things are as always.
func TestAfterARestoreSyncIsOrdinary(t *testing.T) {
	w := newWorld(t)
	plan(w)
	settle(t, w.a, w.devices()...)
	dir := w.a.backup(t)
	w.restoreFrom(dir, true)
	settle(t, w.a, w.devices()...)
	write(t, w.d1.v, w.id, "line one\ntwo\n")
	settle(t, w.a, w.devices()...)
	has(t, tree(t, w.d2.root), "Plan.md", "line one\ntwo\n")
	if must(w.a.v.Get(w.id)).Conflict {
		t.Fatal("flagged")
	}
}

// surviving is the part of saved that a restore cannot have taken: what is in
// held, all that the devices and the backup have.
func surviving(saved []string, held string) (out []string) {
	for _, s := range saved {
		if strings.Contains(held, s) {
			out = append(out, s)
		}
	}
	return out
}

// The random runs, with the atrium restored from a backup part way.
func TestRestoredBackupRandomised(t *testing.T) {
	seeds := uint64(30)
	if !everyPoint {
		seeds = 8
	}
	for seed := uint64(1); seed <= seeds; seed++ {
		t.Run(fmt.Sprintf("notes_seed_%d", seed), func(t *testing.T) { randomRun(t, seed, 120, restored) })
		t.Run(fmt.Sprintf("notebooks_seed_%d", seed), func(t *testing.T) {
			withNotebooks(t)
			notebooksRun(t, seed, 100, true, false)
		})
	}
}

// A full check cut short anywhere is done again: what the atrium does not list
// is sent to it (a restored one), or goes to the trash (a forgotten delete).
func TestFullCheckCutShort(t *testing.T) {
	for _, why := range []string{"restored", "forgotten delete"} {
		for k := 1; ; k++ {
			w := newWorld(t)
			plan(w)
			settle(t, w.a, w.devices()...)
			dir := w.a.backup(t)
			g := must(w.d1.v.CreateNote("Other.md", []byte("other")))
			settle(t, w.a, w.devices()...)
			if why == "restored" {
				must(0, w.d2.v.Trash(g.ID)) // only d1 has it
				must(0, w.d2.v.DeleteForever(g.ID))
				w.restoreFrom(dir, true)
				must(0, w.d2.e.rec.removeBase(g.ID))
			} else {
				must(0, w.a.v.Trash(g.ID))
				must(0, w.a.v.DeleteForever(g.ID))
				must(w.a.v.CreateNote("Later.md", []byte("later"))) // numbered past the delete
			}
			n := w.d1.writes(k)
			w.d1.trySync()
			done := int(n.Load()) < k
			settle(t, w.a, w.devices()...)
			if _, there := tree(t, w.a.v.Root())["Other.md"]; there != (why == "restored") {
				t.Fatalf("%s, crash before write %d: there: %v", why, k, there)
			}
			if done {
				break
			}
		}
	}
}

// Trashed here while the restored atrium's full check ran, which was cut short
// after it, and put back: it is sent again all the same.
func TestRestoredBackupTrashedDuringTheCheck(t *testing.T) {
	w := newWorld(t)
	dir := w.a.backup(t)
	plan(w)
	w.d1.sync(t)
	w.a.restoreFrom(t, dir, true, w.devices())
	trashOrFail(t, w.d1.v, w.id)
	must(w.d1.v.CreateNote("Other.md", []byte("other")))
	w.d1.net.reset()
	w.d1.net.dropReq = 3 // hello, the feed, then the upload of Other
	w.d1.trySync()
	if c := must(w.d1.e.rec.cursor()); c.Epoch != w.a.v.Epoch() {
		t.Fatal("the test does not test it")
	}
	must(0, w.d1.v.Restore(w.id, ""))
	settle(t, w.a, w.devices()...)
	has(t, tree(t, w.a.v.Root()), "Plan.md", "line one\n")
}

// doubted is a world whose d1 has Plan.md with a base from before a restore,
// left over from the pass that saw it: the cursor is at the end.
func doubted(t *testing.T, change func(b *Base)) *world {
	w := newWorld(t)
	w.historyOff()
	plan(w)
	settle(t, w.a, w.devices()...)
	b := must(w.d1.e.rec.base(w.id))
	b.Epoch = "before"
	if change != nil {
		change(b)
	}
	must(0, w.d1.e.rec.saveBase(w.id, *b))
	return w
}

func (w *world) atEnd() {
	must(0, w.d1.e.rec.saveCursor(Cursor{Epoch: w.a.v.Epoch(), Since: w.a.v.Seq()}))
}

// Its number is another text's on the atrium, and the feed is past it.
func TestDoubtedPushAsksFirst(t *testing.T) {
	w := doubted(t, nil)
	write(t, w.a.v, w.id, "theirs\n")
	b := must(w.d1.e.rec.base(w.id))
	b.Rev = must(w.a.v.Get(w.id)).Rev
	must(0, w.d1.e.rec.saveBase(w.id, *b))
	w.atEnd()
	write(t, w.d1.v, w.id, "mine\n")
	w.d1.sync(t)
	contains(t, tree(t, w.a.v.Root()), "Plan.md", "theirs", "mine")
}

// The atrium lists the delete of what it has emptied since: an undoubted copy
// would go to the trash, but this one it may never have had.
func TestDoubtedNotTakenForAForgottenDelete(t *testing.T) {
	w := doubted(t, nil)
	must(0, w.a.v.Trash(w.id))
	must(0, w.a.v.DeleteForever(w.id))
	must(w.a.v.CreateNote("Later.md", nil))
	w.d1.sync(t)
	has(t, tree(t, w.a.v.Root()), "Plan.md", "line one\n")
}

// Deleting what the atrium holds just as it was is no reason for a candidate.
func TestDoubtedDeleteOfTheSame(t *testing.T) {
	w := doubted(t, func(b *Base) { b.Rev += 1000 })
	trashOrFail(t, w.d1.v, w.id)
	w.d1.sync(t)
	if live(w.a.v, w.id) || len(must(w.a.v.ListCandidates())) != 0 {
		t.Fatal("not deleted, or kept for review for nothing")
	}
}

// A delete agreed before the restore has another number now.
func TestDoubtedAgreedDelete(t *testing.T) {
	for _, what := range []string{"restored here", "restored on the atrium"} {
		t.Run(what, func(t *testing.T) {
			w := newWorld(t)
			plan(w)
			settle(t, w.a, w.devices()...)
			trashOrFail(t, w.a.v, w.id)
			settle(t, w.a, w.devices()...)
			b := must(w.d1.e.rec.base(w.id))
			b.Epoch, b.Deleted = "before", b.Deleted+1000
			must(0, w.d1.e.rec.saveBase(w.id, *b))
			must(0, w.d1.e.rec.saveCursor(Cursor{Epoch: "before", Since: 999}))
			if what == "restored here" {
				must(0, w.d1.v.Restore(w.id, ""))
			} else {
				w.d1.sync(t)
				must(0, w.a.v.Restore(w.id, ""))
			}
			settle(t, w.a, w.devices()...)
			if !live(w.a.v, w.id) || !live(w.d1.v, w.id) || len(must(w.a.v.ListCandidates())) != 0 {
				t.Fatal("the restore did not stand")
			}
		})
	}
}

// Cleared here, put back, and the restored atrium has none of it.
func TestDoubtedClearedAndPutBack(t *testing.T) {
	w := newWorld(t)
	plan(w)
	settle(t, w.a, w.devices()...)
	must(0, w.d1.e.Clear(context.Background(), w.id))
	b := must(w.d1.e.rec.base(w.id))
	b.Epoch = "before"
	must(0, w.d1.e.rec.saveBase(w.id, *b))
	must(0, w.d1.v.Restore(w.id, ""))
	must(0, w.a.v.Trash(w.id))
	must(0, w.a.v.DeleteForever(w.id))
	w.atEnd()
	w.d1.sync(t)
	has(t, tree(t, w.a.v.Root()), "Plan.md", "line one\n")
}

// A copy kept as a candidate leaves a base that never had a number. A delete
// made here later is of an unknown version: it goes through all the same.
func TestDeleteAfterACandidateWithNoBase(t *testing.T) {
	w := newWorld(t)
	plan(w)
	settle(t, w.a, w.devices()...)
	must(0, w.d1.e.rec.removeBase(w.id))
	write(t, w.d1.v, w.id, "edited\n")
	trashOrFail(t, w.a.v, w.id)
	noWaiting(t, w.d1.sync(t))
	must(0, w.a.v.Restore(w.id, ""))
	must(0, w.d1.v.Restore(w.id, ""))
	trashOrFail(t, w.d1.v, w.id)
	noWaiting(t, w.d1.sync(t))
	settle(t, w.a, w.devices()...)
	if live(w.a.v, w.id) {
		t.Fatal("the delete did not reach the atrium")
	}
}

// A full check that cannot finish with a note is done again.
func TestFullCheckThatCouldNotFinish(t *testing.T) {
	w := newWorld(t)
	plan(w)
	settle(t, w.a, w.devices()...)
	must(0, w.a.v.Trash(w.id))
	must(0, w.a.v.DeleteForever(w.id))
	must(w.a.v.CreateNote("Later.md", []byte("later")))
	block := filepath.Join(w.d1.root, ".ids", "trash")
	must(0, os.RemoveAll(block))
	must(0, os.WriteFile(block, nil, 0o600)) // the trash cannot be made
	if s := w.d1.sync(t); len(s.Waiting) != 1 {
		t.Fatalf("%+v", s)
	}
	must(0, os.Remove(block))
	settle(t, w.a, w.devices()...)
	lacks(t, tree(t, w.d1.root), "Plan.md")
}
