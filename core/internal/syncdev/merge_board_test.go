package syncdev

import (
	"strings"
	"testing"

	"styli/core/internal/itinerarium"
	"styli/core/internal/vault"
)

// Two devices arranging the same path's board while apart. The board is in the
// path's own file, so this is the Markdown merge again: what must hold is that
// no card and no stop is ever lost.

type place struct{ x, y int }

// boardOf is a path with stops a, b and c and one sticky card per name in
// cards, each tied to a stop and placed where at says (0,0 when not given).
func boardOf(order []string, cards []string, at map[string]place) string {
	p := itinerarium.Path{Title: "Path", Description: "Order matters."}
	for _, id := range order {
		p.Entries = append(p.Entries, itinerarium.Entry{Title: id, Path: id + ".md", ID: id, Comment: "why " + id})
	}
	for _, c := range cards {
		pl := at[c]
		p.Board = append(p.Board, itinerarium.Card{ID: c, Kind: itinerarium.Sticky, On: "a", X: pl.x, Y: pl.y, Text: "note " + c})
	}
	return p.String()
}

// cardsOf parses v's copy and returns where each card is. A card's text must
// still hold its line; a clash may add marker lines around it, and may leave
// one copy of a card with only marker lines, as long as another copy kept it.
func cardsOf(t *testing.T, v *vault.Vault, id string) map[string][]place {
	t.Helper()
	p, ok := itinerarium.Parse(text(t, v, id))
	if !ok {
		t.Fatalf("%s: the marker was lost:\n%s", v.Root(), text(t, v, id))
	}
	out, kept := map[string][]place{}, map[string]bool{}
	for _, c := range p.Board {
		out[c.ID] = append(out[c.ID], place{c.X, c.Y})
		kept[c.ID] = kept[c.ID] || strings.Contains(c.Text, "note "+c.ID)
	}
	for c := range out {
		if !kept[c] {
			t.Fatalf("%s: card %s lost its text:\n%s", v.Root(), c, text(t, v, id))
		}
	}
	if !must(v.Get(id)).Conflict {
		for _, c := range p.Board {
			if c.Text != "note "+c.ID {
				t.Fatalf("%s: card %s text %q in a clean merge", v.Root(), c.ID, c.Text)
			}
		}
	}
	return out
}

func everyCardKept(t *testing.T, id string, want []string, vs ...*vault.Vault) {
	t.Helper()
	for _, v := range vs {
		got := cardsOf(t, v, id)
		for _, w := range want {
			if len(got[w]) == 0 {
				t.Fatalf("%s: card %s was lost:\n%s", v.Root(), w, text(t, v, id))
			}
		}
	}
}

func TestBoardMovesOfDifferentCardsMergeCleanly(t *testing.T) {
	a := newAtrium(t)
	d1, d2 := a.deviceWith(t, nil), a.deviceWith(t, nil)
	stops, cards := []string{"a", "b", "c"}, []string{"s1", "s2", "s3"}
	g := must(d1.v.CreateNote("Path.md", []byte(boardOf(stops, cards, nil))))
	d1.sync(t)
	d2.sync(t)
	write(t, d1.v, g.ID, boardOf(stops, cards, map[string]place{"s1": {10, 20}}))
	write(t, d2.v, g.ID, boardOf(stops, cards, map[string]place{"s2": {-30, 40}}))
	settle(t, a, d1, d2)
	for _, v := range []*vault.Vault{a.v, d1.v, d2.v} {
		got := cardsOf(t, v, g.ID)
		if must(v.Get(g.ID)).Conflict || got["s1"][0] != (place{10, 20}) || got["s2"][0] != (place{-30, 40}) || got["s3"][0] != (place{}) {
			t.Fatalf("%s: %v (flagged %v)\n%s", v.Root(), got, must(v.Get(g.ID)).Conflict, text(t, v, g.ID))
		}
	}
}

func TestBoardMoveAndStopReorderMergeCleanly(t *testing.T) {
	a := newAtrium(t)
	d1, d2 := a.deviceWith(t, nil), a.deviceWith(t, nil)
	cards := []string{"s1", "s2"}
	g := must(d1.v.CreateNote("Path.md", []byte(boardOf([]string{"a", "b", "c"}, cards, nil))))
	d1.sync(t)
	d2.sync(t)
	write(t, d1.v, g.ID, boardOf([]string{"b", "a", "c"}, cards, nil))
	write(t, d2.v, g.ID, boardOf([]string{"a", "b", "c"}, cards, map[string]place{"s2": {5, 5}}))
	settle(t, a, d1, d2)
	for _, v := range []*vault.Vault{a.v, d1.v, d2.v} {
		if must(v.Get(g.ID)).Conflict || cardsOf(t, v, g.ID)["s2"][0] != (place{5, 5}) || entryIDs(t, v, g.ID)[0] != "b" {
			t.Fatalf("%s:\n%s", v.Root(), text(t, v, g.ID))
		}
	}
}

