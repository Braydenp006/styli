package web

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"styli/core/internal/settings"
)

func TestMarkdownOfANotebook(t *testing.T) {
	e, id := notebookEnv(t)
	url := "/api/notes/" + id + "/markdown"
	if m := e.call(t, "GET", url, nil, 200); m["exists"] != false {
		t.Fatal(m)
	}
	e.call(t, "PUT", url, map[string]any{"text": "x", "base": ""}, 400) // only the reader makes one
	ver := must(e.v.WriteNotebookNote(id, []byte("first"), ""))
	m := e.call(t, "GET", url, nil, 200)
	if m["exists"] != true || m["text"] != "first" || m["version"] != ver {
		t.Fatal(m)
	}
	next := e.call(t, "PUT", url, map[string]any{"text": "second", "base": ver}, 200)["version"]
	e.call(t, "PUT", url, map[string]any{"text": "third", "base": ver}, 409)
	if b, _ := os.ReadFile(filepath.Join(e.root, "Maths/N.ink/N.md")); string(b) != "second" {
		t.Fatalf("%q", b)
	}
	// History, and going back to a version, as for a note.
	var vs struct{ Versions []struct{ ID string } }
	_, b := e.req(t, "GET", "/api/notes/"+id+"/history", nil)
	if err := json.Unmarshal(b, &vs); err != nil || len(vs.Versions) == 0 {
		t.Fatalf("%s", b)
	}
	e.call(t, "PUT", url, map[string]any{"text": "fourth", "base": next, "keep_old": true}, 200)
	ver = e.call(t, "GET", url, nil, 200)["version"].(string)
	hist := must(e.v.History(id))
	old := hist[len(hist)-1].ID
	want := string(must(e.v.ReadVersion(id, old)))
	e.call(t, "POST", "/api/notes/"+id+"/history/"+old+"/restore", map[string]any{"base": ver}, 200)
	if m := e.call(t, "GET", url, nil, 200); m["text"] != want {
		t.Fatal(m, want)
	}
	// A Markdown file taken away by hand is said to be missing, and is not a server error.
	must(0, os.Remove(filepath.Join(e.root, "Maths/N.ink/N.md")))
	ver = e.call(t, "PUT", url, map[string]any{"text": "x", "base": e.mdVersion(t, id)}, 404)["code"].(string)
	if ver != "missing" {
		t.Fatal(ver)
	}
	// A note that is not a notebook has none of this.
	note := e.create(t, "a.md", "text")
	e.call(t, "GET", "/api/notes/"+note+"/markdown", nil, 404)
	e.call(t, "PUT", "/api/notes/"+note+"/markdown", map[string]any{"text": "x", "base": "y"}, 404)
	e.call(t, "POST", "/api/notes/"+note+"/convert", nil, 404)
}

func (e *tenv) mdVersion(t *testing.T, id string) string {
	g := must(e.v.Get(id))
	for _, f := range g.Files {
		if g.Name(f) == "note.md" {
			return f.Version
		}
	}
	return ""
}

func TestMarkdownClashIsOnTheConflictsPage(t *testing.T) {
	e, id := notebookEnv(t)
	text := "a\n<<<<<<< this device\nb\n=======\nc\n>>>>>>> atrium\n"
	ver := must(e.v.WriteNotebookNote(id, []byte(text), ""))
	must(0, e.v.SetConflict(id, true))
	c := e.call(t, "GET", "/api/conflicts", nil, 200)["conflicts"].([]any)[0].(map[string]any)
	if c["text"] != text || c["version"] != ver || c["notebook"] != true {
		t.Fatal(c)
	}
	e.call(t, "PUT", "/api/notes/"+id+"/markdown", map[string]any{"text": "a\nb\n", "base": ver, "settle": true}, 200)
	c = e.call(t, "GET", "/api/conflicts", nil, 200)["conflicts"].([]any)[0].(map[string]any)
	if c["text"] != "" { // its pages are still to be settled
		t.Fatal(c)
	}
}

