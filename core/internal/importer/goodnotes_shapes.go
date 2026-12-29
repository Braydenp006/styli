package importer

import (
	"math"

	"google.golang.org/protobuf/encoding/protowire"

	"styli/core/internal/ink/inkpb"
)

// GoodNotes shapes, connectors and pictures, as the public sample notebooks
// hold them (Kaih1825/parser-for-goodnotes, MIT, describes the same fields).
// As with strokes, a record with a field not seen in the samples is left out
// and counted, never guessed at.
//
//   - A shape is a stroke (kind 7) whose point container is empty; field 9
//     holds its outline: 1 a line through points (repeated {1: point}),
//     2 a curve ({1: start, 2: control, 3: end}, plus 4 for a second
//     control), 3 a rectangle ({1: centre, 2: size}), 4 an ellipse
//     ({1: centre, 2: radii, 3: turn in radians}); 15 is its line width.
//   - A connector is kind 22 of type 31: from field 21 ({1: {1: start},
//     3: {1: end}}, 5 its middle) or 20 ({1: {1: start}, 2: each bend,
//     3: {1: end}}); 30 and 31 the arrowheads at the start and the end;
//     32 the style ({1: width, 2: {2: dashes}, 3: {1: colour}}).
//   - A picture is kind 1: 2 the whole picture's box ({1: corner, 2: size}),
//     3 the part shown ({1: centre, 2: size}), 4 its attachment.

// gnPoint reads {1: x, 2: y}; Protocol Buffers leaves out a zero, so a
// missing one is 0.
func gnPoint(fs []pbField) (x, y float64, ok bool) {
	if fs == nil {
		return 0, 0, false
	}
	for _, f := range fs {
		if (f.num != 1 && f.num != 2) || f.typ != protowire.Fixed32Type {
			return 0, 0, false
		}
	}
	x, _ = pbFloat(fs, 1)
	y, _ = pbFloat(fs, 2)
	if !gnFinite(x) || !gnFinite(y) {
		return 0, 0, false
	}
	return x, y, true
}

func gnFinite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) && math.Abs(v) < 1e6 }

// gnOnly says whether fs holds no field but those in nums.
func gnOnly(fs []pbField, nums ...protowire.Number) bool {
	for _, f := range fs {
		known := false
		for _, n := range nums {
			known = known || f.num == n
		}
		if !known {
			return false
		}
	}
	return true
}

