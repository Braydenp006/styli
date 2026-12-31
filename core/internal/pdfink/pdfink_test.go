package pdfink

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
)

// makePDF writes a one-page PDF, 200 x 300 points, with the given drawing
// commands, annotations (the inside of the Annots array) and extra objects
// (numbered from 5).
func makePDF(content, annots string, extra ...string) []byte {
	return makePDFWith("", content, annots, extra...)
}

// makePDFWith is makePDF with more keys in the page's dictionary (a /Rotate).
func makePDFWith(pageKeys, content, annots string, extra ...string) []byte {
	objs := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 200 300] " + pageKeys + " /Contents 4 0 R /Resources << /ExtGState << /Half << /CA 0.4 >> >> >> /Annots [" + annots + "] >>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(content)+1, content),
	}
	objs = append(objs, extra...)
	var b bytes.Buffer
	b.WriteString("%PDF-1.7\n")
	offs := make([]int, len(objs))
	for i, o := range objs {
		offs[i] = b.Len()
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, o)
	}
	x := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(objs)+1)
	for _, o := range offs {
		fmt.Fprintf(&b, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objs)+1, x)
	return b.Bytes()
}

// pageOf is page 1's drawing commands and annotation kinds in a PDF.
func pageOf(t *testing.T, pdf []byte) (string, []string) {
	t.Helper()
	ctx, err := api.ReadContext(context.Background(), bytes.NewReader(pdf), model.NewDefaultConfiguration())
	if err != nil {
		t.Fatal(err)
	}
	ctx.EnsurePageCount()
	d, _, _, err := ctx.PageDict(context.Background(), 1, false)
	if err != nil {
		t.Fatal(err)
	}
	c, _ := ctx.PageContent(d, 1)
	var kinds []string
	if a, ok := d.Find("Annots"); ok {
		arr, _ := ctx.DereferenceArray(a)
		for _, o := range arr {
			ad, _ := ctx.DereferenceDict(o)
			kinds = append(kinds, name(ad, "Subtype"))
		}
	}
	return string(c), kinds
}

func TestLiftInkAnnotations(t *testing.T) {
	pdf := makePDF("BT /F1 12 Tf (Hello) Tj ET", "5 0 R 6 0 R 7 0 R",
		"<< /Type /Annot /Subtype /Ink /Rect [0 0 200 300] /C [1 0 0] /CA 0.5 /BS << /W 2 >> /InkList [[10 290 20 280 30 290] [50 50]] /Popup 6 0 R >>",
		"<< /Type /Annot /Subtype /Popup /Rect [0 0 10 10] /Parent 5 0 R >>",
		"<< /Type /Annot /Subtype /Text /Rect [0 0 10 10] /Contents (a note) >>")
	before := append([]byte(nil), pdf...)
	r, err := Lift(pdf)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(pdf, before) {
		t.Fatal("the PDF given was changed")
	}
	s := r.Pages[0].Strokes
	if len(s) != 2 {
		t.Fatalf("%d strokes, want 2", len(s))
	}
	u := func(p float64) int32 { return int32(p*unitsPerPoint + 0.5) }
	if s[0].X[0] != u(10) || s[0].Y[0] != u(10) || s[0].Y[1] != u(20) || len(s[0].X) != 3 {
		t.Errorf("first stroke at %v %v: want from the top left", s[0].X, s[0].Y)
	}
	if s[0].Color != 0x80FF0000 || !s[0].Highlight || s[0].Width != uint32(u(2)) {
		t.Errorf("colour %08x highlight %v width %d", s[0].Color, s[0].Highlight, s[0].Width)
	}
	content, kinds := pageOf(t, r.Clean)
	if strings.Join(kinds, ",") != "Text" {
		t.Errorf("annotations left %v, want only the text note", kinds)
	}
	if !strings.Contains(content, "(Hello) Tj") {
		t.Errorf("page text lost: %q", content)
	}
}

