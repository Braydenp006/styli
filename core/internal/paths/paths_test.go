package paths

import (
	"errors"
	"reflect"
	"testing"
)

const example = `<!-- styli:path -->
# How I came to think about sync

A line of thought over several weeks.

1. [Offline devices](../ideas/offline-devices.md) <!-- styli:id=3f9a -->
   Where it started: what happens when a device is away.
1. [Merge conflicts](../ideas/merge-conflicts.md)
   Why the first idea was not enough.
`

func sameEntries(a, b []Entry) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !reflect.DeepEqual(a[i], b[i]) {
			return false
		}
	}
	return true
}

func TestParse(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want Path
		ok   bool
	}{
		{
			name: "example",
			src:  example,
			ok:   true,
			want: Path{
				Title:       "How I came to think about sync",
				Description: "A line of thought over several weeks.",
				Entries: []Entry{
					{
						Title:   "Offline devices",
						Path:    "../ideas/offline-devices.md",
						ID:      "3f9a",
						Comment: "Where it started: what happens when a device is away.",
					},
					{
						Title:   "Merge conflicts",
						Path:    "../ideas/merge-conflicts.md",
						Comment: "Why the first idea was not enough.",
					},
				},
			},
		},
		{
			name: "no id comment",
			src: `<!-- styli:path -->
# Path

1. [Loose ends](../notes/loose.md)
   Still open.
`,
			ok: true,
			want: Path{
				Title: "Path",
				Entries: []Entry{
					{Title: "Loose ends", Path: "../notes/loose.md", Comment: "Still open."},
				},
			},
		},
		{
			name: "no marker",
			src: `# Just a note

1. [Offline devices](../ideas/offline-devices.md)
`,
			ok: false,
		},
		{
			name: "stray line joins the entry",
			src: `<!-- styli:path -->
# Path

1. [First](../a.md) <!-- styli:id=aa -->
   A comment.
2. [Second](../b.md)
   Its comment.
`,
			ok: true,
			want: Path{
				Title: "Path",
				Entries: []Entry{
					{Title: "First", Path: "../a.md", ID: "aa", Comment: "A comment."},
					{Title: "Second", Path: "../b.md", Comment: "Its comment."},
				},
			},
		},
		{
			name: "stray line after an entry joins that entry",
			src: `<!-- styli:path -->
# Path

1. [First](../a.md)
   A comment.
   A second line, not numbered at all.
2. [Second](../b.md)
`,
			ok: true,
			want: Path{
				Title: "Path",
				Entries: []Entry{
					{Title: "First", Path: "../a.md", Comment: "A comment.\nA second line, not numbered at all."},
					{Title: "Second", Path: "../b.md"},
				},
			},
		},
		{
			name: "two line description",
			src: `<!-- styli:path -->
# Path

First line of the description.
Second line of the description.

1. [First](../a.md)
`,
			ok: true,
			want: Path{
				Title:       "Path",
				Description: "First line of the description.\nSecond line of the description.",
				Entries:     []Entry{{Title: "First", Path: "../a.md"}},
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := Parse(tc.src)
			if ok != tc.ok {
				t.Fatalf("ok = %v, want %v", ok, tc.ok)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("Parse = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestRoundTrip(t *testing.T) {
	tests := []struct {
		name string
		want Path
	}{
		{
			name: "example",
			want: Path{
				Title:       "How I came to think about sync",
				Description: "A line of thought over several weeks.",
				Entries: []Entry{
					{Title: "Offline devices", Path: "../ideas/offline-devices.md", ID: "3f9a", Comment: "Where it started: what happens when a device is away."},
					{Title: "Merge conflicts", Path: "../ideas/merge-conflicts.md", Comment: "Why the first idea was not enough."},
				},
			},
		},
		{
			name: "no entries",
			want: Path{Title: "Empty"},
		},
		{
			name: "two line description and multi line comment",
			want: Path{
				Title:       "Path",
				Description: "One.\nTwo.",
				Entries: []Entry{
					{Title: "First", Path: "../a.md", ID: "aa", Comment: "Line one.\nLine two."},
				},
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			text := tc.want.String()
			got, ok := Parse(text)
			if !ok {
				t.Fatalf("Parse(%q) reported no marker", text)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("round trip = %+v, want %+v", got, tc.want)
			}
		})
	}

	// The example is already in canonical form: it survives verbatim.
	if got := mustParse(t, example).String(); got != example {
		t.Fatalf("example was rewritten:\n%q\nwant\n%q", got, example)
	}
}

func TestStringNumbersEveryEntryOne(t *testing.T) {
	p := Path{
		Title: "Renumbered",
		Entries: []Entry{
			{Title: "One", Path: "../one.md", ID: "a1"},
			{Title: "Two", Path: "../two.md"},
			{Title: "Three", Path: "../three.md", Comment: "Last."},
		},
	}
	want := `<!-- styli:path -->
# Renumbered

1. [One](../one.md) <!-- styli:id=a1 -->
1. [Two](../two.md)
1. [Three](../three.md)
   Last.
`
	if got := p.String(); got != want {
		t.Fatalf("String =\n%q\nwant\n%q", got, want)
	}

	// Numbers written in the source are ignored on read.
	src := `<!-- styli:path -->
# Renumbered

7. [One](../one.md) <!-- styli:id=a1 -->
3. [Two](../two.md)
42. [Three](../three.md)
   Last.
`
	if got, ok := Parse(src); !ok || got.String() != want {
		t.Fatalf("Parse(%q).String() =\n%q\nwant\n%q", src, got.String(), want)
	}
}

func mustParse(t *testing.T, src string) Path {
	t.Helper()
	p, ok := Parse(src)
	if !ok {
		t.Fatalf("Parse reported no marker for %q", src)
	}
	return p
}

func TestCheck(t *testing.T) {
	ok := Path{Title: "T", Entries: []Entry{{Title: "A", Path: "../a b.md", ID: "x1", Comment: "why\nmore"}}}
	if err := ok.Check(); err != nil {
		t.Fatalf("valid path refused: %v", err)
	}
	if got := mustParse(t, ok.String()); !reflect.DeepEqual(got, ok) {
		t.Fatalf("valid path did not round-trip: %+v", got)
	}
	bad := map[string]Entry{
		"empty link":        {Title: "A"},
		"newline in link":   {Title: "A", Path: "a\nb.md"},
		"bracket in title":  {Title: "A]", Path: "a.md"},
		"newline in title":  {Title: "A\nB", Path: "a.md"},
		"space in ID":       {Title: "A", Path: "a.md", ID: "x 1"},
		"arrow in ID":       {Title: "A", Path: "a.md", ID: "x-->"},
		"entry in comment":  {Title: "A", Path: "a.md", Comment: "fine\n2. [B](b.md)"},
		"marker in comment": {Title: "A", Path: "a.md", Comment: "<!-- styli:path -->"},
	}
	for name, e := range bad {
		if err := (Path{Title: "T", Entries: []Entry{e}}).Check(); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: Check = %v, want ErrInvalid", name, err)
		}
	}
	if err := (Path{Title: "T", Description: "intro\n1. [B](b.md)"}).Check(); !errors.Is(err, ErrInvalid) {
		t.Errorf("entry in description: Check = %v", err)
	}
	if err := (Path{Title: "A\nB"}).Check(); !errors.Is(err, ErrInvalid) {
		t.Errorf("newline in path title: Check = %v", err)
	}
}

// The Itinerarium's old marker is not read any more: such a note opens as an
// ordinary note (no paths were ever made with it).
func TestOldMarkerIsNotAPath(t *testing.T) {
	src := "<!-- styli:itinerarium -->\n# Old\n\n1. [A](a.md) <!-- styli:id=a -->\n"
	if _, ok := Parse(src); ok || IsPath(src) {
		t.Fatal("the old marker was read as a path")
	}
	if !IsPath("\n\n  <!-- styli:path -->\n# New\n") {
		t.Fatal("the new marker was not read")
	}
}

// The note's own cards block is kept as written, after the overview, when a
// path is read and written again, and nothing in it is read as a stop.
func TestCardsBlockIsKept(t *testing.T) {
	src := "<!-- styli:path -->\n# P\n\n1. [A](a.md) <!-- styli:id=a -->\n\n<!-- styli:cards -->\n- todo <!-- styli:card=t1 -->\n  - [ ] Read A\n\n- sticky <!-- styli:card=s1 -->\n  1. [B](b.md) is not a stop\n"
	p, ok := Parse(src)
	if !ok || len(p.Entries) != 1 {
		t.Fatalf("%v %+v", ok, p.Entries)
	}
	if got := p.String(); got != src {
		t.Fatalf("written back:\n%q\nwant:\n%q", got, src)
	}
	p.Entries = append(p.Entries, Entry{Title: "C", Path: "c.md", ID: "c"})
	q, _ := Parse(p.String())
	if len(q.Entries) != 2 || q.Cards != p.Cards {
		t.Fatalf("%+v %q", q.Entries, q.Cards)
	}
}

func TestBranchesRoundTrip(t *testing.T) {
	in := Path{
		Title: "Forked",
		Entries: []Entry{
			{Title: "Intro", Path: "Intro.md", ID: "n1"},
			{Title: "Track A", Path: "A.md", ID: "n2", From: []string{"n1"}},
			{Title: "Track B", Path: "B.md", ID: "n3", From: []string{"n1"}},
			{Title: "Wrap", Path: "Wrap.md", ID: "n4", From: []string{"n2", "n3"}},
		},
	}
	if err := in.Check(); err != nil {
		t.Fatalf("Check: %v", err)
	}
	got, ok := Parse(in.String())
	if !ok {
		t.Fatal("Parse returned ok=false")
	}
	if !sameEntries(got.Entries, in.Entries) {
		t.Fatalf("entries = %+v, want %+v", got.Entries, in.Entries)
	}
	bad := Path{Title: "Bad", Entries: []Entry{{Title: "X", Path: "X.md", ID: "n1", From: []string{"a,b"}}}}
	if err := bad.Check(); err == nil {
		t.Fatal("Check accepted comma inside from ID")
	}
}
