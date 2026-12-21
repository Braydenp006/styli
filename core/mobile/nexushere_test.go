package mobile

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"styli/core/internal/vault"
)

// topicEmbedder puts a note about the sea and a note about stars far apart, and alike notes together. It counts how
// often the model is asked, so the kept vectors can be seen at work.
type topicEmbedder struct{ asked int }

func (p *topicEmbedder) Complete(_, _, _, _, _ string) (string, error) { return "", nil }
func (p *topicEmbedder) Embed(_ string, text string) (string, error) {
	p.asked++
	switch {
	case strings.Contains(text, "sea"):
		return "[1,0.1,0]", nil
	case strings.Contains(text, "star"):
		return "[0,1,0.1]", nil
	}
	return "[0,0,1]", nil
}

func TestTheNexusAndRelatedWorkOnThisDeviceWithNoAtrium(t *testing.T) {
	vault.Settle = 0
	notes, cfg := t.TempDir(), t.TempDir()
	write(t, notes, "Ocean/Tides.md", "the sea rises twice a day")
	write(t, notes, "Ocean/Waves.md", "waves on the sea")
	write(t, notes, "Sky/Stars.md", "every star we saw")
	write(t, notes, "Sky/Night.md", "a star chart for the night")
	write(t, notes, "Maths/N.ink/page-001.stylog", oneStroke(t))
	write(t, notes, "Maths/N.ink/note.json", `{"title":"N","kind":"ink","made":1}`)
	c, err := Open(notes, cfg, "Phone", logs{t}, &openApp{open: map[string]bool{}})
	if err != nil {
		t.Fatal(err)
	}
	c.v.SetNotebooks(true)
	t.Cleanup(c.Close)
	if _, _, err := c.v.Rescan(); err != nil {
		t.Fatal(err)
	}
	if c.Paired() {
		t.Fatal("a new device is not paired")
	}
	model := filepath.Join(t.TempDir(), "m.gguf")
	write(t, filepath.Dir(model), "m.gguf", "GGUF a sample model")
	if err := c.UseCustomLocalModel("embedding", model, ""); err != nil {
		t.Fatal(err)
	}
	if err := c.SetLocalAITask("embedding", true, "inapp", "", "", ""); err != nil {
		t.Fatal(err)
	}
	r := &topicEmbedder{}
	c.SetNativeAIRunner(r)

	s, err := c.Nexus()
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		Nodes []struct {
			ID, Title, Folder, Kind string
			Topic                   int
		}
		Edges  []struct{ A, B int }
		Topics []struct{ Name string }
		Here   bool
	}
	if err := json.Unmarshal([]byte(s), &m); err != nil {
		t.Fatal(err)
	}
	if !m.Here || len(m.Nodes) != 5 {
		t.Fatalf("map: %s", s)
	}
	at := map[string]int{}
	for i, n := range m.Nodes {
		at[n.Title] = i
	}
	linked := map[[2]string]bool{}
	for _, e := range m.Edges {
		a, b := m.Nodes[e.A].Title, m.Nodes[e.B].Title
		linked[[2]string{a, b}], linked[[2]string{b, a}] = true, true
	}
	if !linked[[2]string{"Tides", "Waves"}] || !linked[[2]string{"Stars", "Night"}] || linked[[2]string{"Tides", "Stars"}] {
		t.Fatalf("links: %v", linked)
	}
	if n := m.Nodes[at["N"]]; n.Kind != "notebook" || n.Topic != -1 {
		t.Fatalf("an unconverted notebook is on the map with no links: %+v", n)
	}
	names := map[string]bool{}
	for _, tp := range m.Topics {
		names[tp.Name] = true
	}
	if !names["Ocean"] || !names["Sky"] {
		t.Fatalf("topics are named after their folder: %v", m.Topics)
	}

	asked := r.asked
	again, err := c.Nexus()
	if err != nil || r.asked != asked {
		t.Fatalf("the second look reads no note again: asked %d then %d (%v)", asked, r.asked, err)
	}
	if again != s {
		t.Fatal("the map keeps its shape between looks")
	}

	id, _ := c.IDForPath("Ocean/Tides.md")
	rel, err := c.Related(id)
	if err != nil || !strings.Contains(rel, `"title":"Waves"`) || strings.Contains(rel, "Stars") {
		t.Fatalf("related: %s %v", rel, err)
	}
	nb, _ := c.IDForPath("Maths/N.ink")
	if _, err := c.Related(nb); err == nil || !strings.Contains(err.Error(), "Convert it first") {
		t.Fatalf("a notebook with no text says so: %v", err)
	}
	hits, err := c.SearchMeaning("the sea")
	if err != nil || !strings.Contains(hits, "Ocean/Tides.md") || strings.Contains(hits, "Sky/") {
		t.Fatalf("search: %s %v", hits, err)
	}
}
