package importer

import (
	"bytes"
	"fmt"
	"path"
	"strings"

	"styli/core/internal/ink/inkpb"
	"styli/core/internal/pdfink"
)

// IsPDF says whether data is a PDF file.
func IsPDF(data []byte) bool {
	return bytes.HasPrefix(bytes.TrimLeft(data[:min(len(data), 1024)], "\x00\t\n\r "), []byte("%PDF-"))
}

// PDFNotebook makes a notebook of a PDF with its handwriting editable
// (docs/goodnotes-and-editable-pdf-plan.md, E2): the PDF as it came is
// source.pdf, kept whole; the copy without the lifted handwriting is
// source-2.pdf, and the pages that had some are drawn on it, with the
// handwriting as strokes. Pages without any stay on source.pdf.
func PDFNotebook(name string, data []byte) (*Notebook, error) {
	r, err := pdfink.Lift(data)
	if err != nil {
		return nil, fmt.Errorf("%w: %s (%v)", ErrNotRecognised, name, err)
	}
	if len(r.Pages) == 0 {
		return nil, ErrEmpty
	}
	nb := &Notebook{Title: strings.TrimSuffix(name, path.Ext(name)), PDFs: [][]byte{data}, Skipped: map[string]int{}}
	if r.Clean != nil {
		nb.PDFs = append(nb.PDFs, r.Clean)
	}
	for i, p := range r.Pages {
		pg := Page{Width: p.Width, Height: p.Height, PDFPage: uint32(i + 1)}
		if pg.Width == 0 || pg.Height == 0 {
			pg.Width, pg.Height = a4W, a4H // a page pdfcpu could not size: drawn on A4, as the apps do
		}
		if len(p.Strokes) > 0 && r.Clean != nil {
			pg.PDFSource = 1
			for _, s := range p.Strokes {
				t := inkpb.Tool_TOOL_PEN
				if s.Highlight {
					t = inkpb.Tool_TOOL_HIGHLIGHTER
				}
				pg.Strokes = append(pg.Strokes, Stroke{Tool: t, Color: s.Color, Width: s.Width, X: s.X, Y: s.Y})
			}
		}
		nb.Pages = append(nb.Pages, pg)
	}
	return nb, nil
}
