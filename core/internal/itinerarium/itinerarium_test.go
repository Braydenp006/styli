package itinerarium

import (
	"reflect"
	"testing"
)

const example = `<!-- styli:itinerarium -->
# How I came to think about sync

A line of thought over several weeks.

1. [Offline devices](../ideas/offline-devices.md) <!-- styli:id=3f9a -->
   Where it started: what happens when a device is away.
2. [Merge conflicts](../ideas/merge-conflicts.md)
   Why the first idea was not enough.
`

func sameEntries(a, b []Entry) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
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
			src: `<!-- styli:itinerarium -->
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
			src: `<!-- styli:itinerarium -->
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
			src: `<!-- styli:itinerarium -->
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
			src: `<!-- styli:itinerarium -->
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

func TestStringRenumbersEntries(t *testing.T) {
	p := Path{
		Title: "Renumbered",
		Entries: []Entry{
			{Title: "One", Path: "../one.md", ID: "a1"},
			{Title: "Two", Path: "../two.md"},
			{Title: "Three", Path: "../three.md", Comment: "Last."},
		},
	}
	want := `<!-- styli:itinerarium -->
# Renumbered

1. [One](../one.md) <!-- styli:id=a1 -->
2. [Two](../two.md)
3. [Three](../three.md)
   Last.
`
	if got := p.String(); got != want {
		t.Fatalf("String =\n%q\nwant\n%q", got, want)
	}

	// Numbers written in the source are ignored on read.
	src := `<!-- styli:itinerarium -->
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
