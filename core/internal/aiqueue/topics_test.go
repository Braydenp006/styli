package aiqueue

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"styli/core/internal/settings"
)

// A topic is named once by the filing reader, in the background, and then known by its notes in any order.
func TestTopicNames(t *testing.T) {
	r := newRig(t, false)
	var asked atomic.Int32
	var said atomic.Value
	said.Store("\"Cell biology.\"\nBecause both are about cells.")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		asked.Add(1)
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"finish_reason": "stop",
			"message": map[string]string{"content": said.Load().(string)}}}})
	}))
	t.Cleanup(srv.Close)
	r.put("Mitosis.md", "# Mitosis\n\nCells divide.")
	r.put("Meiosis.md", "# Meiosis\n\nCells divide twice.")
	gs, _ := r.v.List()
	ids := []string{gs[0].ID, gs[1].ID}

	names, icons, err := r.q.TopicNames([][]string{ids, {ids[0]}})
	if err != nil || len(names) != 2 || names[0] != "" || names[1] != "" || icons[0] != TopicIconPath(TopicIconDefault) {
		t.Fatal(names, icons, err)
	}
	if err := r.q.nameTopics(context.Background()); err != nil || asked.Load() != 0 {
		t.Fatal("asked with no reader set", err, asked.Load())
	}
	h := r.set.Hub()
	h.AI.Filing = settings.Reader{Server: srv.URL + "/v1", Model: "m"}
	r.set.SetHub(h)
	if err := r.q.nameTopics(context.Background()); err != nil || asked.Load() != 1 {
		t.Fatal(err, asked.Load())
	}
	names, icons, _ = r.q.TopicNames([][]string{{ids[1], ids[0]}})
	if names[0] != "Cell biology" || icons[0] != TopicIconPath(TopicIconDefault) {
		t.Fatalf("%q %q", names[0], icons[0]) // the second line was no icon name: the default, and not asked again
	}
	r.q.nameTopics(context.Background())
	if asked.Load() != 1 {
		t.Fatal("named again")
	}

	// A topic named before topics had icons (icon NULL) keeps its name and is asked again, for an icon.
	if _, err := r.q.db.Exec(`UPDATE topic_names SET icon=NULL`); err != nil {
		t.Fatal(err)
	}
	said.Store("Cell biology\n**Flask.**")
	if names, _, _ = r.q.TopicNames([][]string{ids}); names[0] != "Cell biology" {
		t.Fatalf("%q", names[0])
	}
	r.q.nameTopics(context.Background())
	if _, icons, _ = r.q.TopicNames([][]string{ids}); asked.Load() != 2 || icons[0] != TopicIconPath("flask") {
		t.Fatal(asked.Load(), icons[0])
	}
	said.Store("<b>" + strings.Repeat("x", 10) + "</b>")

	// A topic that gains a note is a new topic; an unusable answer is kept as no name, and not asked again.
	r.put("Cells.md", "# Cells\n\nWhat cells are.")
	gs, _ = r.v.List()
	three := []string{gs[0].ID, gs[1].ID, gs[2].ID}
	r.q.TopicNames([][]string{three})
	r.q.nameTopics(context.Background())
	r.q.nameTopics(context.Background())
	if names, _, _ = r.q.TopicNames([][]string{three}); names[0] != "" || asked.Load() != 3 {
		t.Fatal(names, asked.Load())
	}
}

func TestCleanTopicName(t *testing.T) {
	for in, want := range map[string]string{
		"Integer arithmetic":           "Integer arithmetic",
		"  \"Cell   biology.\"  ":      "Cell biology",
		"Topic: Networking\nmore text": "Networking",
		"**Algebra**":                  "Algebra",
		"":                             "",
		"# Heading":                    "",
		strings.Repeat("word ", 20):    "",
	} {
		if got, _ := cleanTopicName(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

func TestTopicIcons(t *testing.T) {
	if !strings.Contains(promptFor("topic"), "{{ICONS}}") {
		t.Fatal("the topic prompt lost its list of icons")
	}
	for in, want := range map[string]string{"flask": "flask", " Icon: Music. ": "music", "`code`": "code", "rocket": "", "": ""} {
		if got := cleanTopicIcon(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
	if TopicIconPath("rocket") != TopicIconPath(TopicIconDefault) || TopicIconPath("") == "" {
		t.Fatal("an unknown icon is not the default")
	}
	for _, n := range TopicIconNames() { // every drawing starts with a move and holds only path letters and numbers
		d := TopicIconPath(n)
		if d[0] != 'M' || strings.Trim(d, "MmLlHhVvCcSsQqAaZz0123456789.,- ") != "" {
			t.Errorf("%s: %q", n, d)
		}
	}
}
