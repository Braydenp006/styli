package inkdraw

import (
	"bytes"
	"errors"
	"math"
	"time"

	"styli/core/internal/ink"
	"styli/core/internal/ink/inkpb"
)

// Options say how a page is drawn.
type Options struct {
	// Dark draws the page as the app does in dark mode: the dark sheet, and grey ink with its lightness turned over.
	Dark bool
	// Picture gives the file a picture on the page points to, as the notebook holds it (ok is false if it is not there).
	Picture func(file string, sha []byte) (Image, bool)
	// PDFBehind says that the original PDF page of an imported PDF's page will be put under this picture (the browser draws it,
	// or Underlay does): the paper is left clear, and nothing says the page is missing.
	PDFBehind bool
	// Deadline stops drawing a page that takes too long (a page from a bad or broken device can hold huge tables or
	// charts): what is not drawn by then is left off. Zero means DrawTime from when drawing starts.
	Deadline time.Time
}

// DrawTime is how long one page may take to draw when Options.Deadline is not set.
const DrawTime = 5 * time.Second

// ErrTooSlow says a page took longer than its deadline to draw.
var ErrTooSlow = errors.New("this page takes too long to draw")

const (
	a4W, a4H     = 21000.0, 29700.0
	darkPage     = 0xFF1C1C1E
	shapePad     = 200.0
	missingPaper = 0xFFE8E8E8
)

// Frame is the part of the page that is drawn: the sheet, or for a canvas with no edges the sheet's rectangle and
// everything drawn beyond it, with a little room round.
func Frame(pg *ink.Page) (x, y, w, h float64) {
	set := pageSet(pg)
	x, y, w, h = 0, 0, float64(set.Width), float64(set.Height)
	if set.Infinite {
		if b, ok := pg.Bounds(); ok {
			const room = 500.0
			l, t, r, bt := math.Min(0, b[0]-room), math.Min(0, b[1]-room), math.Max(w, b[2]+room), math.Max(h, b[3]+room)
			x, y, w, h = l, t, r-l, bt-t
		}
	}
	return
}

func pageSet(pg *ink.Page) *inkpb.PageSet {
	if pg.Set != nil && pg.Set.Width > 0 && pg.Set.Height > 0 {
		return pg.Set
	}
	return &inkpb.PageSet{Width: a4W, Height: a4H, Template: inkpb.Template_TEMPLATE_LINED}
}

// PaperFor is the colour the picture of the page starts with: none where a PDF page goes under it, else the sheet.
func PaperFor(pg *ink.Page, o Options) Color {
	if o.PDFBehind && pageSet(pg).PdfPage > 0 {
		return Color{}
	}
	c, _ := Paper(pg, o.Dark)
	return c
}

// Paper is the colour of the page's sheet, and whether ink on it is drawn for a dark sheet.
func Paper(pg *ink.Page, dark bool) (Color, bool) {
	set := pageSet(pg)
	fill := ARGB(0xFFFFFFFF)
	switch {
	case set.Color != 0:
		fill = ARGB(set.Color | 0xFF000000)
	case dark:
		fill = ARGB(darkPage)
	}
	// A PDF page is a white picture whatever the paper says, so its ink is for a light sheet.
	lum := 0.299*float64(fill.R) + 0.587*float64(fill.G) + 0.114*float64(fill.B)
	return fill, set.PdfPage == 0 && lum < 128
}

// tone is TextRender.tone: on a dark sheet a grey is drawn as its lightness opposite, anything else as it is.
func tone(c uint32, dark bool) Color {
	if dark {
		r, g, b := int(c>>16&0xFF), int(c>>8&0xFF), int(c&0xFF)
		if max(r, g, b)-min(r, g, b) <= 10 {
			return Color{uint8(255 - r), uint8(255 - g), uint8(255 - b), uint8(c >> 24)}
		}
	}
	return ARGB(c)
}

// ink is a colour where zero alpha means the page's ordinary ink, black.
func inkColor(c uint32, dark bool) Color {
	if c>>24 == 0 {
		c = 0xFF000000
	}
	return tone(c, dark)
}