func TestConvertFromTheWeb(t *testing.T) {
	e, id := notebookEnv(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": "read"}}}})
	}))
	defer srv.Close()
	if m := e.call(t, "GET", "/api/ai", nil, 200); m["reader"] != false || m["held"] != 1.0 {
		t.Fatal(m)
	}
	e.call(t, "POST", "/api/ai/convert-all", nil, 409)
	e.call(t, "POST", "/api/notes/"+id+"/convert", nil, 409)
	// Saving the rest of the settings leaves the reader alone.
	h := e.set.Hub()
	h.AI.Conversion = settings.Reader{Server: srv.URL, Model: "m"}
	e.call(t, "PUT", "/api/settings/hub", h, 200)
	e.call(t, "PUT", "/api/settings/hub", map[string]any{"name": "Home"}, 200)
	if e.set.Hub().AI.Conversion.Server != srv.URL {
		t.Fatal("the reader was lost")
	}
	if m := e.call(t, "POST", "/api/ai/convert-all", nil, 200); m["total"] != 2.0 || m["done"] != 0.0 || m["converting"] != true {
		t.Fatal(m)
	}
	if m := e.call(t, "POST", "/api/ai/stop", nil, 200); m["total"] != 0.0 || m["held"] != 1.0 || m["converting"] != false {
		t.Fatal(m)
	}
	e.call(t, "POST", "/api/ai/convert-all", nil, 200)
	if m := e.call(t, "GET", "/api/notes/"+id+"/convert", nil, 200); m["converting"] != true || m["total"] != 2.0 {
		t.Fatal(m)
	}
	if m := e.call(t, "POST", "/api/notes/"+id+"/convert/later", nil, 200); m["converting"] != false || m["waiting"] != true {
		t.Fatal(m)
	}
	e.call(t, "POST", "/api/notes/"+id+"/convert", nil, 200)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { e.ai.Run(ctx); close(done) }()
	defer func() { cancel(); <-done }()
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		if m := e.call(t, "GET", "/api/notes/"+id+"/markdown", nil, 200); m["exists"] == true {
			if !strings.Contains(m["text"].(string), "read") {
				t.Fatal(m)
			}
			return
		}
	}
	t.Fatal("never written")
}

func TestReaderCallsNeedASignIn(t *testing.T) {
	e, id := notebookEnv(t)
	for _, c := range [][2]string{{"GET", "/api/ai"}, {"POST", "/api/ai/convert-all"}, {"POST", "/api/ai/stop"}, {"GET", "/api/notes/" + id + "/markdown"}, {"PUT", "/api/notes/" + id + "/markdown"},
		{"GET", "/api/notes/" + id + "/convert"}, {"POST", "/api/notes/" + id + "/convert"}, {"POST", "/api/notes/" + id + "/convert/later"}} {
		if resp, _ := e.as(t, "", c[0], c[1], nil); resp.StatusCode != 401 {
			t.Errorf("%s %s: %d", c[0], c[1], resp.StatusCode)
		}
	}
}

func TestLockANotebookFromTheWeb(t *testing.T) {
	e, id := notebookEnv(t)
	url := "/api/notes/" + id + "/ai-lock"
	if m := e.call(t, "PUT", url, map[string]any{"locked": true}, 200); m["locked"] != true {
		t.Fatal(m)
	}
	if m := e.call(t, "GET", "/api/notes/"+id+"/convert", nil, 200); m["locked"] != true {
		t.Fatal(m)
	}
	if m := e.call(t, "PUT", url, map[string]any{"locked": false}, 200); m["locked"] != nil {
		t.Fatal(m)
	}
	e.call(t, "PUT", "/api/notes/"+e.create(t, "a.md", "x")+"/ai-lock", map[string]any{"locked": true}, 404)
}

func TestProfileOfANotebookFromTheWeb(t *testing.T) {
	e, id := notebookEnv(t)
	url := "/api/notes/" + id + "/ai-profile"
	if m := e.call(t, "PUT", url, map[string]any{"profile": "slides"}, 200); m["profile"] != "slides" {
		t.Fatal(m)
	}
	e.call(t, "PUT", url, map[string]any{"profile": "nonsense"}, 400)
	if m := e.call(t, "PUT", url, map[string]any{"profile": ""}, 200); m["profile"] != nil {
		t.Fatal(m)
	}
}

