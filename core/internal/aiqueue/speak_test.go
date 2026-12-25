package aiqueue

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"styli/core/internal/reader"
	"styli/core/internal/speak"
)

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
	note, used, err := WriteSpoken(context.Background(), says("To-do list", "# To do\n\n- [ ] Call mom"), "call mom", "", now)
	if err != nil || used != "To-do list" || note != "# To do\n\n- [ ] Call mom\n" || len(asked) != 2 || !strings.Contains(asked[1], "TEMPLATE, To-do list") {
		t.Fatal(note, used, err, asked)
	}
	if _, used, err = WriteSpoken(context.Background(), says("# J"), "call mom", "Journal", now); err != nil || used != "Journal" || len(asked) != 1 {
		t.Fatal(used, err, len(asked)) // a chosen template is not asked about
	}
	long := strings.Repeat("word ", speak.MaxWords)
	if note, _, err = WriteSpoken(context.Background(), says(), long, "", now); err != nil || strings.TrimSpace(note) != strings.TrimSpace(long) {
		t.Fatal("long speech was lost", err)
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
	right := 0
	for _, c := range cases {
		note, used, err := WriteSpoken(context.Background(), ask, c[1], "", time.Now())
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
