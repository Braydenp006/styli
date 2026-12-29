package importer

import (
	"bytes"
	"image"
	"image/png"
	"testing"

	"google.golang.org/protobuf/encoding/protowire"

	"styli/core/internal/ink/inkpb"
)

// gnPt is a point message {1: x, 2: y}.
func gnPt(x, y float32) []byte { return gnMsg(gnF{1, x}, gnF{2, y}) }

// gnShapeRec is a shape: a stroke with an empty point container and its outline f9.
func gnShapeRec(id string, f9 []byte, move []byte) [][]byte {
	empty := gnTpl(gnUniform+"vA(f)", uint16(2), float32(1.559), uint32(0), uint32(0), uint32(0), uint16(1), uint32(0))
	head := gnMsg(gnF{1, id}, gnF{16, uint64(24)})
	body := gnMsg(gnF{7, gnMsg(gnF{1, id}, gnF{2, empty}, gnF{4, gnMsg(gnF{1, float32(0.5)}, gnF{4, float32(1)})}, gnF{6, move}, gnF{9, f9})})
	return [][]byte{head, body}
}

func gnObject(id string, kind uint64, body []byte) [][]byte {
	return [][]byte{gnMsg(gnF{1, id}, gnF{16, uint64(24)}), gnMsg(gnF{protowire.Number(kind), body})}
}

// makeGoodNotesPage is a notebook of one 1320 × 2640 page holding page.
func makeGoodNotesPage(t *testing.T, page [][]byte, files map[string][]byte) []byte {
	t.Helper()
	id := "AAAAAAAA-0000-0000-0000-000000000001"
	events := gnRecs(
		gnMsg(gnF{1, "LAYER"}, gnF{2, gnMsg(gnF{8, gnMsg(gnF{1, float32(1320)}, gnF{2, float32(2640)})})}),
		gnMsg(gnF{1, id}, gnF{54, gnMsg(gnF{2, id}, gnF{3, gnReg("LAYER", 1)}, gnF{4, gnReg("a", 1)})}),
	)
	all := map[string][]byte{"index.events.pb": events, "notes/AAAAAAAA-0000-0000-0000-000000000002": gnRecs(page...)}
	for k, v := range files {
		all[k] = v
	}
	return makeZip(t, all)
}

