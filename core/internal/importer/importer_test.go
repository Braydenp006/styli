package importer

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"styli/core/internal/ink"
	"styli/core/internal/ink/inkpb"
)

// ---------------------------------------------------------------- Samsung Notes

func readSample(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestSamsungHandwriting(t *testing.T) {
	nbs, err := Import("Lecture 3_251009_012211.sdocx", readSample(t, "samsung-text.sdocx"))
	if err != nil {
		t.Fatal(err)
	}
	if len(nbs) != 1 {
		t.Fatalf("want one note, got %d", len(nbs))
	}
	nb := nbs[0]
	if nb.Title != "Lecture 3" {
		t.Errorf("the export date should come off the title, got %q", nb.Title)
	}
	if len(nb.Pages) != 1 {
		t.Fatalf("want one page, got %d", len(nb.Pages))
	}
	pg := nb.Pages[0]
	if pg.Width != a4W || pg.Height < 29000 || pg.Height > 30000 {
		t.Errorf("an A4 page should stay A4, got %dx%d", pg.Width, pg.Height)
	}
	if pg.Template != inkpb.Template_TEMPLATE_LINED {
		t.Errorf("lined paper should stay lined, got %v", pg.Template)
	}
	if len(pg.Strokes) < 100 {
		t.Fatalf("the handwriting should come through, got %d strokes", len(pg.Strokes))
	}
	pressured := 0
	for _, s := range pg.Strokes {
		if s.Tool != inkpb.Tool_TOOL_PEN || s.Color>>24 != 0xFF || s.Width == 0 {
			t.Fatalf("a pen stroke came through as %v colour %08x width %d", s.Tool, s.Color, s.Width)
		}
		for i := range s.X {
			if s.X[i] < 0 || s.X[i] > int32(pg.Width) || s.Y[i] < 0 || s.Y[i] > int32(pg.Height) {
				t.Fatalf("a point fell off the page: %d,%d", s.X[i], s.Y[i])
			}
		}
		if len(s.Pressure) == len(s.X) {
			pressured++
		}
	}
	if pressured == 0 {
		t.Error("the pen's pressure was lost")
	}
}

func TestSamsungPicture(t *testing.T) {
	nbs, err := Import("picture.sdocx", readSample(t, "samsung-image.sdocx"))
	if err != nil {
		t.Fatal(err)
	}
	pg := nbs[0].Pages[0]
	if len(pg.Images) != 1 {
		t.Fatalf("want one picture, got %d", len(pg.Images))
	}
	im := pg.Images[0]
	if len(im.Data) == 0 || im.Ext == "" || im.SrcW == 0 || im.Width == 0 || im.Height == 0 {
		t.Errorf("the picture is incomplete: %+v", Image{X: im.X, Y: im.Y, Width: im.Width, Height: im.Height, Ext: im.Ext, SrcW: im.SrcW, SrcH: im.SrcH})
	}
	if im.X < 0 || im.X+int32(im.Width) > int32(pg.Width) {
		t.Errorf("the picture is off the page at %d, %d wide", im.X, im.Width)
	}
	if len(pg.Strokes) == 0 {
		t.Error("the writing under the picture was lost")
	}
}

// A damaged page must give an error, never a crash.
func TestSamsungDamagedPages(t *testing.T) {
	data := readSample(t, "samsung-text.sdocx")
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	var page []byte
	files := map[string][]byte{}
	for _, f := range z.File {
		b, _ := readMember(f)
		files[f.Name] = b
		if strings.HasSuffix(f.Name, ".page") {
			page = b
		}
	}
	for _, cut := range []int{0, 3, 8, 40, len(page) / 3, len(page) / 2, len(page) - 40} {
		for _, flip := range []bool{false, true} {
			bad := append([]byte(nil), page[:cut]...)
			if flip {
				bad = append([]byte(nil), page...)
				for i := cut; i < len(bad) && i < cut+16; i++ {
					bad[i] ^= 0xFF
				}
			}
			repl := map[string][]byte{}
			for k, v := range files {
				repl[k] = v
				if strings.HasSuffix(k, ".page") {
					repl[k] = bad
				}
			}
			_, _ = Import("damaged.sdocx", makeZip(t, repl)) // only a panic fails
		}
	}
}

// ---------------------------------------------------------------- Notability

// plist builds binary property lists for the tests: just the kinds a keyed
// archive uses.
type plist struct{ objs [][]byte }

type plUID uint64

func (p *plist) add(v any) int {
	i := len(p.objs)
	p.objs = append(p.objs, nil)
	var b []byte
	head := func(kind byte, n int) {
		if n < 15 {
			b = append(b, kind<<4|byte(n))
			return
		}
		b = append(b, kind<<4|0xF, 0x13)
		b = binary.BigEndian.AppendUint64(b, uint64(n))
	}
	ref := func(v any) []byte { return binary.BigEndian.AppendUint16(nil, uint16(p.add(v))) }
	switch v := v.(type) {
	case int:
		b = append(b, 0x13)
		b = binary.BigEndian.AppendUint64(b, uint64(v))
	case float64:
		b = append(b, 0x23)
		b = binary.BigEndian.AppendUint64(b, math.Float64bits(v))
	case string:
		head(5, len(v))
		b = append(b, v...)
	case []byte:
		head(4, len(v))
		b = append(b, v...)
	case plUID:
		b = append(b, 0x83)
		b = binary.BigEndian.AppendUint32(b, uint32(v))
	case []any:
		var refs []byte
		for _, e := range v {
			refs = append(refs, ref(e)...)
		}
		head(0xA, len(v))
		b = append(b, refs...)
	case map[string]any:
		keys := make([]string, 0, len(v))
		for k := range v {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		var ks, vs []byte
		for _, k := range keys {
			ks = append(ks, ref(k)...)
			vs = append(vs, ref(v[k])...)
		}
		head(0xD, len(v))
		b = append(b, ks...)
		b = append(b, vs...)
	default:
		panic(fmt.Sprintf("plist: %T", v))
	}
	p.objs[i] = b
	return i
}

func (p *plist) bytes(top any) []byte {
	p.add(top)
	out := []byte("bplist00")
	var offsets []uint64
	for _, o := range p.objs {
		offsets = append(offsets, uint64(len(out)))
		out = append(out, o...)
	}
	table := uint64(len(out))
	for _, o := range offsets {
		out = binary.BigEndian.AppendUint64(out, o)
	}
	out = append(out, make([]byte, 6)...)
	out = append(out, 8, 2)
	out = binary.BigEndian.AppendUint64(out, uint64(len(p.objs)))
	out = binary.BigEndian.AppendUint64(out, 0)
	return binary.BigEndian.AppendUint64(out, table)
}

func floats32(v ...float64) []byte {
	var b []byte
	for _, f := range v {
		b = binary.LittleEndian.AppendUint32(b, math.Float32bits(float32(f)))
	}
	return b
}

func ints32(v ...int) []byte {
	var b []byte
	for _, n := range v {
		b = binary.LittleEndian.AppendUint32(b, uint32(int32(n)))
	}
	return b
}

// session builds a Notability Session.plist as a keyed archive: the root is
// object 1, reached through $top like the real files.
func session(root map[string]any) []byte {
	var p plist
	return p.bytes(map[string]any{
		"$archiver": "NSKeyedArchiver",
		"$top":      map[string]any{"root": plUID(1)},
		"$objects":  []any{"$null", root},
	})
}

func makeZip(t *testing.T, files map[string][]byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	names := make([]string, 0, len(files))
	for n := range files {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		f, err := w.Create(n)
		if err != nil {
			t.Fatal(err)
		}
		f.Write(files[n])
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// tinyPDF is a one-page PDF of the given size in points.
func tinyPDF(w, h int) []byte {
	objs := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %d %d] >>", w, h),
	}
	out := "%PDF-1.4\n"
	var offs []int
	for i, o := range objs {
		offs = append(offs, len(out))
		out += fmt.Sprintf("%d 0 obj\n%s\nendobj\n", i+1, o)
	}
	xref := len(out)
	out += fmt.Sprintf("xref\n0 %d\n0000000000 65535 f \n", len(objs)+1)
	for _, o := range offs {
		out += fmt.Sprintf("%010d 00000 n \n", o)
	}
	out += fmt.Sprintf("trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objs)+1, xref)
	return []byte(out)
}

func tinyPNG(t *testing.T) []byte {
	img := image.NewRGBA(image.Rect(0, 0, 40, 20))
	for x := 0; x < 40; x++ {
		img.Set(x, 10, color.RGBA{200, 0, 0, 255})
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// notabilityNote is a small note: a native page, then a landscape page of a
// PDF, with a pen stroke and a highlighter stroke on the first page, an
// eraser path, a stroke on the second page, flowing text, a text box and a
// picture.
func notabilityNote(t *testing.T) []byte {
	const canvas = 600.0
	s := 612 / canvas
	page1H := 803.25 / s // the first page's height on the canvas
	hash := map[string]any{
		"numcurves": 4,
		"numpoints": 9,
		"curvespoints": floats32(
			100, 100, 200, 100, 300, 120, // pen on page 1
			50, 400, 250, 400, // highlighter on page 1
			10, 10, 20, 20, // an eraser's path
			100, page1H+100, // a dot on page 2
		),
		"curvesnumpoints": ints32(3, 2, 2, 1),
		"curveswidth":     floats32(2, 20, 10, 3),
		"curvescolors":    []byte{0x12, 0x03, 0x77, 0xFF, 0xFF, 0xEB, 0x3B, 0xFF, 0, 0, 0, 0xFF, 0, 0x80, 0, 0xFF},
		"curvesstyles":    []byte{3, 4, 5, 3},
	}
	root := map[string]any{
		"name":                    "Biology week 2",
		"creationDate":            map[string]any{"NS.time": 700000000.0},
		"documentPaperAttributes": map[string]any{"paperSize": "letter"},
		"sessionFormatVersion":    5,
		"richText": map[string]any{
			"reflowState":         map[string]any{"pageWidthInDocumentCoordsKey": canvas},
			"Handwriting Overlay": map[string]any{"SpatialHash": hash},
			"attributedString":    map[string]any{"stringKey": "\n\nCells and tissues"},
			"pageLayoutArray": map[string]any{"NS.objects": []any{
				map[string]any{"kPageLayoutPDFPageNumberKey": math.MaxInt64},
				map[string]any{"kPageLayoutPDFFileNameKey": "handout.pdf", "kPageLayoutPDFPageNumberKey": 1},
			}},
			"mediaObjects": map[string]any{"NS.objects": []any{
				map[string]any{"textStore": map[string]any{"attributedString": map[string]any{"stringKey": "Label"}},
					"documentOrigin": "{300, 500}", "unscaledContentSize": "{120, 30}"},
				map[string]any{"relativePath": "Images/cell.png",
					"documentOrigin": "{20, 600}", "unscaledContentSize": "{80, 40}"},
			}},
		},
	}
	return makeZip(t, map[string][]byte{
		"Biology week 2/Session.plist":        session(root),
		"Biology week 2/PDFs/handout.pdf":     tinyPDF(792, 612),
		"Biology week 2/Images/cell.png":      tinyPNG(t),
		"Biology week 2/Recordings/rec-1.m4a": []byte("not really audio"),
		"Biology week 2/metadata.plist":       session(map[string]any{}),
	})
}

func TestNotabilityNote(t *testing.T) {
	nbs, err := Import("Biology week 2.note", notabilityNote(t))
	if err != nil {
		t.Fatal(err)
	}
	nb := nbs[0]
	if nb.Title != "Biology week 2" || nb.Made.Year() != 2023 {
		t.Errorf("title %q made %v", nb.Title, nb.Made)
	}
	if len(nb.Pages) != 2 || len(nb.PDFs) != 1 {
		t.Fatalf("want two pages and one PDF, got %d and %d", len(nb.Pages), len(nb.PDFs))
	}
	p1, p2 := nb.Pages[0], nb.Pages[1]
	if p1.Width != letterW || p1.PDFPage != 0 {
		t.Errorf("the first page should be a letter page, got %d wide on PDF page %d", p1.Width, p1.PDFPage)
	}
	if p2.PDFPage != 1 || p2.PDFSource != 0 || p2.Width <= p2.Height {
		t.Errorf("the second page should be the landscape PDF page, got %dx%d on PDF page %d", p2.Width, p2.Height, p2.PDFPage)
	}
	if len(p1.Strokes) != 2 || len(p2.Strokes) != 1 {
		t.Fatalf("want two strokes on page 1 and one on page 2 (the eraser left out), got %d and %d", len(p1.Strokes), len(p2.Strokes))
	}
	pen, hi := p1.Strokes[0], p1.Strokes[1]
	if pen.Tool != inkpb.Tool_TOOL_PEN || pen.Color != 0xFF120377 {
		t.Errorf("the pen came through as %v %08x", pen.Tool, pen.Color)
	}
	if hi.Tool != inkpb.Tool_TOOL_HIGHLIGHTER || hi.Color>>24 > 0x99 || hi.Color&0xFFFFFF != 0xFFEB3B {
		t.Errorf("the highlighter came through as %v %08x", hi.Tool, hi.Color)
	}
	// 100 canvas units at 612/600 points each, plus the 12-point margin.
	if want := int32((100*scaleFor(600) + 12) * unitsPerPoint); abs(pen.X[0]-want) > 2 {
		t.Errorf("the pen starts at x %d, want %d", pen.X[0], want)
	}
	if got := p2.Strokes[0].Y[0]; got < 0 || got > int32(p2.Height)/2 {
		t.Errorf("the dot should be near the top of page 2, got y %d of %d", got, p2.Height)
	}
	if len(p1.Texts) != 2 {
		t.Fatalf("want the flowing text and the text box, got %d texts", len(p1.Texts))
	}
	texts := []string{p1.Texts[0].Text, p1.Texts[1].Text}
	sort.Strings(texts)
	if texts[0] != "Cells and tissues" || texts[1] != "Label" {
		t.Errorf("texts %q", texts)
	}
	if len(p1.Images) != 1 || p1.Images[0].Ext != "png" || p1.Images[0].SrcW != 40 {
		t.Errorf("the picture did not come through: %d pictures", len(p1.Images))
	}
	if nb.Skipped["audio recording"] != 1 {
		t.Errorf("the recording should be counted as left out, got %v", nb.Skipped)
	}
}

func scaleFor(canvas float64) float64 { return 612 / canvas }

func abs(v int32) int32 {
	if v < 0 {
		return -v
	}
	return v
}

func TestNotabilityDarkPaperInk(t *testing.T) {
	hash := map[string]any{
		"numcurves":       3,
		"curvespoints":    floats32(10, 10, 20, 20, 30, 30, 40, 40, 50, 50, 60, 60),
		"curvesnumpoints": ints32(2, 2, 2),
		"curveswidth":     floats32(2, 2, 2),
		"curvescolors":    []byte{0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0x00, 0x00, 0xFF, 0xF8, 0xF8, 0xF8, 0xFF},
		"curvesstyles":    []byte{3, 3, 3},
	}
	data := makeZip(t, map[string][]byte{"N/Session.plist": session(map[string]any{"name": "Night",
		"richText": map[string]any{"Handwriting Overlay": map[string]any{"SpatialHash": hash}}})})
	nbs, err := Import("Night.note", data)
	if err != nil {
		t.Fatal(err)
	}
	st := nbs[0].Pages[0].Strokes
	if st[0].Color != 0xFF000000 {
		t.Errorf("white ink on dark paper should be kept as ordinary ink, got %08x", st[0].Color)
	}
	if st[2].Color != 0xFF070707 {
		t.Errorf("light grey ink should become dark grey, got %08x", st[2].Color)
	}
	if st[1].Color != 0xFFFF0000 {
		t.Errorf("coloured ink should stay as it is, got %08x", st[1].Color)
	}
}

func TestNotabilityDamaged(t *testing.T) {
	good := notabilityNote(t)
	z, _ := zip.NewReader(bytes.NewReader(good), int64(len(good)))
	var plistBytes []byte
	for _, f := range z.File {
		if strings.HasSuffix(f.Name, "Session.plist") {
			plistBytes, _ = readMember(f)
		}
	}
	for cut := 0; cut < len(plistBytes); cut += max(1, len(plistBytes)/60) {
		bad := append([]byte(nil), plistBytes...)
		bad[cut] ^= 0x5A
		_, _ = Import("x.note", makeZip(t, map[string][]byte{"x/Session.plist": bad}))
		_, _ = Import("x.note", makeZip(t, map[string][]byte{"x/Session.plist": plistBytes[:cut]}))
	}
	// Point counts that run past the points must be refused.
	hash := map[string]any{
		"numcurves":       1,
		"curvespoints":    floats32(1, 2),
		"curvesnumpoints": ints32(1 << 30),
	}
	data := makeZip(t, map[string][]byte{"x/Session.plist": session(map[string]any{
		"richText": map[string]any{"Handwriting Overlay": map[string]any{"SpatialHash": hash}}})})
	if _, err := Import("x.note", data); err == nil {
		t.Error("damaged ink should give an error")
	}
}

// ---------------------------------------------------------------- the rest

func TestFilesStyliCantRead(t *testing.T) {
	if _, err := Import("Physics.goodnotes", []byte("PK whatever")); !errors.Is(err, ErrGoodNotes) {
		t.Errorf("a GoodNotes file should say it can't be brought in yet, got %v", err)
	}
	if _, err := Import("notes.txt", []byte("hello")); !errors.Is(err, ErrNotRecognised) {
		t.Errorf("a text file should not be recognised, got %v", err)
	}
	if _, err := Import("other.zip", makeZip(t, map[string][]byte{"a.txt": []byte("x")})); !errors.Is(err, ErrNotRecognised) {
		t.Errorf("a zip with no notes should not be recognised, got %v", err)
	}
	if _, err := Import("gn.zip", makeZip(t, map[string][]byte{"a.goodnotes": []byte("x")})); !errors.Is(err, ErrGoodNotes) {
		t.Errorf("a zip of only GoodNotes files should say so, got %v", err)
	}
}

func TestZipOfNotes(t *testing.T) {
	data := makeZip(t, map[string][]byte{
		"export/Lecture_251009_012211.sdocx": readSample(t, "samsung-text.sdocx"),
		"export/Biology week 2.note":         notabilityNote(t),
		"export/Physics.goodnotes":           []byte("x"),
		"__MACOSX/export/._Physics.note":     []byte("x"),
	})
	nbs, err := Import("export.zip", data)
	if err != nil {
		t.Fatal(err)
	}
	var titles []string
	skipped := 0
	for _, nb := range nbs {
		titles = append(titles, nb.Title)
		skipped += nb.Skipped["note file that couldn't be read"]
	}
	sort.Strings(titles)
	if strings.Join(titles, ",") != "Biology week 2,Lecture" {
		t.Errorf("titles %q", titles)
	}
	if skipped != 1 {
		t.Errorf("the damaged GoodNotes file should be counted as left out once, got %d", skipped)
	}
}

func TestWriteMakesANotebookStyliOpens(t *testing.T) {
	dir := t.TempDir()
	for _, data := range [][]byte{notabilityNote(t), notabilityNote(t)} {
		nbs, err := Import("Biology week 2.note", data)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := Write(dir, nbs[0], NewWriter()); err != nil {
			t.Fatal(err)
		}
	}
	nbDir := filepath.Join(dir, "Biology week 2.ink")
	if _, err := os.Stat(filepath.Join(dir, "Biology week 2 2.ink")); err != nil {
		t.Error("a second import of the same note should get its own name")
	}
	var meta struct {
		Title, Kind string
		Made        int64
	}
	mb, _ := os.ReadFile(filepath.Join(nbDir, "note.json"))
	if err := json.Unmarshal(mb, &meta); err != nil || meta.Title != "Biology week 2" || meta.Kind != "pdf" || meta.Made == 0 {
		t.Errorf("note.json %s (%v)", mb, err)
	}
	if _, err := os.Stat(filepath.Join(nbDir, "source.pdf")); err != nil {
		t.Error("the PDF was not kept")
	}
	pics, _ := filepath.Glob(filepath.Join(nbDir, "pictures", "*.png"))
	if len(pics) != 1 {
		t.Errorf("want one picture file, got %d", len(pics))
	}
	logs, _ := filepath.Glob(filepath.Join(nbDir, "page-*.stylog"))
	if len(logs) != 2 {
		t.Fatalf("want two page logs, got %d", len(logs))
	}
	strokes := 0
	for _, l := range logs {
		b, _ := os.ReadFile(l)
		pg, err := ink.ReadPage(b)
		if err != nil {
			t.Fatal(err)
		}
		for _, o := range pg.Layers {
			if o.Kind == "stroke" {
				strokes++
			}
		}
	}
	if strokes != 3 {
		t.Errorf("want three strokes back from the logs, got %d", strokes)
	}
	left, _ := filepath.Glob(filepath.Join(dir, ".styli-import-*"))
	if len(left) != 0 {
		t.Errorf("working folders were left behind: %v", left)
	}
}
