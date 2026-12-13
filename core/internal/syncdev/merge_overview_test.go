package syncdev

import (
	"strings"
	"testing"

	"styli/core/internal/paths"
	"styli/core/internal/vault"
)

// A path's overview written on one device while the path changes on another. The
// overview is in the path's own file, so this is the Markdown merge again: no
// stop and no line of an overview may be lost.

func overviewOf(order []string, ending string) string {
	p := paths.Path{Title: "Path", Description: "Order matters."}
	for _, id := range order {
		p.Entries = append(p.Entries, paths.Entry{Title: id, Path: id + ".md", ID: id, Comment: "why " + id})
	}
	if ending != "" {
		p.Overview = paths.Overview{Text: ending, Made: "0123456789abcdef"}
	}
	p.Cards = "<!-- styli:cards -->\n- sticky <!-- styli:card=s1 -->\n  note s1"
	return p.String()
}

func overviewText(t *testing.T, v *vault.Vault, id string) string {
	t.Helper()
	p, ok := paths.Parse(text(t, v, id))
	if !ok {
		t.Fatalf("%s: the marker was lost:\n%s", v.Root(), text(t, v, id))
	}
	return p.Overview.Text
}

func TestOverviewAndReorderMergeCleanly(t *testing.T) {
	a := newAtrium(t)
	d1, d2 := a.deviceWith(t, nil), a.deviceWith(t, nil)
	g := must(d1.v.CreateNote("Path.md", []byte(overviewOf([]string{"a", "b", "c"}, ""))))
	d1.sync(t)
	d2.sync(t)
	write(t, d1.v, g.ID, overviewOf([]string{"a", "b", "c"}, "A, then B.\nC ends it."))
	write(t, d2.v, g.ID, overviewOf([]string{"b", "a", "c"}, ""))
	settle(t, a, d1, d2)
	for _, v := range []*vault.Vault{a.v, d1.v, d2.v} {
		if must(v.Get(g.ID)).Conflict || overviewText(t, v, g.ID) != "A, then B.\nC ends it." || entryIDs(t, v, g.ID)[0] != "b" {
			t.Fatalf("%s:\n%s", v.Root(), text(t, v, g.ID))
		}
		everyCardKept(t, g.ID, []string{"s1"}, v)
	}
}

func TestOverviewAndANewStopAreBothKept(t *testing.T) {
	a := newAtrium(t)
	d1, d2 := a.deviceWith(t, nil), a.deviceWith(t, nil)
	g := must(d1.v.CreateNote("Path.md", []byte(overviewOf([]string{"a", "b"}, ""))))
	d1.sync(t)
	d2.sync(t)
	write(t, d1.v, g.ID, overviewOf([]string{"a", "b"}, "A, then B."))
	write(t, d2.v, g.ID, overviewOf([]string{"a", "b", "c"}, ""))
	settle(t, a, d1, d2)
	everyEntryKept(t, g.ID, []string{"a", "b", "c"}, a.v, d1.v, d2.v)
	for _, v := range []*vault.Vault{a.v, d1.v, d2.v} {
		if !strings.Contains(overviewText(t, v, g.ID), "A, then B.") {
			t.Fatalf("%s: the overview was lost:\n%s", v.Root(), text(t, v, g.ID))
		}
	}
}

func TestOverviewWrittenOnTwoDevicesIsFlaggedAndKept(t *testing.T) {
	a := newAtrium(t)
	d1, d2 := a.deviceWith(t, nil), a.deviceWith(t, nil)
	g := must(d1.v.CreateNote("Path.md", []byte(overviewOf([]string{"a", "b"}, "Old wrap."))))
	d1.sync(t)
	d2.sync(t)
	write(t, d1.v, g.ID, overviewOf([]string{"a", "b"}, "First device's wrap."))
	write(t, d2.v, g.ID, overviewOf([]string{"a", "b"}, "Second device's wrap."))
	settle(t, a, d1, d2)
	everyEntryKept(t, g.ID, []string{"a", "b"}, a.v, d1.v, d2.v)
	for _, v := range []*vault.Vault{a.v, d1.v, d2.v} {
		all := text(t, v, g.ID)
		if !must(v.Get(g.ID)).Conflict || !strings.Contains(all, "First device's wrap.") || !strings.Contains(all, "Second device's wrap.") {
			t.Fatalf("%s: flagged %v:\n%s", v.Root(), must(v.Get(g.ID)).Conflict, all)
		}
	}
}

// everyCardKept fails unless each card of want is still in the note's cards block.
func everyCardKept(t *testing.T, id string, want []string, vs ...*vault.Vault) {
	t.Helper()
	for _, v := range vs {
		s := text(t, v, id)
		for _, w := range want {
			if !strings.Contains(s, "<!-- styli:card="+w+" -->") {
				t.Fatalf("%s: card %s was lost:\n%s", v.Root(), w, s)
			}
		}
	}
}