func TestLiftDrawnLinesLeavesThePage(t *testing.T) {
	page := strings.Join([]string{
		"BT /F1 12 Tf 10 10 Td (Title) Tj ET",
		"0.5 w 10 10 100 50 re S",                                                                             // a table frame
		"1 w 10 200 m 190 200 l S",                                                                            // a rule
		"10 220 m 50 220 l 50 260 l 10 260 l h S",                                                             // a square drawn as lines
		"[3] 0 d 10 100 m 30 140 60 80 90 120 c S [] 0 d",                                                     // a dashed curve
		"10 150 m 30 170 60 130 90 160 c f",                                                                   // a filled shape
		"1 0 0 RG 2 w 20 280 m 30 290 40 270 50 285 c 60 295 70 275 80 288 c S",                               // handwriting with curves
		"0 0 1 RG 1 w 100 100 m 103 104 l 107 103 l 110 108 l 114 106 l 118 111 l 121 109 l S",                // handwriting as short lines
		"0 1 0 RG /Half gs 0.6 w 150 150 m 152 153 l S 0.8 w 152 153 m 155 154 l S 1 w 155 154 m 157 158 l S", // a cairo-style pressure stroke
	}, "\n")
	r, err := Lift(makePDF(page, ""))
	if err != nil {
		t.Fatal(err)
	}
	s := r.Pages[0].Strokes
	if len(s) != 3 {
		t.Fatalf("%d strokes, want 3: %+v", len(s), s)
	}
	if s[0].Color != 0xFFFF0000 || s[1].Color != 0xFF0000FF || len(s[1].X) != 7 {
		t.Errorf("strokes %08x %08x (%d points)", s[0].Color, s[1].Color, len(s[1].X))
	}
	if len(s[2].X) != 4 || !s[2].Highlight || s[2].Color>>24 != 0x66 || s[2].Width != units(0.8) {
		t.Errorf("joined pressure stroke: %d points, highlight %v, colour %08x, width %d", len(s[2].X), s[2].Highlight, s[2].Color, s[2].Width)
	}
	if r.Pages[0].Kept != 5 {
		t.Errorf("kept %d lines on the page, want 5", r.Pages[0].Kept)
	}
	content, _ := pageOf(t, r.Clean)
	for _, want := range []string{"(Title) Tj", "100 50 re S", "190 200 l S", "10 260 l h S", "90 120 c S", "90 160 c f", "0.8 w", "/Half gs"} {
		if !strings.Contains(content, want) {
			t.Errorf("cleaned page lost %q:\n%s", want, content)
		}
	}
	for _, gone := range []string{"80 288 c", "121 109 l", "157 158 l", "152 153 m"} {
		if strings.Contains(content, gone) {
			t.Errorf("cleaned page still draws %q", gone)
		}
	}
}

func TestLiftNothingToLift(t *testing.T) {
	r, err := Lift(makePDF("0.5 w 10 10 100 50 re S BT (x) Tj ET", ""))
	if err != nil {
		t.Fatal(err)
	}
	if r.Clean != nil || r.Strokes() != 0 {
		t.Errorf("nothing to lift, yet clean %d bytes, %d strokes", len(r.Clean), r.Strokes())
	}
}

func FuzzPaths(f *testing.F) {
	f.Add(band(10, 10))
	f.Add("q 1 0 0 -1 0 10 cm 1 w 0 0 m 1 1 l 2 0 3 1 4 0 c S Q BI /W 1 ID xx EI (a\\)b) <</A [1 2]>> BDC [3] 0 d f*")
	f.Fuzz(func(t *testing.T, s string) {
		for _, p := range chains(paths([]byte(s))) {
			handDrawn(p)
			outlined(p, 1, func(x, y float64) (int32, int32) { return 0, 0 })
			for _, sub := range p.subs {
				if mid, w, ok := centerline(sub); ok && (len(mid) == 0 || math.IsNaN(w) || w <= 0) {
					t.Fatalf("centerline ok with %d points, width %v", len(mid), w)
				}
			}
			for _, sp := range p.spans {
				if sp[0] < 0 || sp[1] > len(s) || sp[0] > sp[1] {
					t.Fatalf("span %v outside %d bytes", sp, len(s))
				}
			}
		}
	})
}

// band is the filled outline of a wave drawn with a pen 2 points wide, as
// apps that write ink as its shape do: one edge out, the other back, rounded
// tips, as short lines.
func band(x0, y0 float64) string {
	var left, right []string
	for i := 0; i <= 40; i++ {
		x := x0 + float64(i)*2
		y := y0 + 8*math.Sin(float64(i)/6)
		dy := 8 * math.Cos(float64(i)/6) / 6 / 2 // the slope, per point of x
		nx, ny := -dy/math.Hypot(1, dy), 1/math.Hypot(1, dy)
		left = append(left, fmt.Sprintf("%.2f %.2f", x+nx, y+ny))
		right = append([]string{fmt.Sprintf("%.2f %.2f", x-nx, y-ny)}, right...)
	}
	var b strings.Builder
	b.WriteString(left[0] + " m ")
	for _, p := range append(left[1:], right...) {
		b.WriteString(p + " l ")
	}
	b.WriteString("h f")
	return b.String()
}

