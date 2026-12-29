package web

import (
	"strings"
	"testing"
)

const pathMarker = "<!-- styli:path -->\n"

func (e *tenv) openPath(t *testing.T, id string) map[string]any {
	t.Helper()
	return e.call(t, "GET", "/api/paths/"+id, nil, 200)
}

func entries(m map[string]any) []map[string]any {
	var out []map[string]any
	for _, x := range m["entries"].([]any) {
		out = append(out, x.(map[string]any))
	}
	return out
}

func TestPathsListHoldsOnlyPaths(t *testing.T) {
	e := newEnv(t)
	a := e.create(t, "ideas/a.md", "# A")
	id := e.create(t, "paths/sync.md", pathMarker+"# Sync\n\nHow sync works.\nSecond line.\n\n1. [A](../ideas/a.md) <!-- styli:id="+a+" -->\n")
	e.create(t, "plain.md", "# Plain\n<!-- styli:path -->")
	l := e.call(t, "GET", "/api/paths", nil, 200)["paths"].([]any)
	if len(l) != 1 || l[0].(map[string]any)["id"] != id || l[0].(map[string]any)["title"] != "Sync" {
		t.Fatalf("%v", l)
	}
	if got := l[0].(map[string]any); got["stops"] != float64(1) || got["about"] != "How sync works." {
		t.Fatalf("stops and about: %v", got)
	}
	e.call(t, "GET", "/api/paths/"+e.create(t, "other.md", "# Not a path"), nil, 404)
}

func TestOpeningAPathFixesStaleLinksOnce(t *testing.T) {
	e := newEnv(t)
	a := e.create(t, "ideas/a.md", "# A")
	b := e.create(t, "ideas/b.md", "# B")
	gone := e.create(t, "ideas/gone.md", "# Gone")
	src := pathMarker + "# Path\n\nWhy.\n\n" +
		"1. [A](../ideas/a.md) <!-- styli:id=" + a + " -->\n   moved later\n" +
		"1. [B](../ideas/b.md)\n" + // no ID yet: found by its link
		"1. [Gone](../ideas/gone.md) <!-- styli:id=" + gone + " -->\n" +
		"1. [Nowhere](../ideas/none.md) <!-- styli:id=zzzz -->\n"
	id := e.create(t, "paths/p.md", src)
	e.call(t, "POST", "/api/notes/"+a+"/move", map[string]string{"folder": "archive"}, 200)
	e.call(t, "POST", "/api/notes/"+gone+"/trash", nil, 204)

	m := e.openPath(t, id)
	got := entries(m)
	want := []struct{ path, id, state string }{
		{"../archive/a.md", a, entryHere},
		{"../ideas/b.md", b, entryHere},
		{"../ideas/gone.md", gone, entryTrash},
		{"../ideas/none.md", "zzzz", entryMissing},
	}
	if len(got) != len(want) {
		t.Fatalf("%v", got)
	}
	for i, w := range want {
		if got[i]["path"] != w.path || got[i]["id"] != w.id || got[i]["state"] != w.state {
			t.Errorf("entry %d: %v, want %+v", i, got[i], w)
		}
	}
	if got[0]["comment"] != "moved later" || m["description"] != "Why." {
		t.Fatalf("text lost: %v", m)
	}

	// The fix was saved: the file holds the new link and B's ID, and every entry is still there.
	text := e.call(t, "GET", "/api/notes/"+id, nil, 200)["text"].(string)
	for _, s := range []string{"(../archive/a.md)", "styli:id=" + b, "[Gone]", "[Nowhere]"} {
		if !strings.Contains(text, s) {
			t.Fatalf("file lacks %q:\n%s", s, text)
		}
	}
	// Nothing left to fix: opening again writes nothing.
	if again := e.openPath(t, id); again["version"] != m["version"] {
		t.Fatal("a second open rewrote the file")
	}
}

