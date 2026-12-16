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

// From the plus button inside a folder, notes go into that folder; a folder
// outside the notes folder is refused.
func TestImportNotesInto(t *testing.T) {
	sample := filepath.Join("..", "internal", "importer", "testdata", "samsung-image.sdocx")
	dir := t.TempDir()
	js, err := ImportNotesInto(sample, "Trip.sdocx", dir, filepath.Join(dir, "Uni", "Maths"))
	if err != nil || !strings.Contains(js, `"folder":"Uni/Maths/Trip.ink"`) {
		t.Fatalf("%s (%v)", js, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "Uni", "Maths", "Trip.ink", "note.json")); err != nil {
		t.Error(err)
	}
	if js, err := ImportNotesInto(sample, "Trip.sdocx", dir, dir); err != nil || !strings.Contains(js, `"folder":"Trip.ink"`) {
		t.Errorf("into the notes folder itself: %s (%v)", js, err)
	}
	if _, err := ImportNotesInto(sample, "Trip.sdocx", dir, filepath.Join(dir, "..", "elsewhere")); err == nil {
		t.Error("a folder outside the notes folder was taken")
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

// TestImportPdfEditable: the quick count, then a notebook with the original,
// the cleaned copy and the strokes, written where the app asked.
func TestImportPdfEditable(t *testing.T) {
	src := filepath.Join("..", "internal", "importer", "testdata", "handwriting.pdf")
	n, err := PdfInk(src)
	if err != nil || n != 2 {
		t.Fatalf("PdfInk = %d, %v; want 2", n, err)
	}
	dest := filepath.Join(t.TempDir(), "Uni")
	out, err := ImportPdfEditable(src, "Lecture 3.pdf", dest, "lectures")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, `"folder":"Lecture 3.ink"`) || !strings.Contains(out, `"strokes":2`) {
		t.Errorf("answer %s", out)
	}
	for _, f := range []string{"source.pdf", "source-2.pdf", "note.json"} {
		if _, err := os.Stat(filepath.Join(dest, "Lecture 3.ink", f)); err != nil {
			t.Error(err)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(dest, "Lecture 3.ink", "note.json")); !strings.Contains(string(b), `"preset":"lectures"`) {
		t.Errorf("note.json without the preset: %s", b)
	}
	// A file that is no PDF has no handwriting and is refused as one.
	bad := filepath.Join(t.TempDir(), "x.pdf")
	os.WriteFile(bad, []byte("not a pdf"), 0o644)
	if n, _ := PdfInk(bad); n != 0 {
		t.Errorf("PdfInk of a non-PDF = %d", n)
	}
	if _, err := ImportPdfEditable(bad, "x.pdf", dest, ""); err == nil || !strings.HasPrefix(err.Error(), "not_recognised:") {
		t.Errorf("non-PDF: %v", err)
	}
}

// TestLiftPdf: strokes per page in page units, and the cleaned copy written
// only when asked.
func TestLiftPdf(t *testing.T) {
	src := filepath.Join("..", "internal", "importer", "testdata", "handwriting.pdf")
	got, err := LiftPdf(src, "")
	if err != nil {
		t.Fatal(err)
	}
	var r struct {
		Pages []struct {
			W, H    int
			Strokes []struct {
				Tool  string
				Color int32
				X, Y  []int32
			}
		}
	}
	if err := json.Unmarshal([]byte(got), &r); err != nil {
		t.Fatal(err)
	}
	if len(r.Pages) != 1 || r.Pages[0].W != 7056 || len(r.Pages[0].Strokes) != 2 || r.Pages[0].Strokes[0].Color != -65536 || r.Pages[0].Strokes[0].Tool != "pen" {
		t.Fatalf("answer %s", got)
	}
	out := filepath.Join(t.TempDir(), "clean.pdf")
	if _, err := LiftPdf(src, out); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(out); err != nil || !strings.HasPrefix(string(b), "%PDF-") {
		t.Errorf("cleaned copy: %v", err)
	}
}
