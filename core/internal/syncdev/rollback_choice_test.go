package syncdev

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"styli/core/internal/vault"
)

// everywhere is all a person could still get to on every machine.
func (w *world) everywhere() string {
	s := ""
	for _, v := range w.vaults() {
		s += anywhere(w.t, v.Root())
	}
	return s
}

// What rollCases end as, whichever is chosen. "" is a note that is not there;
// the names-swapped case is only checked to settle.
var rollEnds = map[string]map[string]map[string]string{
	"a newer version":                             {"devices": {"Plan.md": "newer\n"}, "atrium": {"Plan.md": "line one\n"}},
	"a newer version, the numbers caught up":      {"devices": {"Plan.md": "newer\n"}, "atrium": {"Plan.md": "line one\n"}},
	"edited on the atrium since the rollback too": {"atrium": {"Plan.md": "there\n"}},
	"only on the devices":                         {"devices": {"New.md": "new"}, "atrium": {"New.md": ""}},
	"deleted since":                               {"devices": {"Plan.md": ""}, "atrium": {"Plan.md": "line one\n"}},
	"moved since":                                 {"devices": {"Work/Plan.md": "line one\n", "Plan.md": ""}, "atrium": {"Plan.md": "line one\n", "Work/Plan.md": ""}},
	"restored since":                              {"devices": {"Plan.md": "line one\n"}, "atrium": {"Plan.md": ""}},
	"written and deleted since":                   {"devices": {"Plan.md": ""}, "atrium": {"Plan.md": "line one\n"}},
	"several":                                     {"devices": {"Plan.md": "newer\n", "New.md": "new", "Same.md": ""}, "atrium": {"Plan.md": "line one\n", "New.md": "", "Same.md": "same"}},
}

// runChoice plays a case to the end: rolled back, reported, chosen, and the
// target device's pass that carries it out gets the fault.
//
// The atrium is restarted after the snapshot is made, as it is in life.
func runChoice(t *testing.T, i int, keep string, late bool, target int, kind faultKind, k int) int {
	c := rollCases[i]
	w := rollWorld(t)
	if c.setup != nil {
		c.setup(w)
		settle(t, w.a, w.devices()...)
	}
	dir := w.a.backup(t)
	w.rollTo(w.a.backup(t))
	if late {
		w.syncAll()
	}
	c.since(w)
	settle(t, w.a, w.devices()...)
	w.rollTo(dir)
	if c.onAtrium != nil {
		c.onAtrium(w)
	}
	w.d1.sync(t)
	if !late { // else the second device connects only after the choice
		w.d2.sync(t)
	}
	before := w.everywhere()
	must(0, w.a.v.Choose(keep))
	count := 0
	for j, d := range w.devices() {
		if j != target {
			d.sync(t)
			continue
		}
		d.net.reset()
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
		if count = d.net.requests(); kind == crash {
			count = int(n.Load())
		}
		d.net.reset()
	}
	settle(t, w.a, w.devices()...)
	f := tree(t, w.a.v.Root())
	for p, want := range rollEnds[c.name][keep] {
		if f[p] != want {
			t.Fatalf("%s is %q, want %q: %v", p, f[p], want, f)
		}
	}
	if c.name == "edited on the atrium since the rollback too" && keep == "devices" {
		contains(t, f, "Plan.md", "newer", "there")
		flagOn(t, w.id, w.vaults()...)
	} else if g, err := w.a.v.Get(w.id); err == nil && g.Conflict {
		t.Fatal("a conflict nobody made")
	}
	after := w.everywhere()
	for _, s := range []string{"newer\n", "line one\n", "there\n", "new", "same"} {
		if strings.Contains(before, s) && !strings.Contains(after, s) {
			t.Fatalf("%q is gone from every machine", s)
		}
	}
	if all := must(w.a.v.Rollbacks()); len(all) != 0 {
		t.Fatalf("still asked: %+v", all)
	}
	// Ordinary again.
	must(w.d1.v.CreateNote("After.md", []byte("after")))
	settle(t, w.a, w.devices()...)
	return count
}

