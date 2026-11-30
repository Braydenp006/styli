package ink

import (
	"bytes"
	"fmt"
	"math"
	"math/rand"
	"os"
	"testing"
	"time"

	"google.golang.org/protobuf/encoding/protodelim"
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"

	"styli/core/internal/ink/inkpb"
)

// pen writes events as one device would, numbering them.
type pen struct {
	name string
	seq  uint64
}

func (p *pen) ev(id string, kind any) *inkpb.Event {
	p.seq++
	e := &inkpb.Event{Device: p.name, Seq: p.seq, Id: []byte(id)}
	switch k := kind.(type) {
	case *inkpb.StrokeAdded:
		e.Kind = &inkpb.Event_StrokeAdded{StrokeAdded: k}
	case *inkpb.StrokeErased:
		e.Kind = &inkpb.Event_StrokeErased{StrokeErased: k}
	case *inkpb.Transformed:
		e.Id, e.Kind = nil, &inkpb.Event_Transformed{Transformed: k}
	case *inkpb.TextBoxSet:
		e.Kind = &inkpb.Event_TextBoxSet{TextBoxSet: k}
	case *inkpb.TextBoxRemoved:
		e.Kind = &inkpb.Event_TextBoxRemoved{TextBoxRemoved: k}
	case *inkpb.PageSet:
		e.Id, e.Kind = nil, &inkpb.Event_PageSet{PageSet: k}
	case *inkpb.ZMoved:
		e.Kind = &inkpb.Event_ZMoved{ZMoved: k}
	case *inkpb.TableSet:
		e.Kind = &inkpb.Event_TableSet{TableSet: k}
	case *inkpb.ShapeSet:
		e.Kind = &inkpb.Event_ShapeSet{ShapeSet: k}
	case *inkpb.ShapeRemoved:
		e.Kind = &inkpb.Event_ShapeRemoved{ShapeRemoved: k}
	case *inkpb.ConnectorSet:
		e.Kind = &inkpb.Event_ConnectorSet{ConnectorSet: k}
	case *inkpb.ConnectorRemoved:
		e.Kind = &inkpb.Event_ConnectorRemoved{ConnectorRemoved: k}
	case *inkpb.ChartSet:
		e.Kind = &inkpb.Event_ChartSet{ChartSet: k}
	case *inkpb.ImageSet:
		e.Kind = &inkpb.Event_ImageSet{ImageSet: k}
	case *inkpb.FillSet:
		e.Kind = &inkpb.Event_FillSet{FillSet: k}
	case *inkpb.TextHighlightSet:
		e.Kind = &inkpb.Event_TextHighlightSet{TextHighlightSet: k}
	default:
		panic(fmt.Sprintf("%T", kind))
	}
	return e
}

func rec(e *inkpb.Event) []byte {
	var b bytes.Buffer
	protodelim.MarshalTo(&b, &inkpb.Record{Body: &inkpb.Record_Event{Event: e}})
	return b.Bytes()
}

func logOf(on []byte, evs ...*inkpb.Event) []byte {
	out := append([]byte(nil), on...)
	if out == nil {
		var b bytes.Buffer
		protodelim.MarshalTo(&b, &inkpb.Record{Body: &inkpb.Record_Header{Header: &inkpb.Header{Version: 1}}})
		out = b.Bytes()
	}
	for _, e := range evs {
		out = append(out, rec(e)...)
	}
	return out
}

func line(x, y int32) *inkpb.StrokeAdded {
	return &inkpb.StrokeAdded{Width: 40, X0: x, Y0: y, Dx: []int32{200}, Dy: []int32{0}}
}

func move(dx, dy float64, ids ...string) *inkpb.Transformed {
	t := &inkpb.Transformed{A: 1, D: 1, E: dx, F: dy}
	for _, id := range ids {
		t.Ids = append(t.Ids, []byte(id))
	}
	return t
}

// sideOp is one change of a side: what it is about, and the event.
type sideOp struct {
	id   string
	kind any
}

type ops []sideOp

