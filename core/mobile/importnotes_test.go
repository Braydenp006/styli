package mobile

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestImportNotes(t *testing.T) {
	sample := filepath.Join("..", "internal", "importer", "testdata", "samsung-image.sdocx")
	dir := t.TempDir()
	js, err := ImportNotes(sample, `C:\Downloads\Trip_251009_012211.sdocx`, dir)
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Notes []struct{ Title, Folder string }
	}
	if err := json.Unmarshal([]byte(js), &got); err != nil || len(got.Notes) != 1 || got.Notes[0].Title != "Trip" || got.Notes[0].Folder != "Imported/Trip.ink" {
		t.Fatalf("%s (%v)", js, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "Imported", "Trip.ink", "note.json")); err != nil {
		t.Error(err)
	}
	other := filepath.Join(dir, "picked")
	os.WriteFile(other, []byte("x"), 0o644)
	if _, err := ImportNotes(other, "x.goodnotes", dir); err == nil || !strings.HasPrefix(err.Error(), "goodnotes: ") {
		t.Errorf("GoodNotes: %v", err)
	}
	if _, err := ImportNotes(other, "x.txt", dir); err == nil || !strings.HasPrefix(err.Error(), "not_recognised: ") {
		t.Errorf("text: %v", err)
	}
	// An Evernote export: one folder of Markdown notes, answered as one note.
	enex := filepath.Join(dir, "home.enex")
	os.WriteFile(enex, []byte(`<en-export><note><title>Shopping</title><content><![CDATA[<en-note><div>milk</div></en-note>]]></content></note></en-export>`), 0o644)
	js, err = ImportNotes(enex, "Home.enex", dir)
	if err != nil || !strings.Contains(js, `"folder":"Imported/Home"`) {
		t.Fatalf("Evernote: %s (%v)", js, err)
	}
	if b, err := os.ReadFile(filepath.Join(dir, "Imported", "Home", "Shopping.md")); err != nil || !strings.Contains(string(b), "milk") {
		t.Errorf("Shopping.md: %q (%v)", b, err)
	}
}

func TestImportNoteFolder(t *testing.T) {
	notes := t.TempDir()
	src := filepath.Join(t.TempDir(), "Uni")
	os.MkdirAll(filepath.Join(src, ".obsidian"), 0o755)
	os.WriteFile(filepath.Join(src, "a.md"), []byte("[[a]]"), 0o644)
	js, err := FindNoteFolders(filepath.Dir(src), 2, notes)
	if err != nil || !strings.Contains(js, `"app":"obsidian"`) {
		t.Fatalf("find: %s %v", js, err)
	}
	js, err = ImportNoteFolder(src, notes)
	if err != nil || !strings.Contains(js, `"folder":"Imported/Uni"`) {
		t.Fatalf("import: %s %v", js, err)
	}
	if _, err := ImportNoteFolder(notes, notes); err == nil || !strings.HasPrefix(err.Error(), "refused: ") {
		t.Errorf("notes folder: %v", err)
	}
}
