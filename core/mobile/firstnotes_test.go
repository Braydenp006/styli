package mobile

import (
	"encoding/json"
	"strings"
	"testing"

	"styli/core/internal/tour"
	"styli/core/internal/vault"
)

func TestTheFirstNotesAreOnTheNexusWithNoModelAndNoAtrium(t *testing.T) {
	vault.Settle = 0
	notes := t.TempDir()
	c, err := Open(notes, t.TempDir(), "Phone", logs{t}, &openApp{open: map[string]bool{}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	s, err := TourFirstNotes(`{"subject":"Lisbon","know":"trams","do":"book the train","wonder":"is it warm?"}`)
	if err != nil {
		t.Fatal(err)
	}
	var made struct {
		Folder string
		Notes  []tour.FirstNote
	}
	if err := json.Unmarshal([]byte(s), &made); err != nil || made.Folder != "Lisbon" || len(made.Notes) != 3 {
		t.Fatalf("%s %v", s, err)
	}
	var at []string
	for _, n := range made.Notes { // as the app's library does
		at = append(at, made.Folder+"/"+n.Title+".md")
		write(t, notes, at[len(at)-1], n.Text)
	}
	b, _ := json.Marshal(at)
	if err := c.JoinFirstNotes("Lisbon", string(b)); err != nil {
		t.Fatal(err)
	}
	if s, err := c.PathsJSON(); err != nil || !strings.Contains(s, `"stops":3`) {
		t.Fatalf("%s %v", s, err)
	}
	var m hereMap
	if s, err = c.Nexus(); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(s), &m); err != nil || !m.Here || !m.Plain || len(m.Nodes) != 4 || len(m.Edges) != 0 {
		t.Fatalf("the notes and the path are on the map: %s %v", s, err)
	}
}
