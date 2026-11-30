package ink

import (
	"bytes"
	"errors"
	"math"
	"sort"

	"google.golang.org/protobuf/proto"

	"styli/core/internal/ink/inkpb"
)

// Object is one thing on a page as a replay leaves it: its last Set message, and for a stroke the moves since.
type Object struct {
	ID    string
	Kind  string // stroke, text, table, shape, connector, fill, image, chart, highlight
	Msg   proto.Message
	Moves []*inkpb.Transformed
}

// Page is a page as a reader draws it: layers bottom to top, and the PDF text highlights (which are not layers).
type Page struct {
	Set        *inkpb.PageSet // nil if the log has none
	Layers     []Object
	Highlights []Object
	byID       map[string]Object
	area       func(id string) [4]float64
}

// Get is the object with this ID, if the page has it.
func (p *Page) Get(id string) (Object, bool) { o, ok := p.byID[id]; return o, ok }

// Bounds is the smallest box round everything on the page, as left, top, right, bottom; ok is false for an empty page or
// one whose reach is not known.
func (p *Page) Bounds() (b [4]float64, ok bool) {
	b = [4]float64{math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)}
	for _, o := range p.Layers {
		a := p.area(o.ID)
		if math.IsInf(a[0], 0) || math.IsInf(a[1], 0) || math.IsInf(a[2], 0) || math.IsInf(a[3], 0) {
			continue
		}
		b = [4]float64{math.Min(b[0], a[0]), math.Min(b[1], a[1]), math.Max(b[2], a[2]), math.Max(b[3], a[3])}
		ok = true
	}
	return b, ok
}

// ReadPage plays back a page's log for drawing. A kind this build does not know is skipped, as the format promises;
// a log that cannot be read, or that contradicts itself, is an error.
func ReadPage(log []byte) (*Page, error) {
	l, err := Parse(bytes.NewReader(log))
	if err != nil {
		return nil, err
	}
	if l.Valid == 0 && len(log) > 0 {
		return nil, errNotALog
	}
	events := make([]*inkpb.Event, 0, len(l.Events))
	for _, e := range l.Events {
		if e.Kind != nil {
			events = append(events, e)
		}
	}
	s, ok := replay(events)
	if !ok {
		return nil, ErrContradicts
	}
	p := &Page{Set: s.page, byID: map[string]Object{}, area: func(id string) [4]float64 { a := s.area(id); return [4]float64{a.l, a.t, a.r, a.b} }}
	for _, id := range s.order {
		o := s.objs[id]
		obj := Object{id, o.kind, o.msg, o.moves}
		p.Layers = append(p.Layers, obj)
		p.byID[id] = obj
	}
	var hs []string
	for id, o := range s.objs {
		if o.kind == "highlight" {
			hs = append(hs, id)
		}
	}
	sort.Strings(hs)
	for _, id := range hs {
		p.Highlights = append(p.Highlights, Object{id, "highlight", s.objs[id].msg, nil})
	}
	return p, nil
}

// ErrContradicts means a log's events do not fit together (a layer move before its object, one name for two kinds).
var ErrContradicts = errContradicts{}

type errContradicts struct{}

func (errContradicts) Error() string { return "ink: the log's events contradict each other" }

var errNotALog = errors.New("ink: not an ink log")
