package importer

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"path"
	"sort"
	"strings"

	"google.golang.org/protobuf/encoding/protowire"

	"styli/core/internal/ink/inkpb"
)

// GoodNotes (.goodnotes). The format has no public description; this reader
// follows what sample notebooks hold (docs/goodnotes-and-editable-pdf-plan.md),
// and leaves out, counted, anything it does not know rather than guess:
//
//   - The file is a zip. index.events.pb is a log of length-prefixed
//     Protocol Buffers records: pages are made (field 54), moved (55) and
//     removed (56); a page's settings ("layer": size, paper) and the paper
//     attachments are records of their own. Values that can change are
//     registers, {1: value, 2: {1: version}}: the highest version wins.
//   - Pages are in the order of their position keys, compared byte by byte.
//   - notes/<page id> holds a page's objects as pairs of records, a header
//     (1 id, 3 deleted) then a body whose one field number is the object's
//     kind: 7 a stroke, 1 a picture, 8 and 21 text, and so on. A page's file
//     is named with its id's last digit changed, so only the first 32
//     characters of an id are compared.
//   - A stroke's points are a "tpl" container (a type signature, then the
//     values), packed with Apple's LZ4 framing (see applelz4.go).
//   - Coordinates are in units of 72/132 of a point, from the top left.

// gnScale turns GoodNotes canvas units into page units.
const gnScale = 72.0 / 132.0 * unitsPerPoint

// pbField is one field of a Protocol Buffers message.
type pbField struct {
	num protowire.Number
	typ protowire.Type
	v   uint64 // varint, fixed32 and fixed64 values
	b   []byte // length-delimited values
}

var errPB = errors.New("damaged record")

func pbFields(b []byte) ([]pbField, error) {
	var out []pbField
	for len(b) > 0 {
		num, typ, n := protowire.ConsumeTag(b)
		if n < 0 {
			return nil, errPB
		}
		b = b[n:]
		f := pbField{num: num, typ: typ}
		switch typ {
		case protowire.VarintType:
			f.v, n = protowire.ConsumeVarint(b)
		case protowire.Fixed32Type:
			var v uint32
			v, n = protowire.ConsumeFixed32(b)
			f.v = uint64(v)
		case protowire.Fixed64Type:
			f.v, n = protowire.ConsumeFixed64(b)
		case protowire.BytesType:
			f.b, n = protowire.ConsumeBytes(b)
		default:
			return nil, errPB
		}
		if n < 0 {
			return nil, errPB
		}
		b = b[n:]
		out = append(out, f)
	}
	return out, nil
}

// pbGet is the last field num, or nil.
func pbGet(fs []pbField, num protowire.Number) *pbField {
	for i := len(fs) - 1; i >= 0; i-- {
		if fs[i].num == num {
			return &fs[i]
		}
	}
	return nil
}

func pbMsg(fs []pbField, num protowire.Number) []pbField {
	if f := pbGet(fs, num); f != nil && f.typ == protowire.BytesType {
		if m, err := pbFields(f.b); err == nil {
			return m
		}
	}
	return nil
}

func pbStr(fs []pbField, num protowire.Number) string {
	if f := pbGet(fs, num); f != nil && f.typ == protowire.BytesType {
		return string(f.b)
	}
	return ""
}

func pbUint(fs []pbField, num protowire.Number) uint64 {
	if f := pbGet(fs, num); f != nil && f.typ == protowire.VarintType {
		return f.v
	}
	return 0
}

// pbFloat reads a float sent as fixed32 or fixed64.
func pbFloat(fs []pbField, num protowire.Number) (float64, bool) {
	f := pbGet(fs, num)
	switch {
	case f == nil:
		return 0, false
	case f.typ == protowire.Fixed32Type:
		return float64(math.Float32frombits(uint32(f.v))), true
	case f.typ == protowire.Fixed64Type:
		return math.Float64frombits(f.v), true
	}
	return 0, false
}

// pbRecords splits a file of varint-length-prefixed records.
func pbRecords(b []byte) ([][]byte, error) {
	var out [][]byte
	for len(b) > 0 {
		r, n := protowire.ConsumeBytes(b)
		if n < 0 {
			return nil, errPB
		}
		out = append(out, r)
		b = b[n:]
	}
	return out, nil
}