// Every row of the rules agreed for pages changed on both sides (docs/DESIGN.md, Sync protocol).
func TestMergeRules(t *testing.T) {
	erase := &inkpb.StrokeErased{}
	a4 := func(f func(*inkpb.PageSet)) *inkpb.PageSet {
		p := &inkpb.PageSet{Width: 21000, Height: 29700}
		f(p)
		return p
	}
	shape := func(x int32) *inkpb.ShapeSet { return &inkpb.ShapeSet{X: x, Y: 10000, Width: 1000, Height: 1000} }
	on := func(a, b string) *inkpb.ConnectorSet {
		end := func(s string) *inkpb.ConnectorEnd {
			if s == "" {
				return &inkpb.ConnectorEnd{X: 14000, Y: 20000}
			}
			return &inkpb.ConnectorEnd{Shape: []byte(s), X: 1000, Y: 10000}
		}
		return &inkpb.ConnectorSet{From: end(a), To: end(b), LineWidth: 40}
	}
	above := func(id string) *inkpb.ZMoved { return &inkpb.ZMoved{Above: []byte(id)} }
	table := func(y int32) *inkpb.TableSet {
		return &inkpb.TableSet{X: 0, Y: y, ColWidths: []uint32{1000, 1000}, RowHeights: []uint32{500}, LineWidth: 40}
	}
	// On the page already: strokes s1 (top), s2 (middle), s3 (bottom), shapes p and q joined by connector c,
	// table t with chart g drawn from it, and text x.
	p := &pen{name: "base"}
	base := logOf(nil, p.ev("", a4(func(*inkpb.PageSet) {})), p.ev("s1", line(1000, 1000)), p.ev("s2", line(1000, 5000)), p.ev("s3", line(1000, 8000)),
		p.ev("p", shape(1000)), p.ev("q", shape(9000)), p.ev("c", on("p", "q")), p.ev("t", table(15000)),
		p.ev("g", &inkpb.ChartSet{X: 1000, Y: 22000, Width: 2000, Height: 2000, SourceTable: []byte("t")}), p.ev("x", &inkpb.TextBoxSet{X: 10000, Y: 1000, Width: 4000, FontSize: 400, Text: "hi"}))
	for _, c := range []struct {
		name string
		a, d ops
		want Conflict
	}{
		{"nothing on either", nil, nil, ""},
		{"only the atrium", ops{{"a", line(0, 0)}, {"s2", erase}}, nil, ""},
		{"only the device", nil, ops{{"d", line(0, 0)}, {"s2", erase}}, ""},

		{"writing in different places", ops{{"a", line(15000, 5000)}}, ops{{"d", line(15000, 15000)}}, ""},
		{"writing over each other", ops{{"a", line(15000, 5000)}}, ops{{"d", line(15000, 5000)}}, Near},
		{"writing 2.9 mm apart", ops{{"a", line(15000, 5000)}}, ops{{"d", line(15000, 5000+80+290)}}, Near},
		{"writing 3 mm apart", ops{{"a", line(15000, 5000)}}, ops{{"d", line(15000, 5000+80+300)}}, ""},
		{"writing beside each other, 2.9 mm", ops{{"a", line(15000, 5000)}}, ops{{"d", line(15200+80+290, 5000)}}, Near},
		{"writing beside each other, 3 mm", ops{{"a", line(15000, 5000)}}, ops{{"d", line(15200+80+300, 5000)}}, ""},
		{"writing again where nothing is left", ops{{"a", line(15000, 5000)}, {"a", erase}}, ops{{"d", line(15000, 5000)}}, ""},

		{"erasing in different places", ops{{"s1", erase}}, ops{{"s2", erase}}, ""},
		{"erasing the same", ops{{"s1", erase}}, ops{{"s1", erase}}, ""},
		{"erasing the same two, one other each", ops{{"s1", erase}, {"s2", erase}}, ops{{"s1", erase}, {"s3", erase}}, ""},
		{"erased against moved", ops{{"s1", erase}}, ops{{"", move(0, 2000, "s1")}}, SameThing},
		{"erased, the other writes where it was", ops{{"s1", erase}}, ops{{"d", line(1000, 1000)}}, Near},
		{"erased the same, and one wrote over it", ops{{"s1", erase}}, ops{{"s1", erase}, {"d", line(1000, 1000)}}, Near},
		{"erased and put back, the other erased", ops{{"s1", erase}, {"s1", line(1000, 1000)}}, ops{{"s1", erase}}, SameThing},

		{"moved in different places", ops{{"", move(3000, 0, "s1")}}, ops{{"", move(3000, 0, "s2")}}, ""},
		{"moved to where the other wrote", ops{{"", move(0, 2000, "s1")}}, ops{{"d", line(1000, 3000)}}, Near},
		{"moved away from where the other wrote", ops{{"", move(12000, 11000, "s1")}}, ops{{"d", line(1000, 1000)}}, Near},
		{"moved differently", ops{{"", move(3000, 0, "s1")}}, ops{{"", move(0, 3000, "s1")}}, SameThing},
		// The same move twice would move it twice. Nothing is lost by asking.
		{"moved the same", ops{{"", move(3000, 0, "s1")}}, ops{{"", move(3000, 0, "s1")}}, Differs},
		{"moved several, the other one of them", ops{{"", move(3000, 0, "s1", "s2")}}, ops{{"s2", erase}}, SameThing},
		{"a move that is not a number", ops{{"", move(math.NaN(), 0, "s1")}}, ops{{"d", line(15000, 15000)}}, Near},
		{"a move off to infinity", ops{{"", move(math.Inf(1), 0, "s1")}}, ops{{"d", line(15000, 15000)}}, Near},

		{"text edited differently", ops{{"x", &inkpb.TextBoxSet{X: 10000, Y: 1000, Width: 4000, FontSize: 400, Text: "a"}}}, ops{{"x", &inkpb.TextBoxSet{X: 10000, Y: 1000, Width: 4000, FontSize: 400, Text: "b"}}}, SameThing},
		{"text edited the same", ops{{"x", &inkpb.TextBoxSet{X: 10000, Y: 1000, Width: 4000, FontSize: 400, Text: "a"}}}, ops{{"x", &inkpb.TextBoxSet{X: 10000, Y: 1000, Width: 4000, FontSize: 400, Text: "a"}}}, ""},
		{"text removed against edited", ops{{"x", &inkpb.TextBoxRemoved{}}}, ops{{"x", &inkpb.TextBoxSet{X: 10000, Y: 1000, Width: 4000, FontSize: 400, Text: "b"}}}, SameThing},
		{"writing under a long text's first line", ops{{"n", &inkpb.TextBoxSet{X: 13000, Y: 12000, Width: 1000, FontSize: 400, Text: "several words that wrap"}}}, ops{{"d", line(13000, 15000)}}, Near},
		{"a turned text box", ops{{"n", &inkpb.TextBoxSet{X: 15000, Y: 12000, Width: 4000, FontSize: 400, Text: "hi", Angle: 9000}}}, ops{{"d", line(14500, 15500)}}, Near},
		{"text with no width", ops{{"n", &inkpb.TextBoxSet{X: 15000, Y: 1000, FontSize: 400, Text: "hi"}}}, ops{{"d", line(1000, 28000)}}, Near},

		{"different shapes", ops{{"p", &inkpb.ShapeSet{X: 1000, Y: 10000, Width: 1000, Height: 1000, Fill: 1}}}, ops{{"d", line(15000, 5000)}}, ""},
		{"a shape each, joined by a connector", ops{{"p", shape(1200)}}, ops{{"q", shape(9200)}}, SameThing},
		{"a shape moved, its connector restyled", ops{{"p", shape(1200)}}, ops{{"c", on("p", "q")}}, SameThing},
		{"a shape moved, a connector joined to it", ops{{"p", shape(1200)}}, ops{{"k", on("", "p")}}, SameThing},
		{"a shape removed, a connector joined to it", ops{{"p", &inkpb.ShapeRemoved{}}, {"c", on("", "q")}}, ops{{"k", on("", "p")}}, SameThing},
		{"a connector each on the same shape", ops{{"k", on("", "p")}}, ops{{"l", on("", "p")}}, SameThing},
		{"a shape moved, the other writes across its connector", ops{{"p", shape(1200)}}, ops{{"d", line(6000, 10500)}}, Near},
		{"a connector removed on both", ops{{"c", &inkpb.ConnectorRemoved{}}}, ops{{"c", &inkpb.ConnectorRemoved{}}}, ""},
		{"a shape removed on both, its connector freed on both", ops{{"p", &inkpb.ShapeRemoved{}}, {"c", on("", "q")}}, ops{{"p", &inkpb.ShapeRemoved{}}, {"c", on("", "q")}}, ""},

		{"a table moved, the other writes in it", ops{{"t", table(15100)}}, ops{{"d", line(300, 15200)}}, Near},
		{"a table moved, its chart restyled", ops{{"t", table(15100)}}, ops{{"g", &inkpb.ChartSet{X: 1000, Y: 22000, Width: 2000, Height: 2000, SourceTable: []byte("t"), Stacked: true}}}, SameThing},
		{"writing in two cells", ops{{"a", line(100, 15200)}}, ops{{"d", line(1200, 15200)}}, ""},
		{"a table each", ops{{"a", &inkpb.TableSet{X: 15000, Y: 1000, ColWidths: []uint32{500}, RowHeights: []uint32{500}}}}, ops{{"d", &inkpb.TableSet{X: 15000, Y: 20000, ColWidths: []uint32{500}, RowHeights: []uint32{500}}}}, ""},
		{"a fill and a stroke in it", ops{{"f", &inkpb.FillSet{Rings: []*inkpb.Ring{{X0: 14000, Y0: 14000, Dx: []int32{4000, 0, -4000}, Dy: []int32{0, 4000, 0}}}}}}, ops{{"d", line(15000, 16000)}}, Near},
		{"a picture and a stroke on it", ops{{"i", &inkpb.ImageSet{X: 14000, Y: 14000, Width: 3000, Height: 3000}}}, ops{{"d", line(15000, 16000)}}, Near},
		{"a highlight and a stroke on it", ops{{"h", &inkpb.TextHighlightSet{Rects: []int32{14000, 14000, 16000, 14400}}}}, ops{{"d", line(15000, 14200)}}, Near},
		{"a highlight and a stroke elsewhere", ops{{"h", &inkpb.TextHighlightSet{Rects: []int32{14000, 14000, 16000, 14400}}}}, ops{{"d", line(15000, 18000)}}, ""},

		{"page look changed, the other writes", ops{{"", a4(func(p *inkpb.PageSet) { p.Color = 0xffffffee })}}, ops{{"d", line(15000, 5000)}}, ""},
		{"page moved in the notebook, the other writes", ops{{"", a4(func(p *inkpb.PageSet) { p.Row = 3 })}}, ops{{"d", line(15000, 5000)}}, ""},
		{"page look changed differently", ops{{"", a4(func(p *inkpb.PageSet) { p.Color = 1 })}}, ops{{"", a4(func(p *inkpb.PageSet) { p.Row = 2 })}}, SameThing},
		{"page look changed the same", ops{{"", a4(func(p *inkpb.PageSet) { p.Row = 2 })}}, ops{{"", a4(func(p *inkpb.PageSet) { p.Row = 2 })}}, ""},
		{"page resized, the other writes", ops{{"", a4(func(p *inkpb.PageSet) { p.Width = 9000 })}}, ops{{"d", line(15000, 5000)}}, Near},

		{"layers moved on both", ops{{"s1", above("s2")}}, ops{{"s3", above("")}}, Layers},
		{"layers moved, the other writes elsewhere", ops{{"s1", above("s2")}}, ops{{"d", line(15000, 5000)}}, ""},
		{"partly erased on both", ops{{"s1", erase}, {"a1", line(1000, 1000)}, {"a1", above("")}}, ops{{"s3", erase}, {"d1", line(1000, 8000)}, {"d1", above("s2")}}, ""},
		// The piece belongs just above s2, which the atrium erased: on its own it would drop to the bottom.
		{"partly erased above something now gone", ops{{"s2", erase}}, ops{{"s3", erase}, {"d1", line(1000, 8000)}, {"d1", above("s2")}}, Layers},
	} {
		t.Run(c.name, func(t *testing.T) {
			pa, pd := &pen{name: "atrium"}, &pen{name: "device"}
			la, ld := logOf(base), logOf(base)
			var evs []*inkpb.Event
			for _, o := range c.a {
				e := pa.ev(o.id, o.kind)
				la, evs = logOf(la, e), append(evs, e)
			}
			want := la
			for _, o := range c.d {
				e := pd.ev(o.id, o.kind)
				ld, want = logOf(ld, e), logOf(want, e)
			}
			got, why := Merge(base, la, ld)
			if why != c.want {
				t.Fatalf("got %q, want %q", why, c.want)
			}
			if _, back := Merge(base, ld, la); back != why {
				t.Fatalf("the other way round: %q, not %q", back, why)
			}
			if c.want != "" && got != nil {
				t.Fatal("a conflict must give no log")
			}
			if c.want == "" && !bytes.Equal(got, want) {
				t.Fatal("not the atrium's log with the device's events after it")
			}
		})
	}
}

