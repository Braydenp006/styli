package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"styli/core/internal/paths"
)

// A path's overview.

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

func TestOverviewWithoutAReaderSaysSo(t *testing.T) {
	e := newEnv(t)
	id := e.create(t, "a.md", "# A\nText.\n")
	got := e.call(t, "POST", "/api/paths/overview", map[string]any{"notes": []string{id}}, 409)
	if got["code"] != "no_reader" || !strings.Contains(got["error"].(string), "Settings") {
		t.Fatalf("%v", got)
	}
	e.call(t, "POST", "/api/paths/overview", map[string]any{"notes": []string{}}, 400)
}

func TestOverviewLeavesOutALockedStop(t *testing.T) {
	e := newEnv(t)
	asked := e.reader(t, "Cells make ATP.\nThe diary is not here.")
	a := e.create(t, "a.md", "# Cells\nMitochondria.\n")
	d := e.create(t, "d.md", "# Diary\nSecret.\n")
	if err := e.ai.SetLocked(d, true); err != nil {
		t.Fatal(err)
	}
	got := e.call(t, "POST", "/api/paths/overview", map[string]any{"notes": []string{a, d}}, 200)
	tag, _ := paths.SourceTag(e.v, []string{a})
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
	if got := e.call(t, "POST", "/api/paths/overview", map[string]any{"notes": []string{d}}, 409); got["code"] != "nothing_to_read" || *asked != "" {
		t.Fatalf("%v, asked %q", got, *asked)
	}
}

// The overview is saved with the path, kept by a save that leaves it out, goes
// stale when a stop changes, and is removed by a save with no text.
func TestOverviewIsSavedWithThePath(t *testing.T) {
	e := newEnv(t)
	a := e.create(t, "a.md", "# A\nOne.\n")
	id := e.create(t, "p.md", pathMarker+"# P\n\n1. [A](a.md) <!-- styli:id="+a+" -->\n")
	got := e.openPath(t, id)
	if got["overview"] != nil {
		t.Fatalf("a new path has an overview: %v", got["overview"])
	}
	tag, _ := paths.SourceTag(e.v, []string{a})
	entries := got["entries"]
	ver := e.call(t, "PUT", "/api/paths/"+id, map[string]any{"title": "P", "entries": entries,
		"overview": map[string]any{"text": "A says one.", "made": tag}, "base": got["version"]}, 200)["version"]
	ov := e.openPath(t, id)["overview"].(map[string]any)
	if ov["text"] != "A says one." || ov["made"] != tag || ov["stale"] == true {
		t.Fatalf("overview %v", ov)
	}
	// A save that knows nothing of the overview keeps it.
	ver = e.call(t, "PUT", "/api/paths/"+id, map[string]any{"title": "P2", "entries": entries, "base": ver}, 200)["version"]
	if ov := e.openPath(t, id)["overview"].(map[string]any); ov["text"] != "A says one." {
		t.Fatalf("kept overview %v", ov)
	}
	// A stop's text changes: the overview says so.
	v := e.call(t, "GET", "/api/notes/"+a, nil, 200)["version"]
	e.call(t, "PUT", "/api/notes/"+a, map[string]any{"text": "# A\nTwo.\n", "base": v}, 200)
	if ov := e.openPath(t, id)["overview"].(map[string]any); ov["stale"] != true {
		t.Fatalf("stale overview %v", ov)
	}
	// An overview with no text is removed.
	e.call(t, "PUT", "/api/paths/"+id, map[string]any{"title": "P2", "entries": entries, "overview": map[string]any{"text": ""}, "base": ver}, 200)
	if got := e.openPath(t, id); got["overview"] != nil {
		t.Fatalf("removed overview %v", got["overview"])
	}
	// A line that would read as a stop is refused.
	ver = e.openPath(t, id)["version"].(string)
	e.call(t, "PUT", "/api/paths/"+id, map[string]any{"title": "P2", "entries": entries, "overview": map[string]any{"text": "1. [X](x.md)"}, "base": ver}, 400)
}
