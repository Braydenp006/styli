// Package pdfink finds handwriting in a PDF and turns it into strokes
// (docs/goodnotes-and-editable-pdf-plan.md, Part 2, phase E1). Two kinds are
// read: ink annotations (what Acrobat, Preview, PDF Expert and many tablet
// apps write when you draw on a PDF) and lines drawn into the page itself
// that look drawn by hand. With the strokes comes a cleaned copy of the PDF
// that no longer draws them, so they are not shown twice. The PDF given is
// never changed.
//
// When in doubt a line stays on the page: a missed stroke is still seen,
// while a table rule lifted by mistake would leave the page broken.
package pdfink

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

// unitsPerPoint turns PDF points (1/72 inch) into the ink format's page units (0.01 mm).
const unitsPerPoint = 2540.0 / 72.0

// Stroke is one line of handwriting, in page units from the page's top left.
type Stroke struct {
	X, Y      []int32
	Color     uint32 // 0xAARRGGBB
	Width     uint32 // page units
	Highlight bool   // see-through ink, drawn under what it covers
}

// Page is what was found on one page.
type Page struct {
	// Width and Height are the page's size as it is shown, in page units
	// (its crop box, turned when the page is turned); 0 when unknown.
	Width, Height uint32
	Strokes       []Stroke
	// Kept counts lines that were left on the page: not hand-drawn enough to
	// be sure, or filled and not one band of ink (phase E4).
	Kept int
}

// Result is what Lift found. Pages[i] is page i+1.
type Result struct {
	Pages []Page
	// Clean is the PDF with every lifted line and annotation taken out, or
	// nil when nothing was lifted.
	Clean []byte
}

// Strokes is how many strokes were found on all pages.
func (r *Result) Strokes() int {
	n := 0
	for _, p := range r.Pages {
		n += len(p.Strokes)
	}
	return n
}

// ErrLocked is a PDF that needs a password, or that may not be changed.
var ErrLocked = errors.New("this PDF is locked, so its handwriting can't be made editable")

// ErrTooManyPages is a PDF whose page count no real file has. The count comes
// from the file itself, so a tiny crafted PDF could otherwise claim billions.
var ErrTooManyPages = errors.New("this PDF says it has more pages than any real PDF, so it can't be read")

const (
	maxPages  = 2000
	maxPoints = 200000 // per page: beyond it a page keeps its ink as it is
	maxCount  = 100000 // pages a PDF may claim at all
)

// Lift reads pdf's handwriting. A PDF pdfcpu cannot read is an error; a page
// it cannot read is left as it is.
func Lift(pdf []byte) (*Result, error) { return lift(pdf, true) }

// Count is how many strokes Lift would find, without writing the cleaned
// copy: a quick look before asking the person.
func Count(pdf []byte) (int, error) {
	r, err := lift(pdf, false)
	if err != nil {
		return 0, err
	}
	return r.Strokes(), nil
}

// Scan is Lift without the cleaned copy: what would be lifted, page by page.
func Scan(pdf []byte) (*Result, error) { return lift(pdf, false) }

func lift(pdf []byte, write bool) (res *Result, err error) {
	// pdfcpu panics on some damaged files, and on a phone a panic closes the app.
	defer func() {
		if x := recover(); x != nil {
			res, err = nil, fmt.Errorf("malformed PDF: %v", x)
		}
	}()
	c := context.Background()
	conf := model.NewDefaultConfiguration()
	ctx, err := api.ReadContext(c, bytes.NewReader(pdf), conf)
	if err != nil {
		return nil, err
	}
	if ctx.Encrypt != nil {
		return nil, ErrLocked
	}
	if err := ctx.EnsurePageCount(); err != nil {
		return nil, err
	}
	if ctx.PageCount < 0 || ctx.PageCount > maxCount {
		return nil, ErrTooManyPages
	}
	n := ctx.PageCount
	if n > maxPages {
		n = maxPages
	}
	res = &Result{Pages: make([]Page, ctx.PageCount)}
	changed := false
	for nr := 1; nr <= n; nr++ {
		d, _, inh, err := ctx.PageDict(c, nr, false)
		if err != nil || d == nil || inh == nil {
			continue
		}
		box := inh.CropBox
		if box == nil {
			box = inh.MediaBox
		}
		if box == nil || !(box.Width() > 0 && box.Height() > 0) {
			continue // the page stays without a size, and whoever draws it picks one
		}
		pg := &res.Pages[nr-1]
		turn := ((inh.Rotate % 360) + 360) % 360
		pg.Width, pg.Height = units(box.Width()), units(box.Height())
		if turn == 90 || turn == 270 {
			pg.Width, pg.Height = pg.Height, pg.Width
		}
		toUnits := func(x, y float64) (int32, int32) {
			// From the PDF's space to the page as shown: from its top left, y down, turned clockwise as /Rotate says.
			var dx, dy float64
			switch turn {
			case 90:
				dx, dy = y-box.LL.Y, x-box.LL.X
			case 180:
				dx, dy = box.UR.X-x, y-box.LL.Y
			case 270:
				dx, dy = box.UR.Y-y, box.UR.X-x
			default:
				dx, dy = x-box.LL.X, box.UR.Y-y
			}
			return int32(math.Round(dx * unitsPerPoint)), int32(math.Round(dy * unitsPerPoint))
		}
		if liftAnnots(ctx, d, pg, toUnits) {
			changed = true
		}
		if liftContent(ctx, d, nr, inh.Resources, pg, toUnits) {
			changed = true
		}
	}
	if !changed || !write {
		return res, nil
	}
	var out bytes.Buffer
	if err := api.WriteContext(c, ctx, &out); err != nil {
		return nil, err
	}
	// The cleaned copy must read back with every page, or it is not used.
	check, err := api.ReadContext(c, bytes.NewReader(out.Bytes()), model.NewDefaultConfiguration())
	if err == nil {
		err = check.EnsurePageCount()
	}
	if err != nil || check.PageCount != ctx.PageCount {
		return nil, errors.New("the cleaned PDF did not read back whole")
	}
	res.Clean = out.Bytes()
	return res, nil
}