// Elbow and curved connectors bulge well past their ends.
func TestMergeConnectorBulge(t *testing.T) {
	for _, route := range []inkpb.ConnectorRoute{inkpb.ConnectorRoute_ROUTE_CURVE, inkpb.ConnectorRoute_ROUTE_ELBOW} {
		base := logOf(nil)
		c := &inkpb.ConnectorSet{From: &inkpb.ConnectorEnd{X: 5000, Y: 5000}, To: &inkpb.ConnectorEnd{X: 9000, Y: 5000}, Route: route, Bend: 3000}
		if _, why := Merge(base, logOf(base, (&pen{name: "a"}).ev("c", c)), logOf(base, (&pen{name: "d"}).ev("s", line(7000, 8000)))); why != Near {
			t.Errorf("%v: %q", route, why)
		}
	}
}

func TestMergeLogsThatDoNotFit(t *testing.T) {
	p, a, d := &pen{name: "base"}, &pen{name: "a"}, &pen{name: "d"}
	base := logOf(nil, p.ev("s1", line(0, 0)), p.ev("s2", line(0, 2000)))
	la := logOf(base, a.ev("a1", line(0, 5000)))
	ld := logOf(base, d.ev("d1", line(0, 9000)))
	raw := func(body ...byte) []byte { return append(protowire.AppendVarint(nil, uint64(len(body))), body...) }
	add := func(b []byte, more []byte) []byte { return append(append([]byte(nil), b...), more...) }
	newer := func() []byte {
		var b bytes.Buffer
		protodelim.MarshalTo(&b, &inkpb.Record{Body: &inkpb.Record_Header{Header: &inkpb.Header{Version: Version + 1}}})
		return b.Bytes()
	}()
	odd := proto.Clone(d.ev("d2", line(0, 12000))).(*inkpb.Event)
	odd.GetStrokeAdded().ProtoReflect().SetUnknown([]byte{0xf8, 0x06, 0x07})
	same := &inkpb.Event{Id: []byte("z"), Device: "a", Seq: 1, Kind: &inkpb.Event_StrokeAdded{StrokeAdded: line(0, 20000)}}
	for _, c := range []struct {
		name    string
		b, a, d []byte
		want    Conflict
	}{
		{"no base", nil, la, ld, NoBase},
		{"atrium lost part of the base", base, logOf(nil), ld, NoBase},
		{"device lost part of the base", base, la, logOf(nil), NoBase},
		{"device is empty", base, la, nil, NoBase},
		{"an old log that never had the base", base, la, logOf(nil, d.ev("k", line(0, 0))), NoBase},
		{"damaged record", base, la, add(ld, raw(0xff, 0xff, 0xff)), Unreadable},
		{"damaged length", base, la, add(ld, bytes.Repeat([]byte{0xff}, 12)), Unreadable},
		{"a record longer than any log", base, la, add(ld, protowire.AppendVarint(nil, 1<<40)), Unreadable},
		{"zeros a crash left at the end", base, la, add(ld, make([]byte, 64)), Unknown},
		{"not a log", base, la, []byte("\x05hello"), Unreadable},
		{"newer format", base, la, newer, Unreadable},
		{"second header", base, la, add(ld, logOf(nil)), Unreadable},
		{"unknown kind of record", base, la, add(ld, raw(0x92, 0x03, 0x01, 0x00)), Unknown},
		{"unknown kind of event", base, la, logOf(ld, &inkpb.Event{Device: "d", Seq: 50, Id: []byte("n")}), Unknown},
		{"unknown field inside an event", base, la, logOf(ld, odd), Unknown},
		{"the same number for two events", base, la, logOf(ld, same), Reused},
		{"a number the base used", base, la, logOf(ld, &inkpb.Event{Id: []byte("z"), Device: "base", Seq: 1, Kind: &inkpb.Event_StrokeAdded{StrokeAdded: line(0, 20000)}}), Reused},
		{"a number used twice by the device", base, la, logOf(ld, d.ev("z", line(0, 20000)), &inkpb.Event{Id: []byte("y"), Device: "d", Seq: d.seq, Kind: &inkpb.Event_StrokeAdded{StrokeAdded: line(0, 25000)}}), Reused},
		{"no writer", base, la, logOf(ld, &inkpb.Event{Id: []byte("z"), Seq: 9, Kind: &inkpb.Event_StrokeAdded{StrokeAdded: line(0, 20000)}}), Reused},
		{"one ID for two kinds of thing", base, la, logOf(ld, d.ev("d1", &inkpb.TextBoxSet{Width: 1})), Unknown},
	} {
		got, why := Merge(c.b, c.a, c.d)
		if why != c.want || got != nil {
			t.Errorf("%s: got %q (%d bytes), want %q", c.name, why, len(got), c.want)
		}
		if c.b != nil {
			if got, why := Merge(c.b, c.d, c.a); why != c.want || got != nil {
				t.Errorf("%s, the other way round: got %q, want %q", c.name, why, c.want)
			}
		}
	}
}