// DrawPage draws the page's paper (the sheet itself is the canvas's own) and everything on it, in the order the app does.
// It says false if the deadline came first and some of the page was left off.
func DrawPage(c Canvas, pg *ink.Page, o Options) (whole bool) {
	deadline := o.Deadline
	if deadline.IsZero() {
		deadline = time.Now().Add(DrawTime)
	}
	whole = true
	set := pageSet(pg)
	x, y, w, h := Frame(pg)
	_, dark := Paper(pg, o.Dark)
	c.Save()
	if !set.Infinite {
		c.Clip(0, 0, w, h)
	}
	if set.PdfPage > 0 && !o.PDFBehind {
		behindPDF(c, set.PdfPage, set.PdfSource, dark)
	}
	drawPaper(c, set.Template, float64(set.Width), float64(set.Height), set.Infinite, x, y, x+w, y+h, dark)
	for _, hl := range pg.Highlights {
		m := hl.Msg.(*inkpb.TextHighlightSet)
		var p Path
		for i := 0; i+3 < len(m.Rects); i += 4 {
			p.Rect(float64(m.Rects[i]), float64(m.Rects[i+1]), float64(m.Rects[i+2]-m.Rects[i]), float64(m.Rects[i+3]-m.Rects[i+1]))
		}
		c.Path(p, Style{Fill: ARGB(m.Color), Blend: "darken"})
	}
	for _, ob := range pg.Layers {
		if time.Now().After(deadline) {
			whole = false
			break
		}
		drawObject(c, pg, ob, o, dark)
	}
	c.Restore()
	return whole
}

func at(c Canvas, x, y, deg float64) {
	c.Transform(Translate(x, y))
	if deg != 0 {
		c.Transform(Rotate(deg))
	}
}

func drawObject(c Canvas, pg *ink.Page, ob ink.Object, o Options, dark bool) {
	c.Save()
	defer c.Restore()
	switch m := ob.Msg.(type) {
	case *inkpb.StrokeAdded:
		stroke(c, m, ob.Moves, dark)
	case *inkpb.TextBoxSet:
		at(c, float64(m.X), float64(m.Y), float64(m.Angle)/100)
		size, width := float64(m.FontSize), float64(m.Width)
		lines := Wrap(m.Text, width, size, false)
		if m.Highlight>>24 != 0 {
			var p Path
			p.Rect(0, 0, width, Height(len(lines), size))
			c.Path(p, Style{Fill: ARGB(m.Highlight)})
		}
		Block(c, lines, width, size, inkColor(m.Color, dark), false, 0)
	case *inkpb.TableSet:
		table(c, m, dark)
	case *inkpb.ShapeSet:
		shapeOf(c, m, dark)
	case *inkpb.ConnectorSet:
		connector(c, pg, m, dark)
	case *inkpb.FillSet:
		var p Path
		for _, r := range m.Rings {
			x, y := float64(r.X0), float64(r.Y0)
			p.Move(x, y)
			for i := range min(len(r.Dx), len(r.Dy)) {
				x, y = x+float64(r.Dx[i]), y+float64(r.Dy[i])
				p.Line(x, y)
			}
			p.Close()
		}
		c.Path(p, Style{Fill: ARGB(m.Color), EvenOdd: true})
	case *inkpb.ImageSet:
		picture(c, m, o)
	case *inkpb.ChartSet:
		at(c, float64(m.X), float64(m.Y), float64(m.Angle)/100)
		drawChart(c, m)
	}
}

// moved is a stroke's points after the moves made since it was drawn.
func moved(m *inkpb.StrokeAdded, moves []*inkpb.Transformed) []pt {
	x, y := float64(m.X0), float64(m.Y0)
	pts := make([]pt, 0, len(m.Dx)+1)
	pts = append(pts, pt{x, y})
	for i := range min(len(m.Dx), len(m.Dy)) {
		x, y = x+float64(m.Dx[i]), y+float64(m.Dy[i])
		pts = append(pts, pt{x, y})
	}
	for _, t := range moves {
		for i, q := range pts {
			pts[i] = pt{t.A*q[0] + t.C*q[1] + t.E, t.B*q[0] + t.D*q[1] + t.F}
		}
	}
	return pts
}

// penScale is how wide a pen line is drawn against its stored width. The tablet's pen is thinner than that where the pen
// is lightly pressed, and about that where it is pressed hard.
const penScale = 0.85