func TestOpeningAPathInConflictWritesNothing(t *testing.T) {
	e := newEnv(t)
	a := e.create(t, "a.md", "# A")
	id := e.create(t, "p.md", pathMarker+"# P\n\n1. [A](a.md)\n")
	before := e.call(t, "GET", "/api/notes/"+id, nil, 200)["version"]
	if err := e.v.SetConflict(id, true); err != nil {
		t.Fatal(err)
	}
	m := e.openPath(t, id)
	if m["conflict"] != true || entries(m)[0]["id"] != a {
		t.Fatalf("%v", m)
	}
	if after := e.call(t, "GET", "/api/notes/"+id, nil, 200)["version"]; after != before {
		t.Fatal("a path in conflict was rewritten")
	}
}

func TestSavingAPath(t *testing.T) {
	e := newEnv(t)
	id := e.create(t, "p.md", pathMarker+"# P\n")
	base := e.openPath(t, id)["version"]
	body := map[string]any{
		"title": "P", "description": "Two steps.", "base": base,
		"entries": []map[string]string{
			{"title": "B", "path": "b.md", "id": "b1", "comment": "second\nthoughts"},
			{"title": "A", "path": "a.md"},
		},
	}
	v := e.call(t, "PUT", "/api/paths/"+id, body, 200)["version"]
	want := pathMarker + "# P\n\nTwo steps.\n\n1. [B](b.md) <!-- styli:id=b1 -->\n   second\n   thoughts\n1. [A](a.md)\n"
	if text := e.call(t, "GET", "/api/notes/"+id, nil, 200)["text"]; text != want {
		t.Fatalf("saved\n%q\nwant\n%q", text, want)
	}

	// A stale base changes nothing.
	if m := e.call(t, "PUT", "/api/paths/"+id, body, 409); m["code"] != "conflict" {
		t.Fatalf("%v", m)
	}
	// An entry that would not read back is refused.
	body["base"] = v
	body["entries"] = []map[string]string{{"title": "A]", "path": "a.md"}}
	e.call(t, "PUT", "/api/paths/"+id, body, 400)
	// A path in conflict is settled in the editor, not here.
	if err := e.v.SetConflict(id, true); err != nil {
		t.Fatal(err)
	}
	body["entries"] = []map[string]string{}
	if m := e.call(t, "PUT", "/api/paths/"+id, body, 409); m["code"] != "contested" {
		t.Fatalf("%v", m)
	}
	if text := e.call(t, "GET", "/api/notes/"+id, nil, 200)["text"]; text != want {
		t.Fatal("a refused save changed the file")
	}
	e.call(t, "PUT", "/api/paths/"+e.create(t, "x.md", "plain"), body, 404)
}

func TestFirstNotesAndTheirPath(t *testing.T) {
	e := newEnv(t)
	e.call(t, "POST", "/api/tour/first", map[string]string{"subject": "Lisbon"}, 400)
	e.call(t, "POST", "/api/tour/first", map[string]any{"subject": "Lisbon", "know": "trams", "trial": true}, 201)
	if groups, err := e.v.List(); err != nil || len(groups) != 0 { // a trial writes nothing
		t.Fatalf("%v %v", groups, err)
	}
	made := e.call(t, "POST", "/api/tour/first", map[string]string{"subject": "Lisbon", "know": "trams", "wonder": "is it warm?"}, 201)
	notes := made["notes"].([]any)
	if made["folder"] != "Lisbon" || len(notes) != 2 {
		t.Fatalf("%v", made)
	}
	at := []any{notes[1].(map[string]any)["path"], notes[0].(map[string]any)["path"]}
	got := entries(e.openPath(t, e.call(t, "POST", "/api/tour/join", map[string]any{"title": "Lisbon", "notes": at}, 201)["id"].(string)))
	if len(got) != 2 || got[0]["title"] != "What I wonder" || got[0]["state"] != entryHere {
		t.Fatalf("%v", got)
	}
}