// A crash can cut either log anywhere. What was whole before the cut is kept, and nothing else changes.
func TestMergeCutAtEveryByte(t *testing.T) {
	p, a, d := &pen{name: "base"}, &pen{name: "a"}, &pen{name: "d"}
	base := logOf(nil, p.ev("s1", line(0, 0)))
	la := logOf(base, a.ev("a1", line(0, 5000)), a.ev("a2", line(0, 6000)))
	d1, d2 := d.ev("d1", line(0, 15000)), d.ev("d2", line(0, 16000))
	ld := logOf(base, d1, d2)
	one, two := len(logOf(base, d1)), len(ld)
	for n := len(base); n <= two; n++ {
		want := la
		if n >= one {
			want = logOf(want, d1)
		}
		if n >= two {
			want = logOf(want, d2)
		}
		if got, why := Merge(base, la, ld[:n]); why != "" || !bytes.Equal(got, want) {
			t.Fatalf("device cut at %d: %q", n, why)
		}
	}
	for n := len(base); n < len(la); n++ {
		got, why := Merge(base, la[:n], ld)
		l, err := Parse(bytes.NewReader(got))
		if why != "" || err != nil || int(l.Valid) != len(got) || !bytes.HasSuffix(got, logOf(nil, d1, d2)[len(logOf(nil)):]) {
			t.Fatalf("atrium cut at %d: %q %v", n, why, err)
		}
	}
	for n := 0; n < len(base); n++ {
		if got, why := Merge(base, la, ld[:n]); why != NoBase || got != nil {
			t.Fatalf("base cut at %d: %q", n, why)
		}
	}
}

