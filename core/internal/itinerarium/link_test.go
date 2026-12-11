package itinerarium

import (
	"strings"
	"testing"
)

// Other Markdown apps write a space in a link as %20. Styli used to read the
// link as written, so "Heat%20engines.md" named no file and the note showed
// as missing.
func TestLinksWrittenWithPercentEscapesFindTheirNotes(t *testing.T) {
	text := "<!-- styli:itinerarium -->\n# P\n\n" +
		"1. [Heat engines](../Physics/Heat%20engines.md)\n" +
		"1. [Odd](<../Physics/Odd name.md>)\n"
	p, ok := Parse(text)
	if !ok {
		t.Fatal("not a path")
	}
	if p.Entries[0].Path != "../Physics/Heat engines.md" || p.Entries[1].Path != "../Physics/Odd name.md" {
		t.Fatalf("paths %q, %q", p.Entries[0].Path, p.Entries[1].Path)
	}
	ids := map[string]string{"Physics/Heat engines.md": "h1", "Physics/Odd name.md": "o1"}
	st := p.Resolve("Itineraria", Lookup{
		PathOf: func(id string) (string, bool) {
			for k, v := range ids {
				if v == id {
					return k, true
				}
			}
			return "", false
		},
		IDOf: func(path string) (string, bool) { id, ok := ids[path]; return id, ok },
	})
	if st[0] != Found || st[1] != Found || p.Entries[0].ID != "h1" || p.Entries[1].ID != "o1" {
		t.Fatalf("statuses %v, entries %+v", st, p.Entries)
	}
}

func TestLinksAreWrittenTheStandardWay(t *testing.T) {
	p := Path{Title: "P", Entries: []Entry{
		{Title: "Heat engines", Path: "../Physics/Heat engines.md", ID: "h1"},
		{Title: "Chapter 2", Path: "Notes (old)/Chapter 2 (draft).md", ID: "c2"},
		{Title: "Été", Path: "Été 100%.md", ID: "e1"},
	}, Board: []Card{{ID: "g", Kind: Group, Notes: []Entry{{Title: "Heat engines", Path: "../Physics/Heat engines.md", ID: "h1"}}}}}
	if err := p.Check(); err != nil {
		t.Fatal(err)
	}
	text := p.String()
	for _, want := range []string{
		"1. [Heat engines](../Physics/Heat%20engines.md) <!-- styli:id=h1 -->",
		"1. [Chapter 2](Notes%20%28old%29/Chapter%202%20%28draft%29.md) <!-- styli:id=c2 -->",
		"1. [Été](Été%20100%25.md) <!-- styli:id=e1 -->",
		"  - [Heat engines](../Physics/Heat%20engines.md) <!-- styli:id=h1 -->",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in\n%s", want, text)
		}
	}
	back, _ := Parse(text)
	for i, e := range p.Entries {
		if back.Entries[i].Path != e.Path {
			t.Errorf("entry %d read back as %q, want %q", i, back.Entries[i].Path, e.Path)
		}
	}
	if back.Board[0].Notes[0].Path != "../Physics/Heat engines.md" {
		t.Errorf("card note read back as %q", back.Board[0].Notes[0].Path)
	}
}

func TestReadLinkKeepsWhatDoesNotDecode(t *testing.T) {
	for in, want := range map[string]string{
		"plain.md":         "plain.md",
		"Lab%20notes.ink":  "Lab notes.ink",
		"100%.md":          "100%.md", // a bare % is not an escape
		"bad%0Aline.md":    "bad%0Aline.md",
		"<a b.md>":         "a b.md",
		"Caf%C3%A9.md":     "Café.md",
		"old style raw.md": "old style raw.md", // what Styli wrote before: still read
	} {
		if got := readLink(in); got != want {
			t.Errorf("readLink(%q) = %q, want %q", in, got, want)
		}
	}
}
