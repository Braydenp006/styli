package notecards

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"styli/core/internal/vault"
)

const note = "# Networks\n\nThe TCP timeout is 60 seconds.\n\n<!-- styli:cards -->\n- sticky <!-- styli:card=K3F9 -->\n  Ask Dana about the TCP timeout\n\n- todo <!-- styli:card=Q81B -->\n  Before Friday\n  - [ ] Read chapter 4\n  - [x] Email the TA\n"

func TestReadsAndWritesBack(t *testing.T) {
	body, block := Split(note)
	if body != "# Networks\n\nThe TCP timeout is 60 seconds.\n" {
		t.Fatalf("body %q", body)
	}
	cards, lead := Parse(block)
	want := []Card{
		{ID: "K3F9", Kind: Sticky, Text: "Ask Dana about the TCP timeout"},
		{ID: "Q81B", Kind: Todo, Text: "Before Friday", Items: []Item{{false, "Read chapter 4"}, {true, "Email the TA"}}},
	}
	if !reflect.DeepEqual(cards, want) || lead != "" {
		t.Fatalf("%+v %q", cards, lead)
	}
	if got := Join(body, Write(cards, lead)); got != note {
		t.Fatalf("written back:\n%q\nwant:\n%q", got, note)
	}
	if Open(cards) != 1 {
		t.Fatal(Open(cards))
	}
	if !strings.Contains(Text(cards), "Read chapter 4") {
		t.Fatal(Text(cards))
	}
}

// A note with no cards has no block, and taking the last card away removes the block.
func TestNoCardsNoBlock(t *testing.T) {
	if body, block := Split("plain\n"); body != "plain\n" || block != "" {
		t.Fatal(body, block)
	}
	if Write(nil, "") != "" || Join("plain\n", "") != "plain\n" {
		t.Fatal("an empty block was written")
	}
}

// The marker in a code block is only text, and unknown kinds and settings are kept.
func TestMarkerInCodeAndUnknownKinds(t *testing.T) {
	src := "```\n<!-- styli:cards -->\n```\n"
	if _, block := Split(src); block != "" {
		t.Fatalf("read the marker in code: %q", block)
	}
	block := "<!-- styli:cards -->\n- drawing <!-- styli:card=d1 size=wide -->\n  Something new\n  - [ ] and a to-do"
	cards, _ := Parse(block)
	if len(cards) != 1 || cards[0].Kind != "drawing" || cards[0].Extra != "size=wide" {
		t.Fatalf("%+v", cards)
	}
	if got := Write(cards, ""); got != block {
		t.Fatalf("%q", got)
	}
}

func TestCheck(t *testing.T) {
	bad := []Card{
		{ID: "a b", Kind: Sticky},
		{ID: "a", Kind: "Sticky"},
		{ID: "a", Kind: Sticky, Text: "- [ ] reads as an item"},
		{ID: "a", Kind: Sticky, Text: "<!-- styli:cards -->"},
		{ID: "a", Kind: Todo, Items: []Item{{Text: "two\nlines"}}},
		{ID: "a", Kind: Sticky, Extra: "card=b"},
	}
	for _, c := range bad {
		if err := Check([]Card{c}); !errors.Is(err, ErrInvalid) {
			t.Errorf("%+v: %v", c, err)
		}
	}
	if err := Check([]Card{{ID: "a", Kind: Sticky}, {ID: "a", Kind: Todo}}); err == nil {
		t.Error("two cards with one name")
	}
}

func TestChangeATypedNoteKeepsItsText(t *testing.T) {
	v, err := vault.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	g, err := v.CreateNote("a.md", []byte("# A\n\nMy own words.\n"))
	if err != nil {
		t.Fatal(err)
	}
	l, err := Change(v, g.ID, &Card{ID: "s1", Kind: Sticky, Text: "  Ask about it  \n\n"}, -1, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(l.Cards) != 1 || l.Cards[0].Text != "Ask about it" {
		t.Fatalf("%+v", l)
	}
	l, err = Change(v, g.ID, &Card{ID: "t1", Kind: Todo, Items: []Item{{Text: "Read"}, {Text: " "}}}, 0, "")
	if err != nil || len(l.Cards) != 2 || l.Cards[0].ID != "t1" || len(l.Cards[0].Items) != 1 || l.Open != 1 {
		t.Fatalf("%+v %v", l, err)
	}
	text, ver, _ := v.ReadNote(g.ID)
	if !strings.HasPrefix(string(text), "# A\n\nMy own words.\n\n<!-- styli:cards -->\n- todo <!-- styli:card=t1 -->") || ver != l.Version {
		t.Fatalf("%q", text)
	}
	// Ticked, then both taken away: the note is as it was.
	if l, err = Change(v, g.ID, &Card{ID: "t1", Kind: Todo, Items: []Item{{true, "Read"}}}, -1, ""); err != nil || l.Open != 0 || l.Cards[0].ID != "t1" {
		t.Fatalf("%+v %v", l, err)
	}
	Change(v, g.ID, nil, -1, "t1")
	if l, err = Change(v, g.ID, nil, -1, "s1"); err != nil || len(l.Cards) != 0 {
		t.Fatal(l, err)
	}
	if text, _, _ := v.ReadNote(g.ID); string(text) != "# A\n\nMy own words.\n" {
		t.Fatalf("%q", text)
	}
	// A note marked as a conflict is left alone.
	if err := v.SetConflict(g.ID, true); err != nil {
		t.Fatal(err)
	}
	if _, err := Change(v, g.ID, &Card{ID: "x", Kind: Sticky, Text: "x"}, -1, ""); !errors.Is(err, ErrContested) {
		t.Fatal(err)
	}
	if l, _ := Load(v, g.ID); !l.ReadOnly {
		t.Fatal("not read only")
	}
}

func TestChangeANotebookUsesItsOwnFile(t *testing.T) {
	root := t.TempDir()
	v, err := vault.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	v.SetNotebooks(true)
	vault.Settle = 0
	dir := filepath.Join(root, "N.ink")
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "note.json"), []byte(`{"title":"N","kind":"ink","made":1}`), 0o644)
	os.WriteFile(filepath.Join(dir, "page-001.stylog"), nil, 0o644)
	v.Rescan()
	var id string
	gs, _ := v.List()
	for _, g := range gs {
		if g.Dir != "" {
			id = g.ID
		}
	}
	if id == "" {
		t.Fatal("no notebook")
	}
	if l, err := Load(v, id); err != nil || len(l.Cards) != 0 || l.Version != "" {
		t.Fatal(l, err)
	}
	l, err := Change(v, id, &Card{ID: "s1", Kind: Sticky, Text: "Redraw the diagram"}, -1, "")
	if err != nil || len(l.Cards) != 1 {
		t.Fatal(l, err)
	}
	b, _ := os.ReadFile(filepath.Join(dir, NotebookFile))
	if string(b) != "<!-- styli:cards -->\n- sticky <!-- styli:card=s1 -->\n  Redraw the diagram\n" {
		t.Fatalf("%q", b)
	}
	if l2, _ := Load(v, id); !reflect.DeepEqual(l2, l) {
		t.Fatalf("%+v\n%+v", l2, l)
	}
}