// register reads a versioned value {1: value, 2: {1: version}}.
func register(fs []pbField, num protowire.Number) (val []byte, ver uint64, ok bool) {
	m := pbMsg(fs, num)
	if m == nil {
		return nil, 0, false
	}
	f := pbGet(m, 1)
	if f == nil || f.typ != protowire.BytesType {
		return nil, 0, false
	}
	return f.b, pbUint(pbMsg(m, 2), 1), true
}

func idKey(id string) string {
	if len(id) > 32 {
		id = id[:32]
	}
	return strings.ToUpper(id)
}

type gnPage struct {
	id       string
	layer    string
	layerVer uint64
	key      []byte
	keyVer   uint64
	made     int
	removed  bool
}

type gnLayer struct {
	paper   string // the paper's attachment, or the id that names it
	pdfPage int    // from 1
	w, h    float64
}

func readGoodNotes(z *zip.Reader, name string) (*Notebook, error) {
	events := zipFile(z, "index.events.pb")
	if events == nil && zipFile(z, "index.notes.pb") == nil {
		return nil, ErrGoodNotes
	}
	recs, err := pbRecords(events)
	if err != nil {
		return nil, fmt.Errorf("%w (%v)", ErrGoodNotes, err)
	}
	pages := map[string]*gnPage{}
	layers := map[string]gnLayer{}
	papers := map[string]string{} // an internal paper id → its attachment
	title := ""
	var order []string
	page := func(id string) *gnPage {
		k := idKey(id)
		if pages[k] == nil {
			pages[k] = &gnPage{id: id, made: len(order)}
			order = append(order, k)
		}
		return pages[k]
	}
	for _, r := range recs {
		top, err := pbFields(r)
		if err != nil {
			continue // one damaged record: the rest still says where the pages are
		}
		id := pbStr(top, 1)
		if b := pbMsg(top, 54); b != nil { // a page is made
			p := page(pbStr(b, 2))
			if v, ver, ok := register(b, 3); ok && ver >= p.layerVer {
				p.layer, p.layerVer = string(v), ver
			}
			if v, ver, ok := register(b, 4); ok && ver >= p.keyVer {
				p.key, p.keyVer = v, ver
			}
		}
		if b := pbMsg(top, 55); b != nil { // moved
			p := page(pbStr(b, 2))
			if v, ver, ok := register(b, 3); ok && ver >= p.keyVer {
				p.key, p.keyVer = v, ver
			}
		}
		if b := pbMsg(top, 56); b != nil { // removed
			page(pbStr(b, 1)).removed = true
		}
		if b := pbMsg(top, 2); b != nil { // a layer: the page's size and paper
			if c := pbMsg(b, 8); c != nil {
				w, okW := pbFloat(c, 1)
				h, okH := pbFloat(c, 2)
				if okW && okH {
					layers[idKey(id)] = gnLayer{paper: pbStr(b, 4), pdfPage: int(pbUint(b, 5)), w: w, h: h}
				}
			}
		}
		if b := pbMsg(top, 6); b != nil { // an attachment: the file that holds it
			if a := pbStr(b, 2); a != "" {
				papers[idKey(pbStr(b, 1))] = a
			}
		}
		if b := pbMsg(top, 30); b != nil && title == "" { // the notebook's own title
			if v, _, ok := register(b, 2); ok {
				title = string(v)
			}
		}
	}
	// A notebook the event log says nothing about: the page list alone, in its order.
	if len(order) == 0 {
		idx, err := pbRecords(zipFile(z, "index.notes.pb"))
		if err != nil {
			return nil, fmt.Errorf("%w (%v)", ErrGoodNotes, err)
		}
		for _, r := range idx {
			if fs, err := pbFields(r); err == nil {
				if id := pbStr(fs, 1); id != "" {
					page(id)
				}
			}
		}
	}
	var list []*gnPage
	for _, k := range order {
		if p := pages[k]; !p.removed && p.id != "" {
			list = append(list, p)
		}
	}
	sort.SliceStable(list, func(i, j int) bool {
		if c := bytes.Compare(list[i].key, list[j].key); c != 0 {
			return c < 0
		}
		return list[i].made < list[j].made
	})
	if len(list) == 0 {
		return nil, fmt.Errorf("%w (no pages)", ErrGoodNotes)
	}
	if len(list) > maxPages {
		return nil, fmt.Errorf("the note has more than %d pages", maxPages)
	}

	files := map[string]*zip.File{} // notes/ and attachments/ members by id
	for _, f := range z.File {
		dir, base := path.Split(f.Name)
		if dir == "notes/" || dir == "attachments/" {
			files[dir+idKey(base)] = f
		}
	}
	if title == "" {
		title = strings.TrimSuffix(path.Base(name), path.Ext(name))
	}
	nb := &Notebook{Title: title}
	attachment := func(id string) []byte { // a picture's file, by its attachment id
		if a, ok := papers[idKey(id)]; ok {
			id = a
		}
		if f := files["attachments/"+idKey(id)]; f != nil {
			if b, err := readMember(f); err == nil {
				return b
			}
		}
		return nil
	}
	pdfOf := map[string]uint32{} // an attachment → its index in nb.PDFs, plus one
	for _, p := range list {
		pg := Page{Width: a4W, Height: a4H}
		if l, ok := layers[idKey(p.layer)]; ok && l.w > 1 && l.h > 1 && l.w < 1e5 && l.h < 1e5 {
			pg.Width, pg.Height = clampU32(l.w*gnScale), clampU32(l.h*gnScale)
			att := l.paper
			if a, ok := papers[idKey(att)]; ok {
				att = a
			}
			if f := files["attachments/"+idKey(att)]; f != nil {
				if b, err := readMember(f); err == nil && bytes.HasPrefix(b, []byte("%PDF")) {
					if pdfOf[att] == 0 {
						nb.PDFs = append(nb.PDFs, b)
						pdfOf[att] = uint32(len(nb.PDFs))
					}
					pg.PDFSource, pg.PDFPage = pdfOf[att]-1, uint32(max(1, l.pdfPage))
				}
			}
		}
		if f := files["notes/"+idKey(p.id)]; f != nil {
			b, err := readMember(f)
			if err != nil {
				return nil, fmt.Errorf("%w (%v)", ErrGoodNotes, err)
			}
			if err := gnPageObjects(b, &pg, nb, attachment); err != nil {
				return nil, fmt.Errorf("%w (%v)", ErrGoodNotes, err)
			}
		}
		nb.Pages = append(nb.Pages, pg)
	}
	return nb, nil
}

