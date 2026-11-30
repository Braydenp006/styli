package inkdraw

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"google.golang.org/protobuf/encoding/protodelim"

	"styli/core/internal/ink"
	"styli/core/internal/ink/inkpb"
)

// log is a page log of these events, numbered as one device would.
func log(t *testing.T, evs ...*inkpb.Event) []byte {
	t.Helper()
	var b bytes.Buffer
	protodelim.MarshalTo(&b, &inkpb.Record{Body: &inkpb.Record_Header{Header: &inkpb.Header{Version: 1}}})
	for i, e := range evs {
		e.Device, e.Seq = "t", uint64(i+1)
		if _, err := protodelim.MarshalTo(&b, &inkpb.Record{Body: &inkpb.Record_Event{Event: e}}); err != nil {
			t.Fatal(err)
		}
	}
	return b.Bytes()
}

func ev(id string, kind any) *inkpb.Event {
	e := &inkpb.Event{Id: []byte(id)}
	switch k := kind.(type) {
	case *inkpb.PageSet:
		e.Id, e.Kind = nil, &inkpb.Event_PageSet{PageSet: k}
	case *inkpb.StrokeAdded:
		e.Kind = &inkpb.Event_StrokeAdded{StrokeAdded: k}
	case *inkpb.TextBoxSet:
		e.Kind = &inkpb.Event_TextBoxSet{TextBoxSet: k}
	case *inkpb.TableSet:
		e.Kind = &inkpb.Event_TableSet{TableSet: k}
	case *inkpb.ShapeSet:
		e.Kind = &inkpb.Event_ShapeSet{ShapeSet: k}
	case *inkpb.ConnectorSet:
		e.Kind = &inkpb.Event_ConnectorSet{ConnectorSet: k}
	case *inkpb.FillSet:
		e.Kind = &inkpb.Event_FillSet{FillSet: k}
	case *inkpb.ChartSet:
		e.Kind = &inkpb.Event_ChartSet{ChartSet: k}
	case *inkpb.ImageSet:
		e.Kind = &inkpb.Event_ImageSet{ImageSet: k}
	case *inkpb.TextHighlightSet:
		e.Kind = &inkpb.Event_TextHighlightSet{TextHighlightSet: k}
	case *inkpb.Transformed:
		e.Id, e.Kind = nil, &inkpb.Event_Transformed{Transformed: k}
	case *inkpb.StrokeErased:
		e.Kind = &inkpb.Event_StrokeErased{StrokeErased: k}
	default:
		panic("kind")
	}
	return e
}

