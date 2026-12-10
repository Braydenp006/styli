package aiqueue

import (
	"testing"
	"time"

	"styli/core/internal/settings"
)

// A PDF notebook's preset, named in its note.json, sets its kind; a manual preset holds its pages until asked; the
// notebook's own kind still wins; a preset no longer there falls back to the default kind.
func TestPDFPresetFromNoteJSON(t *testing.T) {
	r := newRig(t, true)
	h := r.set.Hub()
	h.AI.PDFPresets = []settings.PDFPreset{{ID: "lab", Name: "Lab sheets", Kind: "none", Manual: true}, {ID: "book", Name: "Book", Kind: "textbook"}}
	if err := r.set.SetHub(h); err != nil {
		t.Fatal(err)
	}
	r.put("Deck.ink/note.json", `{"title":"Deck","kind":"pdf","made":1700000000000,"preset":"lab"}`)
	r.put("Deck.ink/source.pdf", samplePDF("Cell biology"))
	r.put("Deck.ink/page-001-aaaaaaaaaaaaaaaa.stylog", pdfPageLog(t, 1, 0, true))
	id := r.noteID()
	if h, p := r.count("held"), r.count("pending"); h != 1 || p != 0 {
		t.Fatalf("held %d pending %d: a manual preset waits to be asked", h, p)
	}
	if k := r.q.EffectiveProfile(id, true); k != "none" {
		t.Fatalf("kind %q, want the preset's none", k)
	}
	g, _ := r.v.Get(id)
	if made, preset := r.q.noteInfo(g); made != 1700000000 || preset != "lab" {
		t.Fatalf("note.json read as %d %q", made, preset)
	}

	r.put("Deck.ink/note.json", `{"title":"Deck","kind":"pdf","preset":"book"}`)
	if k := r.q.EffectiveProfile(id, true); k != "textbook" {
		t.Fatalf("kind %q, want the preset's textbook", k)
	}
	if err := r.q.SetProfile(id, "slides"); err != nil {
		t.Fatal(err)
	}
	if k := r.q.EffectiveProfile(id, true); k != "slides" {
		t.Fatalf("kind %q, want the notebook's own slides", k)
	}
	r.q.SetProfile(id, "")
	r.put("Deck.ink/note.json", `{"title":"Deck","kind":"pdf","preset":"gone"}`)
	if k := r.q.EffectiveProfile(id, true); k != "slides" {
		t.Fatalf("kind %q, want the default slides for a preset that is gone", k)
	}

	// Not manual: a written page waits as usual.
	r.put("Deck.ink/page-001-aaaaaaaaaaaaaaaa.stylog", pdfPageLog(t, 1, 0, false))
	r.advance(time.Minute)
	if p := r.count("pending"); p != 1 {
		t.Fatalf("pending %d, want 1 once the preset is not manual", p)
	}
}