// gnShape adds the shape whose outline is f9 to pg, moved by (dx, dy).
func gnShape(f9 []pbField, color uint32, dx, dy float64, pg *Page) bool {
	if !gnOnly(f9, 1, 2, 3, 4, 5, 15) {
		return false
	}
	w, ok := pbFloat(f9, 15)
	if !ok || !gnFinite(w) || w <= 0 {
		return false
	}
	half := w * 11 / 24 // as for a pen of one width (gnStrokePaths)
	lineWidth := clampU32(math.Max(1, 2*half*gnScale))
	line := func(xs, ys []float64) bool {
		if len(xs) < 2 {
			return false
		}
		p := gnPath{}
		for i := range xs {
			p.x, p.y, p.r = append(p.x, xs[i]+dx), append(p.y, ys[i]+dy), append(p.r, half)
		}
		pg.Strokes = append(pg.Strokes, p.stroke(color))
		return true
	}
	switch {
	case pbGet(f9, 1) != nil: // a line through points
		var xs, ys []float64
		for _, f := range pbMsg(f9, 1) {
			if f.num != 1 || f.typ != protowire.BytesType {
				return false
			}
			fs, err := pbFields(f.b)
			if err != nil {
				return false
			}
			x, y, ok := gnPoint(fs)
			if !ok {
				return false
			}
			xs, ys = append(xs, x), append(ys, y)
		}
		n := len(xs)
		if n < 2 {
			return false
		}
		if n >= 4 && math.Hypot(xs[0]-xs[n-1], ys[0]-ys[n-1]) < 0.5 { // closed: a polygon
			return gnPolygon(xs[:n-1], ys[:n-1], dx, dy, color, lineWidth, pg)
		}
		// Styli draws a pen line smoothly through its points; points close together keep straight lines straight.
		var lx, ly []float64
		for i := 0; i+1 < n; i++ {
			steps := max(1, int(math.Hypot(xs[i+1]-xs[i], ys[i+1]-ys[i])/4))
			if len(lx)+steps > 100000 {
				return false // far longer than any line a person drew: a damaged or crafted file
			}
			for k := 0; k < steps; k++ {
				t := float64(k) / float64(steps)
				lx, ly = append(lx, xs[i]+t*(xs[i+1]-xs[i])), append(ly, ys[i]+t*(ys[i+1]-ys[i]))
			}
		}
		return line(append(lx, xs[n-1]), append(ly, ys[n-1]))
	case pbGet(f9, 2) != nil: // one curve
		c := pbMsg(f9, 2)
		if !gnOnly(c, 1, 2, 3, 4) {
			return false
		}
		var pts [][2]float64
		for _, n := range []protowire.Number{1, 2, 3, 4} {
			if pbGet(c, n) == nil {
				continue
			}
			x, y, ok := gnPoint(pbMsg(c, n))
			if !ok {
				return false
			}
			pts = append(pts, [2]float64{x, y})
		}
		if len(pts) < 3 {
			return false
		}
		var xs, ys []float64
		for i := 0; i <= 30; i++ { // a quadratic curve, or a cubic with a second control
			t := float64(i) / 30
			u := 1 - t
			var x, y float64
			if len(pts) == 3 {
				x = u*u*pts[0][0] + 2*u*t*pts[1][0] + t*t*pts[2][0]
				y = u*u*pts[0][1] + 2*u*t*pts[1][1] + t*t*pts[2][1]
			} else {
				x = u*u*u*pts[0][0] + 3*u*u*t*pts[1][0] + 3*u*t*t*pts[2][0] + t*t*t*pts[3][0]
				y = u*u*u*pts[0][1] + 3*u*u*t*pts[1][1] + 3*u*t*t*pts[2][1] + t*t*t*pts[3][1]
			}
			xs, ys = append(xs, x), append(ys, y)
		}
		return line(xs, ys)
	case pbGet(f9, 3) != nil, pbGet(f9, 4) != nil: // a rectangle, or an ellipse
		kind, m, turn := inkpb.ShapeKind_SHAPE_RECT, pbMsg(f9, 3), 0.0
		if m == nil {
			kind, m = inkpb.ShapeKind_SHAPE_ELLIPSE, pbMsg(f9, 4)
			if !gnOnly(m, 1, 2, 3) {
				return false
			}
			if pbGet(m, 3) != nil {
				var ok bool
				if turn, ok = pbFloat(m, 3); !ok || !gnFinite(turn) {
					return false
				}
			}
		} else if !gnOnly(m, 1, 2) {
			return false
		}
		cx, cy, ok1 := gnPoint(pbMsg(m, 1))
		sw, sh, ok2 := gnPoint(pbMsg(m, 2)) // a rectangle's size, an ellipse's radii
		if !ok1 || !ok2 || sw <= 0 || sh <= 0 {
			return false
		}
		if kind == inkpb.ShapeKind_SHAPE_RECT {
			sw, sh = sw/2, sh/2
		}
		// Styli turns a shape about its box's top left, GoodNotes about its centre:
		// the corner is where the centre lands after the turn, less the turned half-size.
		sin, cos := math.Sincos(turn)
		x := cx + dx - (sw*cos - sh*sin)
		y := cy + dy - (sw*sin + sh*cos)
		pg.Shapes = append(pg.Shapes, &inkpb.ShapeSet{
			Kind: kind, X: clampI32(x * gnScale), Y: clampI32(y * gnScale),
			Width: clampU32(2 * sw * gnScale), Height: clampU32(2 * sh * gnScale),
			Angle: int32(math.Round(turn * 180 / math.Pi * 100)),
			Color: color | 0xFF<<24, LineWidth: lineWidth,
		})
		return true
	}
	return false
}

// gnPolygon adds a closed outline through the corners (xs, ys), in canvas
// units, as a Styli polygon: its box, and each corner as a part of 10000 of it.
func gnPolygon(xs, ys []float64, dx, dy float64, color, lineWidth uint32, pg *Page) bool {
	x0, y0, x1, y1 := xs[0], ys[0], xs[0], ys[0]
	area := 0.0
	for i := range xs {
		x0, y0, x1, y1 = math.Min(x0, xs[i]), math.Min(y0, ys[i]), math.Max(x1, xs[i]), math.Max(y1, ys[i])
		j := (i + 1) % len(xs)
		area += xs[i]*ys[j] - xs[j]*ys[i]
	}
	if x1-x0 <= 0 || y1-y0 <= 0 {
		return false
	}
	var v []uint32
	for k := range xs {
		i := k
		if area < 0 { // the corners go clockwise on the page (y downward)
			i = len(xs) - 1 - k
		}
		v = append(v, uint32(math.Round((xs[i]-x0)/(x1-x0)*10000)), uint32(math.Round((ys[i]-y0)/(y1-y0)*10000)))
	}
	pg.Shapes = append(pg.Shapes, &inkpb.ShapeSet{
		Kind: inkpb.ShapeKind_SHAPE_POLYGON, X: clampI32((x0 + dx) * gnScale), Y: clampI32((y0 + dy) * gnScale),
		Width: clampU32((x1 - x0) * gnScale), Height: clampU32((y1 - y0) * gnScale),
		Color: color | 0xFF<<24, LineWidth: lineWidth, Vertices: v,
	})
	return true
}

