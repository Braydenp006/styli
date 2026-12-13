package aiqueue

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"styli/core/internal/paths"
	"styli/core/internal/settings"
)

func TestOverviewLeavesOutLockedNotesAndCleansTheAnswer(t *testing.T) {
	w := newWrig(t, "text")
	e := newEmb(t, []float32{1})
	e.says = []string{"# Overview\n- Bread needs flour.\n1. Kneading builds **gluten**.\n<!-- styli:path -->"}
	w.linker(e)
	w.put("Bread.md", "# Bread\nflour, water, yeast\n")
	w.put("Diary.md", "private thoughts\n")
	w.put("Knead.md", "knead for ten minutes\n")
	a, d, k := w.groupID("Bread.md"), w.groupID("Diary.md"), w.groupID("Knead.md")
	if err := w.q.SetLocked(d, true); err != nil {
		t.Fatal(err)
	}

	text, made, skip, err := w.q.PathOverview(context.Background(), []string{a, d, k, "gone"})
	if err != nil {
		t.Fatal(err)
	}
	if want := "Overview\nBread needs flour.\nKneading builds gluten."; text != want {
		t.Fatalf("text %q, want %q", text, want)
	}
	if !reflect.DeepEqual(skip, []string{d, "gone"}) {
		t.Fatalf("skip %v", skip)
	}
	if tag, _ := paths.SourceTag(w.v, []string{a, k}); made != tag {
		t.Fatalf("made %q, tag %q", made, tag)
	}
	prompt, asked := e.asked()
	if strings.Contains(asked, "private") || !strings.Contains(asked, "1. Title: Bread") || !strings.Contains(asked, "2. Title: Knead") {
		t.Fatalf("asked %q", asked)
	}
	if !strings.Contains(prompt, "overview of the path") {
		t.Fatalf("prompt %q", prompt)
	}
}

func TestOverviewWithEveryNoteLocked(t *testing.T) {
	w := newWrig(t, "text")
	e := newEmb(t, []float32{1})
	w.linker(e)
	w.put("Diary.md", "private\n")
	id := w.groupID("Diary.md")
	if err := w.q.SetLocked(id, true); err != nil {
		t.Fatal(err)
	}
	if _, _, skip, err := w.q.PathOverview(context.Background(), []string{id}); !errors.Is(err, ErrNothingToRead) || len(skip) != 1 {
		t.Fatalf("err %v, skip %v", err, skip)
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
	id := w.groupID("A.md")
	if _, _, _, err := w.q.PathOverview(context.Background(), []string{id}); !errors.Is(err, ErrNoReader) {
		t.Fatalf("overview err %v", err)
	}
}

func TestShareGivesEveryNoteSomeText(t *testing.T) {
	if share(24000, 4) != 6000 || share(24000, 60) != minNoteText || share(100, 0) != 100 {
		t.Fatal(share(24000, 4), share(24000, 60))
	}
}
