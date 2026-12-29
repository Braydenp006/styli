package inkdraw

import (
	"math"
	"sort"
	"strconv"

	"styli/core/internal/ink/inkpb"
)

// Charts, drawn as the tablet draws them (a port of ChartDraw.kt) onto any Canvas. The chart stands on a white panel whatever
// the page is, so its text is always for a light sheet. A "3D" look is the same flat drawing with depth added, as on the tablet.
// Shortcut: a 3D ball is a lit disc with a shadow and a bright spot, not a radial gradient.

type gfx struct {
	c   Canvas
	f   float64 // the chart's text size
	ink Color
	px  float64 // a hairline
}

func col(c uint32) Color { return ARGB(c) }

var (
	white    = Color{255, 255, 255, 255}
	black    = Color{0, 0, 0, 255}
	gridCol  = ARGB(0xFFE0E0E0)
	mutedCol = ARGB(0xFF757575)
)

func shade(c uint32, k float64) uint32 {
	ch := func(sh uint) uint32 {
		v := int(float64(c>>sh&0xFF) * k)
		return uint32(min(255, max(0, v)))
	}
	return c&0xFF000000 | ch(16)<<16 | ch(8)<<8 | ch(0)
}

func withAlpha(c uint32, a uint32) uint32 { return c&0x00FFFFFF | a<<24 }

func (g *gfx) fill(p Path, c uint32) { g.c.Path(p, Style{Fill: col(c)}) }
func (g *gfx) fillC(p Path, c Color) { g.c.Path(p, Style{Fill: c}) }
func (g *gfx) stroke(p Path, w float64, c Color, dash []float64) {
	g.c.Path(p, Style{Stroke: c, Width: w, Round: true, Dash: dash})
}

func (g *gfx) line(x0, y0, x1, y1, w float64, c Color, dash ...float64) {
	var p Path
	p.Move(x0, y0)
	p.Line(x1, y1)
	g.stroke(p, w, c, dash)
}

func (g *gfx) rect(b bx, c uint32) {
	var p Path
	p.Rect(b.l, b.t, b.r-b.l, b.b-b.t)
	g.fill(p, c)
}

func (g *gfx) circle(x, y, r float64, c Color, stroke float64) {
	var p Path
	p.Ellipse(x-r, y-r, 2*r, 2*r)
	if stroke > 0 {
		g.stroke(p, stroke, c, nil)
	} else {
		g.fillC(p, c)
	}
}

func (g *gfx) label(s string, x, y, size float64, align int, c Color, bold bool) {
	g.c.Text(x, y, s, size, c, bold, align)
}

// haloLabel is a label with a pale outline so the text reads over ribbons or fills.
func (g *gfx) haloLabel(s string, x, y, size float64, align int, c Color, bold bool) {
	d := size * 0.14
	for _, o := range [][2]float64{{-d, 0}, {d, 0}, {0, -d}, {0, d}, {-d, -d}, {d, d}, {-d, d}, {d, -d}} {
		g.c.Text(x+o[0], y+o[1], s, size, Color{255, 255, 255, 0xE6}, bold, align)
	}
	g.c.Text(x, y, s, size, c, bold, align)
}

// fitted is s cut short with an ellipsis so that it is no wider than max at size.
func fitted(s string, max, size float64) string { return fittedB(s, max, size, false) }

// fittedB is fitted for text that may be bold.
func fittedB(s string, max, size float64, bold bool) string {
	if Width(s, size, bold) <= max {
		return s
	}
	r := []rune(s)
	n := len(r)
	for n > 1 && Width(string(r[:n])+"…", size, bold) > max {
		n--
	}
	return trimRight(string(r[:n])) + "…"
}

func trimRight(s string) string {
	for len(s) > 0 && (s[len(s)-1] == ' ' || s[len(s)-1] == '\t') {
		s = s[:len(s)-1]
	}
	return s
}

// drawChart draws the chart in its box, whose top left is (0, 0) in the canvas as it is.
func drawChart(c Canvas, m *inkpb.ChartSet) {
	ch := newChart(m)
	g := &gfx{c: c, f: ch.textSize(), px: 30}
	tc := m.TextColor
	if tc>>24 == 0 {
		tc = 0xFF000000
	}
	g.ink = col(tc)
	lay := layoutOf(ch)
	var bg Path
	bg.Rect(0, 0, ch.w, ch.h)
	g.fillC(bg, white)
	if ch.kind != kSpark {
		g.stroke(bg, g.px, ARGB(0xFFBDBDBD), nil)
	}
	f := g.f
	if lay.title != nil {
		g.label(fittedB(ch.title, lay.title.r-lay.title.l, f*1.2, true), (lay.title.l+lay.title.r)/2, lay.title.b-f*0.4, f*1.2, 1, g.ink, true)
	}
	p := lay.plot
	switch ch.kind {
	case kPie, kDonut:
		g.pie(ch, p)
	case kRadar:
		g.radar(ch, p)
	case kPolar:
		g.polar(ch, p)
	case kFunnel:
		g.funnel(ch, p)
	case kGauge:
		g.gauge(ch, p)
	case kSpark:
		g.sparkline(ch, p)
	case kScatter, kBubble:
		g.scatter(ch, p)
	case kHist:
		g.histogram(ch, p)
	case kBox:
		g.boxplot(ch, p)
	case kHeat:
		g.heatmap(ch, p)
	case kTree:
		g.treemap(ch, p)
	case kGantt:
		g.gantt(ch, p)
	case kSankey:
		g.sankey(ch, p)
	case kSun:
		g.sunburst(ch, p)
	case kTimeline:
		g.timeline(ch, p)
	case kCalendar:
		g.calendar(ch, p)
	case kFunction:
		g.function(ch, p)
	case kMap:
		g.geoMap(ch, p)
	default:
		g.axesChart(ch, lay)
	}
	if lay.legend != nil {
		g.legend(ch, *lay.legend, lay.legendSide)
	}
	if lay.xLabel != nil {
		g.label(fitted(ch.xLabel, lay.xLabel.r-lay.xLabel.l, f), (lay.xLabel.l+lay.xLabel.r)/2, lay.xLabel.b-f*0.3, f, 1, g.ink, false)
	}
	if lay.yLabel != nil {
		c.Save()
		cx, cy := (lay.yLabel.l+lay.yLabel.r)/2, (lay.yLabel.t+lay.yLabel.b)/2
		c.Transform(Translate(cx, cy))
		c.Transform(Rotate(-90))
		g.label(fitted(ch.yLabel, lay.yLabel.b-lay.yLabel.t, f), 0, f*0.35, f, 1, g.ink, false)
		c.Restore()
	}
}

// tilted scales the drawing up and down about (cx, cy) by t, for the slanted view of a 3D pie.
func (g *gfx) tilted(cy, t float64, draw func()) {
	g.c.Save()
	g.c.Transform(Matrix{1, 0, 0, t, 0, cy * (1 - t)})
	draw()
	g.c.Restore()
}

func (g *gfx) shifted(dy float64, draw func()) {
	g.c.Save()
	g.c.Transform(Translate(0, dy))
	draw()
	g.c.Restore()
}

// ---- the charts with a value axis: bar, line, area, waterfall, combo, candlestick ----