func TestBoardCardsAddedOnTwoDevicesAreAllKept(t *testing.T) {
	a := newAtrium(t)
	d1, d2 := a.deviceWith(t, nil), a.deviceWith(t, nil)
	stops := []string{"a", "b"}
	g := must(d1.v.CreateNote("Path.md", []byte(boardOf(stops, []string{"s1"}, nil))))
	d1.sync(t)
	d2.sync(t)
	write(t, d1.v, g.ID, boardOf(stops, []string{"s1", "n1"}, nil))
	write(t, d2.v, g.ID, boardOf(stops, []string{"s1", "n2"}, nil))
	settle(t, a, d1, d2)
	everyCardKept(t, g.ID, []string{"s1", "n1", "n2"}, a.v, d1.v, d2.v)
	everyEntryKept(t, g.ID, stops, a.v, d1.v, d2.v)
}

func TestBoardSameCardMovedTwiceIsFlaggedAndKept(t *testing.T) {
	a := newAtrium(t)
	d1, d2 := a.deviceWith(t, nil), a.deviceWith(t, nil)
	stops, cards := []string{"a", "b"}, []string{"s1", "s2"}
	g := must(d1.v.CreateNote("Path.md", []byte(boardOf(stops, cards, nil))))
	d1.sync(t)
	d2.sync(t)
	write(t, d1.v, g.ID, boardOf(stops, cards, map[string]place{"s1": {1, 1}}))
	write(t, d2.v, g.ID, boardOf(stops, cards, map[string]place{"s1": {2, 2}}))
	settle(t, a, d1, d2)
	everyCardKept(t, g.ID, cards, a.v, d1.v, d2.v)
	for _, v := range []*vault.Vault{a.v, d1.v, d2.v} {
		if !must(v.Get(g.ID)).Conflict {
			t.Fatalf("%s: a clash on one card was not flagged:\n%s", v.Root(), text(t, v, g.ID))
		}
	}
}

// A piece added on one device and an overview on another, while apart: both are kept, with what makes them work (the
// piece's part and the overview's tag), whether or not the merge was clean.
func TestPieceAndOverviewAddedOnTwoDevicesAreKept(t *testing.T) {
	a := newAtrium(t)
	d1, d2 := a.deviceWith(t, nil), a.deviceWith(t, nil)
	base := itinerarium.Path{Title: "Path", Entries: []itinerarium.Entry{{Title: "a", Path: "a.md", ID: "a"}}}
	g := must(d1.v.CreateNote("Path.md", []byte(base.String())))
	d1.sync(t)
	d2.sync(t)
	withPiece, withOverview := base, base
	withPiece.Board = []itinerarium.Card{{ID: "p1", Kind: itinerarium.Piece, On: "a", Y: 300,
		Notes: []itinerarium.Entry{{Title: "a", Path: "a.md", ID: "a", Part: "heading:Krebs cycle"}}}}
	withOverview.Board = []itinerarium.Card{{ID: "o1", Kind: itinerarium.Overview, X: 400, Made: "0123456789abcdef",
		Text: "A says one thing.", Notes: []itinerarium.Entry{{Title: "a", Path: "a.md", ID: "a"}}}}
	write(t, d1.v, g.ID, withPiece.String())
	write(t, d2.v, g.ID, withOverview.String())
	settle(t, a, d1, d2)
	for _, v := range []*vault.Vault{a.v, d1.v, d2.v} {
		p, ok := itinerarium.Parse(text(t, v, g.ID))
		if !ok {
			t.Fatalf("%s: marker lost:\n%s", v.Root(), text(t, v, g.ID))
		}
		var piece, overview bool
		for _, c := range p.Board {
			piece = piece || (c.ID == "p1" && len(c.Notes) == 1 && c.Notes[0].Part == "heading:Krebs cycle")
			overview = overview || (c.ID == "o1" && c.Made == "0123456789abcdef" && strings.Contains(c.Text, "A says one thing."))
		}
		if !piece || !overview {
			t.Fatalf("%s: piece %v, overview %v:\n%s", v.Root(), piece, overview, text(t, v, g.ID))
		}
	}
}