func TestGoodNotesShapes(t *testing.T) {
	var pic bytes.Buffer
	if err := png.Encode(&pic, image.NewRGBA(image.Rect(0, 0, 4, 2))); err != nil {
		t.Fatal(err)
	}
	var page [][]byte
	// A rectangle 264 × 132 units about (264, 264), moved 132 right: its corner at (264, 198).
	page = append(page, gnShapeRec("R", gnMsg(gnF{3, gnMsg(gnF{1, gnPt(264, 264)}, gnF{2, gnPt(264, 132)})}, gnF{15, float32(1.559)}), gnPt(132, 0))...)
	// An ellipse with radii 132 and 66 about (660, 660), turned a quarter.
	page = append(page, gnShapeRec("E", gnMsg(gnF{4, gnMsg(gnF{1, gnPt(660, 660)}, gnF{2, gnPt(132, 66)}, gnF{3, float32(1.5707964)})}, gnF{15, float32(1.559)}), nil)...)
	// A closed triangle (back to its start) and an open line.
	tri := gnMsg(gnF{1, gnPt(0, 132)}, gnF{1, gnPt(132, 132)}, gnF{1, gnPt(66, 0)}, gnF{1, gnPt(0, 132)})
	page = append(page, gnShapeRec("T", gnMsg(gnF{1, tri}, gnF{15, float32(1.559)}), nil)...)
	page = append(page, gnShapeRec("L", gnMsg(gnF{1, gnMsg(gnF{1, gnPt(0, 0)}, gnF{1, gnPt(132, 0)})}, gnF{15, float32(1.559)}), nil)...)
	// A shape with a field not seen yet: left out.
	page = append(page, gnShapeRec("X", gnMsg(gnF{7, gnPt(1, 1)}, gnF{15, float32(1.559)}), nil)...)
	// A connector through one bend, dashed, with a solid head at its start and an open one at its end.
	page = append(page, gnObject("C", 22, gnMsg(gnF{2, uint64(31)},
		gnF{20, gnMsg(gnF{1, gnMsg(gnF{1, gnPt(0, 0)})}, gnF{2, gnPt(132, 66)}, gnF{3, gnMsg(gnF{1, gnPt(264, 0)})})},
		gnF{30, uint64(2)}, gnF{31, uint64(1)},
		gnF{32, gnMsg(gnF{1, float32(132)}, gnF{2, gnMsg(gnF{2, gnPt(1, 1)})}, gnF{3, gnMsg(gnF{1, gnMsg(gnF{1, float32(1)}, gnF{4, float32(1)})})})}))...)
	// A picture 132 × 66 about (132, 132), and a cropped one (shown smaller than it is).
	page = append(page, gnObject("P", 1, gnMsg(gnF{2, gnMsg(gnF{1, gnPt(66, 99)}, gnF{2, gnPt(132, 66)})}, gnF{3, gnMsg(gnF{1, gnPt(132, 132)}, gnF{2, gnPt(132, 66)})}, gnF{4, "PICFILE"}))...)
	page = append(page, gnObject("Q", 1, gnMsg(gnF{2, gnMsg(gnF{1, gnPt(0, 0)}, gnF{2, gnPt(132, 66)})}, gnF{3, gnMsg(gnF{1, gnPt(33, 33)}, gnF{2, gnPt(66, 66)})}, gnF{4, "PICFILE"}))...)

	nbs, err := Import("s.goodnotes", makeGoodNotesPage(t, page, map[string][]byte{"attachments/PICFILE": pic.Bytes()}))
	if err != nil {
		t.Fatal(err)
	}
	nb := nbs[0]
	pg := nb.Pages[0]
	if len(pg.Shapes) != 3 || len(pg.Strokes) != 1 || len(pg.Connectors) != 1 || len(pg.Images) != 1 {
		t.Fatalf("%d shapes, %d strokes, %d connectors, %d pictures; skipped %v", len(pg.Shapes), len(pg.Strokes), len(pg.Connectors), len(pg.Images), nb.Skipped)
	}
	if nb.Skipped["shape"] != 1 || nb.Skipped["picture"] != 1 {
		t.Errorf("skipped %v, want the unknown shape and the cropped picture", nb.Skipped)
	}
	// 132 units = 1 inch = 2540.
	r := pg.Shapes[0]
	if r.Kind != inkpb.ShapeKind_SHAPE_RECT || r.X != 5080 || r.Y != 3810 || r.Width != 5080 || r.Height != 2540 || r.Color != 0xFF800000 || r.LineWidth != 27 {
		t.Errorf("rectangle %+v", r)
	}
	// Turned a quarter about its centre (12700, 12700): the top-left corner of its 5080 × 2540 box goes to (13970, 10160).
	e := pg.Shapes[1]
	if e.Kind != inkpb.ShapeKind_SHAPE_ELLIPSE || e.Angle != 9000 || e.Width != 5080 || e.Height != 2540 || e.X != 13970 || e.Y != 10160 {
		t.Errorf("ellipse %+v", e)
	}
	tr := pg.Shapes[2]
	if tr.Kind != inkpb.ShapeKind_SHAPE_POLYGON || tr.Width != 2540 || tr.Height != 2540 || len(tr.Vertices) != 6 {
		t.Fatalf("triangle %+v", tr)
	}
	// Drawn anticlockwise on the page, so turned round: top middle, bottom right, bottom left.
	if v := tr.Vertices; v[0] != 5000 || v[1] != 0 || v[2] != 10000 || v[3] != 10000 || v[4] != 0 || v[5] != 10000 {
		t.Errorf("triangle corners %v", tr.Vertices)
	}
	if l := pg.Strokes[0]; len(l.X) < 10 || l.X[0] != 0 || l.X[len(l.X)-1] != 2540 || l.Y[len(l.Y)-1] != 0 {
		t.Errorf("open line %d points, ending at (%d, %d)", len(l.X), l.X[len(l.X)-1], l.Y[len(l.Y)-1])
	}
	c := pg.Connectors[0]
	if c.From.X != 0 || c.To.X != 5080 || len(c.Via) != 2 || c.Via[0] != 2540 || c.Via[1] != 1270 || c.Route != inkpb.ConnectorRoute_ROUTE_CURVE ||
		c.FromHead != inkpb.Arrowhead_ARROW_FILLED || c.ToHead != inkpb.Arrowhead_ARROW_OPEN || c.LineStyle != inkpb.LineStyle_LINE_DASHED ||
		c.Color != 0xFFFF0000 || c.LineWidth != 2540 {
		t.Errorf("connector %+v", c)
	}
	if im := pg.Images[0]; im.X != 1270 || im.Y != 1905 || im.Width != 2540 || im.Height != 1270 || im.Ext != "png" || im.SrcW != 4 || im.SrcH != 2 {
		t.Errorf("picture %+v", im)
	}
	if _, err := Write(t.TempDir(), nb, NewWriter()); err != nil {
		t.Fatal(err)
	}
}

// FuzzGoodNotesPage feeds damaged pages to the object reader: it may leave
// things out, but never panic.
func FuzzGoodNotesPage(f *testing.F) {
	f.Add(gnRecs(gnShapeRec("R", gnMsg(gnF{3, gnMsg(gnF{1, gnPt(1, 1)}, gnF{2, gnPt(2, 2)})}, gnF{15, float32(1)}), nil)...))
	f.Add(gnRecs(gnObject("C", 22, gnMsg(gnF{2, uint64(31)}, gnF{20, gnMsg(gnF{1, gnMsg(gnF{1, gnPt(0, 0)})}, gnF{3, gnMsg(gnF{1, gnPt(1, 0)})})}))...))
	f.Add(gnRecs(gnObject("P", 1, gnMsg(gnF{2, gnMsg(gnF{2, gnPt(1, 1)})}, gnF{3, gnMsg(gnF{2, gnPt(1, 1)})}, gnF{4, "A"}))...))
	f.Fuzz(func(t *testing.T, b []byte) {
		var pg Page
		_ = gnPageObjects(b, &pg, &Notebook{}, func(string) []byte { return nil })
	})
}

// A few bytes can hold points a million units apart: such a line is left out,
// not filled in with hundreds of millions of points.
func TestGoodNotesEndlessLineIsLeftOut(t *testing.T) {
	var pts []gnF
	for i := range 1000 {
		pts = append(pts, gnF{1, gnPt(float32(i%2)*9e5, float32(i%2)*9e5)})
	}
	pts = append(pts, gnF{1, gnPt(5, 77)})
	page := gnShapeRec("L", gnMsg(gnF{1, gnMsg(pts...)}, gnF{15, float32(1.559)}), nil)
	nbs, err := Import("s.goodnotes", makeGoodNotesPage(t, page, nil))
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range nbs[0].Pages[0].Strokes {
		if len(s.X) > 100000 {
			t.Fatalf("%d points", len(s.X))
		}
	}
}