// everything is a page with one of every kind of thing.
func everything(t *testing.T) []byte {
	box := &inkpb.ShapeSet{Kind: inkpb.ShapeKind_SHAPE_RECT, X: 3000, Y: 12000, Width: 4000, Height: 2000, Color: 0xFF000000, LineWidth: 40, Text: "Start here", FontSize: 500, Corner: 300}
	oval := &inkpb.ShapeSet{Kind: inkpb.ShapeKind_SHAPE_ELLIPSE, X: 11000, Y: 15000, Width: 4000, Height: 2000, Color: 0xFF0000FF, LineWidth: 40, Fill: 0x33FF0000, LineStyle: inkpb.LineStyle_LINE_DASHED}
	tri := &inkpb.ShapeSet{Kind: inkpb.ShapeKind_SHAPE_POLYGON, X: 3000, Y: 17000, Width: 3000, Height: 3000, Color: 0xFF008800, LineWidth: 40, Vertices: []uint32{5000, 0, 10000, 10000, 0, 10000}}
	return log(t,
		ev("", &inkpb.PageSet{Width: 21000, Height: 29700, Template: inkpb.Template_TEMPLATE_GRID_MEDIUM}),
		ev("s1", &inkpb.StrokeAdded{Color: 0xFF000000, Width: 30, X0: 2000, Y0: 2000, Dx: []int32{200, 200, 200}, Dy: []int32{100, -100, 100}}),
		ev("s2", &inkpb.StrokeAdded{Tool: inkpb.Tool_TOOL_HIGHLIGHTER, Color: 0x99FFEB3B, Width: 600, X0: 2000, Y0: 3500, Dx: []int32{3000}, Dy: []int32{0}}),
		ev("s3", &inkpb.StrokeAdded{Tool: inkpb.Tool_TOOL_DOTTED, Color: 0xFFCC0000, Width: 40, X0: 2000, Y0: 4500, Dx: []int32{3000}, Dy: []int32{0}}),
		ev("", &inkpb.Transformed{Ids: [][]byte{[]byte("s1")}, A: 1, D: 1, E: 3000, F: 0}),
		ev("t1", &inkpb.TextBoxSet{X: 8000, Y: 2000, Width: 6000, FontSize: 600, Text: "Hello, wrapped text over several words\nand a second line", Angle: 500}),
		ev("tb", &inkpb.TableSet{X: 3000, Y: 6000, ColWidths: []uint32{3000, 3000}, RowHeights: []uint32{900, 900}, LineWidth: 30, CellText: []string{"Name", "Score", "Ann", "10"}, HeaderRow: true, ColAlign: []uint32{0, 2}}),
		ev("b1", box), ev("b2", oval), ev("b3", tri),
		ev("c1", &inkpb.ConnectorSet{From: &inkpb.ConnectorEnd{Shape: []byte("b1")}, To: &inkpb.ConnectorEnd{Shape: []byte("b2")}, ToHead: inkpb.Arrowhead_ARROW_FILLED, LineWidth: 40, Route: inkpb.ConnectorRoute_ROUTE_ELBOW}),
		ev("c2", &inkpb.ConnectorSet{From: &inkpb.ConnectorEnd{Shape: []byte("b1")}, To: &inkpb.ConnectorEnd{Shape: []byte("b3")}, ToHead: inkpb.Arrowhead_ARROW_OPEN, LineWidth: 40, Route: inkpb.ConnectorRoute_ROUTE_CURVE}),
		ev("f1", &inkpb.FillSet{Color: 0x5500AAFF, Rings: []*inkpb.Ring{{X0: 12000, Y0: 6000, Dx: []int32{2000, 0, -2000}, Dy: []int32{0, 2000, 0}}}}),
		ev("ch", &inkpb.ChartSet{X: 12000, Y: 9000, Width: 6000, Height: 3500, Title: "Sales", FontSize: 400}),
		ev("hl", &inkpb.TextHighlightSet{Color: 0x66FFFF00, Rects: []int32{2000, 25000, 9000, 25600}, Text: "x"}),
	)
}

func page(t *testing.T, log []byte) *ink.Page {
	t.Helper()
	pg, err := ink.ReadPage(log)
	if err != nil {
		t.Fatal(err)
	}
	return pg
}

// wellFormed checks that the SVG is XML all the way through.
func wellFormed(t *testing.T, b []byte) {
	t.Helper()
	d := xml.NewDecoder(bytes.NewReader(b))
	for {
		if _, err := d.Token(); err == io.EOF {
			return
		} else if err != nil {
			t.Fatalf("%v\n%s", err, b)
		}
	}
}

func TestSVGOfEverything(t *testing.T) {
	svg := SVGOf(page(t, everything(t)), Options{})
	wellFormed(t, svg)
	s := string(svg)
	for _, want := range []string{"<svg ", "Start here", "Hello, wrapped text", "Sales", "Name", "stroke-dasharray", `fill-rule="evenodd"`, "mix-blend-mode:darken", "text-anchor"} {
		if !strings.Contains(s, want) {
			t.Errorf("no %q in the picture", want)
		}
	}
	if dark := string(SVGOf(page(t, everything(t)), Options{Dark: true})); !strings.Contains(dark, `fill="#1c1c1e"`) || !strings.Contains(dark, `stroke="#ffffff"`) {
		t.Error("the dark page is not dark")
	}
}

func TestStrokeMovedAndErased(t *testing.T) {
	l := log(t,
		ev("", &inkpb.PageSet{Width: 1000, Height: 1000}),
		ev("a", &inkpb.StrokeAdded{Width: 10, X0: 100, Y0: 100, Dx: []int32{10}, Dy: []int32{0}}),
		ev("", &inkpb.Transformed{Ids: [][]byte{[]byte("a")}, A: 2, D: 2, E: 5, F: 7}),
		ev("b", &inkpb.StrokeAdded{Width: 10, X0: 500, Y0: 500, Dx: []int32{10}, Dy: []int32{0}}),
		ev("b", &inkpb.StrokeErased{}),
	)
	pg := page(t, l)
	if len(pg.Layers) != 1 {
		t.Fatal("an erased stroke is drawn")
	}
	got := moved(pg.Layers[0].Msg.(*inkpb.StrokeAdded), pg.Layers[0].Moves)
	if got[0] != (pt{205, 207}) || got[1] != (pt{225, 207}) {
		t.Fatalf("%v", got)
	}
}

