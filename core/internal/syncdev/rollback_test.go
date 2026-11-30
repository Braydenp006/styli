package syncdev

import (
	"context"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"styli/core/internal/vault"
)

// The atrium, config folder and all, put back to a snapshot. It cannot know by
// itself; a device that has seen a number it never gave does.

func rollWorld(t *testing.T) *world {
	t.Helper()
	w := newWorld(t)
	must(0, w.a.v.StartRanges())
	w.historyOff()
	plan(w)
	must(w.d1.v.CreateNote("Same.md", []byte("same")))
	settle(t, w.a, w.devices()...)
	return w
}

func (w *world) rollTo(dir string) {
	w.a.restoreFrom(w.t, dir, false, w.devices())
	w.historyOff()
}

func (w *world) report(d *device) vault.Differs { return must(w.a.v.Rollbacks())[d.k.ID] }

var rollCases = []struct {
	name         string
	setup        func(w *world)
	since, apart func(w *world) // since: synced, then lost; apart: on the devices, not synced
	onAtrium     func(w *world) // after the rollback
	want         vault.Differs  // what both devices find
}{
	{name: "a newer version", since: func(w *world) { write(w.t, w.d1.v, w.id, "newer\n") }, want: vault.Differs{Newer: 1}},
	{name: "a newer version, the numbers caught up",
		since: func(w *world) { write(w.t, w.d1.v, w.id, "newer\n") },
		onAtrium: func(w *world) {
			for i := 0; i < 20; i++ {
				must(w.a.v.CreateNote(fmt.Sprintf("Web %d.md", i), nil))
			}
		}, want: vault.Differs{Newer: 1}},
	{name: "edited on the atrium since the rollback too",
		since:    func(w *world) { write(w.t, w.d1.v, w.id, "newer\n") },
		onAtrium: func(w *world) { write(w.t, w.a.v, w.id, "there\n") }, want: vault.Differs{Newer: 1}},
	{name: "only on the devices", since: func(w *world) { must(w.d1.v.CreateNote("New.md", []byte("new"))) }, want: vault.Differs{Only: 1}},
	{name: "deleted since", since: func(w *world) { trashOrFail(w.t, w.d1.v, w.id) }, want: vault.Differs{Back: 1}},
	{name: "moved since", since: func(w *world) { must(0, w.d1.v.Move(w.id, "Work")) }, want: vault.Differs{Newer: 1}},
	{name: "restored since", setup: func(w *world) { trashOrFail(w.t, w.d1.v, w.id) },
		since: func(w *world) { must(0, w.d1.v.Restore(w.id, "")) }, want: vault.Differs{Only: 1}},
	{name: "written and deleted since", since: func(w *world) {
		write(w.t, w.d1.v, w.id, "newer\n")
		w.syncAll()
		trashOrFail(w.t, w.d1.v, w.id)
	}, want: vault.Differs{Back: 1}},
	{name: "names swapped since", setup: func(w *world) { must(w.d1.v.CreateNote("b.md", []byte("b"))) },
		since: func(w *world) {
			var b string
			for _, g := range must(w.a.v.List()) {
				if g.Note.Path == "b.md" {
					b = g.ID
				}
			}
			renameOnAtrium(w.t, w.a.v, w.id, "spare.md")
			renameOnAtrium(w.t, w.a.v, b, "Plan.md")
			renameOnAtrium(w.t, w.a.v, w.id, "b.md")
		}, want: vault.Differs{Newer: 2}},
	{name: "several", since: func(w *world) {
		write(w.t, w.d1.v, w.id, "newer\n")
		must(w.d1.v.CreateNote("New.md", []byte("new")))
		for _, g := range must(w.d1.v.List()) {
			if g.Note.Path == "Same.md" {
				trashOrFail(w.t, w.d1.v, g.ID)
			}
		}
	}, want: vault.Differs{Newer: 1, Only: 1, Back: 1}},
}

func withoutWeb(f map[string]string) map[string]string {
	f = maps.Clone(f)
	for p := range f {
		if strings.HasPrefix(p, "Web ") || p == "After.md" {
			delete(f, p)
		}
	}
	return f
}

