package aiqueue

import "testing"

// A search opens a notebook at the page whose text has the first word found.
func TestPageAt(t *testing.T) {
	note := "# Lab\n\n<!-- styli:page 1 portrait -->\nIntro text\n\n<!-- styli:page 2 landscape -->\nOtters swim\n\n<!-- styli:page 3 portrait -->\nRivers\n"
	for _, c := range []struct {
		words string
		want  int
	}{{"otters", 2}, {"RIVERS otters", 2}, {"rivers", 3}, {"intro", 1}, {"lab", 0}, {"badgers", 0}, {"", 0}} {
		if got := PageAt(note, c.words); got != c.want {
			t.Errorf("PageAt(%q) = %d, want %d", c.words, got, c.want)
		}
	}
	if got := PageAt("no markers, otters", "otters"); got != 0 {
		t.Errorf("no markers: %d", got)
	}
}
