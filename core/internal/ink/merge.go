package ink

import (
	"bytes"
	"slices"

	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"

	"styli/core/internal/ink/inkpb"
)

// Gap is how far apart two changes must be, in page units, to be in different areas: 3 mm.
const Gap = 300

// Conflict is why a page was not merged by itself. It is empty when it was.
type Conflict string

const (
	// Unreadable: a log is damaged, or of a newer format.
	Unreadable Conflict = "unreadable"
	// Unknown: a log holds something this build does not understand, so it cannot tell what it would touch.
	Unknown Conflict = "unknown"
	// NoBase: a log does not start with the shared base.
	NoBase Conflict = "no-base"
	// Reused: two different events have the same writer and number.
	Reused Conflict = "reused"
	// SameThing: both sides changed the same object, or one changed what the other's depends on.
	SameThing Conflict = "same-thing"
	// Near: both sides changed the same part of the page.
	Near Conflict = "near"
	// Layers: both sides rearranged layers, or the two orders cannot both be kept.
	Layers Conflict = "layers"
	// Differs: played back, the merged log would not show what both sides made.
	Differs Conflict = "differs"
)

// entry is one event of a log, with its bytes as they are in the file.
type entry struct {
	raw []byte
	ev  *inkpb.Event
}

type identity struct {
	device string
	seq    uint64
}

func (e entry) identity() identity { return identity{e.ev.Device, e.ev.Seq} }

// Merge puts together one page's log as changed on the atrium and on a device
// since base, the version both had. The merged log is the atrium's followed by
// the device's own events, each copied byte for byte: no event of either is
// lost or rewritten. It changes nothing; when the rules (docs/DESIGN.md, Sync
// protocol) do not allow merging, or it is not sure, there is no merged log and
// the Conflict says why. A record cut off at the end of a log is left out, as
// every reader does.
func Merge(base, atrium, device []byte) ([]byte, Conflict) {
	var valid [3][]byte
	var logs [3][]entry
	for i, b := range [][]byte{base, atrium, device} {
		v, l, why := split(b)
		if why != "" {
			return nil, why
		}
		valid[i], logs[i] = v, l
	}
	// Both must be the base with events added. An empty base shares nothing.
	if len(valid[0]) == 0 || !bytes.HasPrefix(valid[1], valid[0]) || !bytes.HasPrefix(valid[2], valid[0]) {
		return nil, NoBase
	}
	n := len(logs[0])
	atriumNew, deviceNew := logs[1][n:], logs[2][n:]

	// An event both have (from an earlier merge, say) is in the atrium's log already.
	inBase, onAtrium, seen := map[identity]bool{}, map[identity][]byte{}, map[identity]bool{}
	for _, e := range logs[0] {
		inBase[e.identity()] = true
	}
	for _, e := range atriumNew {
		id := e.identity()
		if id.device == "" || inBase[id] || onAtrium[id] != nil {
			return nil, Reused
		}
		onAtrium[id] = e.raw
	}
	var ours []entry
	both := map[identity]bool{}
	for _, e := range deviceNew {
		id := e.identity()
		if id.device == "" || inBase[id] || seen[id] {
			return nil, Reused
		}
		seen[id] = true
		if raw := onAtrium[id]; raw == nil {
			ours = append(ours, e)
		} else if bytes.Equal(raw, e.raw) {
			both[id] = true
		} else {
			return nil, Reused
		}
	}
	var theirs, shared []entry
	for _, e := range atriumNew {
		if both[e.identity()] {
			shared = append(shared, e)
		} else {
			theirs = append(theirs, e)
		}
	}
	merged := slices.Clone(valid[1])
	for _, e := range ours {
		merged = append(merged, e.raw...)
	}
	if len(ours) == 0 {
		return merged, "" // the atrium has it all
	}
	if len(theirs) == 0 && bytes.Equal(merged, valid[2]) {
		return merged, "" // the device has it all
	}
	if why := compatible(events(logs[0]), events(shared), events(logs[1]), events(theirs), events(logs[2]), events(ours)); why != "" {
		return nil, why
	}
	return merged, ""
}

