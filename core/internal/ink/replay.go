package ink

import (
	"bytes"
	"math"
	"slices"
	"unicode/utf8"

	"google.golang.org/protobuf/proto"

	"styli/core/internal/ink/inkpb"
)

// object is one thing on a page as a replay leaves it. Everything but a stroke
// is its last Set message; a stroke is what was added and the moves since.
type object struct {
	kind  string
	msg   proto.Message
	moves []*inkpb.Transformed
}

func (o *object) equal(p *object) bool {
	if o == nil || p == nil {
		return o == p
	}
	return o.kind == p.kind && proto.Equal(o.msg, p.msg) && slices.EqualFunc(o.moves, p.moves, func(a, b *inkpb.Transformed) bool {
		return a.A == b.A && a.B == b.B && a.C == b.C && a.D == b.D && a.E == b.E && a.F == b.F
	})
}

// state is a page after some events: what is on it, its layers bottom to top,
// and its PageSet (nil if none).
type state struct {
	objs    map[string]*object
	order   []string
	inOrder map[string]bool // the IDs in order, so checking one is not a walk through them all
	page    *inkpb.PageSet
}

// setOf gives the kind and the whole new state an event carries for its object;
// removedOf gives the kind an event removes. Both are nil/"" for other events.
func setOf(e *inkpb.Event) (string, proto.Message) {
	switch k := e.Kind.(type) {
	case *inkpb.Event_StrokeAdded:
		return "stroke", k.StrokeAdded
	case *inkpb.Event_TextBoxSet:
		return "text", k.TextBoxSet
	case *inkpb.Event_TableSet:
		return "table", k.TableSet
	case *inkpb.Event_ShapeSet:
		return "shape", k.ShapeSet
	case *inkpb.Event_ConnectorSet:
		return "connector", k.ConnectorSet
	case *inkpb.Event_FillSet:
		return "fill", k.FillSet
	case *inkpb.Event_ImageSet:
		return "image", k.ImageSet
	case *inkpb.Event_ChartSet:
		return "chart", k.ChartSet
	case *inkpb.Event_TextHighlightSet:
		return "highlight", k.TextHighlightSet
	}
	return "", nil
}

func removedOf(e *inkpb.Event) string {
	switch e.Kind.(type) {
	case *inkpb.Event_StrokeErased:
		return "stroke"
	case *inkpb.Event_TextBoxRemoved:
		return "text"
	case *inkpb.Event_TableRemoved:
		return "table"
	case *inkpb.Event_ShapeRemoved:
		return "shape"
	case *inkpb.Event_ConnectorRemoved:
		return "connector"
	case *inkpb.Event_FillRemoved:
		return "fill"
	case *inkpb.Event_ImageRemoved:
		return "image"
	case *inkpb.Event_ChartRemoved:
		return "chart"
	case *inkpb.Event_TextHighlightRemoved:
		return "highlight"
	}
	return ""
}

// replay applies events the way the app's InkLogReader does. It is false for
// anything it cannot be sure the app would read the same way.
func replay(events ...[]*inkpb.Event) (*state, bool) {
	s := &state{objs: map[string]*object{}, inOrder: map[string]bool{}}
	for _, part := range events {
		for _, e := range part {
			if !s.apply(e) {
				return nil, false
			}
		}
	}
	// A layer move of something already gone leaves its ID behind; nothing is drawn for it.
	s.order = slices.DeleteFunc(s.order, func(id string) bool { return s.objs[id] == nil })
	return s, true
}