func TestPinAndMovesFromTheWeb(t *testing.T) {
	e, id := notebookEnv(t)
	if m := e.call(t, "PUT", "/api/notes/"+id+"/ai-pin", map[string]any{"pinned": true}, 200); m["pinned"] != true {
		t.Fatal(m)
	}
	if m := e.call(t, "GET", "/api/ai/moves", nil, 200); m["moves"] == nil {
		t.Fatal(m)
	}
	e.call(t, "POST", "/api/ai/moves/999/undo", nil, 409)
	e.call(t, "POST", "/api/ai/moves/x/undo", nil, 400)
}

func TestRelatedFromTheWeb(t *testing.T) {
	e, id := notebookEnv(t)
	m := e.call(t, "GET", "/api/notes/"+id+"/related", nil, 200)
	if r, ok := m["related"].([]any); !ok || len(r) != 0 {
		t.Fatal(m)
	}
	other := e.create(t, "b.md", "text")
	e.call(t, "POST", "/api/notes/"+id+"/related/"+other+"/dismiss", nil, 200)
	e.call(t, "POST", "/api/notes/"+id+"/related/nope/dismiss", nil, 404)
}

func TestNexusFromTheWeb(t *testing.T) {
	e, id := notebookEnv(t)
	e.create(t, "b.md", "text")
	m := e.call(t, "GET", "/api/nexus", nil, 200)
	nodes, _ := m["nodes"].([]any)
	if len(nodes) < 2 || m["edges"] == nil {
		t.Fatal(m)
	}
	_ = id
}

func TestNexusTopicsFromTheWeb(t *testing.T) {
	e, id := notebookEnv(t)
	m := e.call(t, "POST", "/api/nexus/topics", map[string]any{"topics": [][]string{{id, "other"}, {id}}}, 200)
	names, _ := m["names"].([]any)
	if len(names) != 2 || names[0] != "" || names[1] != "" { // not named yet: the queue names them later
		t.Fatal(m)
	}
	e.call(t, "POST", "/api/nexus/topics", "nonsense", 400)
}

func TestLinkNowFromTheWeb(t *testing.T) {
	e, _ := notebookEnv(t)
	e.call(t, "POST", "/api/ai/link-now", nil, 409) // the linker is off
}

// The map's layout is saved for known notes only, comes back with the nodes, and is refused out of range.
func TestNexusLayoutFromTheWeb(t *testing.T) {
	e, id := notebookEnv(t)
	e.call(t, "PUT", "/api/nexus/layout", map[string]any{"positions": map[string]any{id: []float64{12.5, -3, 0.75}, "gone": []float64{1, 1}}}, 200)
	m := e.call(t, "GET", "/api/nexus", nil, 200)
	nodes, _ := m["nodes"].([]any)
	found := false
	for _, n := range nodes {
		nd := n.(map[string]any)
		if nd["id"] == id {
			found = nd["x"] == 12.5 && nd["y"] == -3.0 && nd["tone"] == 0.75
		} else if nd["x"] != nil {
			t.Fatal("a note never placed has a position", nd)
		}
	}
	if !found {
		t.Fatal(nodes)
	}
	e.call(t, "PUT", "/api/nexus/layout", map[string]any{"positions": map[string]any{id: []float64{2e6, 0}}}, 400)
	e.call(t, "PUT", "/api/nexus/layout", map[string]any{"positions": map[string]any{id: []float64{1, 1, 2}}}, 400)
	e.call(t, "PUT", "/api/nexus/layout", map[string]any{"positions": map[string]any{id: []float64{1}}}, 400)
	e.call(t, "PUT", "/api/nexus/layout", map[string]any{"positions": map[string]any{id: []float64{1, 2}}}, 200) // no tone
	e.call(t, "PUT", "/api/nexus/layout", "nonsense", 400)
}