// Merging again after a crash, before the device knew the first merge had landed, adds nothing twice.
func TestMergeAgainIsTheSame(t *testing.T) {
	p, a, d := &pen{name: "base"}, &pen{name: "a"}, &pen{name: "d"}
	base := logOf(nil, p.ev("s1", line(0, 0)))
	la := logOf(base, a.ev("a1", line(0, 5000)))
	ld := logOf(base, d.ev("", move(0, 15000, "s1")))
	m, why := Merge(base, la, ld)
	if why != "" {
		t.Fatal(why)
	}
	if got, why := Merge(base, m, ld); why != "" || !bytes.Equal(got, m) {
		t.Fatal("merged again:", why)
	}
	// The device wrote more in between, still against the old base.
	e := d.ev("", move(0, 500, "s1"))
	if got, why := Merge(base, m, logOf(ld, e)); why != "" || !bytes.Equal(got, logOf(m, e)) {
		t.Fatal("more written in between:", why)
	}
}

// Both have the atrium's and the device's events, but the last word on x differs with the order: never guess.
func TestMergeSharedEventInAnotherOrder(t *testing.T) {
	p, a, d := &pen{name: "base"}, &pen{name: "a"}, &pen{name: "d"}
	box := func(s string) *inkpb.TextBoxSet { return &inkpb.TextBoxSet{Width: 4000, FontSize: 400, Text: s} }
	base := logOf(nil, p.ev("x", box("")))
	last, mine := a.ev("x", box("last")), d.ev("x", box("mine"))
	if got, why := Merge(base, logOf(base, last, a.ev("a", line(0, 20000))), logOf(base, mine, last)); why == "" || got != nil {
		t.Fatal("merged to the wrong text")
	}
	// The same with nothing on the atrium that the device has not got.
	if got, why := Merge(base, logOf(base, last), logOf(base, mine, last)); why == "" || got != nil {
		t.Fatal("merged to the wrong text, the device having everything")
	}
}

// How far each kind of thing reaches. Too small an area would let two changes land on each other unasked.
func TestAreas(t *testing.T) {
	p := &pen{name: "p"}
	square := &inkpb.ShapeSet{X: 5000, Y: 5000, Width: 2000, Height: 1000}
	for _, c := range []struct {
		name string
		set  any
		want box // what it must cover
	}{
		{"turned box", &inkpb.TextBoxSet{X: 5000, Y: 5000, Width: 2000, FontSize: 400, Angle: 4500}, box{4580, 5000, 6400, 6400}},
		{"3D chart", &inkpb.ChartSet{X: 5000, Y: 5000, Width: 2000, Height: 1000, FontSize: 400, ThreeD: true}, box{4600, 4600, 7400, 6400}},
		{"arrowhead", &inkpb.ConnectorSet{From: &inkpb.ConnectorEnd{X: 5000, Y: 5000}, To: &inkpb.ConnectorEnd{X: 6000, Y: 5000}, LineWidth: 100}, box{5000, 4500, 6000, 5500}},
		{"bend points", &inkpb.ConnectorSet{From: &inkpb.ConnectorEnd{}, To: &inkpb.ConnectorEnd{}, Via: []int32{3000, -2000}}, box{0, -2000, 3000, 0}},
		{"connector on a shape that has moved", &inkpb.ConnectorSet{From: &inkpb.ConnectorEnd{Shape: []byte("shape")}, To: &inkpb.ConnectorEnd{Shape: []byte("shape")}}, box{5000, 5000, 7000, 6000}},
		{"text running out of a shape", &inkpb.ShapeSet{X: 5000, Y: 5000, Width: 1000, Height: 100, Text: "one two three", FontSize: 400}, box{5000, 4000, 6000, 6000}},
		{"a stroke with half a point", &inkpb.StrokeAdded{Dx: []int32{1}}, everywhere},
		{"a fill with half a point", &inkpb.FillSet{Rings: []*inkpb.Ring{{Dx: []int32{1}}}}, everywhere},
		{"text wrapped to nothing", &inkpb.TextBoxSet{Text: "a", FontSize: 400}, everywhere},
		{"several lines", &inkpb.TextBoxSet{Width: 9000, FontSize: 400, Text: "a\nb\nc\nd"}, box{0, 0, 9000, 2400}},
	} {
		st, ok := replay([]*inkpb.Event{p.ev("shape", square), p.ev("o", c.set)})
		if !ok {
			t.Fatal(c.name)
		}
		if g := st.area("o"); g.l > c.want.l || g.t > c.want.t || g.r < c.want.r || g.b < c.want.b {
			t.Errorf("%s: %v does not cover %v", c.name, g, c.want)
		}
	}
	if st, _ := replay(nil); st.area("gone") != nothing {
		t.Error("what is not there has an area")
	}
}

