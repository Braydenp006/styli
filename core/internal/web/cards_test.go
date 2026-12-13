package web

import (
	"strings"
	"testing"
)

// A note's cards: put one, change it, tick an item, take it away; the note's own text is never touched, and an edit
// to the note made meanwhile is kept.
func TestCardsOnATypedNote(t *testing.T) {
	e := newEnv(t)
	id := e.create(t, "a.md", "# A\nOne.\n")
	got := e.call(t, "GET", "/api/notes/"+id+"/cards", nil, 200)
	if cs := got["cards"].([]any); len(cs) != 0 || got["readonly"] != false {
		t.Fatalf("%v", got)
	}
	got = e.call(t, "POST", "/api/notes/"+id+"/cards", map[string]any{"card": map[string]any{"kind": "sticky", "text": "  Ask Dana  \n\n"}}, 200)
	cs := got["cards"].([]any)
	if len(cs) != 1 || cs[0].(map[string]any)["text"] != "Ask Dana" || cs[0].(map[string]any)["id"] == "" {
		t.Fatalf("%v", got)
	}
	sticky := cs[0].(map[string]any)["id"].(string)

	// The note is edited in the editor meanwhile; the next card goes into that text.
	n := e.call(t, "GET", "/api/notes/"+id, nil, 200)
	text := n["text"].(string)
	if !strings.Contains(text, "<!-- styli:cards -->") || !strings.Contains(text, "Ask Dana") {
		t.Fatalf("note text %q", text)
	}
	e.call(t, "PUT", "/api/notes/"+id, map[string]any{"text": strings.Replace(text, "One.", "One and two.", 1), "base": n["version"]}, 200)
	got = e.call(t, "POST", "/api/notes/"+id+"/cards", map[string]any{"at": 0, "card": map[string]any{"kind": "todo", "text": "Friday",
		"items": []any{map[string]any{"text": "Read chapter 4"}, map[string]any{"text": "Email the TA", "done": true}, map[string]any{"text": " "}}}}, 200)
	cs = got["cards"].([]any)
	if len(cs) != 2 || cs[0].(map[string]any)["kind"] != "todo" || got["open"] != float64(1) || len(cs[0].(map[string]any)["items"].([]any)) != 2 {
		t.Fatalf("%v", got)
	}
	n = e.call(t, "GET", "/api/notes/"+id, nil, 200)
	if text := n["text"].(string); !strings.HasPrefix(text, "# A\nOne and two.\n") || !strings.Contains(text, "- [x] Email the TA") {
		t.Fatalf("note text %q", text)
	}

	got = e.call(t, "POST", "/api/notes/"+id+"/cards", map[string]any{"remove": sticky}, 200)
	if cs := got["cards"].([]any); len(cs) != 1 || strings.Contains(e.call(t, "GET", "/api/notes/"+id, nil, 200)["text"].(string), "Ask Dana") {
		t.Fatalf("%v", got)
	}

	// Neither or both: refused. A card that would not read back: refused.
	e.call(t, "POST", "/api/notes/"+id+"/cards", map[string]any{}, 400)
	e.call(t, "POST", "/api/notes/"+id+"/cards", map[string]any{"card": map[string]any{"kind": "sticky", "text": "x"}, "remove": sticky}, 400)
	e.call(t, "POST", "/api/notes/"+id+"/cards", map[string]any{"card": map[string]any{"kind": "Bad Kind", "text": "x"}}, 400)
	e.call(t, "GET", "/api/notes/nope/cards", nil, 404)
}