func (g *gfx) axesChart(c0 *cht, lay layout) {
	c := effective(c0)
	f, p := g.f, lay.plot
	sc := scaleFor(c0, false)
	sc2 := sc
	has2 := false
	if c.kind == kCombo {
		for _, s := range c.series {
			has2 = has2 || s.secondary
		}
	}
	if has2 {
		sc2 = scaleFor(c0, true)
	}
	side := c.horizontal && c.kind == kBar
	d := 0.0
	if c.threeD {
		d = f * 0.9
	}
	n := len(c.categories)
	var comboLeft, comboRight *Color
	if c.kind == kCombo && has2 {
		for _, s := range c.series {
			if !s.secondary {
				v := col(s.color)
				comboLeft = &v
				break
			}
		}
	}
	if has2 {
		for _, s := range c.series {
			if s.secondary {
				v := col(s.color)
				comboRight = &v
				break
			}
		}
	}
	for _, t := range sc.ticks() {
		shown := formatNum(t)
		if c0.pyramid {
			shown = formatNum(math.Abs(t))
		}
		if side {
			x := xOf(p, sc, t)
			if !c.hideGrid {
				g.line(x, p.t, x, p.b, g.px, gridCol)
			}
			g.label(shown, x, p.b+f*1.2, f*0.8, 1, g.ink, false)
		} else {
			y := yOf(p, sc, t)
			if !c.hideGrid {
				g.line(p.l, y, p.r, y, g.px, gridCol)
			}
			ic := g.ink
			if comboLeft != nil {
				ic = *comboLeft
			}
			g.label(shown, p.l-f*0.4, y+f*0.3, f*0.8, 2, ic, false)
		}
	}
	if has2 {
		for _, t := range sc2.ticks() {
			ic := g.ink
			if comboRight != nil {
				ic = *comboRight
			}
			g.label(formatNum(t), p.r+f*0.4, yOf(p, sc2, t)+f*0.3, f*0.8, 0, ic, false)
		}
	}
	if side {
		slot := (p.b - p.t) / float64(max(1, n))
		room := sideRoom(c) - f*0.5
		for i, name := range c.categories {
			g.label(fitted(name, room, f*0.8), p.l-f*0.4, p.t+slot*(float64(i)+0.5)+f*0.3, f*0.8, 2, g.ink, false)
		}
	} else {
		slot := (p.r - p.l) / float64(max(1, n))
		for i, name := range c.categories {
			x := p.l + slot*(float64(i)+0.5)
			if lay.slant > 0 {
				// Too long to sit flat: written on a slant, ending under its slot.
				g.c.Save()
				g.c.Transform(Translate(x, p.b+f*0.9))
				g.c.Transform(Rotate(-45))
				g.label(fitted(name, (lay.slant-f*0.9)/0.71, f*0.8), f*0.3, f*0.3, f*0.8, 2, g.ink, false)
				g.c.Restore()
				continue
			}
			g.label(fitted(name, slot*0.95, f*0.8), x, p.b+f*1.2, f*0.8, 1, g.ink, false)
		}
	}
	switch c.kind {
	case kWaterfall:
		g.waterfall(c, p, sc, d)
	case kCandle:
		g.candles(c, p, sc)
	default:
		g.areas(c, p, sc, sc2, d)
		g.bars(c, p, sc, sc2, d, side)
		g.lines(c, p, sc, sc2, d)
		g.errorBars(c0, p, sc, sc2)
	}
	if side {
		zero := math.Min(math.Max(xOf(p, sc, 0), p.l), p.r)
		g.line(zero, p.t, zero, p.b, g.px*1.5, g.ink)
		g.line(p.l, p.b, p.r, p.b, g.px*1.5, g.ink)
	} else {
		zero := math.Min(math.Max(yOf(p, sc, 0), p.t), p.b)
		g.line(p.l, zero, p.r, zero, g.px*1.5, g.ink)
		g.line(p.l, p.t, p.l, p.b, g.px*1.5, g.ink)
		if has2 {
			g.line(p.r, p.t, p.r, p.b, g.px*1.5, g.ink)
		}
	}
	if c.kind != kCandle && c.kind != kWaterfall && !side {
		g.trendlines(c, p, sc, sc2)
	}
}

func (g *gfx) box3d(b bx, color uint32, d float64) {
	g.rect(b, color)
	if d > 0 {
		o := d * 0.6
		var side, top Path
		side.Move(b.r, b.t)
		side.Line(b.r+o, b.t-o)
		side.Line(b.r+o, b.b-o)
		side.Line(b.r, b.b)
		side.Close()
		g.fill(side, shade(color, 0.7))
		top.Move(b.l, b.t)
		top.Line(b.l+o, b.t-o)
		top.Line(b.r+o, b.t-o)
		top.Line(b.r, b.t)
		top.Close()
		g.fill(top, shade(color, 1.2))
	}
}

func (g *gfx) bars(c *cht, p bx, sc, sc2 scale, d float64, side bool) {
	f := g.f
	for j, row := range barsOf(c, p, sc, sc2) {
		for i, b := range row {
			if b == nil {
				continue
			}
			g.box3d(*b, c.series[j].color, d)
			if c.showValues {
				v, ok := c.series[j].at(i)
				if !ok {
					continue
				}
				if side {
					if v >= 0 {
						g.label(formatNum(v), b.r+f*0.2, (b.t+b.b)/2+f*0.3, f*0.7, 0, g.ink, false)
					} else {
						g.label(formatNum(v), b.l-f*0.2, (b.t+b.b)/2+f*0.3, f*0.7, 2, g.ink, false)
					}
				} else if v >= 0 {
					g.label(formatNum(v), (b.l+b.r)/2, b.t-f*0.2-d*0.6, f*0.7, 1, g.ink, false)
				} else {
					g.label(formatNum(v), (b.l+b.r)/2, b.b+f*0.9, f*0.7, 1, g.ink, false)
				}
			}
		}
	}
}

// polyline is the points of a line as it is drawn: the curve sampled for a smooth one, the corners added for a stepped one.
func polyline(pts []pair, curve inkpb.ChartCurve) []pair {
	switch curve {
	case inkpb.ChartCurve_CURVE_SMOOTH:
		if len(pts) < 2 {
			return pts
		}
		out := []pair{pts[0]}
		for _, s := range smooth(pts) {
			for k := 1; k <= 10; k++ {
				t := float64(k) / 10
				u := 1 - t
				out = append(out, pair{u*u*u*s.x0 + 3*u*u*t*s.c1x + 3*u*t*t*s.c2x + t*t*t*s.x1, u*u*u*s.y0 + 3*u*u*t*s.c1y + 3*u*t*t*s.c2y + t*t*t*s.y1})
			}
		}
		return out
	case inkpb.ChartCurve_CURVE_STEP:
		return steps(pts)
	}
	return pts
}

// ribbonQuad is one piece of a ribbon: the segment a to b swept by (o, -o), with a thin edge in its own colour so no seam shows.
func (g *gfx) ribbonQuad(a, b pair, o float64, colour uint32, seam float64) {
	var p Path
	p.Move(a.a, a.b)
	p.Line(b.a, b.b)
	p.Line(b.a+o, b.b-o)
	p.Line(a.a+o, a.b-o)
	p.Close()
	g.c.Path(p, Style{Fill: col(colour), Stroke: col(colour), Width: seam, Round: true})
}

