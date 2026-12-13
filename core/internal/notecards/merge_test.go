package notecards

import (
	"strings"
	"testing"
)

func block(cards ...Card) []byte { return []byte(Write(cards, "") + "\n") }

var (
	s1 = Card{ID: "s1", Kind: Sticky, Text: "Ask Dana"}
	t1 = Card{ID: "t1", Kind: Todo, Text: "Friday", Items: []Item{{false, "Read 4"}}}
	n1 = Card{ID: "n1", Kind: Sticky, Text: "New here"}
	n2 = Card{ID: "n2", Kind: Sticky, Text: "New there"}
)

func ids(t *testing.T, b []byte) string {
	t.Helper()
	cards, _ := Parse(string(b))
	var out []string
	for _, c := range cards {
		out = append(out, c.ID)
	}
	return strings.Join(out, ",")
}

func TestMergeDifferentCards(t *testing.T) {
	base := block(s1, t1)
	ticked := t1
	ticked.Items = []Item{{true, "Read 4"}}
	edited := s1
	edited.Text = "Ask Dana on Monday"
	mine := block(edited, n1, t1)   // s1 edited, n1 added after it
	theirs := block(s1, ticked, n2) // t1 ticked, n2 added at the end
	got, clash := Merge(mine, base, theirs)
	if clash {
		t.Fatal("a clash")
	}
	if ids(t, got) != "s1,n1,t1,n2" {
		t.Fatalf("%s\n%s", ids(t, got), got)
	}
	cards, _ := Parse(string(got))
	if cards[0].Text != "Ask Dana on Monday" || !cards[2].Items[0].Done {
		t.Fatalf("%+v", cards)
	}
}

func TestMergeTakeAways(t *testing.T) {
	base := block(s1, t1)
	ticked := t1
	ticked.Items = []Item{{true, "Read 4"}}
	// Taken away here, left alone there: gone. Taken away there, changed here: kept, changed.
	got, clash := Merge(block(ticked), base, block(t1))
	if clash || ids(t, got) != "t1" {
		t.Fatalf("%s %v", got, clash)
	}
	got, _ = Merge(block(s1, ticked), base, block(s1))
	if ids(t, got) != "s1,t1" || !strings.Contains(string(got), "[x] Read 4") {
		t.Fatalf("%s", got)
	}
	// Both taken away: nothing left, and no block.
	got, _ = Merge(block(), base, block())
	if len(got) != 0 {
		t.Fatalf("%q", got)
	}
}

func TestMergeSameCardChangedOnBothKeepsBoth(t *testing.T) {
	base := block(s1)
	a, b := s1, s1
	a.Text, b.Text = "Here", "There"
	got, clash := Merge(block(a), base, block(b))
	if !clash {
		t.Fatal("no clash")
	}
	cards, _ := Parse(string(got))
	if len(cards) != 2 || cards[0].Text != "There" || cards[1].Text != "Here" || cards[1].ID != "s1-2" || cards[1].Extra != "clash=1" {
		t.Fatalf("%+v", cards)
	}
	if Check(cards) != nil {
		t.Fatal(Check(cards))
	}
	// The same change on both is no clash.
	if _, clash := Merge(block(a), base, block(a)); clash {
		t.Fatal("a clash for the same change")
	}
}

func TestMergeWithoutBaseKeepsEverything(t *testing.T) {
	a := s1
	a.Text = "Other"
	got, clash := Merge(block(a, n1), nil, block(s1, n2))
	if !clash {
		t.Fatal("no clash")
	}
	if ids(t, got) != "s1,s1-2,n1,n2" && ids(t, got) != "s1,s1-2,n2,n1" {
		t.Fatalf("%s", ids(t, got))
	}
}

// A name written twice by hand loses neither card.
func TestMergeKeepsCardsSharingAName(t *testing.T) {
	twice := []byte("<!-- styli:cards -->\n- sticky <!-- styli:card=a -->\n  One\n\n- sticky <!-- styli:card=a -->\n  Two\n")
	got, clash := Merge(twice, twice, append(append([]byte{}, twice...), block(n2)[len(Marker)+1:]...))
	if clash || !strings.Contains(string(got), "One") || !strings.Contains(string(got), "Two") || !strings.Contains(string(got), "New there") {
		t.Fatalf("%s", got)
	}
}