// gnKinds names, for the summary, the objects not brought in yet.
var gnKinds = map[protowire.Number]string{
	1: "picture", 8: "text box", 21: "text box", 12: "typed text", 9: "shape fill", 22: "connector",
}

// gnPageObjects reads one page's objects onto pg.
func gnPageObjects(b []byte, pg *Page, nb *Notebook, attachment func(id string) []byte) error {
	recs, err := pbRecords(b)
	if err != nil {
		return err
	}
	if len(recs)%2 != 0 {
		return errors.New("a page's records are not in pairs")
	}
	for i := 0; i < len(recs); i += 2 { // a header, then its object
		head, errH := pbFields(recs[i])
		fs, errB := pbFields(recs[i+1])
		if errH != nil || errB != nil || len(fs) != 1 || fs[0].typ != protowire.BytesType {
			nb.skip("object Styli can't read yet")
			continue
		}
		kind := fs[0].num
		body, err := pbFields(fs[0].b)
		if err != nil {
			nb.skip("object Styli can't read yet")
			continue
		}
		if pbUint(head, 3) == 1 || pbUint(body, 14) == 1 { // erased
			continue
		}
		if kind == 1 && gnPicture(body, pg, attachment) {
			continue
		}
		if kind == 22 && gnConnector(body, pg) {
			continue
		}
		if kind != 7 {
			if k, ok := gnKinds[kind]; ok {
				nb.skip(k)
			} else {
				nb.skip("object Styli can't read yet")
			}
			continue
		}
		dx, dy, ok := gnMove(pbMsg(body, 6))
		if !ok {
			nb.skip("moved stroke")
			continue
		}
		blob := pbGet(body, 2)
		if blob == nil || blob.typ != protowire.BytesType {
			nb.skip("shape")
			continue
		}
		raw, err := appleLZ4(blob.b)
		if err != nil {
			nb.skip("stroke Styli can't read yet")
			continue
		}
		paths, err := gnStrokePaths(raw)
		if err != nil {
			nb.skip("stroke Styli can't read yet")
			continue
		}
		color := gnColor(pbMsg(body, 4))
		if len(paths) == 0 { // a shape: its outline is in field 9
			if !gnShape(pbMsg(body, 9), color, dx, dy, pg) {
				nb.skip("shape")
			}
			continue
		}
		for _, p := range paths {
			for i := range p.x {
				p.x[i], p.y[i] = p.x[i]+dx, p.y[i]+dy
			}
			pg.Strokes = append(pg.Strokes, p.stroke(color))
		}
	}
	return nil
}