func addCurve(p *Path, pts []pair, curve inkpb.ChartCurve) {
	if len(pts) == 0 {
		return
	}
	if curve == inkpb.ChartCurve_CURVE_SMOOTH {
		p.Move(pts[0].a, pts[0].b)
		for _, s := range smooth(pts) {
			p.Cubic(s.c1x, s.c1y, s.c2x, s.c2y, s.x1, s.y1)
		}
		return
	}
	q := pts
	if curve == inkpb.ChartCurve_CURVE_STEP {
		q = steps(pts)
	}
	p.Move(q[0].a, q[0].b)
	for _, t := range q[1:] {
		p.Line(t.a, t.b)
	}
}

// runs are the runs of consecutive points that exist (a blank value breaks a line or area), as indices.
func runs(pts []ptn) [][]int {
	var out [][]int
	var cur []int
	for i, q := range pts {
		if q.ok {
			cur = append(cur, i)
		} else if len(cur) > 0 {
			out, cur = append(out, cur), nil
		}
	}
	if len(cur) > 0 {
		out = append(out, cur)
	}
	return out
}

func pairs(pts []ptn, idx []int) []pair {
	out := make([]pair, len(idx))
	for k, i := range idx {
		out[k] = pair{pts[i].x, pts[i].y}
	}
	return out
}

func (g *gfx) areas(c *cht, p bx, sc, sc2 scale, d float64) {
	for j, b := range areasOf(c, p, sc, sc2) {
		if b == nil {
			continue
		}
		colour := c.series[j].color
		o := d * 0.6
		for _, run := range runs(b.top) {
			top, bottom := pairs(b.top, run), pairs(b.bottom, run)
			if d > 0 {
				edge := polyline(top, c.curve)
				for k := 0; k+1 < len(edge); k++ {
					g.ribbonQuad(edge[k], edge[k+1], o, shade(colour, 0.6), c.textSize()*0.04)
				}
			}
			var path Path
			addCurve(&path, top, c.curve)
			for k := len(bottom) - 1; k >= 0; k-- {
				path.Line(bottom[k].a, bottom[k].b)
			}
			path.Close()
			g.fill(path, withAlpha(colour, 0xB3)) // a little see-through, so stacked areas can be told apart
		}
	}
}

func (g *gfx) lines(c *cht, p bx, sc, sc2 scale, d float64) {
	f := g.f
	for j, pts := range linePoints(c, p, sc, sc2) {
		if c.kindOf(c.series[j]) != kLine {
			continue
		}
		colour := c.series[j].color
		o := d * 0.6
		for _, run := range runs(pts) {
			q := pairs(pts, run)
			edge := polyline(q, c.curve)
			if d > 0 && len(edge) > 1 {
				for k := 0; k+1 < len(edge); k++ {
					g.ribbonQuad(edge[k], edge[k+1], o, shade(colour, 0.6), c.textSize()*0.04)
				}
			}
			var path Path
			addCurve(&path, q, c.curve)
			g.stroke(path, f*0.2, col(colour), nil)
		}
		for i, pt := range pts {
			if !pt.ok {
				continue
			}
			if !c.hideMarkers {
				g.circle(pt.x, pt.y, f*0.3, col(colour), 0)
			}
			if c.showValues {
				if v, ok := c.series[j].at(i); ok {
					g.label(formatNum(v), pt.x, pt.y-f*0.5, f*0.7, 1, g.ink, false)
				}
			}
		}
	}
}

func (g *gfx) trendlines(c *cht, p bx, sc, sc2 scale) {
	n := len(c.categories)
	for _, s := range c.series {
		if !s.trend {
			continue
		}
		m, b, ok := trend(s, n)
		if !ok {
			continue
		}
		s0 := sc
		if s.secondary {
			s0 = sc2
		}
		slot := (p.r - p.l) / float64(n)
		g.line(p.l+slot*0.5, yOf(p, s0, b), p.l+slot*(float64(n)-0.5), yOf(p, s0, b+m*float64(n-1)), g.px*2, col(s.color), c.textSize()*0.6, c.textSize()*0.4)
	}
}

func (g *gfx) waterfall(c *cht, p bx, sc scale, d float64) {
	f := g.f
	var prev *stepBar
	for _, b := range waterfallBars(c, p, sc) {
		b := b
		colour := uint32(totalColor)
		switch b.kind {
		case 0:
			colour = upColor
		case 1:
			colour = downColor
		}
		if prev != nil {
			y := yOf(p, sc, prev.level)
			g.line(prev.box.r, y, b.box.l, y, f*0.05, ARGB(0xFF9E9E9E))
		}
		g.box3d(b.box, colour, d)
		if c.showValues {
			g.label(formatNum(b.level), (b.box.l+b.box.r)/2, b.box.t-f*0.2, f*0.7, 1, g.ink, false)
		}
		prev = &b
	}
}

func (g *gfx) candles(c *cht, p bx, sc scale) {
	for _, k := range candlesOf(c, p, sc) {
		if k == nil {
			continue
		}
		colour := uint32(downColor)
		if k.up {
			colour = upColor
		}
		g.line(k.x, k.high, k.x, k.low, math.Max(g.px*1.5, c.textSize()*0.1), col(colour))
		lo, hi := math.Min(k.open, k.close), math.Max(k.open, k.close)
		d := 0.0
		if c.threeD {
			d = c.textSize() * 0.9
		}
		g.box3d(bx{k.x - k.w/2, lo, k.x + k.w/2, math.Max(hi, lo+g.px)}, colour, d)
	}
}

// ---- the value axes the second batch share ----

func (g *gfx) yAxis(c *cht, p bx, sc scale) {
	f := g.f
	for _, t := range sc.ticks() {
		y := yOf(p, sc, t)
		if !c.hideGrid {
			g.line(p.l, y, p.r, y, g.px, gridCol)
		}
		g.label(formatNum(t), p.l-f*0.4, y+f*0.3, f*0.8, 2, g.ink, false)
	}
}

func (g *gfx) xAxis(c *cht, p bx, sc scale, date bool) {
	f := g.f
	for _, t := range sc.ticks() {
		x := xOf(p, sc, t)
		if !c.hideGrid {
			g.line(x, p.t, x, p.b, g.px, gridCol)
		}
		text := formatNum(t)
		if date {
			text = dateLabel(t)
		}
		align := 1
		if x > p.r-f*1.5 {
			align = 2
		}
		g.label(text, x, p.b+f*1.2, f*0.8, align, g.ink, false)
	}
}

func (g *gfx) frame(p bx) {
	g.line(p.l, p.b, p.r, p.b, g.px*1.5, g.ink)
	g.line(p.l, p.t, p.l, p.b, g.px*1.5, g.ink)
}

// ---- scatter and bubble ----