// The last check, by itself: a merged page that does not show what each side made is refused.
func TestFaithful(t *testing.T) {
	page := func(order string, w uint32) *state {
		s := &state{objs: map[string]*object{}, page: &inkpb.PageSet{Width: w}}
		for _, r := range order {
			s.order = append(s.order, string(r))
			s.objs[string(r)] = &object{kind: "stroke", msg: &inkpb.StrokeAdded{X0: r}}
		}
		return s
	}
	for _, c := range []struct {
		name            string
		before, a, d, m *state
		want            Conflict
	}{
		{"the same", page("xyz", 1), page("xyz", 1), page("xyz", 1), page("xyz", 1), ""},
		{"turned over by one side", page("xy", 1), page("yx", 1), page("xy", 1), page("yx", 1), ""},
		{"turned over by one side, and not kept", page("xy", 1), page("yx", 1), page("xy", 1), page("xy", 1), Layers},
		{"turned over by the other, and not kept", page("xy", 1), page("xy", 1), page("yx", 1), page("xy", 1), Layers},
		{"turned over by neither", page("xy", 1), page("xy", 1), page("xy", 1), page("yx", 1), Layers},
		{"new on both, not in one order", page("", 1), page("xy", 1), page("yx", 1), page("xy", 1), Layers},
		{"page not what it was", page("x", 1), page("x", 1), page("x", 1), page("x", 2), Differs},
		{"pages that differ untouched", page("x", 1), page("x", 1), page("x", 2), page("x", 1), Differs},
		{"something missing", page("xy", 1), page("xy", 1), page("xy", 1), page("x", 1), Differs},
		{"something extra", page("x", 1), page("x", 1), page("x", 1), page("xy", 1), Differs},
	} {
		if why := faithful(c.m, c.before, side{st: c.a}, side{st: c.d}); why != c.want {
			t.Errorf("%s: %q, want %q", c.name, why, c.want)
		}
	}
}

// proto/testdata/replay.stylog holds every kind of event in a random order, and replay.txt what it must show.
// The Kotlin test reads both, so the app and the merge play a log back alike. STYLI_UPDATE_GOLDEN=1 rewrites them.
func TestSharedReplay(t *testing.T) {
	const dir = "../../../proto/testdata/"
	r, p := rand.New(rand.NewSource(1)), &pen{name: "p"}
	type thing struct {
		id   string
		kind int
	}
	var here []thing
	set := []func() any{
		func() any { return line(int32(r.Intn(9000)), int32(r.Intn(9000))) },
		func() any { return &inkpb.TextBoxSet{Width: 100, FontSize: 10, Text: "t"} },
		func() any { return &inkpb.TableSet{ColWidths: []uint32{100}, RowHeights: []uint32{100}} },
		func() any { return &inkpb.ShapeSet{Width: 500, Height: 500} },
		func() any { return &inkpb.ConnectorSet{From: &inkpb.ConnectorEnd{}, To: &inkpb.ConnectorEnd{X: 900}} },
		func() any { return &inkpb.FillSet{Rings: []*inkpb.Ring{{Dx: []int32{9, 0}, Dy: []int32{0, 9}}}} },
		func() any { return &inkpb.ImageSet{Width: 10, Height: 10, File: "pictures/a.png"} },
		func() any { return &inkpb.ChartSet{Width: 10, Height: 10} },
		func() any { return &inkpb.TextHighlightSet{Rects: []int32{0, 0, 9, 9}} },
	}
	remove := []*inkpb.Event{
		{Kind: &inkpb.Event_StrokeErased{StrokeErased: &inkpb.StrokeErased{}}}, {Kind: &inkpb.Event_TextBoxRemoved{TextBoxRemoved: &inkpb.TextBoxRemoved{}}},
		{Kind: &inkpb.Event_TableRemoved{TableRemoved: &inkpb.TableRemoved{}}}, {Kind: &inkpb.Event_ShapeRemoved{ShapeRemoved: &inkpb.ShapeRemoved{}}},
		{Kind: &inkpb.Event_ConnectorRemoved{ConnectorRemoved: &inkpb.ConnectorRemoved{}}}, {Kind: &inkpb.Event_FillRemoved{FillRemoved: &inkpb.FillRemoved{}}},
		{Kind: &inkpb.Event_ImageRemoved{ImageRemoved: &inkpb.ImageRemoved{}}}, {Kind: &inkpb.Event_ChartRemoved{ChartRemoved: &inkpb.ChartRemoved{}}},
		{Kind: &inkpb.Event_TextHighlightRemoved{TextHighlightRemoved: &inkpb.TextHighlightRemoved{}}},
	}
	evs := []*inkpb.Event{p.ev("", &inkpb.PageSet{Width: 21000, Height: 29700, Row: 2})}
	for i := 0; i < 600; i++ {
		switch k := r.Intn(10); {
		case k < 4 || len(here) < 3:
			x := thing{fmt.Sprintf("%016d", i), r.Intn(len(set))}
			here = append(here, x)
			evs = append(evs, p.ev(x.id, set[x.kind]()))
		case k < 6: // again: whole-state, it keeps its layer
			x := here[r.Intn(len(here))]
			evs = append(evs, p.ev(x.id, set[x.kind]()))
		case k < 7:
			n := r.Intn(len(here))
			e := proto.Clone(remove[here[n].kind]).(*inkpb.Event)
			p.seq++
			e.Device, e.Seq, e.Id = "p", p.seq, []byte(here[n].id)
			evs, here = append(evs, e), append(here[:n:n], here[n+1:]...)
		case k < 8:
			evs = append(evs, p.ev("", move(float64(r.Intn(100)), float64(r.Intn(100)), here[r.Intn(len(here))].id, here[r.Intn(len(here))].id)))
		default: // above something there, something gone, or nothing: the bottom
			at := [][]byte{[]byte(here[r.Intn(len(here))].id), []byte(fmt.Sprintf("%016d", r.Intn(600))), nil}[r.Intn(3)]
			x := here[r.Intn(len(here))]
			if x.kind != 8 && string(at) != x.id { // a highlight has no layer
				evs = append(evs, p.ev(x.id, &inkpb.ZMoved{Above: at}))
			}
		}
	}
	log := logOf(nil, evs...)
	st, ok := replay(evs)
	if !ok {
		t.Fatal("not played back")
	}
	var out bytes.Buffer
	for _, id := range st.order {
		fmt.Fprintf(&out, "%x", id)
		if o := st.objs[id]; o.kind == "stroke" {
			x, y := float64(o.msg.(*inkpb.StrokeAdded).X0), float64(o.msg.(*inkpb.StrokeAdded).Y0)
			for _, m := range o.moves {
				x, y = x+m.E, y+m.F
			}
			fmt.Fprintf(&out, " %.0f %.0f", x, y)
		}
		out.WriteByte('\n')
	}
	fmt.Fprintf(&out, "row %d\n", st.page.Row)
	for name, want := range map[string][]byte{"replay.stylog": log, "replay.txt": out.Bytes()} {
		if os.Getenv("STYLI_UPDATE_GOLDEN") != "" {
			os.WriteFile(dir+name, want, 0o644)
		}
		if got, err := os.ReadFile(dir + name); err != nil || !bytes.Equal(got, want) {
			t.Errorf("%s differs (%v); rerun with STYLI_UPDATE_GOLDEN=1 if the change is meant", name, err)
		}
	}
	// Odd logs the app might read another way are not played back at all.
	z := &inkpb.ZMoved{}
	for _, odd := range [][]*inkpb.Event{
		{p.ev("g", z), p.ev("g", line(0, 0))}, {p.ev("", line(0, 0))}, {p.ev("", z)}, {p.ev("", &inkpb.StrokeErased{})},
		{p.ev("x", line(0, 0)), p.ev("x", &inkpb.TextBoxRemoved{})},
	} {
		if _, ok := replay(odd); ok {
			t.Errorf("played back %v", odd)
		}
	}
}