// gnMove reads a stroke moved after drawing: {1: dx, 2: dy} as floats in
// canvas units, to add to its points, which stay where they were drawn. Any
// other field is a move not seen yet (a turn or a resize?): not ok.
func gnMove(fs []pbField) (dx, dy float64, ok bool) {
	for _, f := range fs {
		if (f.num != 1 && f.num != 2) || f.typ != protowire.Fixed32Type {
			return 0, 0, false
		}
	}
	dx, _ = pbFloat(fs, 1)
	dy, _ = pbFloat(fs, 2)
	if math.IsNaN(dx) || math.IsInf(dx, 0) || math.IsNaN(dy) || math.IsInf(dy, 0) {
		return 0, 0, false
	}
	return dx, dy, true
}

// gnColor reads {1..4: r, g, b, a as floats from 0 to 1} as 0xAARRGGBB.
func gnColor(fs []pbField) uint32 {
	c := [4]float64{0, 0, 0, 1}
	for i := range c {
		if v, ok := pbFloat(fs, protowire.Number(i+1)); ok && !math.IsNaN(v) {
			c[i] = math.Max(0, math.Min(1, v))
		}
	}
	b := func(v float64) uint32 { return uint32(math.Round(v * 255)) }
	return b(c[3])<<24 | b(c[0])<<16 | b(c[1])<<8 | b(c[2])
}

// gnPath is one sub-path of a stroke: its pen samples in canvas units, and
// each one's half-width (all the same for a pen of one width).
type gnPath struct {
	x, y, r []float64
}

func (p gnPath) stroke(color uint32) Stroke {
	s := Stroke{Tool: inkpb.Tool_TOOL_PEN, Color: color | 0xFF<<24}
	if a := color >> 24; a < 0xF0 { // see-through ink is a highlighter's
		s.Tool, s.Color = inkpb.Tool_TOOL_HIGHLIGHTER, color
	}
	top := 0.0
	for _, r := range p.r {
		top = math.Max(top, r)
	}
	s.Width = clampU32(math.Max(1, 2*top*gnScale))
	s.X, s.Y = make([]int32, len(p.x)), make([]int32, len(p.y))
	var pr []byte
	for i := range p.x {
		s.X[i], s.Y[i] = clampI32(p.x[i]*gnScale), clampI32(p.y[i]*gnScale)
		v := byte(255)
		if top > 0 {
			v = byte(math.Max(1, math.Min(255, math.Round(p.r[i]/top*255))))
		}
		pr = append(pr, v)
		if v != 255 {
			s.Pressure = pr
		}
	}
	if s.Pressure != nil {
		s.Pressure = pr
	}
	return s
}

