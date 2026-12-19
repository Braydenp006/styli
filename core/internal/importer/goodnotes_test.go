package importer

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math"
	"os"
	"strings"
	"testing"

	"google.golang.org/protobuf/encoding/protowire"

	"styli/core/internal/ink/inkpb"
)

// The sample is a throwaway notebook made for this (samples/ is not in git):
// page 1 says "Hello Test" in 14 pen strokes on grid paper, page 2 is empty.
func TestGoodNotesSample(t *testing.T) {
	b, err := os.ReadFile("../../../samples/goodnotes/hello-test.goodnotes")
	if err != nil {
		t.Skip("no sample:", err)
	}
	nbs, err := Import("hello-test.goodnotes", b)
	if err != nil {
		t.Fatal(err)
	}
	nb := nbs[0]
	if nb.Title != "Untitled (Draft)" || len(nb.PDFs) != 1 || len(nb.Pages) != 2 || len(nb.Skipped) != 0 {
		t.Fatalf("title %q, %d PDFs, %d pages, skipped %v", nb.Title, len(nb.PDFs), len(nb.Pages), nb.Skipped)
	}
	p := nb.Pages[0]
	// 834.24 × 1078.82 canvas units is the paper's 455.04 × 588.45 pt.
	if p.Width != 16053 || p.Height != 20759 || p.PDFPage != 1 || len(p.Strokes) != 14 || len(nb.Pages[1].Strokes) != 0 {
		t.Fatalf("page 1: %d×%d, PDF page %d, %d strokes", p.Width, p.Height, p.PDFPage, len(p.Strokes))
	}
	s := p.Strokes[0]
	if s.Tool != inkpb.Tool_TOOL_PEN || s.Color != 0xFF1E1B1B || len(s.X) != 19 || s.X[0] != 13597 || s.Y[0] != 9755 {
		t.Errorf("first stroke: %v %08x %d points from (%d, %d)", s.Tool, s.Color, len(s.X), s.X[0], s.Y[0])
	}
	if _, err := Write(t.TempDir(), nb, NewWriter()); err != nil {
		t.Fatal(err)
	}
}

// gnMsg builds a message from fields: a varint for uint64, a fixed32 float
// for float32, bytes for string, []byte and nested gnMsg.
type gnF struct {
	n protowire.Number
	v any
}

func gnMsg(fs ...gnF) []byte {
	var b []byte
	for _, f := range fs {
		switch v := f.v.(type) {
		case uint64:
			b = protowire.AppendTag(b, f.n, protowire.VarintType)
			b = protowire.AppendVarint(b, v)
		case float32:
			b = protowire.AppendTag(b, f.n, protowire.Fixed32Type)
			b = protowire.AppendFixed32(b, math.Float32bits(v))
		case string:
			b = protowire.AppendTag(b, f.n, protowire.BytesType)
			b = protowire.AppendString(b, v)
		case []byte:
			b = protowire.AppendTag(b, f.n, protowire.BytesType)
			b = protowire.AppendBytes(b, v)
		}
	}
	return b
}

func gnRecs(recs ...[]byte) []byte {
	var b []byte
	for _, r := range recs {
		b = protowire.AppendBytes(b, r)
	}
	return b
}

func gnReg(val string, ver uint64) []byte {
	return gnMsg(gnF{1, val}, gnF{2, gnMsg(gnF{1, ver})})
}

// gnTpl packs a container: sig, then the values (u16 for "v" places is the caller's job).
func gnTpl(sig string, vals ...any) []byte {
	var b bytes.Buffer
	b.WriteString("tpl\x00")
	binary.Write(&b, binary.LittleEndian, uint32(0))
	b.WriteString(sig)
	b.WriteByte(0)
	for _, v := range vals {
		binary.Write(&b, binary.LittleEndian, v)
	}
	// Stored ("bv4-"), not packed: the frame reader is tested on its own below.
	var f bytes.Buffer
	f.WriteString("bv4-")
	binary.Write(&f, binary.LittleEndian, uint32(b.Len()))
	f.Write(b.Bytes())
	f.WriteString("bv4$")
	return f.Bytes()
}

func gnStroke(id string, blob []byte, r, g, bl, a float32, deleted bool) [][]byte {
	return gnMovedStroke(id, blob, r, g, bl, a, deleted, []byte{})
}

