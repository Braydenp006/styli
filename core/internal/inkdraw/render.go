package inkdraw

import (
	"fmt"

	"styli/core/internal/ink"
)

// SVGOf is the page as an SVG picture.
func SVGOf(pg *ink.Page, o Options) []byte {
	b, _ := SVGWithin(pg, o)
	return b
}

// SVGWithin is SVGOf, saying false if the deadline came first and some of the page was left off.
func SVGWithin(pg *ink.Page, o Options) ([]byte, bool) {
	x, y, w, h := Frame(pg)
	paper := PaperFor(pg, o)
	s := NewSVG(x, y, w, h, paper)
	whole := DrawPage(s, pg, o)
	return s.Bytes(), whole
}

// AddPage draws the page on a new page of the PDF, in the light colours of paper.
func (p *PDF) AddPage(pg *ink.Page, o Options) {
	o.Dark = false
	x, y, w, h := Frame(pg)
	paper := PaperFor(pg, o)
	p.BeginPage(x, y, w, h, paper)
	DrawPage(p, pg, o)
	p.EndPage()
}

// behindPDF says what is missing from a page of an imported PDF: the PDF page itself is not drawn yet (only the ink on it).
func behindPDF(c Canvas, pdfPage, source uint32, dark bool) {
	name := "the original PDF"
	if source > 0 {
		name = fmt.Sprintf("PDF %d of this note", source+1)
	}
	c.Text(500, 800, fmt.Sprintf("Page %d of %s is not shown here yet, only what was written on it.", pdfPage, name), 420, tone(0xFF888888, dark), false, 0)
}