func (s *state) apply(e *inkpb.Event) bool {
	if s.inOrder == nil {
		s.inOrder = map[string]bool{}
		for _, id := range s.order {
			s.inOrder[id] = true
		}
	}
	id := string(e.Id)
	leave := func() {
		if !s.inOrder[id] {
			return
		}
		if i := slices.Index(s.order, id); i >= 0 {
			s.order = slices.Delete(s.order, i, i+1)
		}
		delete(s.inOrder, id)
	}
	if kind, msg := setOf(e); msg != nil {
		old := s.objs[id]
		if id == "" || old != nil && old.kind != kind {
			return false
		}
		if old == nil && kind != "highlight" {
			if s.inOrder[id] {
				return false // moved in the layers before it existed
			}
			if kind == "table" || kind == "fill" {
				s.order = slices.Insert(s.order, 0, id)
			} else {
				s.order = append(s.order, id)
			}
			s.inOrder[id] = true
		}
		s.objs[id] = &object{kind: kind, msg: msg}
		return true
	}
	if kind := removedOf(e); kind != "" {
		if old := s.objs[id]; id == "" || old != nil && old.kind != kind {
			return false
		}
		delete(s.objs, id)
		leave()
		return true
	}
	switch k := e.Kind.(type) {
	case *inkpb.Event_PageSet:
		s.page = k.PageSet
	case *inkpb.Event_ZMoved:
		if id == "" {
			return false
		}
		leave()
		at := 0 // also when `above` is not there, as in the app
		if len(k.ZMoved.Above) > 0 {
			at = slices.Index(s.order, string(k.ZMoved.Above)) + 1
		}
		s.order = slices.Insert(s.order, at, id)
		s.inOrder[id] = true
	case *inkpb.Event_Transformed:
		for _, b := range k.Transformed.Ids {
			if o := s.objs[string(b)]; o != nil && o.kind == "stroke" {
				s.objs[string(b)] = &object{kind: o.kind, msg: o.msg, moves: append(slices.Clone(o.moves), k.Transformed)}
			}
		}
	default:
		return false // a kind this build does not know
	}
	return true
}

// box is an area of the page, in page units.
type box struct{ l, t, r, b float64 }

var nothing = box{math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)}

// everywhere is the area of something whose reach is not known.
var everywhere = box{math.Inf(-1), math.Inf(-1), math.Inf(1), math.Inf(1)}

func (b *box) add(x, y float64) {
	b.l, b.t, b.r, b.b = math.Min(b.l, x), math.Min(b.t, y), math.Max(b.r, x), math.Max(b.b, y)
}

func (b box) grow(by float64) box { return box{b.l - by, b.t - by, b.r + by, b.b + by} }

// near is whether two areas are less than gap apart.
func (b box) near(o box, gap float64) bool {
	return b.l-o.r < gap && o.l-b.r < gap && b.t-o.b < gap && o.t-b.b < gap
}

// rect is the area of a width by height box at (x, y), turned about that corner.
func rect(x, y int32, w, h float64, angle int32) box {
	sin, cos := math.Sincos(float64(angle) * math.Pi / 18000)
	b := nothing
	for _, p := range [4][2]float64{{0, 0}, {w, 0}, {w, h}, {0, h}} {
		b.add(float64(x)+p[0]*cos-p[1]*sin, float64(y)+p[0]*sin+p[1]*cos)
	}
	return b
}

// textHeight is how tall text wrapped to width could be. The core has no fonts,
// so it is a generous guess: a line that wraps early can waste half its width,
// which is why it counts well over the width of an ordinary letter.
func textHeight(text string, size, width float64) float64 {
	if text == "" {
		return size * 1.5
	}
	if width <= 0 {
		return math.Inf(1)
	}
	lines := 0.0
	for _, p := range bytes.Split([]byte(text), []byte("\n")) {
		lines += math.Ceil(1.3*float64(utf8.RuneCount(p))*size/width) + 1
	}
	return lines * size * 1.5
}

// area is everywhere the object id may be drawn in s: never too small, sometimes too large.
func (s *state) area(id string) box {
	o := s.objs[id]
	if o == nil {
		return nothing
	}
	b := s.reach(o)
	if b == nothing {
		return b
	}
	for _, v := range [4]float64{b.l, b.t, b.r, b.b} {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return everywhere // a place that is no place could be any place
		}
	}
	return b
}