// liftAnnots takes a page's ink annotations as strokes and out of the page.
func liftAnnots(ctx *model.Context, d types.Dict, pg *Page, toUnits func(x, y float64) (int32, int32)) bool {
	o, ok := d.Find("Annots")
	if !ok {
		return false
	}
	arr, err := ctx.DereferenceArray(o)
	if err != nil || len(arr) == 0 {
		return false
	}
	gone := map[int]bool{} // the annotations taken out, by their place in the list
	refs := map[types.IndirectRef]bool{}
	for i, a := range arr {
		ad, err := ctx.DereferenceDict(a)
		if err != nil || ad == nil || name(ad, "Subtype") != "Ink" {
			continue
		}
		if f := intOf(ctx, ad, "F"); f&(1|2|32) != 0 { // invisible, hidden or no-view: never shown, so not ink the person sees
			continue
		}
		list, err := ctx.DereferenceArray(ad["InkList"])
		if err != nil || len(list) == 0 {
			continue
		}
		color, ok := annotColor(ctx, ad)
		if !ok {
			continue // no colour: drawn invisibly
		}
		alpha := 1.0
		if v, ok := numOf(ctx, ad, "CA"); ok {
			alpha = math.Max(0, math.Min(1, v))
		}
		width := 1.0
		if bs, err := ctx.DereferenceDict(ad["BS"]); err == nil && bs != nil {
			if v, ok := numOf(ctx, bs, "W"); ok {
				width = v
			}
		} else if b, err := ctx.DereferenceArray(ad["Border"]); err == nil && len(b) >= 3 {
			if v, err := ctx.DereferenceNumber(b[2]); err == nil {
				width = v
			}
		}
		var strokes []Stroke
		for _, l := range list {
			pts, err := ctx.DereferenceArray(l)
			if err != nil || len(pts) < 2 {
				continue
			}
			s := Stroke{Color: uint32(math.Round(alpha*255))<<24 | color, Width: units(width), Highlight: alpha < 0.9}
			for k := 0; k+1 < len(pts) && len(s.X) < maxPoints; k += 2 {
				x, e1 := ctx.DereferenceNumber(pts[k])
				y, e2 := ctx.DereferenceNumber(pts[k+1])
				if e1 != nil || e2 != nil || math.IsNaN(x+y) || math.IsInf(x+y, 0) {
					continue
				}
				ux, uy := toUnits(x, y)
				s.X, s.Y = append(s.X, ux), append(s.Y, uy)
			}
			if len(s.X) > 0 {
				strokes = append(strokes, s)
			}
		}
		if len(strokes) == 0 {
			continue
		}
		pg.Strokes = append(pg.Strokes, strokes...)
		gone[i] = true
		if r, ok := a.(types.IndirectRef); ok {
			refs[r] = true
		}
	}
	if len(gone) == 0 {
		return false
	}
	var keep types.Array
	for i, a := range arr {
		if gone[i] {
			continue
		}
		if ad, err := ctx.DereferenceDict(a); err == nil && ad != nil && name(ad, "Subtype") == "Popup" {
			if p, ok := ad["Parent"].(types.IndirectRef); ok && refs[p] {
				continue // the note window of an annotation taken out
			}
		}
		keep = append(keep, a)
	}
	if len(keep) == 0 {
		d.Delete("Annots")
	} else {
		d.Update("Annots", keep)
	}
	return true
}