func (g *gfx) scatter(c *cht, p bx) {
	f := g.f
	sx, sy := scatterScales(c)
	g.yAxis(c, p, sy)
	g.xAxis(c, p, sx, false)
	g.frame(p)
	bubble := c.kind == kBubble
	all := dotsOf(c, p, sx, sy)
	for j, s := range c.series {
		if s.trend {
			if m, b, r2, ok := trendXY(s); ok {
				var xs []float64
				for i := range s.values {
					if _, has := s.at(i); has {
						if x, okx := s.xAt(i); okx {
							xs = append(xs, x)
						}
					}
				}
				x0, x1 := minOf(xs), maxOf(xs)
				pt := func(x float64) (float64, float64) { return p.l + sx.fraction(x)*(p.r-p.l), yOf(p, sy, m*x+b) }
				ax, ay := pt(x0)
				bx2, by := pt(x1)
				g.line(ax, ay, bx2, by, g.px*2, col(s.color), f*0.6, f*0.4)
				if c.showValues {
					g.label("R² "+formatNum(math.Floor(r2*100+0.5)/100), bx2, by-f*0.5, f*0.8, 2, col(s.color), false)
				}
			}
		}
		w := math.Max(g.px*1.5, f*0.08)
		for _, d := range all[j] { // error bars sit behind the points
			if d == nil {
				continue
			}
			e := s.errAt(d.index)
			v, ok := s.at(d.index)
			if e == 0 || !ok {
				continue
			}
			yt, yb := yOf(p, sy, v+e), yOf(p, sy, v-e)
			g.line(d.x, yt, d.x, yb, w, g.ink)
			g.line(d.x-f*0.3, yt, d.x+f*0.3, yt, w, g.ink)
			g.line(d.x-f*0.3, yb, d.x+f*0.3, yb, w, g.ink)
		}
		for _, d := range all[j] {
			if d == nil {
				continue
			}
			r := f * 0.35
			if bubble {
				r = math.Max(d.r, f*0.2)
			}
			if c.threeD {
				a := uint32(0xFF)
				if bubble {
					a = 0xE6
				}
				g.ball(d.x, d.y, r, s.color, a)
			} else if bubble {
				g.circle(d.x, d.y, r, col(withAlpha(s.color, 0xA6)), 0)
				g.circle(d.x, d.y, r, col(s.color), g.px)
			} else {
				g.circle(d.x, d.y, r, col(s.color), 0)
			}
			if c.showValues && d.index < len(c.categories) && trimSpace(c.categories[d.index]) != "" {
				g.label(c.categories[d.index], d.x+r+f*0.2, d.y+f*0.3, f*0.7, 0, g.ink, false)
			}
		}
	}
}

// ball is a ball standing on the plot: a flat shadow down and to the right, then a lit disc with a bright spot.
func (g *gfx) ball(x, y, r float64, colour uint32, alpha uint32) {
	var sh Path
	sh.Ellipse(x-r*0.4, y+r*0.75, r*1.8, r*0.5)
	g.fillC(sh, Color{0, 0, 0, 0x30})
	body := withAlpha(colour, alpha)
	g.circle(x, y, r, col(shade(body, 0.8)), 0)
	g.circle(x-r*0.12, y-r*0.14, r*0.82, col(body), 0)
	g.circle(x-r*0.38, y-r*0.42, r*0.2, Color{255, 255, 255, 0x99}, 0)
}

func (g *gfx) errorBars(c *cht, p bx, sc, sc2 scale) {
	f := g.f
	w := math.Max(g.px*1.5, f*0.08)
	for _, spans := range errorBarsOf(c, p, sc, sc2) {
		for _, e := range spans {
			if e == nil {
				continue
			}
			g.line(e.x, e.top, e.x, e.bottom, w, g.ink)
			g.line(e.x-f*0.3, e.top, e.x+f*0.3, e.top, w, g.ink)
			g.line(e.x-f*0.3, e.bottom, e.x+f*0.3, e.bottom, w, g.ink)
		}
	}
}

// ---- histogram ----

func (g *gfx) histogram(c *cht, p bx) {
	f := g.f
	h := histogramOf(c)
	if h == nil {
		return
	}
	top := 1.0
	for _, n := range h.counts {
		top = math.Max(top, float64(n))
	}
	sy := niceScale(0, top, 6, true)
	g.yAxis(c, p, sy)
	e0, e1 := h.edges[0], h.edges[len(h.edges)-1]
	x := func(e float64) float64 { return p.l + (e-e0)/(e1-e0)*(p.r-p.l) }
	d := 0.0
	if c.threeD {
		d = f * 0.9
	}
	colour := uint32(colourFor(0))
	if len(c.series) > 0 {
		colour = c.series[0].color
	}
	for k, n := range h.counts {
		g.box3d(bx{x(h.edges[k]) + g.px, yOf(p, sy, float64(n)), x(h.edges[k+1]) - g.px, yOf(p, sy, 0)}, colour, d)
		if c.showValues && n > 0 {
			g.label(strconv.Itoa(n), (x(h.edges[k])+x(h.edges[k+1]))/2, yOf(p, sy, float64(n))-f*0.2-d*0.6, f*0.7, 1, g.ink, false)
		}
	}
	every := max(1, int(math.Ceil(float64(len(h.edges))/8)))
	for k, e := range h.edges {
		if k%every == 0 {
			g.label(formatShort(e), x(e), p.b+f*1.2, f*0.8, 1, g.ink, false)
		}
	}
	g.frame(p)
}

// ---- box plot ----

func (g *gfx) boxplot(c *cht, p bx) {
	f := g.f
	sc := boxScale(c)
	g.yAxis(c, p, sc)
	d := 0.0
	if c.threeD {
		d = f * 0.9
	}
	for j, b := range boxesOf(c, p, sc) {
		colour := c.series[j].color
		x := p.l + (p.r-p.l)/float64(2*len(c.series))*float64(2*j+1)
		if b != nil {
			x = b.x
		}
		g.label(c.series[j].name, x, p.b+f*1.2, f*0.8, 1, g.ink, false)
		if b == nil {
			continue
		}
		w := f * 0.12
		g.line(b.x, b.low, b.x, b.q1, w, g.ink)
		g.line(b.x, b.q3, b.x, b.high, w, g.ink)
		g.line(b.x-b.w/4, b.low, b.x+b.w/4, b.low, w, g.ink)
		g.line(b.x-b.w/4, b.high, b.x+b.w/4, b.high, w, g.ink)
		g.box3d(bx{b.x - b.w/2, b.q3, b.x + b.w/2, b.q1}, colour, d)
		g.line(b.x-b.w/2, b.median, b.x+b.w/2, b.median, f*0.22, white)
		if c.showMean {
			g.circle(b.x, b.mean, f*0.28, g.ink, 0)
			g.circle(b.x, b.mean, f*0.14, white, 0)
		}
		if !c.hideOutliers {
			for _, o := range b.outliers {
				g.circle(b.x, o, f*0.3, col(colour), f*0.1)
			}
		}
	}
	g.frame(p)
}

// ---- heatmap ----

func (g *gfx) heatmap(c *cht, p bx) {
	f := g.f
	d := 0.0
	if c.threeD {
		d = f * 0.9
	}
	for _, cell := range heatCells(c, p) {
		b := cell.box
		if !cell.has {
			g.rect(b, 0xFFF0F0F0)
			continue
		}
		g.box3d(b, heatColour(c, cell.t), d*(0.25+0.75*cell.t)) // a hotter cell stands higher
		if c.showValues {
			tc := black
			if cell.t > 0.55 {
				tc = white
			}
			g.label(formatNum(cell.value), (b.l+b.r)/2, (b.t+b.b)/2+f*0.3, f*0.8, 1, tc, false)
		}
	}
	rows, cols := len(c.categories), len(c.series)
	room := sideRoom(c) - f*0.5
	for r := range rows {
		g.label(fitted(c.categories[r], room, f*0.8), p.l-f*0.4, p.t+(p.b-p.t)/float64(rows)*(float64(r)+0.5)+f*0.3, f*0.8, 2, g.ink, false)
	}
	for k := range cols {
		g.label(fitted(c.series[k].name, (p.r-p.l)/float64(cols)*0.95, f*0.8), p.l+(p.r-p.l)/float64(cols)*(float64(k)+0.5), p.b+f*1.2, f*0.8, 1, g.ink, false)
	}
}