// gnConnector adds a connector (kind 22, type 31) to pg.
func gnConnector(body []pbField, pg *Page) bool {
	if pbUint(body, 2) != 31 || !gnOnly(body, 1, 2, 3, 6, 7, 15, 20, 21, 30, 31, 32) {
		return false
	}
	dx, dy, ok := gnMove(pbMsg(body, 6))
	if !ok {
		return false
	}
	end := func(fs []pbField) (float64, float64, bool) { // {1: point}
		if !gnOnly(fs, 1) {
			return 0, 0, false
		}
		return gnPoint(pbMsg(fs, 1))
	}
	var pts [][2]float64
	add := func(x, y float64, ok bool) bool {
		pts = append(pts, [2]float64{x, y})
		return ok
	}
	if m := pbMsg(body, 21); m != nil { // straight: start, end and its middle
		if !gnOnly(m, 1, 3, 5) || !add(end(pbMsg(m, 1))) || !add(end(pbMsg(m, 3))) {
			return false
		}
	} else if m := pbMsg(body, 20); m != nil { // through bends
		if !gnOnly(m, 1, 2, 3) || !add(end(pbMsg(m, 1))) {
			return false
		}
		for _, f := range m {
			if f.num != 2 {
				continue
			}
			fs, err := pbFields(f.b)
			if err != nil || f.typ != protowire.BytesType || !add(gnPoint(fs)) {
				return false
			}
		}
		if !add(end(pbMsg(m, 3))) {
			return false
		}
	} else {
		return false
	}
	style := pbMsg(body, 32)
	if !gnOnly(style, 1, 2, 3) {
		return false
	}
	w, ok := pbFloat(style, 1)
	if !ok || !gnFinite(w) || w <= 0 {
		w = 1
	}
	at := func(p [2]float64) *inkpb.ConnectorEnd {
		return &inkpb.ConnectorEnd{X: clampI32((p[0] + dx) * gnScale), Y: clampI32((p[1] + dy) * gnScale)}
	}
	c := &inkpb.ConnectorSet{
		From: at(pts[0]), To: at(pts[len(pts)-1]),
		FromHead: gnArrow(pbUint(body, 30)), ToHead: gnArrow(pbUint(body, 31)),
		Color:     gnColor(pbMsg(pbMsg(style, 3), 1)) | 0xFF<<24,
		LineWidth: clampU32(math.Max(1, w*gnScale)),
	}
	if pbGet(pbMsg(style, 2), 2) != nil { // a dash pattern
		c.LineStyle = inkpb.LineStyle_LINE_DASHED
	}
	if len(pts) > 2 { // GoodNotes draws a connector through bends as a smooth curve
		c.Route = inkpb.ConnectorRoute_ROUTE_CURVE
	}
	for _, p := range pts[1 : len(pts)-1] {
		c.Via = append(c.Via, clampI32((p[0]+dx)*gnScale), clampI32((p[1]+dy)*gnScale))
	}
	pg.Connectors = append(pg.Connectors, c)
	return true
}

// gnArrow maps GoodNotes' arrowheads: 1 open, 2 a solid triangle, 3 a dot.
func gnArrow(v uint64) inkpb.Arrowhead {
	switch v {
	case 1:
		return inkpb.Arrowhead_ARROW_OPEN
	case 2:
		return inkpb.Arrowhead_ARROW_FILLED
	case 3:
		return inkpb.Arrowhead_ARROW_DOT
	}
	return inkpb.Arrowhead_ARROW_NONE
}

// gnPicture adds a picture (kind 1) to pg.
// shortcut: a cropped picture is left out (counted as a picture); upgrade when ImageSet can show part of a picture.
func gnPicture(body []pbField, pg *Page, attachment func(id string) []byte) bool {
	if !gnOnly(body, 1, 2, 3, 4, 5, 6, 15, 18) {
		return false
	}
	dx, dy, ok := gnMove(pbMsg(body, 6))
	if !ok {
		return false
	}
	whole, shown := pbMsg(body, 2), pbMsg(body, 3)
	if !gnOnly(whole, 1, 2) || !gnOnly(shown, 1, 2) {
		return false
	}
	ww, wh, ok1 := gnPoint(pbMsg(whole, 2))
	cx, cy, ok2 := gnPoint(pbMsg(shown, 1))
	sw, sh, ok3 := gnPoint(pbMsg(shown, 2))
	if !ok1 || !ok2 || !ok3 || sw <= 0 || sh <= 0 || math.Abs(ww-sw) > 0.5 || math.Abs(wh-sh) > 0.5 {
		return false
	}
	data := attachment(pbStr(body, 4))
	ext, pw, ph, ok := imageInfo(data)
	if !ok {
		return false
	}
	pg.Images = append(pg.Images, Image{
		X: clampI32((cx - sw/2 + dx) * gnScale), Y: clampI32((cy - sh/2 + dy) * gnScale),
		Width: clampU32(sw * gnScale), Height: clampU32(sh * gnScale),
		Data: data, Ext: ext, SrcW: uint32(pw), SrcH: uint32(ph),
	})
	return true
}