// runRoll plays one case; device 1's first pass after the rollback gets the fault.
func runRoll(t *testing.T, i int, legacy bool, kind faultKind, k int) int {
	c := rollCases[i]
	w := rollWorld(t)
	if c.setup != nil {
		c.setup(w)
		settle(t, w.a, w.devices()...)
	}
	dir := w.a.backup(t)
	c.since(w)
	settle(t, w.a, w.devices()...)
	if legacy {
		for _, d := range w.devices() {
			for _, id := range must(d.e.rec.baseIDs()) {
				b := must(d.e.rec.base(id))
				b.Epoch = ""
				must(0, d.e.rec.saveBase(id, *b))
			}
		}
	}
	w.rollTo(dir)
	if c.onAtrium != nil {
		c.onAtrium(w)
	}
	there := withoutWeb(tree(t, w.a.v.Root()))
	here := withoutWeb(tree(t, w.d1.root))
	count := 0
	w.d1.net.reset()
	n := w.d1.writes(0)
	switch kind {
	case dropRequest:
		w.d1.net.dropReq = k
	case dropReply:
		w.d1.net.dropReply = k
	case crash:
		n = w.d1.writes(k)
	}
	w.d1.trySync()
	if count = w.d1.net.requests(); kind == crash {
		count = int(n.Load())
	}
	w.d1.net.reset()
	// Over many passes, restarts and other changes, nothing that differs moves.
	must(w.a.v.CreateNote("After.md", []byte("still syncs")))
	for round := 0; round < 3; round++ {
		for _, d := range w.devices() {
			d.build()
			st := d.sync(t)
			if want := c.want.Newer + c.want.Only + c.want.Back; len(st.Waiting) != want {
				t.Fatalf("waiting: %+v, want %d", st.Waiting, want)
			}
			if got := w.report(d); got != c.want {
				t.Fatalf("reported %+v, want %+v", got, c.want)
			}
			if got := tree(t, d.root); !equal(withoutWeb(got), here) || got["After.md"] != "still syncs" {
				t.Fatalf("changed here: %v, was %v", got, here)
			}
			if got := withoutWeb(tree(t, w.a.v.Root())); !equal(got, there) {
				t.Fatalf("changed on the atrium: %v, was %v", got, there)
			}
		}
	}
	if cs := must(w.a.v.ListCandidates()); len(cs) != 0 {
		t.Fatalf("candidates: %+v", cs)
	}
	return count
}

func TestRollbackWaits(t *testing.T) {
	for i, c := range rollCases {
		for _, legacy := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s, legacy %v", c.name, legacy), func(t *testing.T) { runRoll(t, i, legacy, "", 0) })
		}
	}
}

func TestRollbackWaitsWithFaults(t *testing.T) {
	for i, c := range rollCases {
		t.Run(c.name, func(t *testing.T) {
			for _, kind := range []faultKind{dropRequest, dropReply, crash} {
				n := runRoll(t, i, false, kind, 0)
				for _, k := range points(n) {
					runRoll(t, i, false, kind, k)
				}
			}
		})
	}
}

// A note last synced before the snapshot is as good as ever: edits from anyone
// go round with no conflict and no question.
func TestRollbackLeavesTheRestAlone(t *testing.T) {
	w := rollWorld(t)
	dir := w.a.backup(t)
	must(w.d1.v.CreateNote("New.md", []byte("new"))) // the rollback is seen through this
	settle(t, w.a, w.devices()...)
	w.rollTo(dir)
	write(t, w.d1.v, w.id, "line one\nedited after\n")
	for i := 0; i < 2; i++ {
		w.d1.sync(t)
		w.d2.sync(t)
	}
	if got := text(t, w.d2.v, w.id); got != "line one\nedited after\n" || must(w.a.v.Get(w.id)).Conflict {
		t.Fatalf("%q", got)
	}
}

// A restart that rolled nothing back asks nothing and checks nothing anew, the
// copy of the counter there or not.
func TestOrdinaryRestartIsNoRollback(t *testing.T) {
	for _, newEpoch := range []bool{false, true} {
		w := rollWorld(t)
		for i := 0; i < 3; i++ {
			write(t, w.d1.v, w.id, fmt.Sprint("edit ", i, "\n"))
			settle(t, w.a, w.devices()...)
			w.a.restoreFrom(t, w.a.backup(t), newEpoch, w.devices())
			w.historyOff()
			settle(t, w.a, w.devices()...)
			if w.report(w.d1).Any() || w.report(w.d2).Any() || must(w.a.v.Get(w.id)).Conflict {
				t.Fatal("asked about nothing")
			}
		}
	}
}