// ---- treemap ----

func (g *gfx) treemap(c *cht, p bx) {
	f := g.f
	d := 0.0
	if c.threeD {
		d = f * 0.5
	}
	var s0 series
	if len(c.series) > 0 {
		s0 = c.series[0]
	}
	for _, t := range treemapOf(c, p) {
		i := t.index
		if t.group >= 0 {
			i = t.group
		}
		colour := colourFor(i)
		b := bx{t.box.l + f*0.1, t.box.t + f*0.1, t.box.r - f*0.1 - d*0.6, t.box.b - f*0.1}
		if b.r <= b.l || b.b <= b.t {
			continue
		}
		fillc := colour
		if t.group >= 0 {
			fillc = shade(colour, 0.85+0.3*float64(t.index%4)/4)
		}
		g.box3d(b, fillc, d)
		v, _ := s0.at(t.index)
		name := c.categories[t.index] + "  " + formatNum(v)
		if Width(name, f*0.85, true) <= (b.r-b.l)-f*0.4 && b.b-b.t > f*1.4 {
			g.label(name, b.l+f*0.3, b.t+f*1.1, f*0.85, 0, white, true)
		}
	}
}

// ---- Gantt ----

func (g *gfx) gantt(c *cht, p bx) {
	f := g.f
	sc := ganttScale(c)
	g.xAxis(c, p, sc, c.dateAxis)
	n := len(c.categories)
	slot := (p.b - p.t) / float64(max(1, n))
	room := sideRoom(c) - f*0.5
	for i := range n {
		g.label(fitted(c.categories[i], room, f*0.8), p.l-f*0.4, p.t+slot*(float64(i)+0.5)+f*0.3, f*0.8, 2, g.ink, false)
	}
	colour := uint32(colourFor(0))
	if len(c.series) > 0 {
		colour = c.series[0].color
	}
	d := 0.0
	if c.threeD {
		d = f * 0.9
	}
	for _, b := range ganttOf(c, p, sc) {
		if b == nil {
			continue
		}
		g.rect(b.box, withAlpha(colour, 0x55)) // the whole span, faint
		if b.done > 0 {
			g.box3d(bx{b.box.l, b.box.t, b.box.l + (b.box.r-b.box.l)*b.done, b.box.b}, colour, d)
		}
		var r Path
		r.Rect(b.box.l, b.box.t, b.box.r-b.box.l, b.box.b-b.box.t)
		g.stroke(r, g.px, col(colour), nil)
	}
	g.markerLine(c, p, sc, c.dateAxis)
	g.frame(p)
}

// markerLine is the dashed line at the chart's marker value (such as today), with its label.
func (g *gfx) markerLine(c *cht, p bx, sc scale, date bool) {
	if c.marker == 0 {
		return
	}
	f := g.f
	v := float64(c.marker) / 1000
	x := xOf(p, sc, v)
	g.line(x, p.t, x, p.b, f*0.12, ARGB(downColor), f*0.5, f*0.3)
	text := formatNum(v)
	if date {
		text = dateLabel(v)
	}
	g.label(text, x+f*0.25, p.t+f*0.9, f*0.75, 0, ARGB(downColor), false)
}

// ---- Sankey ----

func (g *gfx) sankey(c *cht, p bx) {
	f := g.f
	lay := sankeyOf(c, p)
	if lay == nil {
		return
	}
	d := 0.0
	if c.threeD {
		d = f * 0.5
	}
	last := 0
	for _, n := range lay.nodes {
		last = max(last, n.level)
	}
	for _, l := range lay.links { // the ribbons first, under the nodes
		colour := colourFor(l.from)
		mx := (l.x0 + l.x1) / 2
		ribbon := func(dx, dy float64, argb uint32) {
			var r Path
			r.Move(l.x0+dx, l.y0+dy)
			r.Cubic(mx+dx, l.y0+dy, mx+dx, l.y1+dy, l.x1+dx, l.y1+dy)
			r.Line(l.x1+dx, l.y1+l.th+dy)
			r.Cubic(mx+dx, l.y1+l.th+dy, mx+dx, l.y0+l.th+dy, l.x0+dx, l.y0+l.th+dy)
			r.Close()
			g.fill(r, argb)
		}
		if d > 0 {
			ribbon(d*0.6, -d*0.6, withAlpha(shade(colour, 0.6), 0x66))
		}
		ribbon(0, 0, withAlpha(colour, 0x80))
		if c.showValues && l.th > f*0.9 {
			g.haloLabel(formatNum(l.value), (l.x0+l.x1)/2, (l.y0+l.y1+l.th)/2+f*0.3, f*0.7, 1, g.ink, false)
		}
	}
	for i, n := range lay.nodes {
		g.box3d(n.box, colourFor(i), d)
		other := false
		for _, o := range lay.nodes {
			other = other || o.level != last
		}
		if n.level == last && other {
			g.haloLabel(n.name, n.box.l-f*0.3, (n.box.t+n.box.b)/2+f*0.3, f*0.85, 2, g.ink, true)
		} else {
			g.haloLabel(n.name, n.box.r+f*0.3+d*0.6, (n.box.t+n.box.b)/2+f*0.3, f*0.85, 0, g.ink, true)
		}
	}
}

// ---- sunburst, pie and the rest that are round ----

// annulus is the slice from startDeg by sweepDeg of the disc of radius r, or of the ring with a hole of radius hole.
func annulus(cx, cy, r, hole, startDeg, sweepDeg float64) Path {
	var p Path
	if hole <= 0 {
		p.Move(cx, cy)
		p.Arc(cx, cy, r, r, startDeg, sweepDeg, false)
		p.Close()
		return p
	}
	p.Arc(cx, cy, r, r, startDeg, sweepDeg, true)
	p.Arc(cx, cy, hole, hole, startDeg+sweepDeg, -sweepDeg, false)
	p.Close()
	return p
}

func deg(r float64) float64 { return r * 180 / math.Pi }