// gnMovedStroke is a stroke moved after drawing by move ({1: dx, 2: dy}).
func gnMovedStroke(id string, blob []byte, r, g, bl, a float32, deleted bool, move []byte) [][]byte {
	del := uint64(0)
	if deleted {
		del = 1
	}
	head := gnMsg(gnF{1, id}, gnF{3, del}, gnF{16, uint64(24)})
	body := gnMsg(gnF{7, gnMsg(gnF{1, id}, gnF{2, blob}, gnF{4, gnMsg(gnF{1, r}, gnF{2, g}, gnF{3, bl}, gnF{4, a})}, gnF{6, move})})
	return [][]byte{head, body}
}

func makeGoodNotes(t *testing.T) []byte {
	t.Helper()
	// A pen stroke: one start (x, y, half-width) and two curves (control, end), each with widths.
	pen := gnTpl(gnPressure,
		uint16(2),
		uint32(3), []uint16{0, 1, 1},
		uint32(3), []float32{132, 264, 1},
		uint32(12), []float32{264, 264, 1, 330, 264, 1, 396, 264, 0.5, 462, 264, 0.5},
		uint32(0), uint32(0), uint32(0), uint32(0), uint32(0), uint32(0), uint32(0))
	// A highlighter: the one-width container, see-through.
	hl := gnTpl(gnUniform+"vA(f)",
		uint16(2), float32(24),
		uint32(2), []uint16{0, 1},
		uint32(1), []float32{0, 0},
		uint32(1), []float32{132, 0, 264, 0},
		uint16(1), uint32(0))
	odd := gnTpl("vA(v)", uint16(1), uint32(0))
	var page [][]byte
	page = append(page, gnStroke("S1", pen, 1, 0, 0, 1, false)...)
	page = append(page, gnStroke("S2", hl, 1, 1, 0, 0.4, false)...)
	page = append(page, gnStroke("S3", pen, 0, 0, 1, 1, true)...) // erased
	page = append(page, gnStroke("S4", odd, 0, 0, 0, 1, false)...)
	page = append(page, gnMovedStroke("S5", pen, 0, 0, 1, 1, false, gnMsg(gnF{1, float32(132)}, gnF{2, float32(-132)}))...) // moved an inch right and up
	page = append(page, gnMovedStroke("S6", pen, 0, 0, 1, 1, false, gnMsg(gnF{1, float32(1)}, gnF{3, float32(2)}))...)      // a move of an unknown kind
	page = append(page, gnMsg(gnF{1, "P1"}, gnF{16, uint64(24)}), gnMsg(gnF{1, gnMsg(gnF{1, "P1"})}))                       // a picture
	events := gnRecs(
		gnMsg(gnF{1, "DOC"}, gnF{30, gnMsg(gnF{1, "DOC"}, gnF{2, gnReg("Physics", 1)})}),
		gnMsg(gnF{1, "PAPERID"}, gnF{6, gnMsg(gnF{1, "PAPERID"}, gnF{2, "PAPERFILE"})}),
		gnMsg(gnF{1, "LAYER"}, gnF{2, gnMsg(gnF{4, "PAPERID"}, gnF{5, uint64(1)}, gnF{8, gnMsg(gnF{1, float32(1320)}, gnF{2, float32(2640)})})}),
		// Made first, but its key puts it second.
		gnMsg(gnF{1, "AAAAAAAA-0000-0000-0000-000000000001"}, gnF{54, gnMsg(gnF{2, "AAAAAAAA-0000-0000-0000-000000000001"}, gnF{3, gnReg("LAYER", 1)}, gnF{4, gnReg("m", 1)})}),
		gnMsg(gnF{1, "BBBBBBBB-0000-0000-0000-000000000001"}, gnF{54, gnMsg(gnF{2, "BBBBBBBB-0000-0000-0000-000000000001"}, gnF{3, gnReg("LAYER", 1)}, gnF{4, gnReg("b", 1)})}),
		// A third page, then removed.
		gnMsg(gnF{1, "CCCCCCCC-0000-0000-0000-000000000001"}, gnF{54, gnMsg(gnF{2, "CCCCCCCC-0000-0000-0000-000000000001"}, gnF{3, gnReg("LAYER", 1)}, gnF{4, gnReg("c", 1)})}),
		gnMsg(gnF{56, gnMsg(gnF{1, "CCCCCCCC-0000-0000-0000-000000000001"})}),
	)
	return makeZip(t, map[string][]byte{
		"schema.pb":             {0x08, 0x18},
		"index.events.pb":       events,
		"index.notes.pb":        {},
		"attachments/PAPERFILE": []byte("%PDF-1.7 paper"),
		// Page files are named with the id's last digit changed.
		"notes/AAAAAAAA-0000-0000-0000-000000000002": gnRecs(page...),
		"notes/BBBBBBBB-0000-0000-0000-000000000002": {},
	})
}