// A small independent model of a page of dots: what each side did to which dot, and where it was.
type dotSide struct {
	log  []byte
	pen  *pen
	at   map[string][2]int // where each dot is now
	did  map[string]bool
	news int
}

func (s *dotSide) act(r *rand.Rand, size int) {
	var ids []string
	for i := 0; i < 40; i++ { // in a fixed order, so a seed always gives the same run
		for _, n := range []string{"base", s.pen.name} {
			if id := fmt.Sprintf("%s%d", n, i); s.has(id) {
				ids = append(ids, id)
			}
		}
	}
	switch k := r.Intn(4); {
	case k < 2 || len(ids) == 0:
		id := fmt.Sprintf("%s%d", s.pen.name, s.news)
		s.news++
		x, y := r.Intn(size), r.Intn(size)
		s.at[id], s.did[id] = [2]int{x, y}, true
		s.log = logOf(s.log, s.pen.ev(id, &inkpb.StrokeAdded{Width: 10, X0: int32(x), Y0: int32(y)}))
	case k == 2:
		id := ids[r.Intn(len(ids))]
		delete(s.at, id)
		s.did[id] = true
		s.log = logOf(s.log, s.pen.ev(id, &inkpb.StrokeErased{}))
	default:
		id := ids[r.Intn(len(ids))]
		dx, dy := r.Intn(2001)-1000, r.Intn(2001)-1000
		s.at[id], s.did[id] = [2]int{s.at[id][0] + dx, s.at[id][1] + dy}, true
		s.log = logOf(s.log, s.pen.ev("", move(float64(dx), float64(dy), id)))
	}
}

func (s *dotSide) has(id string) bool { _, ok := s.at[id]; return ok }

// far says whether the rules allow merging, worked out from the dots alone.
func far(base map[string][2]int, a, d *dotSide) bool {
	for x := range a.did {
		for y := range d.did {
			_, kx := a.at[x]
			_, ky := d.at[x]
			if x == y {
				if kx || ky { // not erased on both
					return false
				}
				continue
			}
			if a.did[y] && d.did[x] && !a.has(x) && !d.has(x) && !a.has(y) && !d.has(y) {
				continue // both erased both
			}
			for _, m := range []map[string][2]int{base, a.at} {
				for _, n := range []map[string][2]int{base, d.at} {
					p, ok1 := m[x]
					q, ok2 := n[y]
					if ok1 && ok2 && max(p[0]-q[0], q[0]-p[0]) < 320 && max(p[1]-q[1], q[1]-p[1]) < 320 {
						return false
					}
				}
			}
		}
	}
	return true
}

// dots reads a log of dots by itself, knowing nothing of replay.
func dots(t *testing.T, b []byte) map[string][2]int {
	l, err := Parse(bytes.NewReader(b))
	if err != nil || int(l.Valid) != len(b) {
		t.Fatal("the merged log does not read:", err)
	}
	out := map[string][2]int{}
	for _, e := range l.Events {
		if s := e.GetStrokeAdded(); s != nil {
			out[string(e.Id)] = [2]int{int(s.X0), int(s.Y0)}
		} else if m := e.GetTransformed(); m != nil {
			if p, ok := out[string(m.Ids[0])]; ok {
				out[string(m.Ids[0])] = [2]int{p[0] + int(m.E), p[1] + int(m.F)}
			}
		} else if e.GetStrokeErased() != nil {
			delete(out, string(e.Id))
		}
	}
	return out
}