func (g *gfx) sunburst(c *cht, p bx) {
	f := g.f
	arcs := sunburstOf(c)
	if len(arcs) == 0 {
		return
	}
	rings := 0
	for _, a := range arcs {
		rings = max(rings, a.depth)
	}
	rings++
	tilt, depth := 1.0, 0.0
	if c.threeD {
		tilt, depth = 0.6, f*1.2
	}
	r := math.Min(p.r-p.l, (p.b-p.t-depth)/tilt) / 2 * 0.95
	cx, cy := (p.l+p.r)/2, (p.t+p.b-depth)/2
	r0 := r * 0.16
	rw := (r - r0) / float64(rings)
	colour := func(a arc) uint32 { return shade(colourFor(a.top), 1+0.14*float64(a.depth)) }
	draw := func(by, dy float64) {
		g.shifted(dy, func() {
			for _, a := range arcs {
				g.fill(annulus(cx, cy, r0+rw*float64(a.depth+1)-rw*0.04, r0+rw*float64(a.depth), deg(a.start), deg(a.sweep)), shade(colour(a), by))
			}
		})
	}
	g.tilted(cy, tilt, func() {
		if depth > 0 {
			for k := 14; k >= 1; k-- {
				draw(0.65, depth/tilt*float64(k)/14)
			}
		}
		draw(1, 0)
	})
	for _, a := range arcs {
		mid := a.start + a.sweep/2
		rr := r0 + rw*(float64(a.depth)+0.5)
		name := a.path[len(a.path)-1]
		if !(a.sweep*rr > Width(name, f*0.75, false)*1.15 && rw > f*0.9) || (tilt < 1 && a.depth > 0) {
			continue
		}
		x, y := cx+rr*math.Cos(mid), cy+rr*math.Sin(mid)*tilt
		g.c.Save()
		g.c.Transform(Translate(x, y))
		if tilt >= 1 {
			if math.Sin(mid) > 0 {
				g.c.Transform(Rotate(deg(mid) - 90))
			} else {
				g.c.Transform(Rotate(deg(mid) + 90))
			}
		}
		g.label(name, 0, f*0.25, f*0.75, 1, white, true)
		g.c.Restore()
	}
}

func (g *gfx) pie(c *cht, p bx) {
	f := g.f
	tilt, depth := 1.0, 0.0
	if c.threeD {
		tilt, depth = 0.6, f*1.2
	}
	r := math.Min(p.r-p.l, (p.b-p.t-depth)/tilt) / 2 * 0.95
	cx, cy := (p.l+p.r)/2, (p.t+p.b-depth)/2
	hole := 0.0
	if c.kind == kDonut {
		hole = r * c.holeFraction()
	}
	slices := pieOf(c)
	g.tilted(cy, tilt, func() {
		if depth > 0 { // the rim: the same slices stacked downwards, darker
			for k := 14; k >= 1; k-- {
				g.shifted(depth/tilt*float64(k)/14, func() {
					for _, s := range slices {
						g.fill(annulus(cx, cy, r, hole, deg(s.start), deg(s.sweep)), shade(colourFor(s.index), 0.65))
					}
				})
			}
		}
		for _, s := range slices {
			g.fill(annulus(cx, cy, r, hole, deg(s.start), deg(s.sweep)), colourFor(s.index))
		}
	})
	var s0 series
	if len(c.series) > 0 {
		s0 = c.series[0]
	}
	for _, s := range slices {
		if s.share < 0.05 && !c.showValues {
			continue
		}
		mid := s.start + s.sweep/2
		rr := r * 0.65
		if hole > 0 {
			rr = (r + hole) / 2
		}
		var shown string
		if c.showValues {
			v, _ := s0.at(s.index)
			shown = formatNum(v)
		} else {
			shown = strconv.Itoa(int(jround(s.share*100))) + "%"
		}
		g.label(shown, cx+rr*math.Cos(mid), cy+rr*math.Sin(mid)*tilt+f*0.3, f*0.9, 1, white, true)
	}
}

func (g *gfx) radar(c *cht, p bx) {
	n := len(c.categories)
	if n < 3 {
		return
	}
	f := g.f
	r := math.Min(p.r-p.l, p.b-p.t)/2 - f*1.6
	cx, cy := (p.l+p.r)/2, (p.t+p.b)/2
	sc, series := radarOf(c, cx, cy, r)
	ticks := sc.ticks()
	if len(ticks) > 0 {
		ticks = ticks[1:]
	}
	for _, t := range ticks { // the rings
		rr := r * sc.fraction(t)
		var ring Path
		for i := range n {
			a := -math.Pi/2 + 2*math.Pi*float64(i)/float64(n)
			x, y := cx+rr*math.Cos(a), cy+rr*math.Sin(a)
			if i == 0 {
				ring.Move(x, y)
			} else {
				ring.Line(x, y)
			}
		}
		ring.Close()
		g.stroke(ring, g.px, gridCol, nil)
	}
	for i := range n {
		a := -math.Pi/2 + 2*math.Pi*float64(i)/float64(n)
		g.line(cx, cy, cx+r*math.Cos(a), cy+r*math.Sin(a), g.px, gridCol)
		align := 1
		if math.Cos(a) > 0.3 {
			align = 0
		} else if math.Cos(a) < -0.3 {
			align = 2
		}
		g.label(c.categories[i], cx+(r+f*0.5)*math.Cos(a), cy+(r+f*0.5)*math.Sin(a)+f*0.3, f*0.8, align, g.ink, false)
	}
	o := 0.0
	if c.threeD {
		o = f * 0.9 * 0.6
	}
	for j, pts := range series {
		colour := c.series[j].color
		if o > 0 { // the walls of the slab, behind the front face
			for i := range pts {
				a, b := pts[i], pts[(i+1)%len(pts)]
				var w Path
				w.Move(a.a, a.b)
				w.Line(b.a, b.b)
				w.Line(b.a+o, b.b-o)
				w.Line(a.a+o, a.b-o)
				w.Close()
				g.fill(w, shade(colour, 0.65))
			}
		}
		var shape Path
		for i, q := range pts {
			if i == 0 {
				shape.Move(q.a, q.b)
			} else {
				shape.Line(q.a, q.b)
			}
		}
		shape.Close()
		if c.filled {
			g.fill(shape, withAlpha(colour, 0x66))
		}
		g.stroke(shape, f*0.18, col(colour), nil)
		if !c.hideMarkers {
			for _, q := range pts {
				g.circle(q.a, q.b, f*0.28, col(colour), 0)
			}
		}
	}
}

func (g *gfx) polar(c *cht, p bx) {
	f := g.f
	tilt, depth := 1.0, 0.0
	if c.threeD {
		tilt, depth = 0.6, f*1.2
	}
	r := math.Min(p.r-p.l, (p.b-p.t-depth)/tilt)/2 - f*1.4
	cx, cy := (p.l+p.r)/2, (p.t+p.b-depth)/2
	wedges := polarOf(c)
	g.tilted(cy, tilt, func() {
		if depth > 0 {
			for k := 14; k >= 1; k-- {
				g.shifted(depth/tilt*float64(k)/14, func() {
					for _, w := range wedges {
						g.fill(annulus(cx, cy, r*w.radius, 0, deg(w.start), deg(w.sweep)), shade(colourFor(w.index), 0.65))
					}
				})
			}
		}
		for k := 1; k <= 4; k++ {
			g.circle(cx, cy, r*float64(k)/4, gridCol, g.px)
		}
		for _, w := range wedges {
			g.fill(annulus(cx, cy, r*w.radius, 0, deg(w.start), deg(w.sweep)), colourFor(w.index))
		}
	})
	for _, w := range wedges {
		mid := w.start + w.sweep/2
		g.label(c.categories[w.index], cx+(r+f*0.6)*math.Cos(mid), cy+(r+f*0.6)*math.Sin(mid)*tilt+f*0.3, f*0.8, 1, g.ink, false)
	}
}