// Restarted in the middle of a pass: what the pass agreed is still good.
func TestRestartMidPassIsNoRollback(t *testing.T) {
	w := rollWorld(t)
	write(t, w.d1.v, w.id, "edit\n")
	for k := 1; k < 8; k++ {
		n := 0
		w.d1.net.onRequest = func() {
			if n++; n == k {
				w.a.v = must(vault.Open(w.a.v.Root())) // as a start would: it jumps
			}
		}
		w.d1.e.Sync(context.Background())
		w.d1.net.onRequest = nil
		w.a.restoreFrom(t, w.a.backup(t), false, w.devices())
		w.historyOff()
		settle(t, w.a, w.devices()...)
		if w.report(w.d1).Any() {
			t.Fatal("asked about nothing")
		}
		write(t, w.d1.v, w.id, fmt.Sprint("edit ", k, "\n"))
	}
}

// Rolled back again before anyone chose, to even earlier.
func TestRolledBackTwice(t *testing.T) {
	w := rollWorld(t)
	first := w.a.backup(t)
	must(w.d1.v.CreateNote("One.md", []byte("one")))
	settle(t, w.a, w.devices()...)
	second := w.a.backup(t)
	must(w.d1.v.CreateNote("Two.md", []byte("two")))
	settle(t, w.a, w.devices()...)
	w.rollTo(second)
	w.syncAll()
	if got := w.report(w.d1); got != (vault.Differs{Only: 1}) {
		t.Fatalf("%+v", got)
	}
	w.rollTo(first)
	w.syncAll()
	if got := w.report(w.d1); got != (vault.Differs{Only: 2}) {
		t.Fatalf("%+v", got)
	}
	// And forward again, to where it had been: nothing is left to ask.
	w.rollTo(second)
	w.syncAll()
	if got := w.report(w.d1); got != (vault.Differs{Only: 1}) {
		t.Fatalf("%+v", got)
	}
}

// Made the same again by hand, on either side: there is nothing left to ask.
func TestRollbackSettledByHand(t *testing.T) {
	w := rollWorld(t)
	dir := w.a.backup(t)
	write(t, w.d1.v, w.id, "newer\n")
	settle(t, w.a, w.devices()...)
	w.rollTo(dir)
	w.syncAll()
	write(t, w.a.v, w.id, "newer\n")
	settle(t, w.a, w.devices()...)
	if all := must(w.a.v.Rollbacks()); len(all) != 0 {
		t.Fatalf("%+v", all)
	}
	write(t, w.d2.v, w.id, "goes on\n")
	settle(t, w.a, w.devices()...)
	has(t, tree(t, w.d1.root), "Plan.md", "goes on\n")
}

// An edit made here while it waits stays here, and waits.
func TestRollbackEditWhileWaiting(t *testing.T) {
	w := rollWorld(t)
	dir := w.a.backup(t)
	write(t, w.d1.v, w.id, "newer\n")
	settle(t, w.a, w.devices()...)
	w.rollTo(dir)
	w.syncAll()
	write(t, w.d1.v, w.id, "newest\n")
	for i := 0; i < 3; i++ {
		w.d1.sync(t)
	}
	if text(t, w.a.v, w.id) != "line one\n" || text(t, w.d1.v, w.id) != "newest\n" || w.report(w.d1) != (vault.Differs{Newer: 1}) {
		t.Fatal("it did not wait")
	}
}

// Trashed on a device while it waits: the delete waits too.
func TestRollbackDeleteWhileWaiting(t *testing.T) {
	w := rollWorld(t)
	dir := w.a.backup(t)
	write(t, w.d1.v, w.id, "newer\n")
	settle(t, w.a, w.devices()...)
	w.rollTo(dir)
	w.syncAll()
	trashOrFail(t, w.d1.v, w.id)
	for i := 0; i < 3; i++ {
		w.d1.sync(t)
	}
	if !live(w.a.v, w.id) || w.report(w.d1) != (vault.Differs{Back: 1}) {
		t.Fatalf("it did not wait: %+v", w.report(w.d1))
	}
}

// Cleared from a device when the atrium held it, which it does no more: the copy
// comes out of the device's trash, and waits.
func TestRollbackOfAClearedNote(t *testing.T) {
	w := rollWorld(t)
	dir := w.a.backup(t)
	write(t, w.d1.v, w.id, "newer\n")
	settle(t, w.a, w.devices()...)
	must(0, w.d1.e.Clear(context.Background(), w.id))
	w.rollTo(dir)
	for i := 0; i < 3; i++ {
		w.d1.sync(t)
	}
	if text(t, w.d1.v, w.id) != "newer\n" || text(t, w.a.v, w.id) != "line one\n" || w.report(w.d1) != (vault.Differs{Newer: 1}) {
		t.Fatalf("%+v", w.report(w.d1))
	}
}

