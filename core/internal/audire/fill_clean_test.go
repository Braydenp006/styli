package audire

import (
	"strings"
	"testing"
	"time"
)

func TestCleanMendsHeadingsTheReaderMisplaced(t *testing.T) {
	answer := "### MY NOTES\n- ### Ad box\n  - It pays people to watch. [0:44]\n### Transcript:\n- ### Lock screen\n  - Unlock with a fingerprint. [6:52]"
	got := Clean([]string{answer}, []Source{{Audio: "N.opus", Cues: []Cue{{Start: 0}, {Start: 10 * time.Minute}}}})
	for _, bad := range []string{"MY NOTES", "Transcript", "- ###"} {
		if strings.Contains(got, bad) {
			t.Fatalf("%q left in:\n%s", bad, got)
		}
	}
	if !strings.Contains(got, "### Ad box\n- It pays people to watch.") || !strings.Contains(got, "### Lock screen\n") || !strings.Contains(got, "[0:44](N.opus#t=44)") {
		t.Fatalf("got:\n%s", got)
	}
}
