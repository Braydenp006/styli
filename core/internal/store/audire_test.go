package store

import (
	"strings"
	"testing"
	"time"

	"styli/core/internal/audire"
)

// Search finds a recorded note by what was said in it, not only by what was typed.
func TestTranscriptsAreSearched(t *testing.T) {
	v, s := newVault(t), newStore(t)
	g := must(v.CreateNote("Audire/Dec 13 14.02.md", []byte("# Standup\n")))
	name := must(audire.AddAudio(v, g.ID, strings.NewReader("audio")))
	vtt := audire.FormatVTT([]audire.Cue{{Start: 0, End: time.Second, Speaker: "Person 1", Text: "the quarterly zeppelin budget"}})
	if err := audire.PutTranscript(v, g.ID, name, vtt); err != nil {
		t.Fatal(err)
	}
	if err := s.Refresh(v, g.ID); err != nil {
		t.Fatal(err)
	}
	hits := must(s.Search("zeppelin", 10))
	if len(hits) != 1 || hits[0].ID != g.ID || hits[0].Title != "Standup" {
		t.Fatalf("hits %+v", hits)
	}
	if hits := must(s.Search("Person", 10)); len(hits) != 0 {
		t.Fatalf("speaker labels are not words of the note: %+v", hits)
	}
}
