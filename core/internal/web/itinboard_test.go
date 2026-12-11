package web

import (
	"strings"
	"testing"
)

// The board around a path's stops: read with the path, saved with it, kept
// when a save leaves it out, and its notes fixed like the stops.

func board(m map[string]any) []map[string]any {
	var out []map[string]any
	for _, x := range m["board"].([]any) {
		out = append(out, x.(map[string]any))
	}
	return out
}

func TestABoardIsReadWithItsPath(t *testing.T) {
	e := newEnv(t)
	a := e.create(t, "ideas/a.md", "# A")
	h := e.create(t, "ideas/heat.md", "# Heat")
	src := itinMarker + "# P\n\n1. [A](../ideas/a.md) <!-- styli:id=" + a + " -->\n\n<!-- styli:board -->\n\n" +
		"- sticky <!-- styli:card=s1 on=" + a + " at=10,-150 -->\n  Ask in class.\n\n" +
		"- group <!-- styli:card=g1 at=600,400 -->\n  Where the heat goes\n  - [Heat](../ideas/heat.md) <!-- styli:id=" + h + " -->\n"
	id := e.create(t, "paths/p.md", src)
	e.call(t, "POST", "/api/notes/"+h+"/move", map[string]string{"folder": "physics"}, 200)

	cards := board(e.itin(t, id))
	if len(cards) != 2 || cards[0]["kind"] != "sticky" || cards[0]["on"] != a || cards[0]["y"] != -150.0 || cards[0]["text"] != "Ask in class." {
		t.Fatalf("%v", cards)
	}
	n := cards[1]["notes"].([]any)[0].(map[string]any)
	if n["path"] != "../physics/heat.md" || n["state"] != entryHere || n["id"] != h {
		t.Fatalf("group note %v", n)
	}
	if text := e.call(t, "GET", "/api/notes/"+id, nil, 200)["text"].(string); !strings.Contains(text, "(../physics/heat.md)") {
		t.Fatalf("the moved note's link was not fixed:\n%s", text)
	}
}

func TestSavingABoard(t *testing.T) {
	e := newEnv(t)
	src := itinMarker + "# P\n\n1. [A](a.md) <!-- styli:id=a1 -->\n\n<!-- styli:board -->\n\n- sticky <!-- styli:card=s1 at=1,2 -->\n  Keep me.\n"
	id := e.create(t, "p.md", src)
	m := e.itin(t, id)

	// A save that leaves the board out (an older page, the tablet) keeps it.
	body := map[string]any{"title": "P", "base": m["version"], "entries": []map[string]string{{"title": "A", "path": "a.md", "id": "a1", "comment": "why"}}}
	v := e.call(t, "PUT", "/api/itineraria/"+id, body, 200)["version"]
	if text := e.call(t, "GET", "/api/notes/"+id, nil, 200)["text"].(string); !strings.Contains(text, "Keep me.") || !strings.Contains(text, "   why\n") {
		t.Fatalf("board dropped:\n%s", text)
	}

	// A save with a board writes it.
	body["base"] = v
	body["board"] = []map[string]any{
		{"id": "t1", "kind": "todo", "on": "a1", "x": 0, "y": 260, "items": []map[string]any{{"done": true, "text": "Read"}, {"done": false, "text": "Quiz"}}},
	}
	v = e.call(t, "PUT", "/api/itineraria/"+id, body, 200)["version"]
	want := itinMarker + "# P\n\n1. [A](a.md) <!-- styli:id=a1 -->\n   why\n\n<!-- styli:board -->\n\n" +
		"- todo <!-- styli:card=t1 on=a1 at=0,260 -->\n  - [x] Read\n  - [ ] Quiz\n"
	if text := e.call(t, "GET", "/api/notes/"+id, nil, 200)["text"]; text != want {
		t.Fatalf("saved\n%q\nwant\n%q", text, want)
	}

	// A card that would not read back is refused and nothing changes.
	body["base"] = v
	body["board"] = []map[string]any{{"id": "t 1", "kind": "todo"}}
	e.call(t, "PUT", "/api/itineraria/"+id, body, 400)
	// An empty board takes the marker away.
	body["board"] = []map[string]any{}
	e.call(t, "PUT", "/api/itineraria/"+id, body, 200)
	if text := e.call(t, "GET", "/api/notes/"+id, nil, 200)["text"].(string); strings.Contains(text, "styli:board") {
		t.Fatalf("marker left:\n%s", text)
	}
}