func (g *gfx) funnel(c *cht, p bx) {
	f := g.f
	cx := (p.l + p.r) / 2
	var s0 series
	if len(c.series) > 0 {
		s0 = c.series[0]
	}
	for _, st := range funnelOf(c, p) {
		var q Path
		q.Move(cx-st.topW/2, st.top)
		q.Line(cx+st.topW/2, st.top)
		q.Line(cx+st.bottomW/2, st.bottom)
		q.Line(cx-st.bottomW/2, st.bottom)
		q.Close()
		g.fill(q, colourFor(st.index))
		if c.threeD { // the right side and the top of each stage
			o := f * 0.9 * 0.6
			tr, br, tl := cx+st.topW/2, cx+st.bottomW/2, cx-st.topW/2
			var side, top Path
			side.Move(tr, st.top)
			side.Line(tr+o, st.top-o)
			side.Line(br+o, st.bottom-o)
			side.Line(br, st.bottom)
			side.Close()
			g.fill(side, shade(colourFor(st.index), 0.7))
			top.Move(tl, st.top)
			top.Line(tl+o, st.top-o)
			top.Line(tr+o, st.top-o)
			top.Line(tr, st.top)
			top.Close()
			g.fill(top, shade(colourFor(st.index), 1.2))
		}
		v, _ := s0.at(st.index)
		name := c.categories[st.index] + "  " + formatNum(v)
		if Width(name, f*0.85, true) > math.Min(st.topW, st.bottomW)*0.9 { // too tight to read inside: put it beside, in ink
			g.label(name, cx+math.Max(st.topW, st.bottomW)/2+f*0.4, (st.top+st.bottom)/2+f*0.3, f*0.85, 0, ARGB(0xFF444444), true)
		} else {
			g.label(name, cx, (st.top+st.bottom)/2+f*0.3, f*0.85, 1, white, true)
		}
	}
}

func (g *gfx) gauge(c *cht, p bx) {
	f := g.f
	dl := gaugeOf(c)
	if dl == nil {
		return
	}
	depth := 0.0
	if c.threeD {
		depth = f
	}
	r := math.Min((p.r-p.l)/2, (p.b-p.t-depth)*0.9)
	cx, cy := (p.l+p.r)/2, (p.t+p.b-depth)/2+r/2
	w := r * 0.22
	valueColour := uint32(colourFor(0))
	if len(c.series) > 0 {
		valueColour = c.series[0].color
	}
	arcPath := func(sweep float64) Path {
		var a Path
		a.Arc(cx, cy, r-w/2, r-w/2, 180, sweep, true)
		return a
	}
	butt := func(a Path, colour Color) { g.c.Path(a, Style{Stroke: colour, Width: w}) }
	if depth > 0 { // the thickness of the dial: the arcs again, lower down and darker
		for k := 30; k >= 1; k-- {
			g.shifted(depth*float64(k)/30, func() {
				butt(arcPath(180), col(shade(0xFFE0E0E0, 0.7)))
				butt(arcPath(180*dl.fraction), col(shade(valueColour, 0.65)))
			})
		}
	}
	butt(arcPath(180), gridCol)
	butt(arcPath(180*dl.fraction), col(valueColour))
	if dl.target != nil {
		a := math.Pi + math.Pi**dl.target
		g.line(cx+(r-w*1.1)*math.Cos(a), cy+(r-w*1.1)*math.Sin(a), cx+(r+w*0.1)*math.Cos(a), cy+(r+w*0.1)*math.Sin(a), f*0.2, g.ink)
	}
	g.label(formatNum(dl.value), cx, cy-r*0.15, f*2, 1, g.ink, true)
	lo, hi := c.gaugeRange()
	g.label(formatNum(lo), cx-r+w/2, cy+f*1.2, f*0.8, 1, g.ink, false)
	g.label(formatNum(hi), cx+r-w/2, cy+f*1.2, f*0.8, 1, g.ink, false)
}

func (g *gfx) sparkline(c *cht, p bx) {
	f := g.f
	if len(c.series) == 0 {
		return
	}
	s := c.series[0]
	one := *c
	one.series = []series{s}
	lo, hi, ok := valueRange(&one, false)
	if !ok {
		return
	}
	sc := niceScale(lo, hi, 3, false)
	pts := linePoints(&one, p, sc, sc)[0]
	colour := s.color
	o := 0.0
	if c.threeD {
		o = f * 0.9 * 0.6
	}
	for _, run := range runs(pts) {
		q := pairs(pts, run)
		edge := polyline(q, c.curve)
		if o > 0 && len(edge) > 1 {
			for k := 0; k+1 < len(edge); k++ {
				g.ribbonQuad(edge[k], edge[k+1], o, shade(colour, 0.6), c.textSize()*0.04)
			}
		}
		var path Path
		addCurve(&path, q, c.curve)
		g.stroke(path, f*0.25, col(colour), nil)
	}
	var have []int
	for i, q := range pts {
		if q.ok {
			have = append(have, i)
		}
	}
	if len(have) > 0 && !c.hideMarkers {
		last := pts[have[len(have)-1]]
		g.circle(last.x, last.y, f*0.4, col(colour), 0)
		hiI, loI := have[0], have[0]
		for _, i := range have {
			if pts[i].y < pts[hiI].y {
				hiI = i // the highest value is the smallest y
			}
			if pts[i].y > pts[loI].y {
				loI = i
			}
		}
		g.circle(pts[loI].x, pts[loI].y, f*0.28, ARGB(downColor), 0) // the lowest value, in red
		g.circle(pts[hiI].x, pts[hiI].y, f*0.28, ARGB(upColor), 0)   // and the highest, in green
	}
}

// ---- timeline and calendar ----

func (g *gfx) timeline(c *cht, p bx) {
	f := g.f
	sc := timelineScale(c)
	axisY := (p.t + p.b) / 2
	events := timelineOf(c, p, sc, func(s string) float64 { return Width(s, f*0.85, false) + f*0.6 })
	g.line(p.l, axisY, p.r, axisY, f*0.14, g.ink)
	for _, t := range axisTicks(sc.lo, sc.hi, 8) {
		x := p.l + sc.fraction(t)*(p.r-p.l)
		if !c.hideGrid {
			g.line(x, p.t, x, p.b, g.px, gridCol)
		}
		g.line(x, axisY-f*0.2, x, axisY+f*0.2, g.px*1.5, g.ink)
		text := formatNum(t)
		if c.dateAxis {
			text = dateLabel(t)
		}
		align := 1
		if x > p.r-f*1.5 {
			align = 2
		}
		g.label(text, x, p.b+f*1.2, f*0.8, align, g.ink, false)
	}
	g.line(p.l, axisY, p.r, axisY, f*0.14, g.ink)
	for _, e := range events {
		if e == nil {
			continue
		}
		colour := colourFor(e.index)
		reach := f*1.4 + float64(e.lane)*f*1.9
		y := axisY + reach
		if e.above {
			y = axisY - reach
		}
		if e.x2 != nil {
			g.rect(bx{e.x, axisY - f*0.25, math.Max(*e.x2, e.x+2), axisY + f*0.25}, withAlpha(colour, 0xAA))
		}
		g.line(e.x, axisY, e.x, y, g.px, col(colour))
		if c.threeD {
			g.ball(e.x, axisY, f*0.4, colour, 0xFF)
		} else {
			g.circle(e.x, axisY, f*0.35, col(colour), 0)
			g.circle(e.x, axisY, f*0.35, white, g.px*1.5)
		}
		ly := y + f*0.95
		if e.above {
			ly = y - f*0.25
		}
		g.label(c.categories[e.index], e.x, ly, f*0.85, 1, g.ink, false)
		if c.showValues {
			if v, ok := c.series[0].at(e.index); ok {
				text := formatNum(v)
				if c.dateAxis {
					text = dateLabel(v)
				}
				vy := y + f*1.75
				if e.above {
					vy = y - f*1.1
				}
				g.label(text, e.x, vy, f*0.65, 1, mutedCol, false)
			}
		}
	}
	g.markerLine(c, p, sc, c.dateAxis)
}

