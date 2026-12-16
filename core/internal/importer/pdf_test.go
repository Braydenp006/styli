package importer

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"styli/core/internal/ink/inkpb"
)

// TestPDFNotebookKeepsTheOriginal: a PDF with handwriting becomes a
// notebook on its pages, the original kept whole as source.pdf, the page with
// handwriting drawn on the cleaned copy, its handwriting as strokes.
func TestPDFNotebookKeepsTheOriginal(t *testing.T) {
	pdf, err := os.ReadFile("testdata/handwriting.pdf")
	if err != nil {
		t.Fatal(err)
	}
	if !IsPDF(pdf) || IsPDF([]byte("PK\x03\x04")) {
		t.Fatal("IsPDF wrong")
	}
	nbs, err := Import("Lecture 3.pdf", pdf)
	if err != nil {
		t.Fatal(err)
	}
	nb := nbs[0]
	if nb.Title != "Lecture 3" || len(nb.PDFs) != 2 || !bytes.Equal(nb.PDFs[0], pdf) || bytes.Equal(nb.PDFs[1], pdf) {
		t.Fatalf("title %q, %d PDFs, original kept %v", nb.Title, len(nb.PDFs), bytes.Equal(nb.PDFs[0], pdf))
	}
	pg := nb.Pages[0]
	if pg.Width != 7056 || pg.Height != 10583 || pg.PDFPage != 1 || pg.PDFSource != 1 {
		t.Errorf("page %+v", pg)
	}
	if len(pg.Strokes) != 2 || pg.Strokes[0].Tool != inkpb.Tool_TOOL_PEN || pg.Strokes[0].Color != 0xFFFF0000 {
		t.Errorf("strokes %+v", pg.Strokes)
	}
	dir, err := Write(t.TempDir(), nb, NewWriter())
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"source.pdf", "source-2.pdf"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			t.Error(err)
		}
	}
}
