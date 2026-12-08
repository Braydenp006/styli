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

	names, err := r.q.TopicNames([][]string{ids, {ids[0]}})
	if err != nil || len(names) != 2 || names[0] != "" || names[1] != "" {
		t.Fatal(names, err)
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
	names, _ = r.q.TopicNames([][]string{{ids[1], ids[0]}})
	if names[0] != "Cell biology" {
		t.Fatalf("%q", names[0])
	}
	r.q.nameTopics(context.Background())
	if asked.Load() != 1 {
		t.Fatal("named again")
	}

	// A topic that gains a note is a new topic; an unusable answer is kept as no name, and not asked again.
	r.put("Cells.md", "# Cells\n\nWhat cells are.")
	gs, _ = r.v.List()
	three := []string{gs[0].ID, gs[1].ID, gs[2].ID}
	said.Store("<b>" + strings.Repeat("x", 10) + "</b>")
	r.q.TopicNames([][]string{three})
	r.q.nameTopics(context.Background())
	r.q.nameTopics(context.Background())
	if names, _ = r.q.TopicNames([][]string{three}); names[0] != "" || asked.Load() != 2 {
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