func (g *gfx) calendar(c *cht, p bx) {
	f := g.f
	cal := calendarOf(c, p)
	if cal == nil {
		return
	}
	left, top := p.l+f*2.6, p.t+f*1.6
	for _, rn := range []struct {
		row  int
		name string
	}{{0, "Mon"}, {2, "Wed"}, {4, "Fri"}} {
		g.label(rn.name, left-f*0.3, top+cal.cell*(float64(rn.row)+0.5)+f*0.25, f*0.65, 2, mutedCol, false)
	}
	for _, m := range cal.months {
		g.label(m.name, left+cal.cell*float64(m.col), top-f*0.35, f*0.75, 0, g.ink, false)
	}
	d := 0.0
	if c.threeD {
		d = math.Min(f*0.9, cal.cell*0.5)
	}
	for _, day := range cal.days {
		b := day.box
		if !day.has {
			g.rect(b, 0xFFF0F0F0)
			continue
		}
		g.box3d(b, heatColour(c, day.t), d*(0.25+0.75*day.t))
		if c.showValues && cal.cell > f*1.6 {
			tc := black
			if day.t > 0.55 {
				tc = white
			}
			g.label(formatNum(day.value), (b.l+b.r)/2, (b.t+b.b)/2+f*0.25, f*0.6, 1, tc, false)
		}
	}
}

// ---- function graph ----

func (g *gfx) function(c *cht, p bx) {
	f := g.f
	x0, x1 := functionX(c)
	y0, y1 := functionY(c)
	sx := func(x float64) float64 { return p.l + (x-x0)/(x1-x0)*(p.r-p.l) }
	sy := func(y float64) float64 { return p.b - (y-y0)/(y1-y0)*(p.b-p.t) }
	xAxisY, yAxisX := p.b, p.l // axes cross at zero when it is on show, otherwise sit on the edge
	if y0 <= 0 && y1 >= 0 {
		xAxisY = sy(0)
	}
	if x0 <= 0 && x1 >= 0 {
		yAxisX = sx(0)
	}
	for _, t := range axisTicks(x0, x1, 7) {
		if !c.hideGrid {
			g.line(sx(t), p.t, sx(t), p.b, g.px, gridCol)
		}
		if t != 0 || yAxisX == p.l {
			g.label(formatNum(t), sx(t), xAxisY+f*1.1, f*0.7, 1, g.ink, false)
		}
	}
	for _, t := range axisTicks(y0, y1, 7) {
		if !c.hideGrid {
			g.line(p.l, sy(t), p.r, sy(t), g.px, gridCol)
		}
		if t != 0 || xAxisY == p.b {
			g.label(formatNum(t), yAxisX-f*0.3, sy(t)+f*0.25, f*0.7, 2, g.ink, false)
		}
	}
	g.line(p.l, xAxisY, p.r, xAxisY, g.px*1.5, g.ink)
	g.line(yAxisX, p.t, yAxisX, p.b, g.px*1.5, g.ink)
	g.c.Save()
	extra := 0.0
	if c.threeD {
		extra = f
	}
	g.c.Clip(p.l, p.t, p.r-p.l+extra, p.b-p.t)
	o := 0.0
	if c.threeD {
		o = f * 0.5 * 0.6
	}
	for j, pieces := range curvesOf(c, p) {
		colour := c.series[j].color
		for _, piece := range pieces {
			if o > 0 {
				for k := 0; k+1 < len(piece); k++ {
					g.ribbonQuad(piece[k], piece[k+1], o, shade(colour, 0.6), c.textSize()*0.04)
				}
			}
			var path Path
			for k, q := range piece {
				if k == 0 {
					path.Move(q.a, q.b)
				} else {
					path.Line(q.a, q.b)
				}
			}
			g.stroke(path, f*0.2, col(colour), nil)
		}
	}
	g.c.Restore()
}

// ---- legend ----

func (g *gfx) legend(c *cht, box bx, column bool) {
	f := g.f
	if c.kind == kMap {
		g.mapRamp(c, box, column)
		return
	}
	names := legendNames(c)
	var colours []uint32
	switch c.kind {
	case kPie, kDonut, kPolar, kFunnel:
		for i := range c.categories {
			colours = append(colours, colourFor(i))
		}
	case kTree:
		for i := range names {
			colours = append(colours, colourFor(i))
		}
	default:
		for _, s := range c.series {
			colours = append(colours, s.color)
		}
	}
	names = names[:min(len(names), len(colours))]
	if len(names) == 0 {
		return
	}
	sw := f * 0.8
	size := f * 0.9
	if column {
		// One name under another, the column centred on the plot's height, names cut short to fit its width.
		row := f * 1.4
		fit := max(1, min(len(names), int((box.b-box.t)/row)))
		y := (box.t+box.b)/2 - row*float64(fit)/2 + row/2
		for k := range fit {
			g.rect(bx{box.l, y - sw/2, box.l + sw, y + sw/2}, colours[k])
			g.label(fitted(names[k], box.r-box.l-sw-f*0.4, size), box.l+sw+f*0.4, y+f*0.3, size, 0, g.ink, false)
			y += row
		}
		return
	}
	widths := make([]float64, len(names))
	for i, n := range names {
		widths[i] = Width(n, size, false)
	}
	cap := legendCap(widths, box.r-box.l, sw+f*1.6, f*2)
	total := 0.0
	for _, w := range widths {
		total += sw + f*0.4 + math.Min(w, cap) + f*1.2
	}
	x := math.Max((box.l+box.r)/2-total/2, box.l)
	y := (box.t + box.b) / 2
	for k, name := range names {
		w := sw + f*0.4 + math.Min(widths[k], cap) + f*1.2
		if x+w > box.r+f { // no room for the rest, even cut short
			break
		}
		g.rect(bx{x, y - sw/2, x + sw, y + sw/2}, colours[k])
		g.label(fitted(name, cap, size), x+sw+f*0.4, y+f*0.3, size, 0, g.ink, false)
		x += w
	}
}

// legendCap is the widest a name in a legend row may be so that all of them fit in room, each also taking extra for
// its swatch and gaps: the long names are cut to one length and the short ones stay whole. It is never below least
// (with too many names for that, the ones that do not fit are left off).
func legendCap(widths []float64, room, extra, least float64) float64 {
	sum := 0.0
	for _, w := range widths {
		sum += w + extra
	}
	if sum <= room || len(widths) == 0 {
		return math.Inf(1)
	}
	sorted := append([]float64(nil), widths...)
	sort.Float64s(sorted)
	used := 0.0 // the names shorter than the cap, whole
	for i, w := range sorted {
		left := len(sorted) - i
		cap := (room - used - float64(len(sorted))*extra) / float64(left)
		if cap <= w {
			return math.Max(cap, least)
		}
		used += w
	}
	return math.Max(sorted[len(sorted)-1], least)
}