func TestGoodNotesNotebook(t *testing.T) {
	nbs, err := Import("x.goodnotes", makeGoodNotes(t))
	if err != nil {
		t.Fatal(err)
	}
	nb := nbs[0]
	if nb.Title != "Physics" || len(nb.Pages) != 2 || len(nb.PDFs) != 1 {
		t.Fatalf("title %q, %d pages, %d PDFs", nb.Title, len(nb.Pages), len(nb.PDFs))
	}
	if len(nb.Pages[0].Strokes) != 0 {
		t.Fatal("page order: the empty page (key b) comes first")
	}
	p := nb.Pages[1]
	if p.Width != 25400 || p.Height != 50800 || p.PDFPage != 1 { // 1320 units = 720 pt = 10 inches
		t.Fatalf("size %d×%d, PDF page %d", p.Width, p.Height, p.PDFPage)
	}
	if len(p.Strokes) != 3 {
		t.Fatalf("%d strokes, want the pen, the highlighter and the moved pen (the erased one left out)", len(p.Strokes))
	}
	pen, hl, moved := p.Strokes[0], p.Strokes[1], p.Strokes[2]
	if len(moved.X) != 4 || moved.X[0] != 2540+2540 || moved.Y[0] != 5080-2540 {
		t.Errorf("moved pen starts at (%d, %d), want (5080, 2540)", moved.X[0], moved.Y[0])
	}
	// Points: the start, the two controls, the last end; 132 units = 1 inch = 2540.
	wantX := []int32{2540, 5080, 7620, 8890}
	if pen.Tool != inkpb.Tool_TOOL_PEN || pen.Color != 0xFFFF0000 || len(pen.X) != 4 {
		t.Fatalf("pen %+v", pen)
	}
	for i, x := range wantX {
		if pen.X[i] != x || pen.Y[i] != 5080 {
			t.Errorf("pen point %d: (%d, %d), want (%d, 5080)", i, pen.X[i], pen.Y[i], x)
		}
	}
	if pen.Width != 38 || len(pen.Pressure) != 4 || pen.Pressure[0] != 255 || pen.Pressure[3] != 128 {
		t.Errorf("pen width %d, pressure %v", pen.Width, pen.Pressure)
	}
	if hl.Tool != inkpb.Tool_TOOL_HIGHLIGHTER || hl.Color>>24 != 0x66 || len(hl.X) != 3 || hl.X[2] != 5080 || hl.Pressure != nil {
		t.Errorf("highlighter %+v", hl)
	}
	if nb.Skipped["picture"] != 1 || nb.Skipped["stroke Styli can't read yet"] != 1 || nb.Skipped["moved stroke"] != 1 {
		t.Errorf("skipped %v", nb.Skipped)
	}
	if _, err := Write(t.TempDir(), nb, NewWriter()); err != nil {
		t.Fatal(err)
	}
}

func TestGoodNotesDamaged(t *testing.T) {
	for _, data := range [][]byte{[]byte("not a zip"), makeZip(t, map[string][]byte{"index.events.pb": {0xFF, 0xFF, 0xFF}})} {
		if _, err := Import("x.goodnotes", data); !errors.Is(err, ErrGoodNotes) {
			t.Errorf("damaged notebook: %v", err)
		}
	}
	// Cut anywhere, a stroke never stops the reader: it is left out, counted.
	blob := gnTpl(gnPressure, uint16(2), uint32(1), []uint16{0}, uint32(3), []float32{1, 2, 3},
		uint32(0), uint32(0), uint32(0), uint32(0), uint32(0), uint32(0), uint32(0), uint32(0))
	for n := 0; n < len(blob); n++ {
		raw, err := appleLZ4(blob[:n])
		if err == nil {
			gnStrokePaths(raw) // must not panic
		}
		if raw, err := appleLZ4(blob); err == nil && n < len(raw) {
			gnStrokePaths(raw[:n])
		}
	}
}

