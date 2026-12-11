package itinerarium

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

const endingPath = `<!-- styli:itinerarium -->
# Cells

1. [Glycolysis](Glycolysis.md) <!-- styli:id=g1 -->
   Where it starts.
1. [Krebs cycle](Krebs%20cycle.md) <!-- styli:id=k2 -->

<!-- styli:ending made=0123456789abcdef skip=k2 size=wide -->
Sugar is split first.
Then the cell makes ATP.

<!-- styli:board -->

- sticky <!-- styli:card=s1 on=g1 at=0,200 -->
  Ask in class.
`

func TestEndingReadsAndWritesBack(t *testing.T) {
	p, ok := Parse(endingPath)
	if !ok {
		t.Fatal("not a path file")
	}
	want := Ending{Text: "Sugar is split first.\nThen the cell makes ATP.", Made: "0123456789abcdef", Skip: []string{"k2"}, Extra: "size=wide"}
	if !reflect.DeepEqual(p.Ending, want) {
		t.Fatalf("ending %+v, want %+v", p.Ending, want)
	}
	if len(p.Entries) != 2 || p.Entries[0].Comment != "Where it starts." || p.Entries[1].Comment != "" {
		t.Fatalf("the ending leaked into a stop: %+v", p.Entries)
	}
	if len(p.Board) != 1 || p.Board[0].Text != "Ask in class." {
		t.Fatalf("board %+v", p.Board)
	}
	if err := p.Check(); err != nil {
		t.Fatal(err)
	}
	if got := p.String(); got != endingPath {
		t.Fatalf("written back:\n%s\nwant:\n%s", got, endingPath)
	}
	if got := p.EndingNotes(); !reflect.DeepEqual(got, []string{"g1"}) {
		t.Fatalf("notes it covers %v", got)
	}
}

func TestNoEndingNoMarker(t *testing.T) {
	p := Path{Title: "P", Entries: []Entry{{Title: "A", Path: "a.md", ID: "a"}}, Ending: Ending{Made: "abc", Text: "  "}}
	if s := p.String(); strings.Contains(s, "styli:ending") {
		t.Fatalf("an empty ending was written:\n%s", s)
	}
	if q, _ := Parse(p.String()); q.Ending.Text != "" {
		t.Fatalf("ending %+v", q.Ending)
	}
}

// A stop added below the ending (by a merge) is still a stop, and its
// commentary stays its own.
func TestAStopUnderTheEndingStaysAStop(t *testing.T) {
	src := "<!-- styli:itinerarium -->\n# P\n\n1. [A](a.md) <!-- styli:id=a -->\n\n<!-- styli:ending made=ab -->\nWrap.\n1. [B](b.md) <!-- styli:id=b -->\n   Why B.\n"
	p, _ := Parse(src)
	if len(p.Entries) != 2 || p.Entries[1].ID != "b" || p.Entries[1].Comment != "Why B." || p.Ending.Text != "Wrap." {
		t.Fatalf("%+v / %+v", p.Entries, p.Ending)
	}
	// Written again, the ending moves after every stop.
	q, _ := Parse(p.String())
	if !reflect.DeepEqual(q, p) {
		t.Fatalf("round trip:\n%+v\n%+v", q, p)
	}
}

// Two endings met in a merge: no line of either is lost, and the first's settings stand.
func TestTwoEndingsKeepEveryLine(t *testing.T) {
	src := "<!-- styli:itinerarium -->\n# P\n\n1. [A](a.md) <!-- styli:id=a -->\n\n<!-- styli:ending made=aa -->\nOne.\n<!-- styli:ending made=bb -->\nTwo.\n"
	p, _ := Parse(src)
	if p.Ending.Text != "One.\nTwo." || p.Ending.Made != "aa" {
		t.Fatalf("%+v", p.Ending)
	}
}

func TestCheckRefusesEndingsThatWouldNotReadBack(t *testing.T) {
	base := Path{Title: "P", Entries: []Entry{{Title: "A", Path: "a.md", ID: "a"}}}
	bad := []Ending{
		{Text: "1. [B](b.md)"},
		{Text: "fine\n<!-- styli:board -->"},
		{Text: "<!-- styli:ending -->"},
		{Text: "x", Made: "not a tag!"},
		{Text: "x", Skip: []string{"a b"}},
		{Text: "x", Extra: "made=1"},
	}
	for _, e := range bad {
		p := base
		p.Ending = e
		if err := p.Check(); !errors.Is(err, ErrInvalid) {
			t.Errorf("%+v: err %v", e, err)
		}
	}
	// A commentary or description line that reads as the ending's marker is refused too.
	p := base
	p.Entries = []Entry{{Title: "A", Path: "a.md", Comment: "<!-- styli:ending -->"}}
	if err := p.Check(); !errors.Is(err, ErrInvalid) {
		t.Errorf("comment: err %v", err)
	}
	p = base
	p.Description = "<!-- styli:ending made=1 -->"
	if err := p.Check(); !errors.Is(err, ErrInvalid) {
		t.Errorf("description: err %v", err)
	}
	p = base
	p.Ending = Ending{Text: "Plain words, a - dash, and # a hash.", Made: "abc", Skip: []string{"x.1"}}
	if err := p.Check(); err != nil {
		t.Errorf("a good ending: %v", err)
	}
}