func TestUnknownKindIsSkipped(t *testing.T) {
	l := log(t, ev("", &inkpb.PageSet{Width: 1000, Height: 1000}), &inkpb.Event{Id: []byte("x")}) // no kind: from a newer version
	if pg := page(t, l); len(pg.Layers) != 0 {
		t.Fatal(pg.Layers)
	}
	if _, err := ink.ReadPage([]byte("not a log at all")); err == nil {
		t.Fatal("a damaged log was read")
	}
}

func TestFrameOfACanvas(t *testing.T) {
	l := log(t,
		ev("", &inkpb.PageSet{Width: 1000, Height: 1000, Infinite: true}),
		ev("a", &inkpb.StrokeAdded{Width: 10, X0: 3000, Y0: -2000, Dx: []int32{100}, Dy: []int32{0}}))
	x, y, w, h := Frame(page(t, l))
	if x != 0 || y > -2000 || x+w < 3100 || y+h < 1000 {
		t.Fatal(x, y, w, h)
	}
}

func TestWrap(t *testing.T) {
	for _, c := range []struct {
		text  string
		width float64
		want  []string
	}{
		{"one two three", 10000, []string{"one two three"}},
		{"a\n\nb", 10000, []string{"a", "", "b"}},
		{"aaa bbb ccc", Width("aaa bbb", 10, false) + 1, []string{"aaa bbb", "ccc"}},
		{"0123456789", Width("0123", 10, false) + 1, []string{"0123", "4567", "89"}},
		{"", 100, []string{""}},
	} {
		if got := Wrap(c.text, c.width, 10, false); strings.Join(got, "|") != strings.Join(c.want, "|") {
			t.Errorf("%q: %q, want %q", c.text, got, c.want)
		}
	}
	for _, l := range Wrap(strings.Repeat("word ", 50), 5000, 400, false) {
		if Width(l, 400, false) > 5000 {
			t.Fatal("a line is too wide:", l)
		}
	}
}

func near(a, b pt) bool { return hyp(a, b) < 1 }

func TestRoutes(t *testing.T) {
	a, b := pt{0, 0}, pt{4000, 3000}
	for kind := int32(0); kind <= 2; kind++ {
		for _, via := range [][]pt{nil, {{1000, 2000}}} {
			p := route(kind, a, nil, b, nil, 0, via)
			if len(p) < 2 || !near(p[0], a) || !near(p[len(p)-1], b) {
				t.Errorf("kind %d via %v: %v", kind, via, p)
			}
			for _, q := range p {
				if math.IsNaN(q[0]) || math.IsNaN(q[1]) {
					t.Fatal("not a number", p)
				}
			}
		}
	}
	// An elbow only runs along the axes.
	p := route(1, a, &pt{1, 0}, b, &pt{-1, 0}, 0, nil)
	for i := 1; i < len(p); i++ {
		if p[i][0] != p[i-1][0] && p[i][1] != p[i-1][1] {
			t.Fatalf("a slanted run: %v", p)
		}
	}
}

func TestShapeMeetsALine(t *testing.T) {
	r := &shape{kind: 0, x: 1000, y: 1000, w: 2000, h: 1000}
	if got := r.outlineToward(9000, 1500); !near(got, pt{3000, 1500}) {
		t.Fatal(got)
	}
	e := &shape{kind: 1, x: 0, y: 0, w: 2000, h: 2000}
	if got := e.outlineToward(0, 1000); !near(got, pt{0, 1000}) {
		t.Fatal(got)
	}
	turned := &shape{kind: 0, x: 0, y: 0, w: 2000, h: 1000, angle: math.Pi / 2} // a quarter turn: the box hangs down from the corner on its left
	if got := turned.center(); !near(got, pt{-500, 1000}) {
		t.Fatal(got)
	}
	if d := r.outwardAt(3000, 1500); !near(pt{d[0] * 100, d[1] * 100}, pt{100, 0}) {
		t.Fatal(d)
	}
}

func TestPaperEveryTemplate(t *testing.T) {
	for tpl := range inkpb.Template_name {
		for _, inf := range []bool{false, true} {
			var sink recorder
			drawPaper(&sink, inkpb.Template(tpl), 21000, 29700, inf, 0, 0, 21000, 29700, false)
			if tpl != 0 && sink.paths == 0 && !(inf && inkpb.Template(tpl) == inkpb.Template_TEMPLATE_CORNELL) {
				t.Errorf("template %d (infinite %v) drew nothing", tpl, inf)
			}
		}
	}
}

