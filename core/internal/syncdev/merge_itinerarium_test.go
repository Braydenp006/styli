package syncdev

import (
	"slices"
	"strings"
	"testing"

	"styli/core/internal/itinerarium"
	"styli/core/internal/vault"
)

// Two devices editing the same Itinerarium while apart. A path is an ordinary
// note, so this is the Markdown merge; what must hold is that no entry is ever
// lost: every ID with its comment survives on every device.

func itinOf(ids ...string) string {
	p := itinerarium.Path{Title: "Path", Description: "Order matters."}
	for _, id := range ids {
		p.Entries = append(p.Entries, itinerarium.Entry{Title: id, Path: id + ".md", ID: id, Comment: "why " + id})
	}
	return p.String()
}

// entryIDs parses v's copy and returns its entries' IDs in order, checking
// each one kept its comment line. A clash's marker lines are folded into
// comments by the parser, so only the first comment line is checked.
func entryIDs(t *testing.T, v *vault.Vault, id string) []string {
	t.Helper()
	p, ok := itinerarium.Parse(text(t, v, id))
	if !ok {
		t.Fatalf("%s: the marker was lost:\n%s", v.Root(), text(t, v, id))
	}
	var out []string
	for _, e := range p.Entries {
		if c, _, _ := strings.Cut(e.Comment, "\n"); c != "why "+e.ID {
			t.Fatalf("%s: entry %s lost its comment: %q", v.Root(), e.ID, e.Comment)
		}
		out = append(out, e.ID)
	}
	return out
}

// everyEntryKept checks every device holds each of want at least once, and
// exactly once unless the merge was flagged for someone to sort out.
func everyEntryKept(t *testing.T, id string, want []string, vs ...*vault.Vault) {
	t.Helper()
	for _, v := range vs {
		got := entryIDs(t, v, id)
		flagged := must(v.Get(id)).Conflict
		for _, w := range want {
			n := 0
			for _, g := range got {
				if g == w {
					n++
				}
			}
			if n == 0 || (n > 1 && !flagged) {
				t.Fatalf("%s: entry %s appears %d times (flagged %v): %v", v.Root(), w, n, flagged, got)
			}
		}
	}
}

func TestItinerariumReordersInDifferentPlacesMergeCleanly(t *testing.T) {
	a := newAtrium(t)
	d1, d2 := a.deviceWith(t, nil), a.deviceWith(t, nil)
	g := must(d1.v.CreateNote("Path.md", []byte(itinOf("a", "b", "c", "d", "e", "f"))))
	d1.sync(t)
	d2.sync(t)
	write(t, d1.v, g.ID, itinOf("b", "a", "c", "d", "e", "f"))
	write(t, d2.v, g.ID, itinOf("a", "b", "c", "d", "f", "e"))
	settle(t, a, d1, d2)
	want := []string{"b", "a", "c", "d", "f", "e"}
	for _, v := range []*vault.Vault{a.v, d1.v, d2.v} {
		if got := entryIDs(t, v, g.ID); !slices.Equal(got, want) || must(v.Get(g.ID)).Conflict {
			t.Fatalf("%s: %v (flagged %v), want %v clean", v.Root(), got, must(v.Get(g.ID)).Conflict, want)
		}
	}
}

func TestItinerariumOverlappingReordersKeepEveryEntry(t *testing.T) {
	a := newAtrium(t)
	d1, d2 := a.deviceWith(t, nil), a.deviceWith(t, nil)
	g := must(d1.v.CreateNote("Path.md", []byte(itinOf("a", "b", "c", "d"))))
	d1.sync(t)
	d2.sync(t)
	write(t, d1.v, g.ID, itinOf("d", "a", "b", "c")) // last to first
	write(t, d2.v, g.ID, itinOf("b", "c", "d", "a")) // first to last
	settle(t, a, d1, d2)
	everyEntryKept(t, g.ID, []string{"a", "b", "c", "d"}, a.v, d1.v, d2.v)
}

func TestItinerariumReorderAndAddKeepEveryEntry(t *testing.T) {
	a := newAtrium(t)
	d1, d2 := a.deviceWith(t, nil), a.deviceWith(t, nil)
	g := must(d1.v.CreateNote("Path.md", []byte(itinOf("a", "b", "c"))))
	d1.sync(t)
	d2.sync(t)
	write(t, d1.v, g.ID, itinOf("c", "a", "b"))
	write(t, d2.v, g.ID, itinOf("a", "b", "c", "n"))
	settle(t, a, d1, d2)
	everyEntryKept(t, g.ID, []string{"a", "b", "c", "n"}, a.v, d1.v, d2.v)
}
