package web

import (
	"slices"
	"testing"
)

// An empty folder is a place to put notes: it is made through the API, it is listed with the folders that have notes
// in them, and it is still there once a note joins it.
func TestEmptyFolders(t *testing.T) {
	e := newEnv(t)
	e.create(t, "Maths/one.md", "# One")
	if got := e.call(t, "POST", "/api/folders", map[string]string{"path": "Empty"}, 201)["path"]; got != "Empty" {
		t.Fatalf("made %v", got)
	}
	e.call(t, "POST", "/api/folders", map[string]string{"path": "Empty/Beneath"}, 201) // with the folder above it
	e.call(t, "POST", "/api/folders", map[string]string{"path": "Empty"}, 409)         // there already
	e.call(t, "POST", "/api/folders", map[string]string{"path": "Maths/One.md"}, 409)  // a note's name
	for _, p := range []string{"", ".", "..", "../out", ".hidden", "a:b", "Note.ink", "Maths//two:2"} {
		e.call(t, "POST", "/api/folders", map[string]string{"path": p}, 400)
	}
	folders := func() []string {
		var out []string
		for _, f := range e.call(t, "GET", "/api/folders", nil, 200)["folders"].([]any) {
			out = append(out, f.(string))
		}
		return out
	}
	want := []string{"Empty", "Empty/Beneath", "Maths"}
	if got := folders(); !slices.Equal(got, want) {
		t.Fatalf("folders %v, want %v", got, want)
	}
	e.create(t, "Empty/two.md", "# Two") // the note keeps the folder listed, from the index or from the disk
	if got := folders(); !slices.Equal(got, want) {
		t.Fatalf("folders with a note %v, want %v", got, want)
	}
}