func TestRollbackChoice(t *testing.T) {
	for i, c := range rollCases {
		for _, keep := range []string{vault.KeepDevices, vault.KeepAtrium} {
			for _, late := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s, %s, late %v", c.name, keep, late), func(t *testing.T) { runChoice(t, i, keep, late, 0, "", 0) })
			}
		}
	}
}

func TestRollbackChoiceWithFaults(t *testing.T) {
	for i, c := range rollCases {
		for _, keep := range []string{vault.KeepDevices, vault.KeepAtrium} {
			t.Run(c.name+", "+keep, func(t *testing.T) {
				for target := 0; target < 2 && (target == 0 || everyPoint); target++ {
					for _, kind := range []faultKind{dropRequest, dropReply, crash} {
						n := runChoice(t, i, keep, target == 1, target, kind, 0)
						for _, k := range points(n) {
							runChoice(t, i, keep, target == 1, target, kind, k)
						}
					}
				}
			})
		}
	}
}

// rolled is a world rolled back to before change, reported by both devices.
func rolled(t *testing.T, setup, change func(w *world)) *world {
	w := rollWorld(t)
	if setup != nil {
		setup(w)
		settle(t, w.a, w.devices()...)
	}
	dir := w.a.backup(t)
	change(w)
	settle(t, w.a, w.devices()...)
	w.rollTo(dir)
	w.syncAll()
	return w
}

func newerPlan(w *world) { write(w.t, w.d1.v, w.id, "newer\n") }

// An edit that never synced is kept as a conflict, never rolled back.
func TestRollBackKeepsUnsentEdits(t *testing.T) {
	w := rolled(t, nil, func(w *world) {
		newerPlan(w)
		must(w.d1.v.CreateNote("New.md", []byte("new\n")))
	})
	var id string
	for _, g := range must(w.d1.v.List()) {
		if g.Note.Path == "New.md" {
			id = g.ID
		}
	}
	write(t, w.d1.v, w.id, "unsent one\n")
	write(t, w.d1.v, id, "unsent two\n")
	must(0, w.a.v.Choose(vault.KeepAtrium))
	settle(t, w.a, w.devices()...)
	contains(t, tree(t, w.a.v.Root()), "Plan.md", "unsent one", "line one")
	flagOn(t, w.id, w.vaults()...)
	txt, _ := candidate(t, w.a)
	if !strings.Contains(txt, "unsent two") {
		t.Fatalf("%q", txt)
	}
}

func TestRollForwardSendsUnsentEdits(t *testing.T) {
	w := rolled(t, nil, newerPlan)
	write(t, w.d1.v, w.id, "unsent\n")
	must(0, w.a.v.Choose(vault.KeepDevices))
	w.d1.sync(t)
	has(t, tree(t, w.a.v.Root()), "Plan.md", "unsent\n")
	w.d2.sync(t) // another newer version: kept beside it
	settle(t, w.a, w.devices()...)
	contains(t, tree(t, w.a.v.Root()), "Plan.md", "unsent", "newer")
}

// What is replaced is a version of the note, with history off.
func TestRollbackReplacedTextIsAVersion(t *testing.T) {
	for keep, lost := range map[string]string{vault.KeepDevices: "line one\n", vault.KeepAtrium: "newer\n"} {
		w := rolled(t, nil, newerPlan)
		must(0, w.a.v.Choose(keep))
		settle(t, w.a, w.devices()...)
		v := w.a.v
		if keep == vault.KeepAtrium {
			v = w.d1.v
		}
		found := false
		for _, ver := range must(v.History(w.id)) {
			found = found || string(must(v.ReadVersion(w.id, ver.ID))) == lost
		}
		if !found {
			t.Fatalf("%s: %q is no version", keep, lost)
		}
	}
}