// liftContent takes the hand-drawn lines out of a page's own drawing.
func liftContent(ctx *model.Context, d types.Dict, nr int, res types.Dict, pg *Page, toUnits func(x, y float64) (int32, int32)) bool {
	// alpha is how solid a named graphics state makes strokes (its CA, key) or fills (ca), 1 when it does not say.
	alpha := func(ext, key string) float64 {
		if ext == "" || res == nil {
			return 1
		}
		gsd, err := ctx.DereferenceDict(res["ExtGState"])
		if err != nil || gsd == nil {
			return 1
		}
		e, err := ctx.DereferenceDict(gsd[ext])
		if err != nil || e == nil {
			return 1
		}
		if v, ok := numOf(ctx, e, key); ok {
			return math.Max(0, math.Min(1, v))
		}
		return 1
	}
	content, err := ctx.PageContent(d, nr)
	if err != nil || len(content) == 0 {
		return false
	}
	var cut [][2]int
	var found []Stroke
	points := 0
	for _, p := range chains(paths(content)) {
		if p.paint != "S" && p.paint != "s" {
			if p.paint != "n" && p.paint != "?" && !p.box && len(p.subs) > 0 && len(p.subs[0]) > 8 {
				strokes, ok := outlined(p, alpha(p.gs.ext, "ca"), toUnits)
				if !ok {
					pg.Kept++
					continue
				}
				for _, s := range strokes {
					points += len(s.X)
				}
				if points > maxPoints {
					pg.Kept++
					break
				}
				found = append(found, strokes...)
				cut = append(cut, p.spans...)
			}
			continue
		}
		if !handDrawn(p) {
			pg.Kept++
			continue
		}
		w := units(p.gs.width * p.gs.ctm.scale())
		var strokes []Stroke
		a := alpha(p.gs.ext, "CA")
		for _, sub := range p.subs {
			s := Stroke{Color: uint32(math.Round(a*255))<<24 | p.gs.color, Width: w, Highlight: a < 0.9}
			for _, q := range sub {
				x, y := toUnits(q.x, q.y)
				if n := len(s.X); n > 0 && s.X[n-1] == x && s.Y[n-1] == y {
					continue
				}
				s.X, s.Y = append(s.X, x), append(s.Y, y)
			}
			if len(s.X) > 0 {
				strokes = append(strokes, s)
				points += len(s.X)
			}
		}
		if points > maxPoints {
			pg.Kept++
			break
		}
		found = append(found, strokes...)
		cut = append(cut, p.spans...)
	}
	if len(cut) == 0 {
		return false
	}
	var b bytes.Buffer
	last := 0
	for _, c := range cut {
		b.Write(content[last:c[0]])
		b.WriteByte(' ')
		last = c[1]
	}
	b.Write(content[last:])
	sd, err := ctx.NewStreamDictForBuf(b.Bytes())
	if err == nil {
		err = sd.Encode()
	}
	var ref *types.IndirectRef
	if err == nil {
		ref, err = ctx.IndRefForNewObject(*sd)
	}
	if err != nil {
		pg.Kept += len(cut) // the page could not be rewritten: its lines stay
		return false
	}
	d.Update("Contents", *ref)
	pg.Strokes = append(pg.Strokes, found...)
	return true
}

// outlined reads a filled path as handwriting written as the shape of its ink
// (see outline.go): every subpath must be one band, or none is taken.
// shortcut: a font's letters turned into outlines, when one is a long even
// band (an S, a C), could pass; upgrade if a real PDF's printed text gets lifted.
func outlined(p path, a float64, toUnits func(x, y float64) (int32, int32)) ([]Stroke, bool) {
	if (p.paint != "f" && p.paint != "F" && p.paint != "f*") || !p.gs.fplain || p.box {
		return nil, false
	}
	var out []Stroke
	for i, sub := range p.subs {
		if len(sub) < 2 {
			continue // a lone move after closing the outline (cairo writes one)
		}
		if i >= len(p.pieces) || p.pieces[i] < outlineMinPieces {
			return nil, false
		}
		mid, w, ok := centerline(sub)
		if !ok {
			return nil, false
		}
		s := Stroke{Color: uint32(math.Round(a*255))<<24 | p.gs.fill, Width: units(w), Highlight: a < 0.9}
		for _, q := range mid {
			x, y := toUnits(q.x, q.y)
			if n := len(s.X); n > 0 && s.X[n-1] == x && s.Y[n-1] == y {
				continue
			}
			s.X, s.Y = append(s.X, x), append(s.Y, y)
		}
		out = append(out, s)
	}
	return out, len(out) > 0
}

