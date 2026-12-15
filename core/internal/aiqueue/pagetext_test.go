package aiqueue

import "testing"

// Each page's text is what follows its marker, without other markers; a page with no marker or no text has none.
func TestPageText(t *testing.T) {
	note := "Title\n<!-- styli:page 1 portrait -->\nFirst page\n<!-- styli:tags a -->\n\n<!-- styli:page 2 landscape -->\n\n<!-- styli:page 3 portrait -->\nThird\n"
	for n, want := range map[int]string{1: "First page", 2: "", 3: "Third", 4: ""} {
		if got := PageText(note, n); got != want {
			t.Errorf("PageText(%d) = %q, want %q", n, got, want)
		}
	}
	if got := PageDescription(note, 1, 3); got != "Page 1 of 3: First page" {
		t.Errorf("got %q", got)
	}
	if got := PageDescription(note, 2, 3); got != "Page 2 of 3, not turned into text yet" {
		t.Errorf("got %q", got)
	}
	if got := PageDescription("", 1, 1); got != "Handwritten page, not turned into text yet" {
		t.Errorf("got %q", got)
	}
}