func TestAppleLZ4(t *testing.T) {
	// "abcd", then 8 bytes from 4 back (overlapping), then "x".
	block := []byte{0x44, 'a', 'b', 'c', 'd', 0x04, 0x00, 0x10, 'x'}
	var f bytes.Buffer
	f.WriteString("bv41")
	binary.Write(&f, binary.LittleEndian, uint32(13))
	binary.Write(&f, binary.LittleEndian, uint32(len(block)))
	f.Write(block)
	f.WriteString("bv4-")
	binary.Write(&f, binary.LittleEndian, uint32(2))
	f.WriteString("yz")
	f.WriteString("bv4$")
	got, err := appleLZ4(f.Bytes())
	if err != nil || string(got) != "abcdabcdabcdxyz" {
		t.Fatalf("%q %v", got, err)
	}
	for _, bad := range [][]byte{
		[]byte("bv41\x0d\x00\x00\x00\xff\x00\x00\x00"),                 // packed size past the end
		[]byte("bv41\x05\x00\x00\x00\x03\x00\x00\x00\x00\x09\x00bv4$"), // a match from before the start
		[]byte("bv4-\x05\x00\x00\x00ab"),                               // stored size past the end
		[]byte("zzzz"),
	} {
		if _, err := appleLZ4(bad); err == nil {
			t.Errorf("%q: no error", bad)
		}
	}
}

// FuzzGoodNotesStroke: any bytes in a stroke's blob are left out or read, never a crash.
func FuzzGoodNotesStroke(f *testing.F) {
	f.Add(gnTpl(gnPressure, uint16(2), uint32(1), []uint16{0}, uint32(3), []float32{1, 2, 3},
		uint32(0), uint32(0), uint32(0), uint32(0), uint32(0), uint32(0), uint32(0), uint32(0)))
	f.Add([]byte("bv41\x0d\x00\x00\x00\x09\x00\x00\x00\x44abcd\x04\x00\x10xbv4$"))
	f.Fuzz(func(t *testing.T, b []byte) {
		if raw, err := appleLZ4(b); err == nil {
			gnStrokePaths(raw)
		}
		gnStrokePaths(b)
	})
}

func TestGoodNotesFountainAndCutStrokes(t *testing.T) {
	read := func(blob []byte) []gnPath {
		t.Helper()
		raw, err := appleLZ4(blob)
		if err != nil {
			t.Fatal(err)
		}
		ps, err := gnStrokePaths(raw)
		if err != nil {
			t.Fatal(err)
		}
		return ps
	}
	none := func(n int) []any { // the arrays after the stroke's own, empty
		out := make([]any, n)
		for i := range out {
			out[i] = uint32(0)
		}
		return out
	}
	// A fountain pen: flags 4 then 5, a start (x, y, r, turn), a segment of nine.
	fountain := append([]any{uint16(2), uint32(2), []uint16{4, 5}, uint32(4), []float32{1, 2, 0.5, 9},
		uint32(9), []float32{3, 4, 0.6, 5, 6, 0.7, 9, 9, 9}}, none(7)...)
	ps := read(gnTpl(gnPressure, fountain...))
	if len(ps) != 1 || len(ps[0].x) != 3 || ps[0].x[1] != 3 || ps[0].y[2] != 6 || math.Abs(ps[0].r[2]-0.7) > 1e-6 {
		t.Errorf("fountain pen: %+v", ps)
	}
	// A pen stroke the eraser cut in two: flags 2 and 3, segments (cx, cy, ex, ey, cr, er);
	// one point that is not a number is dropped.
	nan := float32(math.NaN())
	cut := append([]any{uint16(2), float32(-1), uint32(4), []uint16{2, 3, 2, 3}, uint32(6), []float32{1, 1, 0.5, 10, 10, 0.5},
		uint32(12), []float32{2, 2, 3, 3, 0.6, 0.7, nan, 11, 12, 12, 0.6, 0.7}}, none(7)...)
	ps = read(gnTpl(gnPressureCut, cut...))
	if len(ps) != 2 || len(ps[0].x) != 3 || ps[0].x[2] != 3 || math.Abs(ps[0].r[2]-0.7) > 1e-6 || len(ps[1].x) != 2 || ps[1].x[1] != 12 {
		t.Errorf("cut stroke: %+v", ps)
	}
}

// A layout nested millions deep is refused instead of overflowing the stack.
func TestTplReadRefusesDeepLayouts(t *testing.T) {
	deep := strings.Repeat("S(", 4_000_000) + "v" + strings.Repeat(")", 4_000_000)
	if _, err := tplRead(deep, []byte{1, 0}); err == nil {
		t.Fatal("a layout nested 4 million deep should be refused")
	}
	nested := strings.Repeat("S(", maxTplDepth+1) + "v" + strings.Repeat(")", maxTplDepth+1)
	if _, err := tplRead(nested, []byte{1, 0}); err == nil {
		t.Fatal("a layout past the depth limit should be refused")
	}
	if v, err := tplRead("S(S(v))", []byte{7, 0}); err != nil || v[0].list[0].list[0].num != 7 {
		t.Fatalf("a normal nested layout should still read: %v %v", v, err)
	}
}