// The stroke containers seen so far. Pen samples are the curves' control
// points; each curve ends halfway to the next sample, so the samples
// themselves, plus the last end, are the stroke.
const (
	gnPressure = "vA(v)A(u)A(u)A(v)A(v)A(u)A(u)A(u)A(u)A(v)"
	gnUniform  = "vuA(v)A(S(uu))A(S(uuuu))"
	gnPencil   = "vuA(v)A(S(uuuuu))A(S(uuuuuuuuuuu))"
	// gnPressureCut is a pressure pen's stroke after the eraser cut it: the
	// pieces are sub-paths, flags 2 start and 3 continue, a segment (cx, cy,
	// ex, ey, cr, er). The fountain pen uses gnPressure's layout with flags 4
	// and 5, a start (x, y, r, a turn) and a segment (cx, cy, cr, ex, ey, er,
	// and three more of the nib), then its filled outline, not needed since
	// the middle line is there.
	gnPressureCut = "vuA(v)A(u)A(u)A(v)A(v)A(u)A(u)A(u)A(u)A(v)"
)

var errTpl = errors.New("unknown stroke container")

// gnStrokePaths reads a tpl container into sub-paths.
func gnStrokePaths(raw []byte) ([]gnPath, error) {
	if len(raw) < 9 || string(raw[:4]) != "tpl\x00" {
		return nil, errTpl
	}
	z := bytes.IndexByte(raw[8:], 0)
	if z < 0 {
		return nil, errTpl
	}
	sig := string(raw[8 : 8+z])
	vals, err := tplRead(sig, raw[8+z+1:])
	if err != nil {
		return nil, err
	}
	nums := func(i int) []float64 { // an array of numbers, or of structs of numbers, flattened
		var out []float64
		var walk func(v tplVal)
		walk = func(v tplVal) {
			if v.list == nil {
				out = append(out, v.num)
				return
			}
			for _, e := range v.list {
				walk(e)
			}
		}
		if i < len(vals) {
			for _, e := range vals[i].list {
				walk(e)
			}
		}
		return out
	}
	switch {
	case sig == gnPressure && len(vals[1].list) > 0 && vals[1].list[0].num == 4: // a fountain pen's flags start at 4
		return gnWalk(gnRepack(nums(1), nums(2), nums(3), 4, 5, 4, 9, [3]int{0, 1, 2}, [6]int{0, 1, 2, 3, 4, 5}))
	case sig == gnPressure: // flags, starts (x, y, r), segments (cx, cy, cr, ex, ey, er)
		return gnWalk(nums(1), nums(2), nums(3), 3, 6, -1)
	case sig == gnPressureCut:
		return gnWalk(gnRepack(nums(2), nums(3), nums(4), 2, 3, 3, 6, [3]int{0, 1, 2}, [6]int{0, 1, 4, 2, 3, 5}))
	case strings.HasPrefix(sig, gnUniform) && (len(sig) == len(gnUniform) || sig[len(gnUniform):] == "vA(f)"):
		return gnWalk(nums(2), nums(3), nums(4), 2, 4, vals[1].num*11/24) // its one width is 11/12 of a unit per step
	case strings.HasPrefix(sig, gnPencil):
		// starts (x, y, azimuth, altitude, pressure); segments (lead, then control and end as starts)
		return gnWalkPencil(nums(2), nums(3), nums(4), vals[1].num*11/24)
	}
	return nil, errTpl
}

// gnRepack turns another container's layout into gnWalk's: flags start and
// cont become 0 and 1, a start of ms numbers becomes (x, y, r) from the places
// st says, a segment of ss numbers (cx, cy, cr, ex, ey, er) from sg. Counts
// that do not fit come back as a flag gnWalk refuses.
func gnRepack(flags, starts, segs []float64, start, cont float64, ms, ss int, st [3]int, sg [6]int) ([]float64, []float64, []float64, int, int, float64) {
	f := make([]float64, len(flags))
	for i, v := range flags {
		switch v {
		case start:
			f[i] = 0
		case cont:
			f[i] = 1
		default:
			f[i] = -1
		}
	}
	if len(starts)%ms != 0 || len(segs)%ss != 0 {
		return []float64{-1}, nil, nil, 3, 6, -1
	}
	s3 := make([]float64, 0, len(starts)/ms*3)
	for i := 0; i+ms <= len(starts); i += ms {
		s3 = append(s3, starts[i+st[0]], starts[i+st[1]], starts[i+st[2]])
	}
	g6 := make([]float64, 0, len(segs)/ss*6)
	for i := 0; i+ss <= len(segs); i += ss {
		for _, k := range sg {
			g6 = append(g6, segs[i+k])
		}
	}
	return f, s3, g6, 3, 6, -1
}

