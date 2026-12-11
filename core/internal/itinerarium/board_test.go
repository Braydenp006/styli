package itinerarium

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

const withBoard = `<!-- styli:itinerarium -->
# How cells get energy

From sunlight to ATP.

1. [Energy](../Physics/Energy.md) <!-- styli:id=e1 -->
   Start with the rule.
1. [Cell respiration](../Biology/Cell%20respiration.ink) <!-- styli:id=e3 -->
   Cells burn that sugar back into usable energy.

<!-- styli:board -->

- sticky <!-- styli:card=k3f9 on=e3 at=12,-165 -->
  Ask about NADH in Thursday's class.
  Bring the diagram.

- todo <!-- styli:card=x81c on=e3 at=14,319 -->
  - [x] Read chapter 9
  - [ ] Redraw the Krebs cycle from memory

- group <!-- styli:card=p2aa at=900,492 -->
  Where the heat goes
  - [Heat engines](../Physics/Heat%20engines.md) <!-- styli:id=h1 -->
  - [Free energy](../Physics/Free%20energy.md)
`

func boardPath() Path {
	return Path{
		Title:       "How cells get energy",
		Description: "From sunlight to ATP.",
		Entries: []Entry{
			{Title: "Energy", Path: "../Physics/Energy.md", ID: "e1", Comment: "Start with the rule."},
			{Title: "Cell respiration", Path: "../Biology/Cell respiration.ink", ID: "e3", Comment: "Cells burn that sugar back into usable energy."},
		},
		Board: []Card{
			{ID: "k3f9", Kind: Sticky, On: "e3", X: 12, Y: -165, Text: "Ask about NADH in Thursday's class.\nBring the diagram."},
			{ID: "x81c", Kind: Todo, On: "e3", X: 14, Y: 319, Items: []Item{{true, "Read chapter 9"}, {false, "Redraw the Krebs cycle from memory"}}},
			{ID: "p2aa", Kind: Group, X: 900, Y: 492, Text: "Where the heat goes", Notes: []Entry{
				{Title: "Heat engines", Path: "../Physics/Heat engines.md", ID: "h1"},
				{Title: "Free energy", Path: "../Physics/Free energy.md"},
			}},
		},
	}
}

func TestParseBoard(t *testing.T) {
	got, ok := Parse(withBoard)
	if !ok {
		t.Fatal("not read as a path")
	}
	if want := boardPath(); !reflect.DeepEqual(got, want) {
		t.Fatalf("got\n%#v\nwant\n%#v", got, want)
	}
}

// The board never leaks into the last stop's commentary, and the stops never
// pick up a card.
func TestBoardKeepsOutOfTheLastComment(t *testing.T) {
	p, _ := Parse(withBoard)
	if c := p.Entries[1].Comment; c != "Cells burn that sugar back into usable energy." {
		t.Fatalf("last comment: %q", c)
	}
	if len(p.Entries) != 2 {
		t.Fatalf("%d entries", len(p.Entries))
	}
}

func TestBoardWritesAsReadAndReadsBack(t *testing.T) {
	p := boardPath()
	if err := p.Check(); err != nil {
		t.Fatal(err)
	}
	if s := p.String(); s != withBoard {
		t.Fatalf("written:\n%s\nwant:\n%s", s, withBoard)
	}
	back, _ := Parse(p.String())
	if !reflect.DeepEqual(back, p) {
		t.Fatalf("read back:\n%#v", back)
	}
}

// A path with no board is written exactly as before the board existed.
func TestNoBoardNoMarker(t *testing.T) {
	p := boardPath()
	p.Board = nil
	if strings.Contains(p.String(), "styli:board") {
		t.Fatalf("marker written for an empty board:\n%s", p.String())
	}
	old, _ := Parse(example)
	if old.String() != example {
		t.Fatalf("an older path changed:\n%s", old.String())
	}
}

// A card of a kind this version doesn't know, and lines above the first card,
// are kept whole, so a later version's board survives an edit made here.
func TestUnknownCardsAndLinesAreKept(t *testing.T) {
	src := `<!-- styli:itinerarium -->
# P

1. [A](A.md) <!-- styli:id=a -->

<!-- styli:board -->

Arranged on the tablet.

- piece <!-- styli:card=t1 on=a at=0,200 future=yes -->
  The table from A
  - [A](A.md) <!-- styli:id=a -->
  - [ ] check the numbers
`
	p, ok := Parse(src)
	if !ok {
		t.Fatal("not read")
	}
	if p.BoardLead != "Arranged on the tablet." {
		t.Fatalf("lead %q", p.BoardLead)
	}
	c := p.Board[0]
	if c.Kind != "piece" || c.Text != "The table from A" || len(c.Notes) != 1 || len(c.Items) != 1 {
		t.Fatalf("card %#v", c)
	}
	again, _ := Parse(p.String())
	if !reflect.DeepEqual(again, p) {
		t.Fatalf("not kept:\n%s", p.String())
	}
}

func TestCheckRefusesCardsThatWouldNotReadBack(t *testing.T) {
	bad := map[string]func(p *Path){
		"same name twice":      func(p *Path) { p.Board[1].ID = p.Board[0].ID },
		"name with a space":    func(p *Path) { p.Board[0].ID = "a b" },
		"no name":              func(p *Path) { p.Board[0].ID = "" },
		"kind in capitals":     func(p *Path) { p.Board[0].Kind = "Sticky" },
		"stop with a space":    func(p *Path) { p.Board[0].On = "e 3" },
		"too far out":          func(p *Path) { p.Board[0].X = MaxPlace + 1 },
		"text reads as item":   func(p *Path) { p.Board[0].Text = "fine\n- [ ] not fine" },
		"text reads as card":   func(p *Path) { p.Board[0].Text = "- sticky <!-- styli:card=zz -->" },
		"text is the marker":   func(p *Path) { p.Board[0].Text = "<!-- styli:board -->" },
		"empty item":           func(p *Path) { p.Board[1].Items[0].Text = "  " },
		"item with a break":    func(p *Path) { p.Board[1].Items[0].Text = "a\nb" },
		"link with a break":    func(p *Path) { p.Board[2].Notes[0].Path = "a\nb.md" },
		"title with ]":         func(p *Path) { p.Board[2].Notes[0].Title = "a]" },
		"comment is the board": func(p *Path) { p.Entries[0].Comment = "<!-- styli:board -->" },
		"description is board": func(p *Path) { p.Description = "<!-- styli:board -->" },
	}
	for name, spoil := range bad {
		p := boardPath()
		spoil(&p)
		if err := p.Check(); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// The notes on a group card are found by ID and their links fixed, like stops.
func TestResolveFixesCardNotes(t *testing.T) {
	p := boardPath()
	l := Lookup{
		PathOf: func(id string) (string, bool) {
			switch id {
			case "h1":
				return "Physics/Thermo/Heat engines.md", true
			case "f1":
				return "Physics/Free energy.md", true
			}
			return "", false
		},
		IDOf: func(p string) (string, bool) {
			if p == "Physics/Free energy.md" {
				return "f1", true
			}
			return "", false
		},
	}
	p.Resolve("Itineraria", l)
	notes := p.Board[2].Notes
	if notes[0].Path != "../Physics/Thermo/Heat engines.md" || notes[1].ID != "f1" {
		t.Fatalf("notes %#v", notes)
	}
	st := p.BoardStatus("Itineraria", l)
	if st[2][0] != Found || st[2][1] != Found || len(st[0]) != 0 {
		t.Fatalf("statuses %v", st)
	}
}
