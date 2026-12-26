package aiqueue

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"styli/core/internal/reader"
	"styli/core/internal/speak"
)

// pickAndWrite is what filling out does with a spoken note.
func pickAndWrite(ask func(context.Context, string, string) (string, error), ts []speak.Template, words, chosen string, now time.Time) (note, used string, err error) {
	t, _, err := pickSpoken(context.Background(), ask, ts, words, chosen)
	if err != nil || t.IsMeeting() {
		return "", t.Name, err
	}
	return WriteSpoken(context.Background(), ask, t, words, now)
}

func TestWriteSpoken(t *testing.T) {
	now := time.Date(2026, 12, 25, 9, 0, 0, 0, time.UTC)
	var asked []string
	says := func(answers ...string) func(context.Context, string, string) (string, error) {
		asked = nil
		return func(_ context.Context, system, user string) (string, error) {
			asked = append(asked, system+user)
			return answers[len(asked)-1], nil
		}
	}
	note, used, err := pickAndWrite(says("To-do list", "# To do\n\n- [ ] Call mom"), speak.Templates(), "call mom", "", now)
	if err != nil || used != "To-do list" || note != "# To do\n\n- [ ] Call mom\n" || len(asked) != 2 || !strings.Contains(asked[1], "TEMPLATE, To-do list") {
		t.Fatal(note, used, err, asked)
	}
	if _, used, err = pickAndWrite(says("# J"), speak.Templates(), "call mom", "Journal", now); err != nil || used != "Journal" || len(asked) != 1 {
		t.Fatal(used, err, len(asked)) // a chosen template is not asked about
	}
	long := strings.Repeat("word ", speak.MaxWords)
	if note, _, err = pickAndWrite(says(), speak.Templates(), long, "Journal", now); err != nil || strings.TrimSpace(note) != strings.TrimSpace(long) {
		t.Fatal("long speech was lost", err)
	}
	for _, c := range []struct{ words, answer string }{{long, ""}, {"hello all", "Meeting"}, {"hello all", "I can't tell"}} {
		if _, used, err = pickAndWrite(says(c.answer), speak.Templates(), c.words, "", now); err != nil || used != speak.Meeting {
			t.Fatal(c.answer, used, err)
		}
	}
}

// TestSpeakOnAReader writes sample speech with a real reader, to try a prompt or a model: STYLI_SPEAK_READER is its
// address and STYLI_SPEAK_CASES a JSON file of [template, what is said] pairs.
func TestSpeakOnAReader(t *testing.T) {
	server := os.Getenv("STYLI_SPEAK_READER")
	if server == "" {
		t.Skip("STYLI_SPEAK_READER is not set")
	}
	b, err := os.ReadFile(os.Getenv("STYLI_SPEAK_CASES"))
	var cases [][2]string
	if err != nil || json.Unmarshal(b, &cases) != nil {
		t.Fatal("STYLI_SPEAK_CASES can't be read", err)
	}
	ask := func(ctx context.Context, system, user string) (string, error) {
		return reader.Client{}.Ask(ctx, reader.Config{Server: server, Model: "test"}, system, user)
	}
	own, _ := speak.Custom("Client visit", "# {{title}}, {{date}}\n\n## Who was there\n\n## What they want\n\n## Budget\n\n## Next steps\n- [ ] \n")
	ts := append([]speak.Template{own}, speak.Templates()...)
	right := 0
	for _, c := range cases {
		note, used, err := pickAndWrite(ask, ts, c[1], "", time.Now())
		if err != nil {
			t.Fatal(err)
		}
		if used == c[0] {
			right++
		}
		t.Logf("SAID: %s\nWANTED %s, PICKED %s\n%s", c[1], c[0], used, note)
	}
	t.Logf("%d of %d templates picked right", right, len(cases))
}

// TestSpeakIntoTablesOnAReader is TestSpeakOnAReader for a table and a list.
func TestSpeakIntoTablesOnAReader(t *testing.T) {
	server := os.Getenv("STYLI_SPEAK_READER")
	if server == "" {
		t.Skip("STYLI_SPEAK_READER is not set")
	}
	ask := func(ctx context.Context, system, user string) (string, error) {
		return reader.Client{}.Ask(ctx, reader.Config{Server: server, Model: "test"}, system, user)
	}
	for _, c := range []struct {
		words string
		place speak.Place
	}{
		{"okay Thursday I did eight to five with an hour for lunch at the Smith job and Friday seven to noon same job", speak.Place{Head: "| Date | Start | End | Break | Job | Total |"}},
		{"there's a maple that's about nine meters and it looks healthy, and a birch, five meters, that has some rot", speak.Place{Head: "| Tree | Height | Condition |"}},
		{"add batteries, a tarp, and um the big flashlight", speak.Place{List: true}},
	} {
		a, err := AddSpoken(context.Background(), ask, speak.Templates(), c.words, c.place, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("SAID: %s\nROWS %q\nITEMS %q", c.words, a.Rows, a.Items)
	}
}

func TestTheAtriumLeavesLockedNotesOutOfWhatIsSpoken(t *testing.T) {
	w, e, id := audireRig(t)
	w.put("Templates/Secret.md", "# My secret form\n")
	secret := w.groupID("Templates/Secret.md")
	if err := w.q.SetLocked(secret, true); err != nil {
		t.Fatal(err)
	}
	e.says = []string{"Plain note", "# Milk\n\nBuy milk."}
	add, err := w.q.AddSpoken(context.Background(), id, "buy milk", speak.Place{})
	if err != nil || add.Text != "Buy milk.\n" {
		t.Fatalf("%+v %v", add, err)
	}
	if _, asked := e.asked(); strings.Contains(asked, "ecret") {
		t.Fatal("a locked template went to the reader")
	}
	if err := w.q.SetLocked(id, true); err != nil {
		t.Fatal(err)
	}
	if _, err := w.q.AddSpoken(context.Background(), id, "buy milk", speak.Place{}); !errors.Is(err, ErrLockedNote) {
		t.Fatal(err)
	}
}