func events(l []entry) []*inkpb.Event {
	out := make([]*inkpb.Event, len(l))
	for i, e := range l {
		out[i] = e.ev
	}
	return out
}

// split cuts a log into its events, and gives the part of it that is whole records.
func split(b []byte) ([]byte, []entry, Conflict) {
	var out []entry
	at := 0
	for at < len(b) {
		body, n := protowire.ConsumeBytes(b[at:])
		if n < 0 {
			if size, m := protowire.ConsumeVarint(b[at:]); m < 0 && len(b)-at >= 10 || m >= 0 && size > 1<<31 {
				return nil, nil, Unreadable // not a length at all
			}
			break // cut off
		}
		rec := &inkpb.Record{}
		if proto.Unmarshal(body, rec) != nil {
			return nil, nil, Unreadable
		}
		if h := rec.GetHeader(); (at == 0) != (h != nil) || h != nil && h.Version > Version {
			if at > 0 && rec.Body == nil {
				return nil, nil, Unknown
			}
			return nil, nil, Unreadable
		}
		if strange(rec.ProtoReflect()) {
			return nil, nil, Unknown
		}
		if at > 0 {
			if rec.GetEvent() == nil {
				return nil, nil, Unknown
			}
			out = append(out, entry{b[at : at+n], rec.GetEvent()})
		}
		at += n
	}
	return b[:at], out, ""
}

// strange is whether m, or a message inside it, has a field this build does not know.
func strange(m protoreflect.Message) bool {
	if len(m.GetUnknown()) > 0 {
		return true
	}
	found := false
	m.Range(func(f protoreflect.FieldDescriptor, v protoreflect.Value) bool {
		if f.Message() == nil {
			return true
		}
		if f.IsList() {
			for i := 0; i < v.List().Len(); i++ {
				found = found || strange(v.List().Get(i).Message())
			}
		} else {
			found = found || strange(v.Message())
		}
		return !found
	})
	return found
}

// pageID stands for the page itself among the IDs of what a side touched.
const pageID = ""

// side is one side's own events and what they touch.
type side struct {
	st     *state
	direct map[string]bool // named by its events
	arrang bool            // it moved something that was there before in the layers
}

func sideOf(st, before *state, own []*inkpb.Event) side {
	s := side{st, map[string]bool{}, false}
	for _, e := range own {
		switch k := e.Kind.(type) {
		case *inkpb.Event_Transformed:
			for _, id := range k.Transformed.Ids {
				s.direct[string(id)] = true
			}
		case *inkpb.Event_PageSet:
			s.direct[pageID] = true
		case *inkpb.Event_ZMoved:
			s.direct[string(e.Id)] = true
			s.arrang = s.arrang || before.objs[string(e.Id)] != nil
		default:
			s.direct[string(e.Id)] = true
		}
	}
	return s
}

// touch is something a side changed, and where it was and is.
type touch struct {
	id    string
	areas []box
}

// touched is everything a side changed or relies on: what its events name, what
// follows those (a shape's connectors, a table's charts), and what those need.
// Only the first two have areas, since the last do not change. What is in same
// carries nothing further: both sides did exactly that.
func (s side) touched(before *state, same map[string]bool) (ids map[string]bool, list []touch) {
	ids = map[string]bool{}
	changed := map[string]bool{}
	for id := range s.direct {
		changed[id] = true
	}
	for _, st := range []*state{before, s.st} {
		for id, o := range st.objs {
			for _, n := range o.needs() {
				if s.direct[n] && !same[n] {
					changed[id] = true
				}
			}
		}
	}
	for id := range changed {
		ids[id] = true
		var areas []box
		for _, st := range []*state{before, s.st} {
			if id == pageID {
				continue
			}
			if a := st.area(id); a != nothing {
				areas = append(areas, a)
			}
			if !same[id] {
				for _, n := range st.objs[id].needs() {
					ids[n] = true
				}
			}
		}
		if id == pageID && reshaped(before.page, s.st.page) {
			areas = []box{everywhere}
		}
		list = append(list, touch{id, areas})
	}
	return ids, list
}