// gnWalk follows the node flags (0 starts a sub-path, 1 continues it with a
// curve) through starts of ms numbers and segments of ss numbers each. half
// is the half-width when the numbers carry none (-1 when they do: x, y, r).
func gnWalk(flags, starts, segs []float64, ms, ss int, half float64) ([]gnPath, error) {
	var out []gnPath
	si, gi := 0, 0
	var cur *gnPath
	end := [3]float64{}
	finish := func() {
		if cur != nil {
			cur.x, cur.y, cur.r = append(cur.x, end[0]), append(cur.y, end[1]), append(cur.r, end[2])
			out = append(out, *cur)
		}
	}
	pt := func(v []float64, xi, ri int) (float64, float64, float64) {
		if half >= 0 {
			return v[xi], v[xi+1], half
		}
		return v[xi], v[xi+1], v[ri]
	}
	for _, f := range flags {
		switch f {
		case 0:
			if si+ms > len(starts) {
				return nil, errTpl
			}
			finish()
			x, y, r := pt(starts[si:], 0, 2)
			cur, end = &gnPath{}, [3]float64{x, y, r}
			si += ms
		case 1:
			if cur == nil || gi+ss > len(segs) {
				return nil, errTpl
			}
			v := segs[gi:]
			cx, cy, cr := pt(v, 0, 2)
			ex, ey, er := pt(v, ss/2, ss/2+2)
			if len(cur.x) == 0 { // the sub-path's first point is where it starts
				cur.x, cur.y, cur.r = append(cur.x, end[0]), append(cur.y, end[1]), append(cur.r, end[2])
			}
			cur.x, cur.y, cur.r = append(cur.x, cx), append(cur.y, cy), append(cur.r, cr)
			end = [3]float64{ex, ey, er}
			gi += ss
		default:
			return nil, errTpl
		}
	}
	finish()
	if si != len(starts) || gi != len(segs) {
		return nil, errTpl // the container holds more than the flags say: not the layout thought
	}
	return gnNumbers(out), nil
}

// gnNumbers drops the points that are not numbers (a cut pencil stroke has
// some) and gives a width that is not one the one before it; a sub-path left
// with no points goes.
func gnNumbers(paths []gnPath) []gnPath {
	var out []gnPath
	for _, p := range paths {
		var q gnPath
		last := 0.5
		for i := range p.x {
			if math.IsNaN(p.x[i]) || math.IsNaN(p.y[i]) {
				continue
			}
			r := p.r[i]
			if math.IsNaN(r) || r < 0 {
				r = last
			}
			last = r
			q.x, q.y, q.r = append(q.x, p.x[i]), append(q.y, p.y[i]), append(q.r, r)
		}
		if len(q.x) > 0 {
			out = append(out, q)
		}
	}
	return out
}

// gnWalkPencil is gnWalk for the pencil's container: a start is (x, y,
// azimuth, altitude, pressure), a segment a lead number then a control and an
// end in that form. Pressure, when the pencil sent one, sets the width.
func gnWalkPencil(flags, starts, segs []float64, half float64) ([]gnPath, error) {
	r := func(p float64) float64 {
		if !(p > 0 && p <= 1) { // NaN too
			return half
		}
		return half * p
	}
	s3 := make([]float64, 0, len(starts)/5*3)
	for i := 0; i+5 <= len(starts); i += 5 {
		s3 = append(s3, starts[i], starts[i+1], r(starts[i+4]))
	}
	g6 := make([]float64, 0, len(segs)/11*6)
	for i := 0; i+11 <= len(segs); i += 11 {
		g6 = append(g6, segs[i+1], segs[i+2], r(segs[i+5]), segs[i+6], segs[i+7], r(segs[i+10]))
	}
	if len(starts)%5 != 0 || len(segs)%11 != 0 {
		return nil, errTpl
	}
	return gnWalk(flags, s3, g6, 3, 6, -1)
}

// tplVal is one value of a tpl container: a number, or a list (an array's
// elements or a struct's members).
type tplVal struct {
	num  float64
	list []tplVal
}

