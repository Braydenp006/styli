package itinerarium

import "testing"

// A path's file name is one Windows can use, the same as the web's noteFileName gives.
func TestFileNameIsPortable(t *testing.T) {
	for in, want := range map[string]string{"con": "con-1", "NUL.tar": "NUL-1.tar", "What? Why*": "What Why", "Ends with a dot.": "Ends with a dot", "Console": "Console", "": "Untitled"} {
		if got := FileName(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}