type recorder struct{ paths int }

func (r *recorder) Save()                                                          {}
func (r *recorder) Restore()                                                       {}
func (r *recorder) Transform(Matrix)                                               {}
func (r *recorder) Clip(x, y, w, h float64)                                        {}
func (r *recorder) Path(p Path, s Style)                                           { r.paths++ }
func (r *recorder) Text(x, y float64, s string, z float64, c Color, b bool, a int) {}
func (r *recorder) Image(Image, float64, float64, float64, float64, float64, float64) bool {
	return true
}

func TestPDFOfEverything(t *testing.T) {
	p := NewPDF()
	pg := page(t, everything(t))
	p.AddPage(pg, Options{})
	p.AddPage(pg, Options{Dark: true}) // a PDF is always for paper
	out := p.Bytes()
	if !bytes.HasPrefix(out, []byte("%PDF-1.4")) || !bytes.HasSuffix(out, []byte("%%EOF\n")) || bytes.Count(out, []byte("/Type /Page ")) != 2 {
		t.Fatal("not the file we meant")
	}
	// Every offset in the table is where its object starts.
	i := bytes.LastIndex(out, []byte("xref\n"))
	lines := strings.Split(string(out[i:]), "\n")
	for n, l := range lines[3:] {
		if !strings.HasSuffix(l, " n ") {
			break
		}
		var off int
		if _, err := fmtSscan(l[:10], &off); err != nil || !bytes.HasPrefix(out[off:], []byte(itoa(n+1)+" 0 obj")) {
			t.Fatalf("object %d is not at %q", n+1, l)
		}
	}
	// A real reader draws it, if there is one here.
	if bin, err := exec.LookPath("pdftoppm"); err == nil {
		dir := t.TempDir()
		os.WriteFile(filepath.Join(dir, "a.pdf"), out, 0o644)
		if msg, err := exec.Command(bin, "-png", "-r", "40", filepath.Join(dir, "a.pdf"), filepath.Join(dir, "out")).CombinedOutput(); err != nil || len(msg) > 0 {
			t.Fatalf("pdftoppm: %v %s", err, msg)
		}
		if m, _ := filepath.Glob(filepath.Join(dir, "out*.png")); len(m) != 2 {
			t.Fatal("pages drawn:", m)
		}
	}
}

func fmtSscan(s string, v *int) (int, error) { return fmt.Sscanf(s, "%d", v) }

func itoa(n int) string { return fmt.Sprint(n) }

// A page of an imported PDF: the original page goes under the ink, as a real PDF page.
func TestUnderlayPutsTheOriginalPageUnderTheInk(t *testing.T) {
	// The original: a one page PDF with its own text, made with our own writer.
	src := NewPDF()
	src.BeginPage(0, 0, 21000, 29700, ARGB(0xFFFFFFFF))
	src.Text(3000, 5000, "ORIGINAL SLIDE TEXT", 900, ARGB(0xFF000000), false, 0)
	src.EndPage()
	srcBytes := src.Bytes()

	pg := page(t, log(t,
		ev("", &inkpb.PageSet{Width: 21000, Height: 29700, PdfPage: 1}),
		ev("t", &inkpb.TextBoxSet{X: 3000, Y: 9000, Width: 8000, FontSize: 700, Text: "Handwritten note"}),
	))
	base := NewPDF()
	base.AddPage(pg, Options{PDFBehind: true})
	b := base.Bytes()
	out, err := Underlay(b, map[int]Source{1: {srcBytes, 1}})
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "o.pdf"), out, 0o644)
	txt, err := exec.Command("pdftotext", filepath.Join(dir, "o.pdf"), "-").Output()
	if err != nil {
		t.Skip("no pdftotext here:", err)
	}
	if !strings.Contains(string(txt), "ORIGINAL SLIDE TEXT") || !strings.Contains(string(txt), "Handwritten note") {
		t.Fatalf("the page has: %q", txt)
	}
	// A page that is not there, or a file that is not a PDF, is an error and not a blank page.
	if _, err := Underlay(b, map[int]Source{1: {srcBytes, 7}}); err == nil {
		t.Fatal("page 7 of a one page PDF")
	}
	if _, err := Underlay(b, map[int]Source{1: {[]byte("not a pdf"), 1}}); err == nil {
		t.Fatal("not a PDF")
	}
	if got, err := Underlay(b, nil); err != nil || !bytes.Equal(got, b) {
		t.Fatal("nothing to put under changed the file")
	}
}
