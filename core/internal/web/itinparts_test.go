package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"styli/core/internal/itinerarium"
)

// A piece card's headings and section, and an overview card's text.

func TestPieceHeadingsAndSection(t *testing.T) {
	e := newEnv(t)
	id := e.create(t, "bio/cells.md", "# Cells\nIntro.\n## Krebs cycle\nCitrate.\n## Electron chain\nLast.\n")
	hs := e.call(t, "GET", "/api/notes/"+id+"/headings", nil, 200)["headings"].([]any)
	if len(hs) != 3 || hs[1].(map[string]any)["text"] != "Krebs cycle" || hs[1].(map[string]any)["level"] != 2.0 {
		t.Fatalf("headings %v", hs)
	}
	got := e.call(t, "GET", "/api/notes/"+id+"/section?heading=Krebs%20cycle", nil, 200)
	if got["found"] != true || got["text"] != "## Krebs cycle\nCitrate.\n" {
		t.Fatalf("section %v", got)
	}
	if got := e.call(t, "GET", "/api/notes/"+id+"/section?heading=Gone", nil, 200); got["found"] != false {
		t.Fatalf("a missing heading %v", got)
	}
	e.call(t, "GET", "/api/notes/nope/headings", nil, 404)
}

func TestOverviewWithoutAReaderSaysSo(t *testing.T) {
	e := newEnv(t)
	id := e.create(t, "a.md", "# A\nText.\n")
	got := e.call(t, "POST", "/api/itineraria/overview", map[string]any{"notes": []string{id}}, 409)
	if got["code"] != "no_reader" || !strings.Contains(got["error"].(string), "Settings") {
		t.Fatalf("%v", got)
	}
	e.call(t, "POST", "/api/itineraria/overview", map[string]any{"notes": []string{}}, 400)
}

func TestOverviewAsksTheReader(t *testing.T) {
	e := newEnv(t)
	var asked string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Messages []struct {
				Content any `json:"content"`
			} `json:"messages"`
		}
		json.NewDecoder(r.Body).Decode(&body)
		b, _ := json.Marshal(body.Messages)
		asked = string(b)
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"finish_reason": "stop", "message": map[string]string{"content": "Cells make **ATP**."}}}})
	}))
	t.Cleanup(srv.Close)
	h := e.set.Hub()
	h.AI.Filing.Server, h.AI.Filing.Model = srv.URL, "test"
	if err := e.set.SetHub(h); err != nil {
		t.Fatal(err)
	}
	id := e.create(t, "a.md", "# Cells\nMitochondria.\n")
	got := e.call(t, "POST", "/api/itineraria/overview", map[string]any{"notes": []string{id}}, 200)
	tag, _ := itinerarium.SourceTag(e.v, []string{id})
	if got["text"] != "Cells make ATP." || got["made"] != tag {
		t.Fatalf("%v (tag %s)", got, tag)
	}
	if !strings.Contains(asked, "Mitochondria") {
		t.Fatalf("the note was not sent: %s", asked)
	}

	// A locked note is never sent.
	if err := e.ai.SetLocked(id, true); err != nil {
		t.Fatal(err)
	}
	asked = ""
	if got := e.call(t, "POST", "/api/itineraria/overview", map[string]any{"notes": []string{id}}, 409); got["code"] != "locked" || asked != "" {
		t.Fatalf("%v, asked %q", got, asked)
	}
}

// An overview card says when a note it was written from has changed since.
func TestOverviewCardGoesStale(t *testing.T) {
	e := newEnv(t)
	a := e.create(t, "a.md", "# A\nOne.\n")
	tag, _ := itinerarium.SourceTag(e.v, []string{a})
	src := itinMarker + "# P\n\n1. [A](a.md) <!-- styli:id=" + a + " -->\n\n<!-- styli:board -->\n\n" +
		"- overview <!-- styli:card=o1 at=0,300 made=" + tag + " -->\n  A says one thing.\n  - [A](a.md) <!-- styli:id=" + a + " -->\n"
	id := e.create(t, "p.md", src)
	if c := board(e.itin(t, id))[0]; c["kind"] != "overview" || c["made"] != tag || c["stale"] == true {
		t.Fatalf("fresh card %v", c)
	}
	v := e.call(t, "GET", "/api/notes/"+a, nil, 200)["version"]
	e.call(t, "PUT", "/api/notes/"+a, map[string]any{"text": "# A\nTwo.\n", "base": v}, 200)
	if c := board(e.itin(t, id))[0]; c["stale"] != true {
		t.Fatalf("changed note, card %v", c)
	}
}
