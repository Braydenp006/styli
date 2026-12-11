package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"styli/core/internal/itinerarium"
)

// A path's ending and its quizzes.

// reader starts a chat reader that answers says and sets it as the filing
// reader; asked is what it was last sent.
func (e *tenv) reader(t *testing.T, says string) *string {
	t.Helper()
	asked := new(string)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Messages []struct {
				Content any `json:"content"`
			} `json:"messages"`
		}
		json.NewDecoder(r.Body).Decode(&body)
		b, _ := json.Marshal(body.Messages)
		*asked = string(b)
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"finish_reason": "stop", "message": map[string]string{"content": says}}}})
	}))
	t.Cleanup(srv.Close)
	h := e.set.Hub()
	h.AI.Filing.Server, h.AI.Filing.Model = srv.URL, "test"
	if err := e.set.SetHub(h); err != nil {
		t.Fatal(err)
	}
	return asked
}

func TestEndingAndQuizWithoutAReaderSaySo(t *testing.T) {
	e := newEnv(t)
	id := e.create(t, "a.md", "# A\nText.\n")
	for _, p := range []string{"ending", "quiz"} {
		got := e.call(t, "POST", "/api/itineraria/"+p, map[string]any{"notes": []string{id}}, 409)
		if got["code"] != "no_reader" || !strings.Contains(got["error"].(string), "Settings") {
			t.Fatalf("%s: %v", p, got)
		}
		e.call(t, "POST", "/api/itineraria/"+p, map[string]any{"notes": []string{}}, 400)
	}
}

func TestEndingLeavesOutALockedStop(t *testing.T) {
	e := newEnv(t)
	asked := e.reader(t, "Cells make ATP.\nThe diary is not here.")
	a := e.create(t, "a.md", "# Cells\nMitochondria.\n")
	d := e.create(t, "d.md", "# Diary\nSecret.\n")
	if err := e.ai.SetLocked(d, true); err != nil {
		t.Fatal(err)
	}
	got := e.call(t, "POST", "/api/itineraria/ending", map[string]any{"notes": []string{a, d}}, 200)
	tag, _ := itinerarium.SourceTag(e.v, []string{a})
	if got["text"] != "Cells make ATP.\nThe diary is not here." || got["made"] != tag {
		t.Fatalf("%v (tag %s)", got, tag)
	}
	if skip := got["skip"].([]any); len(skip) != 1 || skip[0] != d {
		t.Fatalf("skip %v", got["skip"])
	}
	if strings.Contains(*asked, "Secret") || !strings.Contains(*asked, "Mitochondria") {
		t.Fatalf("asked %s", *asked)
	}
	// Every stop locked: nothing is sent.
	*asked = ""
	if got := e.call(t, "POST", "/api/itineraria/ending", map[string]any{"notes": []string{d}}, 409); got["code"] != "nothing_to_read" || *asked != "" {
		t.Fatalf("%v, asked %q", got, *asked)
	}
}

func TestQuizComesBackReadyToShow(t *testing.T) {
	e := newEnv(t)
	q := func(n int) string {
		return `{"question":"Q` + string(rune('0'+n)) + `?","choices":["a","b","c","d"],"answer":"C","why":"Because.","note":1}`
	}
	e.reader(t, `{"questions":[`+q(1)+`,`+q(2)+`,`+q(3)+`]}`)
	a := e.create(t, "a.md", "# Cells\nMitochondria.\n")
	got := e.call(t, "POST", "/api/itineraria/quiz", map[string]any{"notes": []string{a}, "focus": a}, 200)
	qs := got["questions"].([]any)
	if len(qs) != 3 {
		t.Fatalf("%v", got)
	}
	for _, x := range qs {
		qq := x.(map[string]any)
		cs := qq["choices"].([]any)
		if len(cs) != 4 || cs[int(qq["answer"].(float64))] != "c" || qq["note"] != a || qq["why"] != "Because." {
			t.Fatalf("question %v", qq)
		}
	}

	e.reader(t, "Sorry, I can't.")
	if got := e.call(t, "POST", "/api/itineraria/quiz", map[string]any{"notes": []string{a}}, 502); got["code"] != "bad_quiz" {
		t.Fatalf("%v", got)
	}
}

// The ending is saved with the path, kept by a save that leaves it out, goes
// stale when a stop changes, and is removed by a save with no text.
func TestEndingIsSavedWithThePath(t *testing.T) {
	e := newEnv(t)
	a := e.create(t, "a.md", "# A\nOne.\n")
	id := e.create(t, "p.md", itinMarker+"# P\n\n1. [A](a.md) <!-- styli:id="+a+" -->\n")
	got := e.itin(t, id)
	if got["ending"] != nil {
		t.Fatalf("a new path has an ending: %v", got["ending"])
	}
	tag, _ := itinerarium.SourceTag(e.v, []string{a})
	entries := got["entries"]
	ver := e.call(t, "PUT", "/api/itineraria/"+id, map[string]any{"title": "P", "entries": entries,
		"ending": map[string]any{"text": "A says one.", "made": tag}, "base": got["version"]}, 200)["version"]
	end := e.itin(t, id)["ending"].(map[string]any)
	if end["text"] != "A says one." || end["made"] != tag || end["stale"] == true {
		t.Fatalf("ending %v", end)
	}
	// A save that knows nothing of the ending keeps it.
	ver = e.call(t, "PUT", "/api/itineraria/"+id, map[string]any{"title": "P2", "entries": entries, "base": ver}, 200)["version"]
	if end := e.itin(t, id)["ending"].(map[string]any); end["text"] != "A says one." {
		t.Fatalf("kept ending %v", end)
	}
	// A stop's text changes: the ending says so.
	v := e.call(t, "GET", "/api/notes/"+a, nil, 200)["version"]
	e.call(t, "PUT", "/api/notes/"+a, map[string]any{"text": "# A\nTwo.\n", "base": v}, 200)
	if end := e.itin(t, id)["ending"].(map[string]any); end["stale"] != true {
		t.Fatalf("stale ending %v", end)
	}
	// An ending with no text is removed.
	e.call(t, "PUT", "/api/itineraria/"+id, map[string]any{"title": "P2", "entries": entries, "ending": map[string]any{"text": ""}, "base": ver}, 200)
	if got := e.itin(t, id); got["ending"] != nil {
		t.Fatalf("removed ending %v", got["ending"])
	}
	// A line that would read as a stop is refused.
	ver = e.itin(t, id)["version"].(string)
	e.call(t, "PUT", "/api/itineraria/"+id, map[string]any{"title": "P2", "entries": entries, "ending": map[string]any{"text": "1. [X](x.md)"}, "base": ver}, 400)
}
