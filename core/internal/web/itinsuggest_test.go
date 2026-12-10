package web

import (
	"strings"
	"testing"

	"styli/core/internal/aiqueue"
)

// A suggestion is listed with titles and paths, accepting it makes a path file (a free name), and it is not offered
// again; Not now hides one, and an unknown key is 404.
func TestSuggestedPathsAcceptAndNotNow(t *testing.T) {
	e := newEnv(t)
	a := e.create(t, "ideas/a.md", "# A")
	b := e.create(t, "b.md", "# B")
	e.create(t, "Itineraria/Cells.md", "taken")
	key := must(e.ai.AddSuggestion(aiqueue.Suggestion{Title: "Cells", About: "How a cell works.",
		Steps: []aiqueue.SuggestedStep{{ID: b, Note: "Start here"}, {ID: a, Note: "Then this"}}}))
	other := must(e.ai.AddSuggestion(aiqueue.Suggestion{Title: "Other", Steps: []aiqueue.SuggestedStep{{ID: a}}}))

	list := e.call(t, "GET", "/api/itineraria/suggested", nil, 200)["suggested"].([]any)
	if len(list) != 2 {
		t.Fatalf("%v", list)
	}
	var cells map[string]any
	for _, x := range list {
		if x.(map[string]any)["key"] == key {
			cells = x.(map[string]any)
		}
	}
	steps := cells["steps"].([]any)
	if s0 := steps[0].(map[string]any); s0["id"] != b || s0["title"] != "b" || s0["path"] != "b.md" || s0["note"] != "Start here" {
		t.Fatalf("%v", steps)
	}

	id := e.call(t, "POST", "/api/itineraria/suggested/"+key+"/accept", nil, 200)["id"].(string)
	text := e.call(t, "GET", "/api/notes/"+id, nil, 200)["text"].(string)
	for _, s := range []string{"# Cells", "How a cell works.", "1. [b](../b.md) <!-- styli:id=" + b + " -->", "   Start here", "1. [a](../ideas/a.md) <!-- styli:id=" + a + " -->"} {
		if !strings.Contains(text, s) {
			t.Fatalf("path lacks %q:\n%s", s, text)
		}
	}
	if got := e.itin(t, id); got["title"] != "Cells" || len(entries(got)) != 2 {
		t.Fatalf("%v", got)
	}

	e.call(t, "POST", "/api/itineraria/suggested/"+other+"/dismiss", nil, 204)
	if list := e.call(t, "GET", "/api/itineraria/suggested", nil, 200)["suggested"].([]any); len(list) != 0 {
		t.Fatalf("accepted and dismissed still offered: %v", list)
	}
	e.call(t, "POST", "/api/itineraria/suggested/nope/dismiss", nil, 404)
	e.call(t, "POST", "/api/itineraria/suggested/nope/accept", nil, 404)
}
