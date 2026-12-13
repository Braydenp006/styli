package paths

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

const overviewPath = `<!-- styli:path -->
# Cells

1. [Glycolysis](Glycolysis.md) <!-- styli:id=g1 -->
   Where it starts.
1. [Krebs cycle](Krebs%20cycle.md) <!-- styli:id=k2 -->

<!-- styli:overview made=0123456789abcdef skip=k2 size=wide -->
Sugar is split first.
Then the cell makes ATP.

<!-- styli:cards -->
- sticky <!-- styli:card=s1 -->
  Ask in class.
`

func TestEndingReadsAndWritesBack(t *testing.T) {
	p, ok := Parse(overviewPath)
	if !ok {
		t.Fatal("not a path file")
	}
	want := Overview{Text: "Sugar is split first.\nThen the cell makes ATP.", Made: "0123456789abcdef", Skip: []string{"k2"}, Extra: "size=wide"}
	if !reflect.DeepEqual(p.Overview, want) {
		t.Fatalf("overview %+v, want %+v", p.Overview, want)
	}
	if len(p.Entries) != 2 || p.Entries[0].Comment != "Where it starts." || p.Entries[1].Comment != "" {
		t.Fatalf("the overview leaked into a stop: %+v", p.Entries)
	}
	if !strings.HasPrefix(p.Cards, "<!-- styli:cards -->\n- sticky") || !strings.HasSuffix(p.Cards, "Ask in class.") {
		t.Fatalf("cards %q", p.Cards)
	}
	if err := p.Check(); err != nil {
		t.Fatal(err)
	}
	if got := p.String(); got != overviewPath {
		t.Fatalf("written back:\n%s\nwant:\n%s", got, overviewPath)
	}
	if got := p.OverviewNotes(); !reflect.DeepEqual(got, []string{"g1"}) {
		t.Fatalf("notes it covers %v", got)
	}
}

func TestNoEndingNoMarker(t *testing.T) {
	p := Path{Title: "P", Entries: []Entry{{Title: "A", Path: "a.md", ID: "a"}}, Overview: Overview{Made: "abc", Text: "  "}}
	if s := p.String(); strings.Contains(s, "styli:overview") {
		t.Fatalf("an empty overview was written:\n%s", s)
	}
	if q, _ := Parse(p.String()); q.Overview.Text != "" {
		t.Fatalf("overview %+v", q.Overview)
	}
}

// A stop added below the overview (by a merge) is still a stop, and its
// commentary stays its own.
func TestAStopUnderTheEndingStaysAStop(t *testing.T) {
	src := "<!-- styli:path -->\n# P\n\n1. [A](a.md) <!-- styli:id=a -->\n\n<!-- styli:overview made=ab -->\nWrap.\n1. [B](b.md) <!-- styli:id=b -->\n   Why B.\n"
	p, _ := Parse(src)
	if len(p.Entries) != 2 || p.Entries[1].ID != "b" || p.Entries[1].Comment != "Why B." || p.Overview.Text != "Wrap." {
		t.Fatalf("%+v / %+v", p.Entries, p.Overview)
	}
	// Written again, the overview moves after every stop.
	q, _ := Parse(p.String())
	if !reflect.DeepEqual(q, p) {
		t.Fatalf("round trip:\n%+v\n%+v", q, p)
	}
}

// Two overviews met in a merge: no line of either is lost, and the first's settings stand.
func TestTwoOverviewsKeepEveryLine(t *testing.T) {
	src := "<!-- styli:path -->\n# P\n\n1. [A](a.md) <!-- styli:id=a -->\n\n<!-- styli:overview made=aa -->\nOne.\n<!-- styli:overview made=bb -->\nTwo.\n"
	p, _ := Parse(src)
	if p.Overview.Text != "One.\nTwo." || p.Overview.Made != "aa" {
		t.Fatalf("%+v", p.Overview)
	}
}

func TestCheckRefusesOverviewsThatWouldNotReadBack(t *testing.T) {
	base := Path{Title: "P", Entries: []Entry{{Title: "A", Path: "a.md", ID: "a"}}}
	bad := []Overview{
		{Text: "1. [B](b.md)"},
		{Text: "fine\n<!-- styli:cards -->"},
		{Text: "<!-- styli:overview -->"},
		{Text: "x", Made: "not a tag!"},
		{Text: "x", Skip: []string{"a b"}},
		{Text: "x", Extra: "made=1"},
	}
	for _, e := range bad {
		p := base
		p.Overview = e
		if err := p.Check(); !errors.Is(err, ErrInvalid) {
			t.Errorf("%+v: err %v", e, err)
		}
	}
	// A commentary or description line that reads as the overview's marker is refused too.
	p := base
	p.Entries = []Entry{{Title: "A", Path: "a.md", Comment: "<!-- styli:overview -->"}}
	if err := p.Check(); !errors.Is(err, ErrInvalid) {
		t.Errorf("comment: err %v", err)
	}
	p = base
	p.Description = "<!-- styli:overview made=1 -->"
	if err := p.Check(); !errors.Is(err, ErrInvalid) {
		t.Errorf("description: err %v", err)
	}
	p = base
	p.Overview = Overview{Text: "Plain words, a - dash, and # a hash.", Made: "abc", Skip: []string{"x.1"}}
	if err := p.Check(); err != nil {
		t.Errorf("a good overview: %v", err)
	}
}
