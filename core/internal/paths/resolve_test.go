package paths

import (
	"reflect"
	"testing"
)

func fakeLookup(idToPath, pathToID map[string]string) Lookup {
	return Lookup{
		PathOf: func(id string) (string, bool) {
			p, ok := idToPath[id]
			return p, ok
		},
		IDOf: func(p string) (string, bool) {
			id, ok := pathToID[p]
			return id, ok
		},
	}
}

func TestResolveMovedNoteRepairsRelativeLink(t *testing.T) {
	l := fakeLookup(map[string]string{"idea1": "archive/a.md"}, nil)

	p := Path{Entries: []Entry{{Title: "a", Path: "../ideas/a.md", ID: "idea1"}}}
	got := p.Resolve("plans", l)

	if len(got) != 1 || got[0] != Found {
		t.Fatalf("statuses = %v, want [Found]", got)
	}
	if p.Entries[0].Path != "../archive/a.md" {
		t.Errorf("Path = %q, want %q", p.Entries[0].Path, "../archive/a.md")
	}
	if p.Entries[0].ID != "idea1" || p.Entries[0].Title != "a" {
		t.Errorf("entry = %+v, want title and ID unchanged", p.Entries[0])
	}
}

func TestResolveNoteInSameDirAsPath(t *testing.T) {
	l := fakeLookup(map[string]string{"b": "ideas/b.md"}, nil)

	p := Path{Entries: []Entry{{Path: "../ideas/b.md", ID: "b"}}}
	p.Resolve("ideas", l)

	if p.Entries[0].Path != "b.md" {
		t.Errorf("Path = %q, want %q", p.Entries[0].Path, "b.md")
	}
}

func TestResolveSiblingFolderAndRootDir(t *testing.T) {
	l := fakeLookup(map[string]string{"c": "notes/deep/c.md"}, nil)

	p := Path{Entries: []Entry{{Path: "c.md", ID: "c"}}}
	p.Resolve("", l)

	if p.Entries[0].Path != "notes/deep/c.md" {
		t.Errorf("Path = %q, want %q", p.Entries[0].Path, "notes/deep/c.md")
	}
}

func TestResolveFillsMissingID(t *testing.T) {
	l := fakeLookup(nil, map[string]string{"ideas/a.md": "idea1"})

	p := Path{Entries: []Entry{{Title: "a", Path: "../ideas/a.md", Comment: "why"}}}
	got := p.Resolve("plans", l)

	if got[0] != Found {
		t.Fatalf("status = %v, want Found", got[0])
	}
	if p.Entries[0].ID != "idea1" {
		t.Errorf("ID = %q, want %q", p.Entries[0].ID, "idea1")
	}
	if p.Entries[0].Path != "../ideas/a.md" {
		t.Errorf("Path = %q, want it left as written", p.Entries[0].Path)
	}
	if p.Entries[0].Title != "a" || p.Entries[0].Comment != "why" {
		t.Errorf("entry = %+v, want title and comment unchanged", p.Entries[0])
	}
}

func TestResolveMissingNoIDEntryIsUntouched(t *testing.T) {
	l := fakeLookup(nil, map[string]string{})

	orig := Entry{Title: "gone", Path: "../ideas/gone.md", Comment: "note"}
	p := Path{Entries: []Entry{orig}}
	got := p.Resolve("plans", l)

	if got[0] != Missing {
		t.Fatalf("status = %v, want Missing", got[0])
	}
	if !reflect.DeepEqual(p.Entries[0], orig) {
		t.Errorf("entry = %+v, want %+v", p.Entries[0], orig)
	}
}

func TestResolveTrashedNoteKeepsOldPath(t *testing.T) {
	l := fakeLookup(map[string]string{}, map[string]string{})

	orig := Entry{Title: "a", Path: "../ideas/a.md", ID: "idea1"}
	p := Path{Entries: []Entry{orig}}
	got := p.Resolve("plans", l)

	if got[0] != Missing {
		t.Fatalf("status = %v, want Missing", got[0])
	}
	if !reflect.DeepEqual(p.Entries[0], orig) {
		t.Errorf("entry = %+v, want %+v", p.Entries[0], orig)
	}
}

func TestResolveDoesNotRepointToNoteAtOldPath(t *testing.T) {
	// idea1 is gone, but a different note (idea2) now sits where it used to be.
	l := fakeLookup(map[string]string{}, map[string]string{"ideas/a.md": "idea2"})

	orig := Entry{Title: "a", Path: "../ideas/a.md", ID: "idea1"}
	p := Path{Entries: []Entry{orig}}
	got := p.Resolve("plans", l)

	if got[0] != Missing {
		t.Fatalf("status = %v, want Missing", got[0])
	}
	if !reflect.DeepEqual(p.Entries[0], orig) {
		t.Errorf("entry = %+v, want %+v", p.Entries[0], orig)
	}
}

func TestResolveStatusesLineUpWithEntries(t *testing.T) {
	l := fakeLookup(
		map[string]string{"live": "archive/live.md"},
		map[string]string{"plans/found.md": "newid"},
	)

	p := Path{Entries: []Entry{
		{Path: "../ideas/live.md", ID: "live"},
		{Path: "../ideas/gone.md", ID: "gone"},
		{Path: "found.md"},
		{Path: "nowhere.md"},
		{Path: "../ideas/live.md", ID: "live"},
	}}
	got := p.Resolve("plans", l)

	want := []Status{Found, Missing, Found, Missing, Found}
	if len(got) != len(want) {
		t.Fatalf("len(statuses) = %d, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("statuses[%d] = %v, want %v", i, got[i], want[i])
		}
	}
	if p.Entries[0].Path != "../archive/live.md" {
		t.Errorf("entry 0 Path = %q, want %q", p.Entries[0].Path, "../archive/live.md")
	}
	if p.Entries[2].ID != "newid" {
		t.Errorf("entry 2 ID = %q, want %q", p.Entries[2].ID, "newid")
	}
}

func TestResolveEmptyEntries(t *testing.T) {
	l := fakeLookup(nil, nil)

	var p Path
	got := p.Resolve("plans", l)

	if len(got) != 0 {
		t.Fatalf("len(statuses) = %d, want 0", len(got))
	}
	if len(p.Entries) != 0 {
		t.Errorf("len(entries) = %d, want 0", len(p.Entries))
	}
}