// An attached file that is replaced is a candidate on the atrium, either way.
func TestRollbackReplacedAttachedFile(t *testing.T) {
	for keep, lost := range map[string]string{vault.KeepDevices: "old picture", vault.KeepAtrium: "new picture"} {
		w := rolled(t, func(w *world) { must(w.d1.v.AddFile(w.id, "pic.png", strings.NewReader("old picture"))) },
			func(w *world) {
				must(0, os.WriteFile(filepath.Join(w.d1.root, "pic.png"), []byte("new picture"), 0o600))
				must2(w.d1.v.Rescan())
			})
		must(0, w.a.v.Choose(keep))
		settle(t, w.a, w.devices()...)
		cs := must(w.a.v.ListCandidates())
		if len(cs) != 1 || cs[0].Why != vault.Replaced {
			t.Fatalf("%s: %+v", keep, cs)
		}
		if b := must(os.ReadFile(filepath.Join(w.a.v.Root(), ".ids", "recovery", cs[0].Key, "files", cs[0].Group.Files[0].Version))); string(b) != lost {
			t.Fatalf("%s keeps %q", keep, b)
		}
		// And it can be brought back, the note being live.
		must(w.a.v.RestoreCandidate(cs[0].Key, ""))
		has(t, tree(t, w.a.v.Root()), "pic.png", lost)
	}
}

// If what would be replaced cannot be kept, nothing is replaced.
func TestRollbackNotKeptNotReplaced(t *testing.T) {
	w := rolled(t, nil, newerPlan)
	block := filepath.Join(w.d1.root, ".ids", "history")
	must(0, os.RemoveAll(block))
	must(0, os.WriteFile(block, nil, 0o600))
	must(0, w.a.v.Choose(vault.KeepAtrium))
	w.d1.trySync()
	if text(t, w.d1.v, w.id) != "newer\n" {
		t.Fatal("replaced, and kept nowhere")
	}
	must(0, os.Remove(block))
	settle(t, w.a, w.devices()...)
	has(t, tree(t, w.d1.root), "Plan.md", "line one\n")
}

// A choice is about its own rollback. A later one is asked about again, and a
// device that was away for both follows each choice for what it lost then.
func TestEachRollbackItsChoice(t *testing.T) {
	w := rolled(t, nil, newerPlan)
	must(0, w.a.v.Choose(vault.KeepDevices))
	settle(t, w.a, w.d1)
	settle(t, w.a, w.devices()...)
	dir := w.a.backup(t)
	write(t, w.d1.v, w.id, "newer still\n")
	settle(t, w.a, w.devices()...)
	w.rollTo(dir)
	w.syncAll()
	if w.report(w.d1).Newer != 1 || text(t, w.a.v, w.id) != "newer\n" {
		t.Fatalf("not asked again: %+v", w.report(w.d1))
	}
	must(0, w.a.v.Choose(vault.KeepAtrium))
	settle(t, w.a, w.devices()...)
	has(t, tree(t, w.d1.root), "Plan.md", "newer\n")
}

func TestAwayForTwoRollbacks(t *testing.T) {
	w := rollWorld(t)
	dir := w.a.backup(t)
	newerPlan(w)
	settle(t, w.a, w.devices()...)
	w.rollTo(dir)
	w.d1.sync(t)
	must(0, w.a.v.Choose(vault.KeepAtrium)) // the first
	w.d1.sync(t)
	dir = w.a.backup(t)
	write(t, w.d1.v, w.id, "second\n")
	w.d1.sync(t)
	w.rollTo(dir)
	w.d1.sync(t)
	must(0, w.a.v.Choose(vault.KeepDevices)) // the second
	w.d1.sync(t)
	settle(t, w.a, w.devices()...) // d2 knew of neither: what it lost was the first's
	has(t, tree(t, w.a.v.Root()), "Plan.md", "second\n")
}

// A choice rolled back with the rest is no choice: it asks again.
func TestChoiceRolledBackToo(t *testing.T) {
	w := rollWorld(t)
	dir := w.a.backup(t)
	again := w.a.backup(t)
	newerPlan(w)
	settle(t, w.a, w.devices()...)
	w.rollTo(dir)
	w.syncAll()
	must(0, w.a.v.Choose(vault.KeepDevices))
	settle(t, w.a, w.devices()...)
	w.rollTo(again)
	w.syncAll()
	if w.report(w.d1).Newer != 1 || text(t, w.a.v, w.id) != "line one\n" {
		t.Fatal("not asked again")
	}
	must(0, w.a.v.Choose(vault.KeepDevices))
	settle(t, w.a, w.devices()...)
	has(t, tree(t, w.a.v.Root()), "Plan.md", "newer\n")
}