// A note whose name a waiting one has here waits with it; nothing is renamed.
func TestRollbackNameInTheWay(t *testing.T) {
	w := rollWorld(t)
	dir := w.a.backup(t)
	must(w.d1.v.CreateNote("New.md", []byte("new")))
	settle(t, w.a, w.devices()...)
	w.rollTo(dir)
	must(w.a.v.CreateNote("New.md", []byte("another, made after")))
	for i := 0; i < 3; i++ {
		w.d1.sync(t)
	}
	has(t, tree(t, w.d1.root), "New.md", "new")
	has(t, tree(t, w.a.v.Root()), "New.md", "another, made after")
	if len(w.d1.e.Status().Waiting) != 2 {
		t.Fatalf("%+v", w.d1.e.Status().Waiting)
	}
}

// A device that joins another atrium does not take its numbers for its own.
func TestAnotherAtriumsNumbers(t *testing.T) {
	w := rollWorld(t)
	other := newAtrium(t)
	must(0, other.v.StartRanges())
	b := must(w.d1.e.rec.base(w.id))
	if vault.Handed(other.v.Ranges(), b.Rev, b.Epoch) {
		t.Fatal("passed for the other atrium's")
	}
}

// A lost report is sent again; a device that has nothing says nothing.
func TestRollbackReportIsSentAgain(t *testing.T) {
	w := rollWorld(t)
	dir := w.a.backup(t)
	write(t, w.d1.v, w.id, "newer\n")
	settle(t, w.a, w.devices()...)
	w.rollTo(dir)
	w.d1.net.down = false
	w.d1.net.reset()
	w.d1.sync(t)
	last := w.d1.net.requests()
	must(0, w.a.v.ReportRollback(w.d1.k.ID, vault.Differs{}))
	w.d1.net.reset()
	w.d1.net.dropReq = last
	w.d1.trySync()
	w.d1.net.reset()
	w.d1.sync(t)
	if !w.report(w.d1).Any() {
		t.Fatal("not sent again")
	}
}

func TestRollbackNotebook(t *testing.T) {
	withNotebooks(t)
	w := rollWorld(t)
	realNotebook(w)
	settle(t, w.a, w.devices()...)
	dir := w.a.backup(t)
	w.on(w.d1.v).add(p1, strokeAt("since", 2000))
	w.on(w.d1.v).deletePage("Maths/N.ink", "page-002.stylog")
	settle(t, w.a, w.devices()...)
	w.rollTo(dir)
	there := tree(t, w.a.v.Root())
	here := tree(t, w.d1.root)
	for i := 0; i < 3; i++ {
		w.syncAll()
	}
	if !equal(there, tree(t, w.a.v.Root())) || !equal(here, tree(t, w.d1.root)) || w.report(w.d2) != (vault.Differs{Newer: 1}) {
		t.Fatalf("%+v", w.report(w.d2))
	}
}

// Random runs, rolled back part way and never told what to do: nothing any
// device or the snapshot had is lost, nothing waits for any other reason, and
// what does not wait is the same everywhere.
func TestRollbackRandomised(t *testing.T) {
	seeds := uint64(40)
	if !everyPoint {
		seeds = 8
	}
	for seed := uint64(1); seed <= seeds; seed++ {
		t.Run(fmt.Sprintf("seed_%d", seed), func(t *testing.T) { randomRun(t, seed, 120, rolledBack) })
	}
}

// rollbackSettle is settle when some groups wait for a person to choose.
func rollbackSettle(t *testing.T, a *atrium, devs []*device) {
	t.Helper()
	for _, d := range devs {
		d.net.reset()
		d.net.down = false
	}
	for i := 0; i < 8; i++ {
		for _, d := range devs {
			d.sync(t)
		}
	}
	waits := map[string]bool{}
	for _, d := range devs {
		for _, x := range d.e.Status().Waiting {
			if !strings.Contains(x.Reason, "rolled back") {
				t.Fatalf("waits for another reason: %+v", x)
			}
			waits[x.ID] = true
		}
	}
	for i, d := range devs {
		cleared := d.clearedHere(t)
		ids := map[string]bool{}
		for _, v := range []*vault.Vault{a.v, d.v} {
			for _, g := range must(v.List()) {
				ids[g.ID] = true
			}
		}
		for id := range ids {
			if waits[id] || cleared[id] {
				continue
			}
			x, e1 := a.v.Get(id)
			y, e2 := d.v.Get(id)
			if e1 != nil || e2 != nil || !vault.SameState(x, y) {
				t.Fatalf("device %d differs on %s and does not wait: %+v %v, %+v %v", i+1, id, x, e1, y, e2)
			}
		}
	}
	t.Logf("%d waiting", len(waits))
}