func TestLiftFilledOutlines(t *testing.T) {
	var disc strings.Builder // a filled circle, in short lines: a dot, not a stroke
	for i := 0; i <= 30; i++ {
		a := float64(i) / 30 * 2 * math.Pi
		op := " l "
		if i == 0 {
			op = " m "
		}
		fmt.Fprintf(&disc, "%.2f %.2f%s", 150+10*math.Cos(a), 250+10*math.Sin(a), op)
	}
	page := strings.Join([]string{
		"0 0 1 rg " + band(10, 100),
		"0 0 0 rg " + disc.String() + "h f",
		"10 10 m 60 10 l 60 40 l 10 40 l h f", // a filled square: too few pieces
	}, "\n")
	r, err := Lift(makePDF(page, ""))
	if err != nil {
		t.Fatal(err)
	}
	s := r.Pages[0].Strokes
	if len(s) != 1 {
		t.Fatalf("%d strokes, want 1", len(s))
	}
	if s[0].Color != 0xFF0000FF || s[0].Width < units(1.6) || s[0].Width > units(2.4) {
		t.Errorf("stroke colour %08x width %d, want blue about %d", s[0].Color, s[0].Width, units(2))
	}
	// The middle line runs from about x 10 to x 90 along the wave.
	xs := s[0].X
	lo, hi := xs[0], xs[len(xs)-1]
	if lo > hi {
		lo, hi = hi, lo
	}
	if lo > int32(units(13)) || hi < int32(units(87)) {
		t.Errorf("middle line from %d to %d, want about %d to %d", lo, hi, units(10), units(90))
	}
	if r.Pages[0].Kept != 1 { // the disc; a shape of a few lines is not even counted
		t.Errorf("kept %d, want 1", r.Pages[0].Kept)
	}
	content, _ := pageOf(t, r.Clean)
	if strings.Count(content, " f") != 2 {
		t.Errorf("clean page should keep two fills:\n%s", content)
	}
}

// A turned page's strokes are placed as the page is shown: from its top left
// after the turn, the page as wide as it then is.
func TestLiftTurnedPage(t *testing.T) {
	page := "1 w 10 40 m 20 60 30 35 40 50 c S"
	u := func(p float64) int32 { return int32(p*unitsPerPoint + 0.5) }
	for _, c := range []struct {
		turn   int
		w      float64
		x0, y0 float64
	}{{0, 200, 10, 260}, {90, 300, 40, 10}, {180, 200, 190, 40}, {270, 300, 260, 190}} {
		r, err := Lift(makePDFWith(fmt.Sprintf("/Rotate %d", c.turn), page, ""))
		if err != nil {
			t.Fatal(err)
		}
		pg := r.Pages[0]
		if len(pg.Strokes) != 1 {
			t.Fatalf("turn %d: %d strokes, kept %d", c.turn, len(pg.Strokes), pg.Kept)
		}
		if pg.Width != units(c.w) || pg.Strokes[0].X[0] != u(c.x0) || pg.Strokes[0].Y[0] != u(c.y0) {
			t.Errorf("turn %d: width %d, first point %d,%d; want %d, %d,%d", c.turn, pg.Width, pg.Strokes[0].X[0], pg.Strokes[0].Y[0], units(c.w), u(c.x0), u(c.y0))
		}
	}
}

// A PDF that claims billions of pages is refused before anything is allocated
// for them, instead of running the app out of memory.
func TestLiftRefusesImpossiblePageCount(t *testing.T) {
	pdf := bytes.Replace(makePDF("", ""), []byte("/Count 1"), []byte("/Count 2000000000"), 1)
	if _, err := Scan(pdf); !errors.Is(err, ErrTooManyPages) {
		t.Fatalf("err = %v, want ErrTooManyPages", err)
	}
}

// Annotations may stand in the page's list as they are, without a number of
// their own.
func TestLiftInkAnnotationWithoutAReference(t *testing.T) {
	r, err := Lift(makePDF("BT /F1 12 Tf (Hello) Tj ET",
		"<< /Type /Annot /Subtype /Ink /Rect [0 0 200 300] /C [0 0 1] /InkList [[10 10 20 20]] >> << /Type /Annot /Subtype /Text /Rect [0 0 10 10] /Contents (a note) >>"))
	if err != nil {
		t.Fatal(err)
	}
	if _, kinds := pageOf(t, r.Clean); len(r.Pages[0].Strokes) != 1 || strings.Join(kinds, ",") != "Text" {
		t.Fatalf("%d strokes, left %v", len(r.Pages[0].Strokes), kinds)
	}
}

func TestLiftPageWithoutASize(t *testing.T) {
	pdf := bytes.Replace(makePDF("", ""), []byte("[0 0 200 300]"), []byte("[0 0 000 000]"), 1)
	r, err := Lift(pdf)
	if err != nil {
		t.Skip("the PDF library refuses it:", err)
	}
	if p := r.Pages[0]; p.Width != 0 || p.Height != 0 {
		t.Fatalf("%d by %d, want unknown", p.Width, p.Height)
	}
}

func TestLiftNumbersTooBigToMeasure(t *testing.T) {
	ring := []pt{{0, 0}, {math.Inf(1), 0}, {math.Inf(1), math.Inf(-1)}, {0, 5}}
	if got := resample(ring, 0); got != nil {
		t.Fatalf("%d points", len(got))
	}
}

// pdfcpu panics on a page box with three numbers: that is an unreadable PDF, not a crash.
func TestLiftDamagedPageBoxIsAnError(t *testing.T) {
	pdf := bytes.Replace(makePDF("", ""), []byte("[0 0 200 300]"), []byte("[000 200 300]"), 1)
	if _, err := Lift(pdf); err == nil {
		t.Fatal("a damaged page box was accepted")
	}
}