func TestMergeRandom(t *testing.T) {
	merged, refused := 0, 0
	for seed := int64(0); seed < 20000; seed++ {
		r := rand.New(rand.NewSource(seed))
		size := []int{1000, 4000, 12000, 40000}[r.Intn(4)]
		start := &dotSide{log: logOf(nil), pen: &pen{name: "base"}, at: map[string][2]int{}, did: map[string]bool{}}
		for i := r.Intn(8); i >= 0; i-- {
			start.act(r, size)
		}
		fork := func(name string) *dotSide {
			s := &dotSide{log: start.log, pen: &pen{name: name}, at: map[string][2]int{}, did: map[string]bool{}}
			for id, p := range start.at {
				s.at[id] = p
			}
			for i := r.Intn(6); i >= 0; i-- {
				s.act(r, size)
			}
			return s
		}
		a, d := fork("a"), fork("d")
		ca, cd := bytes.Clone(a.log), bytes.Clone(d.log)
		got, why := Merge(start.log, a.log, d.log)
		_, back := Merge(start.log, d.log, a.log)
		if (why == "") != (back == "") || (why == "") != far(start.at, a, d) {
			t.Fatalf("seed %d: %q, other way %q, but far apart is %v", seed, why, back, far(start.at, a, d))
		}
		if !bytes.Equal(ca, a.log) || !bytes.Equal(cd, d.log) {
			t.Fatalf("seed %d: an input changed", seed)
		}
		if why != "" {
			refused++
			continue
		}
		merged++
		if !bytes.Equal(got, append(ca, cd[len(start.log):]...)) {
			t.Fatalf("seed %d: an event was lost, changed or added", seed)
		}
		want := map[string][2]int{}
		for id, p := range a.at {
			if !d.did[id] {
				want[id] = p
			}
		}
		for id, p := range d.at {
			if !a.did[id] {
				want[id] = p
			}
		}
		if page := dots(t, got); fmt.Sprint(page) != fmt.Sprint(want) {
			t.Fatalf("seed %d: shows %v, want %v", seed, page, want)
		}
	}
	if merged < 2000 || refused < 2000 {
		t.Errorf("not a fair test: %d merged, %d refused", merged, refused)
	}
	t.Logf("%d merged, %d refused", merged, refused)
}

// Three devices that were offline come back one at a time, then catch up.
func TestMergeThreeDevices(t *testing.T) {
	all := 0
	for seed := int64(0); seed < 3000; seed++ {
		r := rand.New(rand.NewSource(seed))
		start := &dotSide{log: logOf(nil), pen: &pen{name: "base"}, at: map[string][2]int{}, did: map[string]bool{}}
		for i := 0; i < 4; i++ {
			start.act(r, 40000)
		}
		atrium, kept := start.log, map[string][]byte{}
		logs := map[string][]byte{}
		for _, n := range []string{"a", "b", "c"} {
			s := &dotSide{log: start.log, pen: &pen{name: n}, at: map[string][2]int{}, did: map[string]bool{}}
			for id, p := range start.at {
				s.at[id] = p
			}
			for i := 0; i < 3; i++ {
				s.act(r, 40000)
			}
			logs[n] = s.log
			if m, why := Merge(start.log, atrium, s.log); why == "" {
				atrium, kept[n] = m, s.log
			}
		}
		for _, n := range []string{"a", "b", "c"} {
			got, why := Merge(start.log, atrium, logs[n])
			if kept[n] != nil && (why != "" || !bytes.Equal(got, atrium)) {
				t.Fatalf("seed %d: %s did not catch up: %q", seed, n, why)
			}
			if kept[n] != nil && !bytes.Contains(atrium, kept[n][len(start.log):]) {
				t.Fatalf("seed %d: the atrium lost %s's events", seed, n)
			}
		}
		if len(kept) == 3 {
			all++
		}
	}
	if all < 300 {
		t.Errorf("not a fair test: all three merged only %d times", all)
	}
}

// Whatever bytes come in, the merge must not crash, and may only give a log that holds both.
func FuzzMerge(f *testing.F) {
	p, a, d := &pen{name: "base"}, &pen{name: "a"}, &pen{name: "d"}
	base := logOf(nil, p.ev("s1", line(0, 0)))
	f.Add(base, rec(a.ev("a1", line(0, 5000))), rec(d.ev("d1", line(0, 9000))))
	f.Add(base, rec(a.ev("c", &inkpb.ConnectorSet{})), rec(d.ev("", move(1, 1, "s1"))))
	f.Fuzz(func(t *testing.T, base, x, y []byte) {
		la, ld := append(bytes.Clone(base), x...), append(bytes.Clone(base), y...)
		got, why := Merge(base, la, ld)
		if _, back := Merge(base, ld, la); (why == "") != (back == "") {
			t.Fatalf("%q one way, %q the other", why, back)
		}
		if why != "" && got != nil {
			t.Fatal("a conflict with a log")
		}
		if why == "" {
			if _, err := Parse(bytes.NewReader(got)); err != nil {
				t.Fatal(err)
			}
		}
	})
}

func TestMergeBigPage(t *testing.T) {
	p, a, d := &pen{name: "base"}, &pen{name: "a"}, &pen{name: "d"}
	var base, left, right []*inkpb.Event
	for i := 0; i < 8000; i++ {
		base = append(base, p.ev(fmt.Sprint("s", i), line(int32(i%80)*250, int32(i/80)*290)))
	}
	for i := 0; i < 1000; i++ {
		left = append(left, a.ev(fmt.Sprint("a", i), line(-3000, int32(i)*30)))
		right = append(right, d.ev(fmt.Sprint("d", i), line(23000, int32(i)*30)))
	}
	b := logOf(nil, base...)
	la, ld := logOf(b, left...), logOf(b, right...)
	start := time.Now()
	if _, why := Merge(b, la, ld); why != "" {
		t.Fatal(why)
	}
	t.Logf("10,000 strokes: %v", time.Since(start))
	if took := time.Since(start); took > 20*time.Second {
		t.Errorf("took %v", took)
	}
}