func (s *state) reach(o *object) box {
	out := nothing
	switch m := o.msg.(type) {
	case *inkpb.StrokeAdded:
		if len(m.Dy) != len(m.Dx) {
			return everywhere
		}
		x, y := float64(m.X0), float64(m.Y0)
		for i := -1; i < len(m.Dx); i++ {
			if i >= 0 {
				x, y = x+float64(m.Dx[i]), y+float64(m.Dy[i])
			}
			px, py := x, y
			for _, t := range o.moves {
				px, py = t.A*px+t.C*py+t.E, t.B*px+t.D*py+t.F
			}
			out.add(px, py)
		}
		out = out.grow(float64(m.Width)) // dots are 1.5 widths across; this leaves room for either
	case *inkpb.TextBoxSet:
		out = rect(m.X, m.Y, float64(m.Width), textHeight(m.Text, float64(m.FontSize), float64(m.Width)), m.Angle)
	case *inkpb.TableSet:
		var w, h float64
		for _, c := range m.ColWidths {
			w += float64(c)
		}
		for _, r := range m.RowHeights {
			h += float64(r)
		}
		out = rect(m.X, m.Y, w, h, 0).grow(float64(m.LineWidth))
	case *inkpb.ShapeSet:
		out = rect(m.X, m.Y, float64(m.Width), float64(m.Height), m.Angle).grow(float64(m.LineWidth))
		if m.Text != "" { // text is wrapped to the shape less 2 mm a side, and can run out of it
			out = out.grow(textHeight(m.Text, float64(m.FontSize), math.Max(1, float64(m.Width)-400)))
		}
	case *inkpb.ConnectorSet:
		for _, e := range []*inkpb.ConnectorEnd{m.From, m.To} {
			out.add(float64(e.GetX()), float64(e.GetY()))
			if sh := s.objs[string(e.GetShape())]; sh != nil && sh.kind == "shape" {
				h := sh.msg.(*inkpb.ShapeSet)
				b := rect(h.X, h.Y, float64(h.Width), float64(h.Height), h.Angle)
				out.add(b.l, b.t)
				out.add(b.r, b.b)
			}
		}
		for i := 0; i+1 < len(m.Via); i += 2 {
			out.add(float64(m.Via[i]), float64(m.Via[i+1]))
		}
		by := math.Max(5*float64(m.LineWidth), 300) // an arrowhead
		if m.Route != inkpb.ConnectorRoute_ROUTE_STRAIGHT {
			// A curve's handles are 0.4 of the span, an elbow leaves by 3 mm, and a bend pushes at most 4/3 of itself.
			by += 300 + math.Hypot(out.r-out.l, out.b-out.t)/2 + 1.4*math.Abs(float64(m.Bend))
		}
		out = out.grow(by)
	case *inkpb.FillSet:
		for _, r := range m.Rings {
			if len(r.Dy) != len(r.Dx) {
				return everywhere
			}
			x, y := float64(r.X0), float64(r.Y0)
			out.add(x, y)
			for i := range r.Dx {
				x, y = x+float64(r.Dx[i]), y+float64(r.Dy[i])
				out.add(x, y)
			}
		}
	case *inkpb.ImageSet:
		out = rect(m.X, m.Y, float64(m.Width), float64(m.Height), m.Angle)
	case *inkpb.ChartSet:
		out = rect(m.X, m.Y, float64(m.Width), float64(m.Height), m.Angle)
		if m.ThreeD { // the depth is drawn outside the box, about one letter deep
			out = out.grow(2*float64(m.FontSize) + math.Max(float64(m.Width), float64(m.Height))/10)
		}
	case *inkpb.TextHighlightSet:
		for i := 0; i+3 < len(m.Rects); i += 4 {
			out.add(float64(m.Rects[i]), float64(m.Rects[i+1]))
			out.add(float64(m.Rects[i+2]), float64(m.Rects[i+3]))
		}
	}
	return out
}

// needs is the IDs of the things o is drawn from: the shapes a connector joins,
// the table a chart reads.
func (o *object) needs() []string {
	var out []string
	if o != nil {
		switch m := o.msg.(type) {
		case *inkpb.ConnectorSet:
			for _, e := range []*inkpb.ConnectorEnd{m.From, m.To} {
				if len(e.GetShape()) > 0 {
					out = append(out, string(e.Shape))
				}
			}
		case *inkpb.ChartSet:
			if len(m.SourceTable) > 0 {
				out = append(out, string(m.SourceTable))
			}
		}
	}
	return out
}
