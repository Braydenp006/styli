package itinerarium

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

const pieceBoard = `<!-- styli:itinerarium -->
# Cells

1. [Cell respiration](Cell%20respiration.md) <!-- styli:id=e3 -->

<!-- styli:board -->

- piece <!-- styli:card=pc1 on=e3 at=20,40 -->
  - [Cell respiration](Cell%20respiration.md) <!-- styli:id=e3 part=heading:Krebs%20cycle -->

- piece <!-- styli:card=pc2 at=300,40 -->
  - [Lab](Lab.ink) <!-- styli:id=n9 part=page:0002.ink area=0.1,0.2,0.5,0.3 -->

- overview <!-- styli:card=ov1 at=600,40 made=0123456789abcdef size=wide -->
  Cells turn sugar into ATP.
  The Krebs cycle is the middle step.
  - [Cell respiration](Cell%20respiration.md) <!-- styli:id=e3 -->
  - [Lab](Lab.ink) <!-- styli:id=n9 -->
`

func TestPiecesAndOverviewsReadAndWriteBack(t *testing.T) {
	p, ok := Parse(pieceBoard)
	if !ok {
		t.Fatal("not a path file")
	}
	want := []Card{
		{ID: "pc1", Kind: Piece, On: "e3", X: 20, Y: 40, Notes: []Entry{{Title: "Cell respiration", Path: "Cell respiration.md", ID: "e3", Part: "heading:Krebs cycle"}}},
		{ID: "pc2", Kind: Piece, X: 300, Y: 40, Notes: []Entry{{Title: "Lab", Path: "Lab.ink", ID: "n9", Part: "page:0002.ink", Area: "0.1,0.2,0.5,0.3"}}},
		{ID: "ov1", Kind: Overview, X: 600, Y: 40, Made: "0123456789abcdef", Extra: "size=wide",
			Text:  "Cells turn sugar into ATP.\nThe Krebs cycle is the middle step.",
			Notes: []Entry{{Title: "Cell respiration", Path: "Cell respiration.md", ID: "e3"}, {Title: "Lab", Path: "Lab.ink", ID: "n9"}}},
	}
	if !reflect.DeepEqual(p.Board, want) {
		t.Fatalf("board\n got %#v\nwant %#v", p.Board, want)
	}
	if err := p.Check(); err != nil {
		t.Fatal(err)
	}
	if got := p.String(); got != pieceBoard {
		t.Fatalf("written back differently:\n%s", got)
	}
}

func TestCheckRefusesBadPiecesAndOverviews(t *testing.T) {
	bad := map[string]func(p *Path){
		"area off the page":  func(p *Path) { p.Board[1].Notes[0].Area = "0.8,0,0.5,0.5" },
		"area with no size":  func(p *Path) { p.Board[1].Notes[0].Area = "0,0,0,0.5" },
		"area not numbers":   func(p *Path) { p.Board[1].Notes[0].Area = "a,b,c,d" },
		"area of three":      func(p *Path) { p.Board[1].Notes[0].Area = "0,0,1" },
		"part with a break":  func(p *Path) { p.Board[0].Notes[0].Part = "heading:a\nb" },
		"part with no id":    func(p *Path) { p.Board[0].Notes[0].ID = "" },
		"made with a space":  func(p *Path) { p.Board[2].Made = "ab cd" },
		"extra not an attr":  func(p *Path) { p.Board[2].Extra = "wide" },
		"extra hides a card": func(p *Path) { p.Board[2].Extra = "card=zz" },
	}
	for name, spoil := range bad {
		p, _ := Parse(pieceBoard)
		spoil(&p)
		if err := p.Check(); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

const sample = "# Cells\nIntro.\n\n## Krebs cycle\nCitrate first.\n```\n# not a heading\n```\n### Steps\nEight of them.\n## Electron chain\nLast.\n"

func TestHeadingsSkipCode(t *testing.T) {
	got := Headings(sample)
	want := []Heading{{1, "Cells"}, {2, "Krebs cycle"}, {3, "Steps"}, {2, "Electron chain"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v", got)
	}
}

func TestSectionRunsToTheNextHeadingAsHigh(t *testing.T) {
	got, ok := Section(sample, "  krebs CYCLE ")
	want := "## Krebs cycle\nCitrate first.\n```\n# not a heading\n```\n### Steps\nEight of them.\n"
	if !ok || got != want {
		t.Fatalf("got %q, %v", got, ok)
	}
	if got, _ := Section(sample, "Electron chain"); !strings.HasSuffix(got, "Last.\n") {
		t.Fatalf("last section %q", got)
	}
	if _, ok := Section(sample, "Glycolysis"); ok {
		t.Fatal("found a heading that is not there")
	}
}
