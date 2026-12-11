package syncdev

import (
	"strings"
	"testing"

	"styli/core/internal/itinerarium"
	"styli/core/internal/vault"
)

// A path's ending written on one device while the path changes on another. The
// ending is in the path's own file, so this is the Markdown merge again: no
// stop and no line of an ending may be lost.

func endingOf(order []string, ending string) string {
	p := itinerarium.Path{Title: "Path", Description: "Order matters."}
	for _, id := range order {
		p.Entries = append(p.Entries, itinerarium.Entry{Title: id, Path: id + ".md", ID: id, Comment: "why " + id})
	}
	if ending != "" {
		p.Ending = itinerarium.Ending{Text: ending, Made: "0123456789abcdef"}
	}
	p.Board = []itinerarium.Card{{ID: "s1", Kind: itinerarium.Sticky, On: "a", Text: "note s1"}}
	return p.String()
}

func endingText(t *testing.T, v *vault.Vault, id string) string {
	t.Helper()
	p, ok := itinerarium.Parse(text(t, v, id))
	if !ok {
		t.Fatalf("%s: the marker was lost:\n%s", v.Root(), text(t, v, id))
	}
	return p.Ending.Text
}

func TestEndingAndReorderMergeCleanly(t *testing.T) {
	a := newAtrium(t)
	d1, d2 := a.deviceWith(t, nil), a.deviceWith(t, nil)
	g := must(d1.v.CreateNote("Path.md", []byte(endingOf([]string{"a", "b", "c"}, ""))))
	d1.sync(t)
	d2.sync(t)
	write(t, d1.v, g.ID, endingOf([]string{"a", "b", "c"}, "A, then B.\nC ends it."))
	write(t, d2.v, g.ID, endingOf([]string{"b", "a", "c"}, ""))
	settle(t, a, d1, d2)
	for _, v := range []*vault.Vault{a.v, d1.v, d2.v} {
		if must(v.Get(g.ID)).Conflict || endingText(t, v, g.ID) != "A, then B.\nC ends it." || entryIDs(t, v, g.ID)[0] != "b" {
			t.Fatalf("%s:\n%s", v.Root(), text(t, v, g.ID))
		}
		everyCardKept(t, g.ID, []string{"s1"}, v)
	}
}

func TestEndingAndANewStopAreBothKept(t *testing.T) {
	a := newAtrium(t)
	d1, d2 := a.deviceWith(t, nil), a.deviceWith(t, nil)
	g := must(d1.v.CreateNote("Path.md", []byte(endingOf([]string{"a", "b"}, ""))))
	d1.sync(t)
	d2.sync(t)
	write(t, d1.v, g.ID, endingOf([]string{"a", "b"}, "A, then B."))
	write(t, d2.v, g.ID, endingOf([]string{"a", "b", "c"}, ""))
	settle(t, a, d1, d2)
	everyEntryKept(t, g.ID, []string{"a", "b", "c"}, a.v, d1.v, d2.v)
	for _, v := range []*vault.Vault{a.v, d1.v, d2.v} {
		if !strings.Contains(endingText(t, v, g.ID), "A, then B.") {
			t.Fatalf("%s: the ending was lost:\n%s", v.Root(), text(t, v, g.ID))
		}
	}
}

func TestEndingWrittenOnTwoDevicesIsFlaggedAndKept(t *testing.T) {
	a := newAtrium(t)
	d1, d2 := a.deviceWith(t, nil), a.deviceWith(t, nil)
	g := must(d1.v.CreateNote("Path.md", []byte(endingOf([]string{"a", "b"}, "Old wrap."))))
	d1.sync(t)
	d2.sync(t)
	write(t, d1.v, g.ID, endingOf([]string{"a", "b"}, "First device's wrap."))
	write(t, d2.v, g.ID, endingOf([]string{"a", "b"}, "Second device's wrap."))
	settle(t, a, d1, d2)
	everyEntryKept(t, g.ID, []string{"a", "b"}, a.v, d1.v, d2.v)
	for _, v := range []*vault.Vault{a.v, d1.v, d2.v} {
		all := text(t, v, g.ID)
		if !must(v.Get(g.ID)).Conflict || !strings.Contains(all, "First device's wrap.") || !strings.Contains(all, "Second device's wrap.") {
			t.Fatalf("%s: flagged %v:\n%s", v.Root(), must(v.Get(g.ID)).Conflict, all)
		}
	}
}