// chains joins runs of one-piece lines into one: apps that draw through
// cairo (Xournal++ among them) write a pressure pen's stroke as one short line
// per piece, each with its own width, each starting where the last ended.
// The joined line keeps the spans of all its pieces (they are cut one by one,
// so the width settings between them stay) and their average width.
func chains(ps []path) []path {
	var out []path
	for _, p := range ps {
		p.spans = [][2]int{{p.start, p.end}}
		if n := len(out); n > 0 && joins(out[n-1], p) {
			last := &out[n-1]
			pieces := float64(len(last.spans))
			if math.Abs(p.gs.width-last.gs.width) > 1e-6 {
				last.varied = true
			}
			last.gs.width = (last.gs.width*pieces + p.gs.width) / (pieces + 1)
			last.subs[0] = append(last.subs[0], p.subs[0][1:]...)
			last.curves += p.curves
			last.spans = append(last.spans, p.spans...)
			last.end = p.end
			continue
		}
		if len(p.subs) == 1 { // a copy, as a chain may grow it
			p.subs = [][]pt{append([]pt(nil), p.subs[0]...)}
		}
		out = append(out, p)
	}
	return out
}

func joins(a, b path) bool {
	if a.paint != "S" || b.paint != "S" || a.box || b.box || len(a.subs) != 1 || len(b.subs) != 1 || len(b.subs[0]) < 2 {
		return false
	}
	if a.gs.color != b.gs.color || a.gs.plain != b.gs.plain || a.gs.dashed != b.gs.dashed || a.gs.ctm != b.gs.ctm {
		return false
	}
	e, s := a.subs[0][len(a.subs[0])-1], b.subs[0][0]
	return math.Abs(e.x-s.x) < 0.01 && math.Abs(e.y-s.y) < 0.01
}

// handDrawn says whether a stroked path looks drawn by hand: a plain colour,
// not dashed, not a box, thin enough for a pen or a highlighter, and made of
// curves or of enough short pieces that it is no ruled line or frame.
func handDrawn(p path) bool {
	if p.box || !p.gs.plain || p.gs.dashed || len(p.subs) == 0 {
		return false
	}
	w := p.gs.width * p.gs.ctm.scale()
	if w <= 0.05 || w > 30 {
		return false // a hairline is the printer's; wider than 30 pt is no pen
	}
	pieces, bent := 0, false
	for _, s := range p.subs {
		if len(s) < 2 {
			continue
		}
		pieces += len(s) - 1
		if !straight(s) {
			bent = true
		}
	}
	if !bent {
		return false // straight lines and frames are the page's
	}
	return p.curves > 0 || pieces >= 6 || p.varied && pieces >= 3
}

// straight says whether a line keeps to one direction or to right angles
// only, as rules, arrows and frames do.
func straight(s []pt) bool {
	length := 0.0
	axis := true
	for i := 1; i < len(s); i++ {
		dx, dy := s[i].x-s[i-1].x, s[i].y-s[i-1].y
		length += math.Hypot(dx, dy)
		if math.Abs(dx) > 0.01 && math.Abs(dy) > 0.01 {
			axis = false
		}
	}
	chord := math.Hypot(s[len(s)-1].x-s[0].x, s[len(s)-1].y-s[0].y)
	return axis || length <= chord*1.02
}

func units(pts float64) uint32 {
	u := math.Round(pts * unitsPerPoint)
	if u < 1 || math.IsNaN(u) {
		return 1
	}
	if u > 1e6 {
		return 1e6
	}
	return uint32(u)
}

func name(d types.Dict, key string) string {
	if n, ok := d[key].(types.Name); ok {
		return n.Value()
	}
	return ""
}

func numOf(ctx *model.Context, d types.Dict, key string) (float64, bool) {
	o, ok := d[key]
	if !ok {
		return 0, false
	}
	v, err := ctx.DereferenceNumber(o)
	return v, err == nil && !math.IsNaN(v)
}

func intOf(ctx *model.Context, d types.Dict, key string) int {
	v, _ := numOf(ctx, d, key)
	return int(v)
}

// annotColor is an annotation's colour (C), black when it has none, and not
// ok when it is drawn without one (an empty C).
func annotColor(ctx *model.Context, d types.Dict) (uint32, bool) {
	o, ok := d["C"]
	if !ok {
		return 0, true
	}
	a, err := ctx.DereferenceArray(o)
	if err != nil {
		return 0, true
	}
	if len(a) == 0 {
		return 0, false
	}
	toks := make([]token, 0, len(a))
	for _, x := range a {
		v, err := ctx.DereferenceNumber(x)
		if err != nil {
			return 0, true
		}
		toks = append(toks, token{num: v, isNum: true})
	}
	c, ok := colorOf(toks)
	if !ok {
		return 0, true
	}
	return c, true
}