// Made since, and cleared from this device: it is put back, and waits too.
func TestRollbackOfAClearedNoteTheAtriumLacks(t *testing.T) {
	w := rollWorld(t)
	dir := w.a.backup(t)
	g := must(w.d1.v.CreateNote("New.md", []byte("new")))
	settle(t, w.a, w.devices()...)
	must(0, w.d1.e.Clear(context.Background(), g.ID))
	w.rollTo(dir)
	for i := 0; i < 3; i++ {
		w.d1.sync(t)
	}
	lacks(t, tree(t, w.a.v.Root()), "New.md")
	if !live(w.d1.v, g.ID) || w.report(w.d1) != (vault.Differs{Only: 1}) {
		t.Fatalf("%+v", w.report(w.d1))
	}
}

// Once a rollback is seen the full check is over, and the cursor moves on.
func TestRollbackCursorMovesOn(t *testing.T) {
	w := rollWorld(t)
	dir := w.a.backup(t)
	write(t, w.d1.v, w.id, "newer\n")
	settle(t, w.a, w.devices()...)
	w.rollTo(dir)
	write(t, w.a.v, w.id, "there too\n") // in the feed, and it waits
	must(w.a.v.CreateNote("After.md", nil))
	w.d1.sync(t)
	if c := must(w.d1.e.rec.cursor()); c.Since != w.a.v.Seq() {
		t.Fatalf("%+v, the atrium is at %d", c, w.a.v.Seq())
	}
}

// Parts of the snapshot are older than others: the atrium's numbers say it knows
// a note, and it does not have it. After a rollback that too is asked about.
func TestRollbackLacksANoteItNumbered(t *testing.T) {
	w := rollWorld(t)
	dir := w.a.backup(t)
	must(0, os.Remove(filepath.Join(dir, ".ids", w.id)))
	must(0, os.Remove(filepath.Join(dir, "Plan.md")))
	must(w.d1.v.CreateNote("New.md", []byte("new"))) // by this the rollback is seen
	settle(t, w.a, w.devices()...)
	w.rollTo(dir)
	for i := 0; i < 3; i++ {
		w.d1.sync(t)
		if c := must(w.d1.e.rec.cursor()); w.report(w.d1) != (vault.Differs{Only: 2}) || !vault.Handed(w.a.v.Ranges(), c.Since, c.Epoch) {
			t.Fatalf("pass %d: %+v, cursor %+v", i, w.report(w.d1), c)
		}
	}
	has(t, tree(t, w.d1.root), "Plan.md", "line one\n")
}

// A full check for another reason does not take what waits for deleted.
func TestRollbackAndAForgottenDelete(t *testing.T) {
	w := rollWorld(t)
	dir := w.a.backup(t)
	must(w.d1.v.CreateNote("New.md", []byte("new")))
	settle(t, w.a, w.devices()...)
	w.rollTo(dir)
	w.d1.sync(t)
	must(0, w.a.v.Trash(w.id))
	must(0, w.a.v.DeleteForever(w.id))
	must(w.a.v.CreateNote("Later.md", nil))
	for i := 0; i < 2; i++ {
		w.d1.sync(t)
	}
	has(t, tree(t, w.d1.root), "New.md", "new")
	lacks(t, tree(t, w.d1.root), "Plan.md")
	if w.report(w.d1) != (vault.Differs{Only: 1}) {
		t.Fatalf("%+v", w.report(w.d1))
	}
}

// The atrium's numbers have gone back, so everything is read again: what this
// device has no record of is there with an old number.
func TestRollbackReadsEverythingAgain(t *testing.T) {
	w := rollWorld(t)
	dir := w.a.backup(t)
	must(w.d1.v.CreateNote("New.md", []byte("new")))
	settle(t, w.a, w.devices()...)
	must(0, w.d1.v.Trash(w.id))
	must(0, w.d1.v.DeleteForever(w.id))
	must(0, w.d1.e.rec.removeBase(w.id))
	w.rollTo(dir)
	w.d1.sync(t)
	has(t, tree(t, w.d1.root), "Plan.md", "line one\n")
}