func stroke(c Canvas, m *inkpb.StrokeAdded, moves []*inkpb.Transformed, dark bool) {
	pts := moved(m, moves)
	col := tone(m.Color, dark)
	w := float64(m.Width)
	var p Path
	switch m.Tool {
	case inkpb.Tool_TOOL_DOTTED:
		dot, space := w*1.5, w*3.5
		if len(pts) == 1 {
			p.Ellipse(pts[0][0]-dot/2, pts[0][1]-dot/2, dot, dot)
			c.Path(p, Style{Fill: col})
			return
		}
		p.Move(pts[0][0], pts[0][1])
		for _, q := range pts[1:] {
			p.Line(q[0], q[1])
		}
		c.Path(p, Style{Stroke: col, Width: dot, Dash: []float64{0.01, space}, Round: true})
		return
	case inkpb.Tool_TOOL_HIGHLIGHTER:
		w *= 1
	default:
		if len(m.Pressure) > 0 { // the pen was pressed, so the line is as wide as the pressure says
			press := make([]float64, len(pts))
			for i := range press {
				press[i] = 1 // a point the device did not give a pressure for
				if i < len(m.Pressure) {
					press[i] = float64(m.Pressure[i]) / 255
				}
			}
			c.Path(ribbonOutlines(pts, press, w), Style{Fill: col})
			return
		}
		w *= penScale
	}
	if len(pts) == 1 { // a tap makes a dot
		pts = append(pts, pt{pts[0][0] + 0.01, pts[0][1]})
	}
	// The line goes through the middle of each segment, with the points as the bends, so a hand-drawn curve is smooth.
	p.Move(pts[0][0], pts[0][1])
	for i := 1; i < len(pts)-1; i++ {
		p.Quad(pts[i][0], pts[i][1], (pts[i][0]+pts[i+1][0])/2, (pts[i][1]+pts[i+1][1])/2)
	}
	p.Line(pts[len(pts)-1][0], pts[len(pts)-1][1])
	round := m.Tool != inkpb.Tool_TOOL_HIGHLIGHTER
	c.Path(p, Style{Stroke: col, Width: w, Round: round})
}

// maxTableSide caps the rows and columns of a table that are drawn. The sizes come from the page, which may come from
// another device: a few bytes can ask for 300000 by 300000 cells.
const maxTableSide = 1000

func table(c Canvas, m *inkpb.TableSet, dark bool) {
	x, y := float64(m.X), float64(m.Y)
	cols, rows := min(len(m.ColWidths), maxTableSide), min(len(m.RowHeights), maxTableSide)
	// Where each line is, worked out once rather than summed again for every cell.
	xs, ys := make([]float64, cols+1), make([]float64, rows+1)
	xs[0], ys[0] = x, y
	for i := range cols {
		xs[i+1] = xs[i] + float64(m.ColWidths[i])
	}
	for i := range rows {
		ys[i+1] = ys[i] + float64(m.RowHeights[i])
	}
	lineX := func(i int) float64 { return xs[i] }
	lineY := func(i int) float64 { return ys[i] }
	tw, th := lineX(cols)-x, lineY(rows)-y
	if m.Fill>>24 != 0 {
		var p Path
		p.Rect(x, y, tw, th)
		c.Path(p, Style{Fill: ARGB(m.Fill)})
	}
	if cols > 0 {
		// Only the cells the page gives a fill, not every cell of the grid.
		for i, f := range m.CellFills {
			r, k := i/len(m.ColWidths), i%len(m.ColWidths)
			if r >= rows {
				break
			}
			if k < cols && f>>24 != 0 {
				var p Path
				p.Rect(lineX(k), lineY(r), lineX(k+1)-lineX(k), lineY(r+1)-lineY(r))
				c.Path(p, Style{Fill: ARGB(f)})
			}
		}
	}
	line := inkColor(m.Color, dark)
	var p Path
	p.Rect(x, y, tw, th)
	for k := 1; k < cols; k++ {
		p.Move(lineX(k), y)
		p.Line(lineX(k), y+th)
	}
	for r := 1; r < rows; r++ {
		p.Move(x, lineY(r))
		p.Line(x+tw, lineY(r))
	}
	c.Path(p, Style{Stroke: line, Width: math.Max(float64(m.LineWidth), hair)})

	hasText := false
	for _, t := range m.CellText {
		hasText = hasText || t != ""
	}
	if !hasText && !m.HeaderRow {
		return
	}
	txt := m.TextColor
	if txt>>24 == 0 {
		txt = m.Color
	}
	ink := inkColor(txt, dark)
	if m.HeaderRow && rows > 0 {
		var hp Path
		hp.Rect(x, y, tw, lineY(1)-y)
		c.Path(hp, Style{Fill: Color{ink.R, ink.G, ink.B, 0x1F}})
	}
	for i, text := range m.CellText {
		if cols == 0 {
			break
		}
		r, k := i/len(m.ColWidths), i%len(m.ColWidths)
		if r >= rows {
			break
		}
		if k >= cols || text == "" {
			continue
		}
		cw, ch := float64(m.ColWidths[k]), float64(m.RowHeights[r])
		pad := math.Min(cw, ch) * 0.08
		size := float64(m.FontSize)
		if size <= 0 {
			size = math.Min(ch*0.5, 900)
		}
		bold := m.HeaderRow && r == 0
		s, lines := size, []string(nil)
		for {
			lines = Wrap(text, cw-2*pad, s, bold)
			if Height(len(lines), s) <= ch-2*pad || s <= size*0.1 {
				break
			}
			s *= 0.9
		}
		align := 0
		if k < len(m.ColAlign) {
			align = int(m.ColAlign[k])
		}
		c.Save()
		c.Clip(lineX(k), lineY(r), cw, ch)
		c.Transform(Translate(lineX(k)+pad, lineY(r)+pad+math.Max(0, ch-2*pad-Height(len(lines), s))/2))
		Block(c, lines, cw-2*pad, s, ink, bold, align)
		c.Restore()
	}
}