// maxTplSig and maxTplDepth bound a tpl layout string's length and nesting.
const (
	maxTplSig   = 256
	maxTplDepth = 16
)

// tplRead reads values laid out as sig says, which must use up b exactly.
// v is a u16, u and f 32-bit floats, A(T) a u32 count then that many T, S(...)
// its members in order; all little-endian, packed.
func tplRead(sig string, b []byte) ([]tplVal, error) {
	// The layout comes from the file, and parse, size and read recurse once per
	// bracket: deep nesting would overflow the stack, which Go can't recover
	// from. Real layouts are under 50 characters and two levels deep.
	if len(sig) > maxTplSig {
		return nil, errTpl
	}
	for depth, i := 0, 0; i < len(sig); i++ {
		switch sig[i] {
		case '(':
			if depth++; depth > maxTplDepth {
				return nil, errTpl
			}
		case ')':
			depth--
		}
	}
	type node struct {
		c    byte
		kids []node
	}
	var parse func(s string, i int) (node, int, error)
	parse = func(s string, i int) (node, int, error) {
		if i >= len(s) {
			return node{}, i, errTpl
		}
		switch c := s[i]; c {
		case 'v', 'u', 'f':
			return node{c: c}, i + 1, nil
		case 'A', 'S':
			if i+1 >= len(s) || s[i+1] != '(' {
				return node{}, i, errTpl
			}
			n := node{c: c}
			i += 2
			for i < len(s) && s[i] != ')' {
				k, j, err := parse(s, i)
				if err != nil {
					return node{}, i, err
				}
				n.kids, i = append(n.kids, k), j
			}
			if i >= len(s) || (c == 'A' && len(n.kids) != 1) || len(n.kids) == 0 {
				return node{}, i, errTpl
			}
			return n, i + 1, nil
		}
		return node{}, i, errTpl
	}
	var top []node
	for i := 0; i < len(sig); {
		n, j, err := parse(sig, i)
		if err != nil {
			return nil, err
		}
		top, i = append(top, n), j
	}
	var size func(n node) int // the fewest bytes one value takes
	size = func(n node) int {
		switch n.c {
		case 'v':
			return 2
		case 'u', 'f', 'A':
			return 4
		}
		t := 0
		for _, k := range n.kids {
			t += size(k)
		}
		return t
	}
	p := 0
	var read func(n node) (tplVal, error)
	read = func(n node) (tplVal, error) {
		switch n.c {
		case 'v':
			if len(b)-p < 2 {
				return tplVal{}, errTpl
			}
			v := binary.LittleEndian.Uint16(b[p:])
			p += 2
			return tplVal{num: float64(v)}, nil
		case 'u', 'f':
			if len(b)-p < 4 {
				return tplVal{}, errTpl
			}
			v := math.Float32frombits(binary.LittleEndian.Uint32(b[p:]))
			p += 4
			if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
				return tplVal{num: math.NaN()}, nil // a cut pencil stroke has some; a point that is one is dropped (gnWalk)
			}
			return tplVal{num: float64(v)}, nil
		case 'A':
			if len(b)-p < 4 {
				return tplVal{}, errTpl
			}
			cnt := int(binary.LittleEndian.Uint32(b[p:]))
			p += 4
			if cnt < 0 || cnt > (len(b)-p)/max(1, size(n.kids[0])) {
				return tplVal{}, errTpl // more elements than the bytes left could hold
			}
			out := tplVal{list: make([]tplVal, 0, cnt)}
			for k := 0; k < cnt; k++ {
				v, err := read(n.kids[0])
				if err != nil {
					return tplVal{}, err
				}
				out.list = append(out.list, v)
			}
			return out, nil
		}
		out := tplVal{list: make([]tplVal, 0, len(n.kids))}
		for _, k := range n.kids {
			v, err := read(k)
			if err != nil {
				return tplVal{}, err
			}
			out.list = append(out.list, v)
		}
		return out, nil
	}
	var vals []tplVal
	for _, n := range top {
		v, err := read(n)
		if err != nil {
			return nil, err
		}
		vals = append(vals, v)
	}
	if p != len(b) {
		return nil, errTpl
	}
	return vals, nil
}
