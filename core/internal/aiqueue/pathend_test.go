package aiqueue

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"styli/core/internal/itinerarium"
	"styli/core/internal/settings"
)

func TestEndingLeavesOutLockedNotesAndCleansTheAnswer(t *testing.T) {
	w := newWrig(t, "text")
	e := newEmb(t, []float32{1})
	e.says = []string{"# Ending\n- Bread needs flour.\n1. Kneading builds **gluten**.\n<!-- styli:board -->"}
	w.linker(e)
	w.put("Bread.md", "# Bread\nflour, water, yeast\n")
	w.put("Diary.md", "private thoughts\n")
	w.put("Knead.md", "knead for ten minutes\n")
	a, d, k := w.groupID("Bread.md"), w.groupID("Diary.md"), w.groupID("Knead.md")
	if err := w.q.SetLocked(d, true); err != nil {
		t.Fatal(err)
	}

	text, made, skip, err := w.q.Ending(context.Background(), []string{a, d, k, "gone"})
	if err != nil {
		t.Fatal(err)
	}
	if want := "Ending\nBread needs flour.\nKneading builds gluten."; text != want {
		t.Fatalf("text %q, want %q", text, want)
	}
	if !reflect.DeepEqual(skip, []string{d, "gone"}) {
		t.Fatalf("skip %v", skip)
	}
	if tag, _ := itinerarium.SourceTag(w.v, []string{a, k}); made != tag {
		t.Fatalf("made %q, tag %q", made, tag)
	}
	prompt, asked := e.asked()
	if strings.Contains(asked, "private") || !strings.Contains(asked, "1. Title: Bread") || !strings.Contains(asked, "2. Title: Knead") {
		t.Fatalf("asked %q", asked)
	}
	if !strings.Contains(prompt, "ending of the path") {
		t.Fatalf("prompt %q", prompt)
	}
}

func TestEndingWithEveryNoteLocked(t *testing.T) {
	w := newWrig(t, "text")
	e := newEmb(t, []float32{1})
	w.linker(e)
	w.put("Diary.md", "private\n")
	id := w.groupID("Diary.md")
	if err := w.q.SetLocked(id, true); err != nil {
		t.Fatal(err)
	}
	if _, _, skip, err := w.q.Ending(context.Background(), []string{id}); !errors.Is(err, ErrNothingToRead) || len(skip) != 1 {
		t.Fatalf("err %v, skip %v", err, skip)
	}
	if _, _, err := w.q.Quiz(context.Background(), []string{id}, id); !errors.Is(err, ErrNothingToRead) {
		t.Fatalf("quiz err %v", err)
	}
	if e.asks.Load() != 0 {
		t.Fatal("a locked note was sent to the reader")
	}
}

func TestEndingAndQuizWithoutAReader(t *testing.T) {
	w := newWrig(t, "text")
	h := w.set.Hub()
	h.AI.Conversion, h.AI.Filing = settings.Reader{}, settings.Reader{}
	if err := w.set.SetHub(h); err != nil {
		t.Fatal(err)
	}
	w.put("A.md", "a\n")
	id := w.groupID("A.md")
	if _, _, _, err := w.q.Ending(context.Background(), []string{id}); !errors.Is(err, ErrNoReader) {
		t.Fatalf("ending err %v", err)
	}
	if _, _, err := w.q.Quiz(context.Background(), []string{id}, ""); !errors.Is(err, ErrNoReader) {
		t.Fatalf("quiz err %v", err)
	}
}

const quizAnswer = "Here is your quiz:\n```json\n" + `{"questions":[
 {"question":"What does yeast make?","choices":["Gas","Salt","Flour","Ice"],"answer":"A","why":"It makes **gas**.","note":1},
 {"question":"How long to knead?","choices":["1 minute","10 minutes","1 hour","1 day"],"answer":"b","why":"The note says ten.","note":2},
 {"question":"Bad: three choices","choices":["a","b","c"],"answer":"A"},
 {"question":"Bad: same choice twice","choices":["a","A","c","d"],"answer":"A"},
 {"question":"Bad: no answer","choices":["a","b","c","d"],"answer":"E"},
 {"question":"What builds gluten?","choices":["Resting","Kneading","Baking","Cooling"],"answer":"B) Kneading","note":9},
 {"question":"What goes in bread?","choices":["Flour","Sand","Glass","Air"],"answer":"A","note":1}
]}` + "\n```"

func TestQuizKeepsOnlyQuestionsThatCanBeUsed(t *testing.T) {
	reverse := func(n int, swap func(i, j int)) {
		for i := 0; i < n/2; i++ {
			swap(i, n-1-i)
		}
	}
	got := quizFrom(quizAnswer, []string{"bread", "knead"}, reverse)
	if len(got) != 4 {
		t.Fatalf("%d questions: %+v", len(got), got)
	}
	want := []struct {
		right, note string
	}{{"Gas", "bread"}, {"10 minutes", "knead"}, {"Kneading", ""}, {"Flour", "bread"}}
	for i, w := range want {
		q := got[i]
		if q.Choices[q.Answer] != w.right || q.Note != w.note {
			t.Errorf("question %d: right %q (want %q), note %q (want %q)", i, q.Choices[q.Answer], w.right, q.Note, w.note)
		}
	}
	if got[0].Choices[0] != "Ice" || got[0].Why != "It makes gas." {
		t.Errorf("choices not shuffled or why not cleaned: %+v", got[0])
	}
	if quizFrom("I can't do that.", nil, reverse) != nil || quizFrom("{not json}", nil, reverse) != nil {
		t.Error("an answer with no quiz gave questions")
	}
}

func TestQuizAsksAboutTheStopAndTheOnesBefore(t *testing.T) {
	w := newWrig(t, "text")
	e := newEmb(t, []float32{1})
	e.says = []string{quizAnswer}
	w.linker(e)
	w.put("Bread.md", "# Bread\nflour, water, yeast\n")
	w.put("Knead.md", "knead for ten minutes\n")
	a, k := w.groupID("Bread.md"), w.groupID("Knead.md")
	qs, skip, err := w.q.Quiz(context.Background(), []string{a, k}, k)
	if err != nil {
		t.Fatal(err)
	}
	if len(qs) != 4 || len(skip) != 0 || qs[1].Note != k {
		t.Fatalf("questions %+v, skip %v", qs, skip)
	}
	for _, q := range qs {
		if len(q.Choices) != 4 || q.Answer < 0 || q.Answer > 3 {
			t.Fatalf("question %+v", q)
		}
	}
	prompt, asked := e.asked()
	if !strings.Contains(asked, "2. Title: Knead.md (the stop they are at)") || !strings.Contains(asked, "1. Title: Bread.md\n") {
		t.Fatalf("asked %q", asked)
	}
	if !strings.Contains(prompt, "multiple-choice") {
		t.Fatalf("prompt %q", prompt)
	}

	// An answer with too few good questions is not given.
	e.says = []string{`{"questions":[{"question":"Only one","choices":["a","b","c","d"],"answer":"A"}]}`}
	if _, _, err := w.q.Quiz(context.Background(), []string{a, k}, ""); !errors.Is(err, ErrBadQuiz) {
		t.Fatalf("err %v", err)
	}
}

func TestShareGivesEveryNoteSomeText(t *testing.T) {
	if share(24000, 4) != 6000 || share(24000, 60) != minNoteText || share(100, 0) != 100 {
		t.Fatal(share(24000, 4), share(24000, 60))
	}
}