func shapeOfSet(m *inkpb.ShapeSet) *shape {
	s := &shape{kind: int32(m.Kind), x: float64(m.X), y: float64(m.Y), w: float64(m.Width), h: float64(m.Height), angle: float64(m.Angle) / 100 * math.Pi / 180}
	for i := 0; i+1 < len(m.Vertices); i += 2 {
		s.corners = append(s.corners, pt{float64(m.Vertices[i]) / 10000, float64(m.Vertices[i+1]) / 10000})
	}
	return s
}

func shapeOf(c Canvas, m *inkpb.ShapeSet, dark bool) {
	at(c, float64(m.X), float64(m.Y), float64(m.Angle)/100)
	w, h := float64(m.Width), float64(m.Height)
	var p Path
	switch m.Kind {
	case inkpb.ShapeKind_SHAPE_RECT:
		p.RoundRect(0, 0, w, h, float64(m.Corner))
	case inkpb.ShapeKind_SHAPE_ELLIPSE:
		p.Ellipse(0, 0, w, h)
	default:
		for i := 0; i+1 < len(m.Vertices); i += 2 {
			x, y := float64(m.Vertices[i])/10000*w, float64(m.Vertices[i+1])/10000*h
			if i == 0 {
				p.Move(x, y)
			} else {
				p.Line(x, y)
			}
		}
		p.Close()
	}
	lw := math.Max(float64(m.LineWidth), hair)
	st := Style{Stroke: inkColor(m.Color, dark), Width: lw}
	if m.Fill>>24 != 0 {
		st.Fill = ARGB(m.Fill)
	}
	if m.LineStyle == inkpb.LineStyle_LINE_DASHED {
		st.Dash = []float64{lw * 4, lw * 3}
	}
	c.Path(p, st)
	if len(bytes.TrimSpace([]byte(m.Text))) > 0 {
		size, width := float64(m.FontSize), math.Max(1, w-2*shapePad)
		lines := Wrap(m.Text, width, size, false)
		c.Transform(Translate(shapePad, (h-Height(len(lines), size))/2))
		Block(c, lines, width, size, inkColor(m.TextColor, dark), false, 1)
	}
}

