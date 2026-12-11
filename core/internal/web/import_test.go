package web

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"styli/core/internal/vault"
)

func TestImportSamsungNote(t *testing.T) {
	e := newEnv(t)
	e.v.SetNotebooks(true)
	vault.Settle = 0
	data := must(os.ReadFile(filepath.Join("..", "importer", "testdata", "samsung-text.sdocx")))
	body := map[string]any{"name": "Lecture 3_251009_012211.sdocx", "data": data}
	got := e.call(t, "POST", "/api/import", body, 201)
	notes := got["notes"].([]any)
	if len(notes) != 1 {
		t.Fatalf("want one note, got %v", got)
	}
	n := notes[0].(map[string]any)
	if n["title"] != "Lecture 3" || n["id"] == "" || n["id"] == nil {
		t.Fatalf("note %v", n)
	}
	if _, err := os.Stat(filepath.Join(e.root, "Imported", "Lecture 3.ink", "note.json")); err != nil {
		t.Fatal("the notebook should be in the Imported folder")
	}
	// It opens like any notebook.
	pages := e.call(t, "GET", "/api/notes/"+n["id"].(string)+"/pages", nil, 200)
	if len(pages["pages"].([]any)) != 1 {
		t.Errorf("pages %v", pages)
	}
	// Bringing it in again keeps both.
	again := e.call(t, "POST", "/api/import", body, 201)["notes"].([]any)[0].(map[string]any)
	if again["title"] != "Lecture 3 2" || again["id"] == n["id"] {
		t.Errorf("a second import should be a second note, got %v", again)
	}
}

func TestImportRefusals(t *testing.T) {
	e := newEnv(t)
	e.v.SetNotebooks(true)
	for _, c := range []struct {
		name string
		data []byte
		code string
	}{
		{"Physics.goodnotes", []byte("x"), "goodnotes"},
		{"notes.txt", []byte("hello"), "not_recognised"},
	} {
		resp, b := e.req(t, "POST", "/api/import", map[string]any{"name": c.name, "data": c.data})
		if resp.StatusCode != 422 || !strings.Contains(string(b), c.code) {
			t.Errorf("%s: %d %s", c.name, resp.StatusCode, b)
		}
	}
	if resp, _ := e.req(t, "POST", "/api/import", `{"name":"a.note","data":"not base64!"}`); resp.StatusCode != 400 {
		t.Errorf("bad data: %d", resp.StatusCode)
	}
	if entries, _ := os.ReadDir(filepath.Join(e.root, "Imported")); len(entries) != 0 {
		t.Errorf("a refused import should write nothing, got %d entries", len(entries))
	}
}