// reshaped is whether the page's size or the PDF behind it changed, which
// matters to anything written on it. Its ruling, colour and place do not.
func reshaped(a, b *inkpb.PageSet) bool {
	return a.GetWidth() != b.GetWidth() || a.GetHeight() != b.GetHeight() || a.GetInfinite() != b.GetInfinite() ||
		a.GetPdfPage() != b.GetPdfPage() || a.GetPdfSource() != b.GetPdfSource()
}

// compatible decides whether theirs and ours, the events only one side has, can both be kept.
func compatible(base, shared, atrium, theirs, device, ours []*inkpb.Event) Conflict {
	before, ok0 := replay(base, shared)
	stA, ok1 := replay(atrium)
	stD, ok2 := replay(device)
	if !ok0 || !ok1 || !ok2 {
		return Unknown
	}
	a, d := sideOf(stA, before, theirs), sideOf(stD, before, ours)

	// What both changed to exactly the same thing is the same change.
	same := map[string]bool{}
	for id := range a.direct {
		if d.direct[id] && (id == pageID && proto.Equal(stA.page, stD.page) || id != pageID && stA.objs[id].equal(stD.objs[id])) {
			same[id] = true
		}
	}
	idsA, listA := a.touched(before, same)
	idsD, listD := d.touched(before, same)
	for id := range idsA {
		if idsD[id] && !same[id] {
			return SameThing
		}
	}
	for _, x := range listA {
		for _, y := range listD {
			if same[x.id] && same[y.id] {
				continue
			}
			for _, p := range x.areas {
				for _, q := range y.areas {
					if p.near(q, Gap) {
						return Near
					}
				}
			}
		}
	}
	if a.arrang && d.arrang {
		return Layers
	}

	// Play the result back, in both orders so that the answer does not depend on
	// which side is the atrium, and check that it shows what each side made.
	for _, parts := range [][2][]*inkpb.Event{{atrium, ours}, {device, theirs}} {
		got, ok := replay(parts[0], parts[1])
		if !ok {
			return Differs
		}
		if why := faithful(got, before, a, d); why != "" {
			return why
		}
	}
	return ""
}

// faithful checks a merged page object by object and layer by layer.
func faithful(got, before *state, a, d side) Conflict {
	ids := map[string]bool{}
	for _, st := range []*state{got, a.st, d.st} {
		for id := range st.objs {
			ids[id] = true
		}
	}
	for id := range ids {
		want, other := a.st.objs[id], d.st.objs[id]
		if d.direct[id] && !a.direct[id] {
			want, other = other, want
		}
		if !got.objs[id].equal(want) || d.direct[id] == a.direct[id] && !want.equal(other) {
			return Differs
		}
	}
	page, other := a.st.page, d.st.page
	if d.direct[pageID] && !a.direct[pageID] {
		page, other = other, page
	}
	if !proto.Equal(got.page, page) || d.direct[pageID] == a.direct[pageID] && !proto.Equal(page, other) {
		return Differs
	}

	// Each pair of objects must be in the order a side put them in, or, where
	// neither changed it, the order they had.
	// shortcut: every pair is compared, about 0.1 s for 10,000 objects; compare sorted runs if pages get bigger.
	place := func(st *state) []int {
		at := make(map[string]int, len(st.order))
		for i, id := range st.order {
			at[id] = i + 1
		}
		out := make([]int, len(got.order)) // 0 where it is not on that side
		for i, id := range got.order {
			out[i] = at[id]
		}
		return out
	}
	pb, pa, pd := place(before), place(a.st), place(d.st)
	for i := range got.order {
		for j := i + 1; j < len(got.order); j++ {
			// cmp: 1 if i is below j as it is in got, -1 if above, 0 if that side does not have both.
			ca, cd := below(pa[i], pa[j]), below(pd[i], pd[j])
			if ca >= 0 && cd >= 0 {
				continue
			}
			if ca <= 0 && cd <= 0 {
				return Layers
			}
			if cb := below(pb[i], pb[j]); cb >= 0 {
				return Layers // one side turned them over, and the result has not
			}
		}
	}
	return ""
}

func below(x, y int) int {
	switch {
	case x == 0 || y == 0:
		return 0
	case x < y:
		return 1
	}
	return -1
}