func connector(c Canvas, pg *ink.Page, m *inkpb.ConnectorSet, dark bool) {
	mk := func(e *inkpb.ConnectorEnd) end {
		out := end{anchor: e.GetAnchor(), x: float64(e.GetX()), y: float64(e.GetY()), fx: float64(e.GetFx()) / 10000, fy: float64(e.GetFy()) / 10000}
		if id := e.GetShape(); len(id) > 0 {
			if o, ok := pg.Get(string(id)); ok && o.Kind == "shape" {
				out.s = shapeOfSet(o.Msg.(*inkpb.ShapeSet))
			}
		}
		return out
	}
	a, b, da, db := ends(mk(m.From), mk(m.To))
	var via []pt
	for i := 0; i+1 < len(m.Via); i += 2 {
		via = append(via, pt{float64(m.Via[i]), float64(m.Via[i+1])})
	}
	path := route(int32(m.Route), a, da, b, db, float64(m.Bend), via)
	if len(path) < 2 {
		return
	}
	col := inkColor(m.Color, dark)
	lw := math.Max(float64(m.LineWidth), hair)
	size := math.Max(float64(m.LineWidth)*5, 300)
	wings := func(tip, other pt) (pt, pt) {
		d := hyp(tip, other)
		if d == 0 {
			return tip, tip
		}
		ux, uy := (other[0]-tip[0])/d, (other[1]-tip[1])/d
		s, co := math.Sincos(25 * math.Pi / 180)
		turned := func(sign float64) pt {
			return pt{tip[0] + size*(ux*co-sign*uy*s), tip[1] + size*(sign*ux*s+uy*co)}
		}
		return turned(1), turned(-1)
	}
	first, afterFirst := path[0], path[1]
	last, beforeLast := path[len(path)-1], path[len(path)-2]
	// A solid head covers the end of the line, so the line stops at its base.
	base := func(tip, other pt, head inkpb.Arrowhead) pt {
		if head != inkpb.Arrowhead_ARROW_FILLED {
			return tip
		}
		l, r := wings(tip, other)
		return pt{(l[0] + r[0]) / 2, (l[1] + r[1]) / 2}
	}
	var line Path
	s0 := base(first, afterFirst, m.FromHead)
	line.Move(s0[0], s0[1])
	for _, q := range path[1 : len(path)-1] {
		line.Line(q[0], q[1])
	}
	e0 := base(last, beforeLast, m.ToHead)
	line.Line(e0[0], e0[1])
	st := Style{Stroke: col, Width: lw, Round: true}
	if m.LineStyle == inkpb.LineStyle_LINE_DASHED {
		st.Dash = []float64{lw * 4, lw * 3}
	}
	c.Path(line, st)
	for _, h := range []struct {
		tip, other pt
		head       inkpb.Arrowhead
	}{{first, afterFirst, m.FromHead}, {last, beforeLast, m.ToHead}} {
		switch h.head {
		case inkpb.Arrowhead_ARROW_OPEN:
			l, r := wings(h.tip, h.other)
			var p Path
			p.Move(h.tip[0], h.tip[1])
			p.Line(l[0], l[1])
			p.Move(h.tip[0], h.tip[1])
			p.Line(r[0], r[1])
			c.Path(p, Style{Stroke: col, Width: lw, Round: true})
		case inkpb.Arrowhead_ARROW_FILLED:
			l, r := wings(h.tip, h.other)
			var p Path
			p.Move(h.tip[0], h.tip[1])
			p.Line(l[0], l[1])
			p.Line(r[0], r[1])
			p.Close()
			c.Path(p, Style{Fill: col})
		case inkpb.Arrowhead_ARROW_DOT:
			var p Path
			p.Ellipse(h.tip[0]-size*0.3, h.tip[1]-size*0.3, size*0.6, size*0.6)
			c.Path(p, Style{Fill: col})
		}
	}
}

func picture(c Canvas, m *inkpb.ImageSet, o Options) {
	at(c, float64(m.X), float64(m.Y), float64(m.Angle)/100)
	w, h := float64(m.Width), float64(m.Height)
	cx, cy, cw, ch := float64(m.CropX)/10000, float64(m.CropY)/10000, float64(m.CropW)/10000, float64(m.CropH)/10000
	if m.CropW == 0 || m.CropH == 0 {
		cx, cy, cw, ch = 0, 0, 1, 1
	}
	if o.Picture != nil && ink.PictureName(m.File) {
		if img, ok := o.Picture(m.File, m.Sha256); ok && c.Image(img, w, h, cx, cy, cw, ch) {
			return
		}
	}
	var p Path // the file is not there, or is of a kind we cannot draw: a grey box
	p.Rect(0, 0, w, h)
	c.Path(p, Style{Fill: ARGB(missingPaper)})
}