// Deleted and written on since the rollback, on the atrium: a person's doing.
func TestRollForwardDoesNotUndoWhatWasDoneSince(t *testing.T) {
	w := rolled(t, nil, func(w *world) {
		newerPlan(w)
		for _, g := range must(w.d1.v.List()) {
			if g.Note.Path == "Same.md" {
				trashOrFail(w.t, w.d1.v, g.ID)
			}
		}
	})
	trashOrFail(t, w.a.v, w.id)
	for _, g := range must(w.a.v.List()) {
		if g.Note.Path == "Same.md" {
			write(t, w.a.v, g.ID, "same, and written on\n")
		}
	}
	must(0, w.a.v.Choose(vault.KeepDevices))
	settle(t, w.a, w.devices()...)
	f := tree(t, w.a.v.Root())
	lacks(t, f, "Plan.md")
	contains(t, f, "Same.md", "same, and written on")
	if txt, _ := candidate(t, w.a); !strings.Contains(txt, "newer") {
		t.Fatalf("%q", txt)
	}
}

func TestRollbackNotebookChoice(t *testing.T) {
	withNotebooks(t)
	since := strokeAt("since", 2000)
	second := realPage() + strokeAt("second", 0)
	for _, keep := range []string{vault.KeepDevices, vault.KeepAtrium} {
		w := rolled(t, realNotebook, func(w *world) {
			n := w.on(w.d1.v)
			n.add(p1, since)
			n.deletePage("Maths/N.ink", "page-002.stylog")
			n.put("Maths/N.ink/page-003.stylog", blank)
		})
		must(0, w.a.v.Choose(keep))
		settle(t, w.a, w.devices()...)
		f := tree(t, w.a.v.Root())
		if keep == vault.KeepDevices {
			has(t, f, p1, blank+since)
			lacks(t, f, p2)
			has(t, f, "Maths/N.ink/page-003.stylog", blank)
		} else {
			has(t, f, p1, blank)
			has(t, f, p2, second)
			lacks(t, f, "Maths/N.ink/page-003.stylog")
			if w.on(w.d1.v).read("Maths/N.ink/.deleted/page-003.stylog") != blank {
				t.Fatal("the page made since is gone")
			}
		}
		if !strings.Contains(w.everywhere(), since) || w.on(w.a.v).group("Maths/N.ink").Conflict {
			t.Fatal("lost, or a conflict")
		}
	}
}

func TestRollbackOfAClearedNoteChoice(t *testing.T) {
	for keep, want := range map[string]string{vault.KeepDevices: "newer\n", vault.KeepAtrium: "line one\n"} {
		w := rollWorld(t)
		dir := w.a.backup(t)
		newerPlan(w)
		settle(t, w.a, w.devices()...)
		must(0, w.d1.e.Clear(t.Context(), w.id))
		w.rollTo(dir)
		w.syncAll()
		must(0, w.a.v.Choose(keep))
		settle(t, w.a, w.devices()...)
		has(t, tree(t, w.a.v.Root()), "Plan.md", want)
	}
}

func TestChooseNonsense(t *testing.T) {
	w := rollWorld(t)
	if err := w.a.v.Choose("both"); !errors.Is(err, vault.ErrBadGroup) {
		t.Fatal(err)
	}
}

func TestZombieNotesAreToldOf(t *testing.T) {
	w := rolled(t, nil, func(w *world) { trashOrFail(w.t, w.d1.v, w.id) })
	var told []string
	w.a.v.SetObserver(func(k, s string) { told = append(told, k+": "+s) })
	must(0, w.a.v.Choose(vault.KeepAtrium))
	if len(told) != 2 || !strings.HasPrefix(told[0], "zombie: Zombie file: a note") {
		t.Fatalf("%q", told)
	}
}

// Random runs, rolled back part way, with a choice made at the end.
func TestRollbackChoiceRandomised(t *testing.T) {
	seeds := uint64(40)
	if !everyPoint {
		seeds = 8
	}
	for seed := uint64(1); seed <= seeds; seed++ {
		for _, kind := range []restoreKind{thenDevices, thenAtrium} {
			t.Run(fmt.Sprintf("seed_%d_%d", seed, kind), func(t *testing.T) { randomRun(t, seed, 120, kind) })
		}
	}
}
