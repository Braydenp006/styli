package aiqueue

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"styli/core/internal/audire"
	"styli/core/internal/settings"
)

func audireRig(t *testing.T) (*wrig, *emb, string) {
	w := newWrig(t, "text")
	e := newEmb(t, []float32{1})
	h := w.set.Hub()
	h.AI.Conversion = settings.Reader{Server: e.URL, Model: "chat"}
	if err := w.set.SetHub(h); err != nil {
		t.Fatal(err)
	}
	w.put("Audire/Dec 13 14.02.md", "# Budget\n- travel\n")
	id := w.groupID("Audire/Dec 13 14.02.md")
	name, err := audire.AddAudio(w.v, id, strings.NewReader("fake audio"))
	if err != nil || name != "Dec 13 14.02.opus" {
		t.Fatal(name, err)
	}
	vtt := audire.FormatVTT([]audire.Cue{
		{Start: 252 * time.Second, End: 256 * time.Second, Speaker: "Person 1", Text: "Q1 numbers are due Friday."},
		{Start: 330 * time.Second, End: 333 * time.Second, Speaker: "You", Text: "Let's halve travel."},
	})
	if err := audire.PutTranscript(w.v, id, name, vtt); err != nil {
		t.Fatal(err)
	}
	return w, e, id
}

func TestFillOutWritesTheSectionOnly(t *testing.T) {
	w, e, id := audireRig(t)
	if err := audire.SetNoteNames(w.v, id, "Dec 13 14.02.opus", audire.Names{"1": "Dana"}); err != nil {
		t.Fatal(err)
	}
	e.says = []string{"### Budget\n- Q1 numbers are due to Dana by Friday. [4:12]\n### travel\n- Halve it. [5:30]"}
	made, err := w.q.FillOut(context.Background(), id, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, asked := e.asked(); !strings.Contains(asked, "MY NOTES:\n# Budget\n- travel") || !strings.Contains(asked, "[4:12] Dana: Q1 numbers") {
		t.Fatalf("asked %q", asked)
	}
	if prompt, _ := e.asked(); !strings.Contains(prompt, "fill out the notes") {
		t.Fatalf("prompt %q", prompt)
	}
	b, _, _ := w.v.ReadNote(id)
	note := string(b)
	if !strings.HasPrefix(note, "# Budget\n- travel\n\n<!-- styli:audire made="+made+" ") ||
		!strings.Contains(note, "- Q1 numbers are due to Dana by Friday. [4:12](Dec%2013%2014.02.opus#t=252)") ||
		!strings.HasSuffix(note, "[5:30](Dec%2013%2014.02.opus#t=330)\n\n<!-- styli:speakers rec=Dec+13+14.02.opus 1=Dana -->\n") {
		t.Fatalf("note:\n%s", note)
	}

	// Edited by hand: not replaced unless forced, and then the edited one is kept in history.
	edited := strings.Replace(note, "by Friday", "by Thursday", 1)
	_, ver, _ := w.v.ReadNote(id)
	if _, err := w.v.WriteNote(id, []byte(edited), ver); err != nil {
		t.Fatal(err)
	}
	e.says = []string{"### Budget\n- again [4:12]"}
	if _, err := w.q.FillOut(context.Background(), id, false); !errors.Is(err, ErrEdited) {
		t.Fatalf("err %v", err)
	}
	if _, err := w.q.FillOut(context.Background(), id, true); err != nil {
		t.Fatal(err)
	}
	b, _, _ = w.v.ReadNote(id)
	if !strings.Contains(string(b), "- again [4:12]") || strings.Contains(string(b), "Thursday") || !strings.HasPrefix(string(b), "# Budget\n- travel\n") {
		t.Fatalf("%s", b)
	}
}

func TestFillOutRespectsTheLockAndNeedsATranscript(t *testing.T) {
	w, e, id := audireRig(t)
	if err := w.q.SetLocked(id, true); err != nil {
		t.Fatal(err)
	}
	if _, err := w.q.FillOut(context.Background(), id, false); !errors.Is(err, ErrLockedNote) {
		t.Fatalf("err %v", err)
	}
	if e.asks.Load() != 0 {
		t.Fatal("a locked note went to the reader")
	}
	w.put("Other.md", "x\n")
	if _, err := w.q.FillOut(context.Background(), w.groupID("Other.md"), false); !errors.Is(err, audire.ErrNoRecording) {
		t.Fatalf("err %v", err)
	}
	other := w.groupID("Other.md")
	if _, err := audire.AddAudio(w.v, other, strings.NewReader("a")); err != nil {
		t.Fatal(err)
	}
	if _, err := w.q.FillOut(context.Background(), other, false); !errors.Is(err, audire.ErrNoTranscript) {
		t.Fatalf("err %v", err)
	}
}

func TestTranscribingAgainReplacesTheTranscript(t *testing.T) {
	w, _, id := audireRig(t)
	vtt := audire.FormatVTT([]audire.Cue{{Start: 0, End: time.Second, Speaker: "You", Text: "better words"}})
	if err := audire.PutTranscript(w.v, id, "Dec 13 14.02.opus", vtt); err != nil {
		t.Fatal(err)
	}
	_, cues, err := audire.ReadTranscript(w.v, id, "Dec 13 14.02.opus")
	if err != nil || len(cues) != 1 || cues[0].Text != "better words" {
		t.Fatal(cues, err)
	}
	g, _ := w.v.Get(id)
	if len(g.Files) != 2 {
		t.Fatalf("files %+v", g.Files)
	}
	if err := audire.PutTranscript(w.v, id, "Nope.opus", vtt); !errors.Is(err, audire.ErrNoRecording) {
		t.Fatal(err)
	}
}