// A lost cursor is not a rollback: what the atrium lacks is sent again, as ever.
func TestLostCursorIsNoRollback(t *testing.T) {
	w := rollWorld(t)
	dir := w.a.backup(t)
	must(0, os.Remove(filepath.Join(dir, ".ids", w.id)))
	must(0, os.Remove(filepath.Join(dir, "Plan.md")))
	w.rollTo(dir)
	must(0, os.Remove(filepath.Join(w.d1.root, ".ids", "sync", "cursor")))
	noWaiting(t, w.d1.sync(t))
	has(t, tree(t, w.a.v.Root()), "Plan.md", "line one\n")
}

// A note both sides have since made the same, though not what was agreed, or
// that the atrium has just as agreed, no longer waits.
func TestDoubtIsLifted(t *testing.T) {
	w := rollWorld(t)
	dir := w.a.backup(t)
	write(t, w.d1.v, w.id, "newer\n")
	settle(t, w.a, w.devices()...)
	w.rollTo(dir)
	w.syncAll()
	write(t, w.a.v, w.id, "a third\n")
	write(t, w.d1.v, w.id, "a third\n")
	noWaiting(t, w.d1.sync(t))

	b := must(w.d1.e.rec.base(w.id))
	b.Epoch = "before"
	must(0, w.d1.e.rec.saveBase(w.id, *b))
	write(t, w.d1.v, w.id, "edited here\n")
	noWaiting(t, w.d1.sync(t))
	if text(t, w.a.v, w.id) != "edited here\n" || must(w.a.v.Get(w.id)).Conflict {
		t.Fatal("what both had was still doubted")
	}
}

// Made and deleted since: neither side has it, so there is nothing to keep asking.
func TestRollbackMadeAndDeletedSince(t *testing.T) {
	w := rollWorld(t)
	dir := w.a.backup(t)
	g := must(w.d1.v.CreateNote("New.md", []byte("new")))
	w.d1.sync(t)
	trashOrFail(t, w.d1.v, g.ID)
	w.d1.sync(t)
	w.rollTo(dir)
	w.d1.sync(t)
	if b := must(w.d1.e.rec.base(g.ID)); w.d1.e.doubts(b) || w.report(w.d1).Any() {
		t.Fatalf("%+v", b)
	}
}

func TestDoubts(t *testing.T) {
	e := &Engine{epoch: "now", ranges: []vault.Range{{From: 0, To: 10, Epoch: "then"}, {From: 100, To: 110, Epoch: "now"}}}
	for _, c := range []struct {
		b    Base
		want bool
	}{
		{Base{Rev: 5, Epoch: "then"}, false}, {Base{Rev: 5, Epoch: "now"}, false}, {Base{Rev: 5}, false},
		{Base{Rev: 50, Epoch: "then"}, true}, {Base{Rev: 50}, true}, {Base{Rev: 111, Epoch: "now"}, true},
		{Base{Rev: 105, Epoch: "now"}, false}, {Base{Rev: 105, Epoch: "then"}, true}, {Base{Rev: 5, Epoch: "before"}, true},
		{Base{Rev: 5, Deleted: 50, Epoch: "now"}, true}, {Base{Rev: 50, Deleted: 105, Epoch: "now"}, false},
		{Base{Deleted: forgottenDelete, Epoch: "now"}, false}, {Base{Deleted: forgottenDelete, Epoch: "before"}, true},
		{Base{Rev: 5, Deleted: forgottenDelete, Epoch: "now"}, false},
	} {
		if e.doubts(&c.b) != c.want {
			t.Errorf("%+v: want %v", c.b, c.want)
		}
	}
	if e.doubts(nil) {
		t.Error("nil")
	}
}

// What a device said before it was restarted is put right when it has nothing
// more to say, and a device that had nothing says so when it has.
func TestRollbackReportsFollow(t *testing.T) {
	w := rollWorld(t)
	must(0, w.a.v.ReportRollback(w.d1.k.ID, vault.Differs{Newer: 4}))
	w.d1.build()
	w.d1.sync(t)
	if w.report(w.d1).Any() {
		t.Fatal("an old report stays")
	}
	dir := w.a.backup(t)
	write(t, w.d1.v, w.id, "newer\n")
	settle(t, w.a, w.devices()...)
	w.rollTo(dir)
	w.d1.e.reported = false
	w.d1.sync(t)
	if !w.report(w.d1).Any() {
		t.Fatal("not reported")
	}
}
