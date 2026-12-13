package mobile

import (
	"encoding/json"
	"strings"
	"testing"
)

// The tablet puts, changes and takes away a typed note's cards; the note's own text stays as it was.
func TestTabletCardsOnATypedNote(t *testing.T) {
	c, notes := pathTablet(t, map[string]string{"a.md": "# A\nOne.\n"})
	id := idOf(t, c, "a.md")
	js, err := c.PutCard(id, `{"kind":"todo","text":"Friday","items":[{"text":"Read chapter 4"},{"text":"Email the TA","done":true}]}`, -1)
	if err != nil {
		t.Fatal(err)
	}
	var l struct {
		Cards []struct{ ID, Kind, Text string }
		Open  int
	}
	if json.Unmarshal([]byte(js), &l) != nil || len(l.Cards) != 1 || l.Cards[0].ID == "" || l.Open != 1 {
		t.Fatalf("%s", js)
	}
	if text := read(t, notes, "a.md"); !strings.HasPrefix(text, "# A\nOne.\n") || !strings.Contains(text, "- [ ] Read chapter 4") {
		t.Fatalf("%q", text)
	}
	if js, err = c.RemoveCard(id, l.Cards[0].ID); err != nil || strings.Contains(read(t, notes, "a.md"), "Friday") {
		t.Fatalf("%s %v", js, err)
	}
	if js, err := c.CardsJSON(id); err != nil || !strings.Contains(js, `"cards":[]`) {
		t.Fatalf("%s %v", js, err)
	}
	if _, err := c.PutCard(id, `{"kind":"Not A Kind","text":"x"}`, -1); err == nil {
		t.Fatal("a card that would not read back was saved")
	}
}

// For a notebook the app has open, the app edits the cards file's text itself.
func TestEditCardsText(t *testing.T) {
	text, err := EditCardsText("", `{"kind":"sticky","text":"Ask Dana"}`, -1, "")
	if err != nil || !strings.HasPrefix(text, "<!-- styli:cards -->\n- sticky <!-- styli:card=") || !strings.HasSuffix(text, "  Ask Dana\n") {
		t.Fatalf("%q %v", text, err)
	}
	js, err := CardsTextJSON(text)
	var l struct{ Cards []struct{ ID string } }
	if err != nil || json.Unmarshal([]byte(js), &l) != nil || len(l.Cards) != 1 {
		t.Fatalf("%s %v", js, err)
	}
	if text, err = EditCardsText(text, "", -1, l.Cards[0].ID); err != nil || text != "" {
		t.Fatalf("%q %v", text, err)
	}
	if CardsFileName() != "styli-cards.md" {
		t.Fatal(CardsFileName())
	}
}
