package aiqueue

import (
	"context"
	"errors"
	"strings"
	"testing"

	"styli/core/internal/itinerarium"
	"styli/core/internal/settings"
)

func TestOverviewAsksTheFilingReaderAndCleansTheAnswer(t *testing.T) {
	w := newWrig(t, "text")
	e := newEmb(t, []float32{1})
	e.says = []string{"- Bread needs flour, water and time.\n\n\"Kneading builds [gluten](x).\"\n<!-- styli:board -->\n2. Rest it."}
	w.linker(e) // sets e as the filing reader
	w.put("Bread.md", "# Bread\nflour, water, yeast\n")
	w.put("Knead.md", "knead for ten minutes\n")
	a, b := w.groupID("Bread.md"), w.groupID("Knead.md")

	text, made, err := w.q.Overview(context.Background(), []string{a, b})
	if err != nil {
		t.Fatal(err)
	}
	if want := "Bread needs flour, water and time.\nKneading builds gluten.\nRest it."; text != want {
		t.Fatalf("text %q, want %q", text, want)
	}
	if tag, _ := itinerarium.SourceTag(w.v, []string{a, b}); made != tag || made == "" {
		t.Fatalf("made %q, tag %q", made, tag)
	}
	_, asked := e.asked()
	if !strings.Contains(asked, "1. Title: Bread") || !strings.Contains(asked, "knead for ten minutes") {
		t.Fatalf("asked %q", asked)
	}
	if prompt, _ := e.asked(); !strings.Contains(prompt, "overview") {
		t.Fatalf("prompt %q", prompt)
	}

	// The tag moves when a note changes.
	w.put("Knead.md", "knead for twelve minutes\n")
	if tag, _ := itinerarium.SourceTag(w.v, []string{a, b}); tag == made {
		t.Fatal("tag did not change with the note")
	}
}

func TestOverviewNeverSendsALockedNote(t *testing.T) {
	w := newWrig(t, "text")
	e := newEmb(t, []float32{1})
	w.linker(e)
	w.put("Diary.md", "private\n")
	id := w.groupID("Diary.md")
	if err := w.q.SetLocked(id, true); err != nil {
		t.Fatal(err)
	}
	if _, _, err := w.q.Overview(context.Background(), []string{id}); !errors.Is(err, ErrLockedNote) {
		t.Fatalf("err %v", err)
	}
	if e.asks.Load() != 0 {
		t.Fatal("a locked note was sent to the reader")
	}
}

func TestOverviewWithoutAReader(t *testing.T) {
	w := newWrig(t, "text")
	h := w.set.Hub()
	h.AI.Conversion, h.AI.Filing = settings.Reader{}, settings.Reader{}
	if err := w.set.SetHub(h); err != nil {
		t.Fatal(err)
	}
	w.put("A.md", "a\n")
	if _, _, err := w.q.Overview(context.Background(), []string{w.groupID("A.md")}); !errors.Is(err, ErrNoReader) {
		t.Fatalf("err %v", err)
	}
}
