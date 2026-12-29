package inkdraw

import (
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"styli/core/internal/ink/inkpb"
)

// The numbers behind a chart: a port of ChartMaths in Chart.kt (axis scales, where bars, points, slices and the rest go),
// so a chart is laid out as it is on the tablet. Values are in the chart's own frame, its box's top left being (0, 0).

type K = inkpb.ChartKind

const (
	kBar       = inkpb.ChartKind_CHART_BAR
	kLine      = inkpb.ChartKind_CHART_LINE
	kPie       = inkpb.ChartKind_CHART_PIE
	kArea      = inkpb.ChartKind_CHART_AREA
	kDonut     = inkpb.ChartKind_CHART_DONUT
	kRadar     = inkpb.ChartKind_CHART_RADAR
	kPolar     = inkpb.ChartKind_CHART_POLAR
	kFunnel    = inkpb.ChartKind_CHART_FUNNEL
	kWaterfall = inkpb.ChartKind_CHART_WATERFALL
	kCombo     = inkpb.ChartKind_CHART_COMBO
	kGauge     = inkpb.ChartKind_CHART_GAUGE
	kSpark     = inkpb.ChartKind_CHART_SPARKLINE
	kCandle    = inkpb.ChartKind_CHART_CANDLESTICK
	kScatter   = inkpb.ChartKind_CHART_SCATTER
	kBubble    = inkpb.ChartKind_CHART_BUBBLE
	kHist      = inkpb.ChartKind_CHART_HISTOGRAM
	kBox       = inkpb.ChartKind_CHART_BOXPLOT
	kHeat      = inkpb.ChartKind_CHART_HEATMAP
	kTree      = inkpb.ChartKind_CHART_TREEMAP
	kGantt     = inkpb.ChartKind_CHART_GANTT
	kSankey    = inkpb.ChartKind_CHART_SANKEY
	kSun       = inkpb.ChartKind_CHART_SUNBURST
	kTimeline  = inkpb.ChartKind_CHART_TIMELINE
	kCalendar  = inkpb.ChartKind_CHART_CALENDAR
	kFunction  = inkpb.ChartKind_CHART_FUNCTION
	kMap       = inkpb.ChartKind_CHART_MAP
)

type bx struct{ l, t, r, b float64 }

// series is a chart's series: one value per category in thousandths, and the categories it has none for.
type series struct {
	name              string
	color             uint32
	values            []int64
	missing           map[int]bool
	kind              K
	secondary, trend  bool
	xs, sizes, errors []int64
	expr              string
}

func (s series) at(i int) (float64, bool) {
	if s.missing[i] || i < 0 || i >= len(s.values) {
		return 0, false
	}
	return float64(s.values[i]) / 1000, true
}

func (s series) errAt(i int) float64 {
	if s.missing[i] || i < 0 || i >= len(s.errors) || s.errors[i] <= 0 {
		return 0
	}
	return float64(s.errors[i]) / 1000
}

func (s series) xAt(i int) (float64, bool) {
	if s.missing[i] || i < 0 || i >= len(s.xs) {
		return 0, false
	}
	return float64(s.xs[i]) / 1000, true
}

func (s series) sizeAt(i int) (float64, bool) {
	if s.missing[i] || i < 0 || i >= len(s.sizes) {
		return 0, false
	}
	return float64(s.sizes[i]) / 1000, true
}

type cht struct {
	kind                          K
	w, h                          float64
	title                         string
	categories                    []string
	series                        []series
	xLabel, yLabel                string
	hideLegend, hideGrid, stacked bool
	textColor                     uint32
	fontSize                      float64
	horizontal, percent           bool
	curve                         inkpb.ChartCurve
	hideMarkers                   bool
	hole                          int
	filled, threeD                bool
	totals                        map[int]bool
	showValues                    bool
	gaugeMin, gaugeMax            int64
	pyramid, dateAxis             bool
	groups                        []string
	bins                          int
	binWidth                      int64
	hideOutliers, showMean        bool
	marker                        int64
	heatLow, heatHigh             uint32
	xMin, xMax, yMin, yMax        int64
	legendPos                     inkpb.LegendPos
	mapName                       string
}

func newChart(m *inkpb.ChartSet) *cht {
	c := &cht{kind: m.Kind, w: float64(m.Width), h: float64(m.Height), title: m.Title, categories: m.Categories, xLabel: m.XLabel, yLabel: m.YLabel,
		hideLegend: m.HideLegend, hideGrid: m.HideGrid, stacked: m.Stacked, textColor: m.TextColor, fontSize: float64(m.FontSize),
		horizontal: m.Horizontal, percent: m.Percent, curve: m.Curve, hideMarkers: m.HideMarkers, hole: int(m.Hole), filled: m.Filled, threeD: m.ThreeD,
		totals: map[int]bool{}, showValues: m.ShowValues, gaugeMin: m.GaugeMin, gaugeMax: m.GaugeMax, pyramid: m.Pyramid, dateAxis: m.DateAxis,
		groups: m.Groups, bins: int(m.Bins), binWidth: m.BinWidth, hideOutliers: m.HideOutliers, showMean: m.ShowMean, marker: m.Marker,
		heatLow: m.HeatLow, heatHigh: m.HeatHigh, xMin: m.XMin, xMax: m.XMax, yMin: m.YMin, yMax: m.YMax,
		legendPos: m.LegendPos, mapName: m.Map}
	for _, t := range m.Totals {
		c.totals[int(t)] = true
	}
	for _, s := range m.Series {
		out := series{name: s.Name, color: s.Color, values: s.Values, missing: map[int]bool{}, kind: s.Kind, secondary: s.Secondary, trend: s.Trendline,
			xs: s.Xs, sizes: s.Sizes, errors: s.Errors, expr: s.Expr}
		for _, i := range s.Missing {
			out.missing[int(i)] = true
		}
		c.series = append(c.series, out)
	}
	return c
}

func (c *cht) textSize() float64 {
	if c.fontSize > 0 {
		return c.fontSize
	}
	return c.h / 24
}

func (c *cht) holeFraction() float64 {
	if c.hole >= 1 && c.hole <= 90 {
		return float64(c.hole) / 100
	}
	return 0.55
}

func (c *cht) gaugeRange() (float64, float64) {
	if c.gaugeMax > c.gaugeMin {
		return float64(c.gaugeMin) / 1000, float64(c.gaugeMax) / 1000
	}
	return 0, 100
}

// kindOf is how series s is drawn: its own kind in a combo, otherwise what the chart is.
func (c *cht) kindOf(s series) K {
	if c.kind == kCombo {
		return s.kind
	}
	return c.kind
}

// palette is the colours of series and slices that were given none (0xAARRGGBB).
var palette = []uint32{0xFF1565C0, 0xFFC62828, 0xFF2E7D32, 0xFFEF6C00, 0xFF4527A0, 0xFF00838F, 0xFFAD1457, 0xFF616161}

func colourFor(i int) uint32 { return palette[i%len(palette)] }

const (
	upColor    = 0xFF2E7D32
	downColor  = 0xFFC62828
	totalColor = 0xFF1565C0
)

type scale struct{ lo, hi, step float64 }

func (s scale) ticks() []float64 {
	n := int(math.Floor((s.hi-s.lo)/s.step + 0.5))
	out := make([]float64, 0, n+1)
	for i := 0; i <= n; i++ {
		out = append(out, s.lo+float64(i)*s.step)
	}
	return out
}

func (s scale) fraction(v float64) float64 {
	if s.hi == s.lo {
		return 0
	}
	return (v - s.lo) / (s.hi - s.lo)
}

func nice(x float64) float64 {
	e := math.Floor(math.Log10(x))
	f := x / math.Pow(10, e)
	switch {
	case f <= 1:
		f = 1
	case f <= 2:
		f = 2
	case f <= 5:
		f = 5
	default:
		f = 10
	}
	return f * math.Pow(10, e)
}

func niceScale(lo, hi float64, maxTicks int, zero bool) scale {
	if zero {
		lo, hi = math.Min(lo, 0), math.Max(hi, 0)
	}
	if hi-lo < 1e-12 {
		lo, hi = lo-1, hi+1
	}
	step := nice((hi - lo) / float64(max(1, maxTicks-1)))
	return scale{math.Floor(lo/step+1e-9) * step, math.Ceil(hi/step-1e-9) * step, step}
}

func hasAxes(k K) bool {
	switch k {
	case kPie, kDonut, kRadar, kPolar, kFunnel, kGauge, kSpark, kTree, kSankey, kSun, kCalendar, kMap:
		return false
	}
	return true
}

func jround(x float64) float64 { return math.Floor(x + 0.5) }

// effective is the chart as its values are drawn: a 100% stack turns each category's values into shares of 100, and a
// population pyramid puts the first series to the left of zero.
func effective(c0 *cht) *cht {
	e := *c0
	if c0.percent && (c0.kind == kBar || c0.kind == kArea) {
		n := len(c0.categories)
		totals := make([]float64, n)
		for i := range n {
			for _, s := range c0.series {
				if v, ok := s.at(i); ok {
					totals[i] += math.Abs(v)
				}
			}
		}
		e.stacked = true
		e.series = nil
		for _, s := range c0.series {
			vals := make([]int64, n)
			for i := range n {
				if totals[i] != 0 {
					v, _ := s.at(i)
					vals[i] = int64(jround(v / totals[i] * 100000))
				}
			}
			s.values = vals
			e.series = append(e.series, s)
		}
	}
	if c0.pyramid && c0.kind == kBar {
		e.horizontal, e.stacked = true, true
		var ser []series
		for i, s := range e.series {
			vals := make([]int64, len(s.values))
			for j, v := range s.values {
				if i == 0 {
					vals[j] = -absI(v)
				} else {
					vals[j] = absI(v)
				}
			}
			s.values = vals
			ser = append(ser, s)
		}
		e.series = ser
	}
	return &e
}

func absI(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}

func (c *cht) stackable(s series) bool {
	k := c.kindOf(s)
	if !c.stacked || (k != kBar && k != kArea) {
		return false
	}
	if c.kind == kCombo {
		hasArea, hasBar := false, false
		for _, o := range c.series {
			hasArea = hasArea || o.kind == kArea
			hasBar = hasBar || o.kind == kBar
		}
		if hasArea && hasBar {
			return false
		}
	}
	return true
}

type pair struct{ a, b float64 }

// waterfallLevels: for each category the level before and after it (a total starts at zero and ends at the running level).
func waterfallLevels(c *cht) []pair {
	if len(c.series) == 0 {
		return nil
	}
	s := c.series[0]
	run := 0.0
	out := make([]pair, len(c.categories))
	for i := range c.categories {
		if c.totals[i] {
			out[i] = pair{0, run}
		} else {
			from := run
			v, _ := s.at(i)
			run += v
			out[i] = pair{from, run}
		}
	}
	return out
}

// valueRange is the smallest and largest value the (primary or secondary) axis must show; ok is false with no value at all.
func valueRange(c0 *cht, secondary bool) (lo, hi float64, ok bool) {
	c := effective(c0)
	if c.kind == kWaterfall {
		lv := waterfallLevels(c)
		if len(lv) == 0 {
			return 0, 0, false
		}
		lo, hi = 0, 0
		for _, p := range lv {
			lo, hi = math.Min(lo, math.Min(p.a, p.b)), math.Max(hi, math.Max(p.a, p.b))
		}
		return lo, hi, true
	}
	lo, hi = math.MaxFloat64, -math.MaxFloat64
	for i := range c.categories {
		pos, neg, stack := 0.0, 0.0, false
		for _, s := range c.series {
			if c.kind == kCombo && s.secondary != secondary {
				continue
			}
			v, has := s.at(i)
			if !has {
				continue
			}
			ok = true
			if c.stackable(s) {
				stack = true
				if v >= 0 {
					pos += v
				} else {
					neg += v
				}
			} else {
				e := s.errAt(i)
				lo, hi = math.Min(lo, v-e), math.Max(hi, v+e)
			}
		}
		if stack {
			lo, hi = math.Min(lo, math.Min(neg, 0)), math.Max(hi, math.Max(pos, 0))
		}
	}
	return lo, hi, ok
}

// scaleFor is the axis for c (bars, areas and waterfalls always include zero, lines need not); a 100% stack runs 0 to 100.
func scaleFor(c *cht, secondary bool) scale {
	if c.percent && (c.kind == kBar || c.kind == kArea) {
		return niceScale(0, 100, 6, true)
	}
	lo, hi, ok := valueRange(c, secondary)
	if !ok {
		lo, hi = 0, 1
	}
	zero := c.kind == kBar || c.kind == kArea || c.kind == kWaterfall || c.kind == kCombo
	return niceScale(lo, hi, 6, zero)
}

type layout struct {
	plot                          bx
	title, legend, xLabel, yLabel *bx
	legendSide                    bool    // the legend is a column beside the plot (left or right), not a row
	slant                         float64 // room below the plot for category names written on a slant; zero when they fit flat
}

// hasLegend is whether c shows a legend: names for the kinds that list them, a colour ramp for a map.
func hasLegend(c *cht) bool {
	return !c.hideLegend && (len(legendNames(c)) > 0 || c.kind == kMap)
}

// legendWidth is how wide a legend beside the plot is: enough for the longest name (a guess from its length, so the
// tablet and the core agree), but no more than three tenths of the chart.
func legendWidth(c *cht) float64 {
	f := c.textSize()
	if c.kind == kMap {
		return math.Min(c.w*0.3, f*5.5)
	}
	longest := 1
	for _, n := range legendNames(c) {
		longest = max(longest, len([]rune(n)))
	}
	return math.Min(c.w*0.3, float64(longest)*f*0.5+f*2.6)
}

// sideRoom is how wide the names down the side of sideways bars, a Gantt chart or a heatmap may be.
func sideRoom(c *cht) float64 {
	f := c.textSize()
	longest := 1
	for _, n := range c.categories {
		longest = max(longest, len([]rune(n)))
	}
	return math.Min(c.w*0.3, float64(longest)*f*0.5+f*0.6)
}

// namesUnder is whether the category names go along the bottom, one under each slot (the kinds axesChart draws upright).
func namesUnder(c *cht) bool {
	switch c.kind {
	case kBar:
		return !c.horizontal && !c.pyramid
	case kLine, kArea, kWaterfall, kCombo, kCandle:
		return true
	}
	return false
}

func legendNames(c *cht) []string {
	switch c.kind {
	case kPie, kDonut, kPolar, kFunnel:
		return c.categories
	case kGauge, kWaterfall, kCandle, kSpark, kHist, kBox, kHeat, kGantt, kSankey, kSun, kTimeline, kCalendar, kMap:
		return nil
	case kTree:
		seen := map[string]bool{}
		var out []string
		for _, g := range c.groups {
			if len(trimSpace(g)) > 0 && !seen[g] {
				seen[g] = true
				out = append(out, g)
			}
		}
		return out
	}
	out := make([]string, len(c.series))
	for i, s := range c.series {
		out[i] = s.name
	}
	return out
}

func trimSpace(s string) string {
	for len(s) > 0 && (s[0] == ' ' || s[0] == '\t' || s[0] == '\n') {
		s = s[1:]
	}
	for len(s) > 0 && (s[len(s)-1] == ' ' || s[len(s)-1] == '\t' || s[len(s)-1] == '\n') {
		s = s[:len(s)-1]
	}
	return s
}

// layoutOf lays the parts out for a box of w by h: a title on top, the legend where it was put (underneath unless
// said otherwise), the axis labels, numbers down the side and category names underneath (on a slant when they would
// not fit flat).
func layoutOf(c *cht) layout {
	w, h := c.w, c.h
	f := c.textSize()
	pad := f * 0.6
	d3 := 0.0
	if c.threeD {
		d3 = f * 0.9
	}
	if c.kind == kSpark {
		return layout{plot: bx{pad, pad + d3, math.Max(pad+1, w-pad-d3), math.Max(pad+1, h-pad)}}
	}
	top, bottom, left, right := pad, h-pad, pad, w-pad
	var l layout
	if trimSpace(c.title) != "" {
		l.title = &bx{pad, top, right, top + f*1.8}
		top += f * 2
	}
	legL := 0.0
	if hasLegend(c) {
		switch c.legendPos {
		case inkpb.LegendPos_LEGEND_TOP:
			l.legend = &bx{pad, top, right, top + f*1.6}
			top += f * 1.9
		case inkpb.LegendPos_LEGEND_LEFT:
			l.legendSide = true
			legL = left
			left += legendWidth(c) + f*0.6
		case inkpb.LegendPos_LEGEND_RIGHT:
			l.legendSide = true
			right -= legendWidth(c)
			legL = right
			right -= f * 0.6
		default:
			l.legend = &bx{pad, bottom - f*1.6, right, bottom}
			bottom -= f * 1.9
		}
	}
	axes := hasAxes(c.kind)
	if axes && trimSpace(c.xLabel) != "" {
		l.xLabel = &bx{left, bottom - f*1.4, right, bottom}
		bottom -= f * 1.6
	}
	if axes && trimSpace(c.yLabel) != "" {
		l.yLabel = &bx{left, top, left + f*1.4, bottom}
		left += f * 1.6
	}
	if c.threeD && (axes || c.kind == kRadar || c.kind == kFunnel || c.kind == kTree || c.kind == kSankey || c.kind == kCalendar || c.kind == kMap) {
		top += d3
		right -= d3
	}
	if axes {
		sideBars := (c.horizontal && c.kind == kBar) || c.kind == kGantt || c.kind == kHeat
		switch {
		case c.kind == kTimeline:
		case sideBars:
			left += sideRoom(c)
		default:
			left += f * 3.6
		}
		if c.kind == kCombo {
			for _, s := range c.series {
				if s.secondary {
					right -= f * 3.6
					break
				}
			}
		}
		under := f * 1.6 // the category names (or, for sideways bars, the numbers) underneath
		if n := len(c.categories); namesUnder(c) && n > 1 {
			longest := 0
			for _, s := range c.categories {
				longest = max(longest, len([]rune(s)))
			}
			// About how wide the longest name is (a guess from its length, so the tablet and the core agree), against its slot.
			wide := float64(longest) * f * 0.8 * 0.55
			if wide > (right-left)/float64(n)*0.95 {
				if room := math.Min(h*0.3, wide*0.71+f*0.9); room > under {
					l.slant = room
					under = room
				}
			}
		}
		bottom -= under
	}
	l.plot = bx{left, top, math.Max(left+1, right), math.Max(top+1, bottom)}
	if l.legendSide {
		l.legend = &bx{legL, l.plot.t, legL + legendWidth(c), l.plot.b}
	}
	return l
}

func yOf(p bx, s scale, v float64) float64 { return p.b - s.fraction(v)*(p.b-p.t) }
func xOf(p bx, s scale, v float64) float64 { return p.l + s.fraction(v)*(p.r-p.l) }

// bars is, for each series and category, the bar's box (nil where the series has no value or is not a bar).
func barsOf(c0 *cht, p bx, sc, sc2 scale) [][]*bx {
	c := effective(c0)
	n, m := len(c.categories), len(c.series)
	if n*m > maxChartCells { // as in heatCells: sizes from the page
		n = 0
	}
	out := make([][]*bx, m)
	for i := range out {
		out[i] = make([]*bx, n)
	}
	var barIdx []int
	for j, s := range c.series {
		if c.kindOf(s) == kBar {
			barIdx = append(barIdx, j)
		}
	}
	if n == 0 || len(barIdx) == 0 {
		return out
	}
	side := c.horizontal && c.kind == kBar
	span := p.r - p.l
	if side {
		span = p.b - p.t
	}
	slot := span / float64(n)
	inner := slot * 0.8
	stack := c.stacked
	if stack && c.kind == kCombo {
		for _, s := range c.series {
			if s.kind == kArea {
				stack = false
			}
		}
	}
	pos := func(s scale, v float64) float64 {
		if side {
			return xOf(p, s, v)
		}
		return yOf(p, s, v)
	}
	rect := func(a0, a1, va, vb float64) *bx {
		if side {
			return &bx{math.Min(va, vb), a0, math.Max(va, vb), a1}
		}
		return &bx{a0, math.Min(va, vb), a1, math.Max(va, vb)}
	}
	for i := range n {
		origin := p.l
		if side {
			origin = p.t
		}
		start := origin + slot*float64(i) + (slot-inner)/2
		posSum, negSum := 0.0, 0.0
		for k, j := range barIdx {
			s := c.series[j]
			sc0 := sc
			if s.secondary {
				sc0 = sc2
			}
			v, ok := s.at(i)
			if !ok {
				continue
			}
			if stack {
				from := negSum
				if v >= 0 {
					from = posSum
				}
				to := from + v
				if v >= 0 {
					posSum = to
				} else {
					negSum = to
				}
				out[j][i] = rect(start, start+inner, pos(sc0, from), pos(sc0, to))
			} else {
				w := inner / float64(len(barIdx))
				out[j][i] = rect(start+w*float64(k), start+w*float64(k+1), pos(sc0, 0), pos(sc0, v))
			}
		}
	}
	return out
}

type stepBar struct {
	box   bx
	kind  int // 0 up, 1 down, 2 total
	level float64
}

func waterfallBars(c *cht, p bx, sc scale) []stepBar {
	n := len(c.categories)
	if n == 0 {
		return nil
	}
	slot := (p.r - p.l) / float64(n)
	inner := slot * 0.8
	var s series
	if len(c.series) > 0 {
		s = c.series[0]
	}
	var out []stepBar
	for i, lv := range waterfallLevels(c) {
		left := p.l + slot*float64(i) + (slot-inner)/2
		ya, yb := yOf(p, sc, lv.a), yOf(p, sc, lv.b)
		kind := 1
		if v, _ := s.at(i); v >= 0 {
			kind = 0
		}
		if c.totals[i] {
			kind = 2
		}
		out = append(out, stepBar{bx{left, math.Min(ya, yb), left + inner, math.Max(ya, yb)}, kind, lv.b})
	}
	return out
}

type ptn struct {
	x, y float64
	ok   bool
}

// linePoints is, for each series, its point in every category (the middle of the slot; !ok where it has no value).
func linePoints(c0 *cht, p bx, sc, sc2 scale) [][]ptn {
	c := effective(c0)
	n := len(c.categories)
	if n*len(c.series) > maxChartCells {
		n = 0
	}
	slot := 0.0
	if n > 0 {
		slot = (p.r - p.l) / float64(n)
	}
	out := make([][]ptn, len(c.series))
	for k, s := range c.series {
		sc0 := sc
		if s.secondary {
			sc0 = sc2
		}
		for i := range n {
			if v, ok := s.at(i); ok {
				out[k] = append(out[k], ptn{p.l + slot*(float64(i)+0.5), yOf(p, sc0, v), true})
			} else {
				out[k] = append(out[k], ptn{})
			}
		}
	}
	return out
}

type band struct{ top, bottom []ptn }

// areas is, for each series drawn as an area, its band: from zero, or stacked on the series below it. Others get nil.
func areasOf(c0 *cht, p bx, sc, sc2 scale) []*band {
	c := effective(c0)
	n := len(c.categories)
	slot := 0.0
	if n > 0 {
		slot = (p.r - p.l) / float64(n)
	}
	areaCount := 0
	for _, s := range c.series {
		if c.kindOf(s) == kArea {
			areaCount++
		}
	}
	stack := c.stacked && areaCount > 0 && c.kind != kCombo
	base := make([]float64, n)
	out := make([]*band, len(c.series))
	for k, s := range c.series {
		if c.kindOf(s) != kArea {
			continue
		}
		sc0 := sc
		if s.secondary {
			sc0 = sc2
		}
		b := &band{}
		for i := range n {
			x := p.l + slot*(float64(i)+0.5)
			v, ok := s.at(i)
			if stack {
				b.bottom = append(b.bottom, ptn{x, yOf(p, sc0, base[i]), true})
				base[i] += v
				b.top = append(b.top, ptn{x, yOf(p, sc0, base[i]), true})
			} else if !ok {
				b.bottom, b.top = append(b.bottom, ptn{}), append(b.top, ptn{})
			} else {
				b.bottom, b.top = append(b.bottom, ptn{x, yOf(p, sc0, 0), true}), append(b.top, ptn{x, yOf(p, sc0, v), true})
			}
		}
		out[k] = b
	}
	return out
}

type cubic struct{ x0, y0, c1x, c1y, c2x, c2y, x1, y1 float64 }

// smooth is a curve through pts (Catmull-Rom, so it passes through every point and does not loop back on itself).
func smooth(pts []pair) []cubic {
	var out []cubic
	for i := 0; i+1 < len(pts); i++ {
		p0, p1, p2, p3 := pts[max(0, i-1)], pts[i], pts[i+1], pts[min(len(pts)-1, i+2)]
		out = append(out, cubic{p1.a, p1.b, p1.a + (p2.a-p0.a)/6, p1.b + (p2.b-p0.b)/6, p2.a - (p3.a-p1.a)/6, p2.b - (p3.b-p1.b)/6, p2.a, p2.b})
	}
	return out
}

// steps is pts as a stepped line: across to the next x at the old height, then up or down.
func steps(pts []pair) []pair {
	var out []pair
	for i, q := range pts {
		if i > 0 {
			out = append(out, pair{q.a, pts[i-1].b})
		}
		out = append(out, q)
	}
	return out
}

// trend is the straight line of best fit through the series' values against the category numbers: slope, intercept.
func trend(s series, n int) (slope, icpt float64, ok bool) {
	var xs, ys []float64
	for i := range n {
		if v, has := s.at(i); has {
			xs, ys = append(xs, float64(i)), append(ys, v)
		}
	}
	if len(xs) < 2 {
		return 0, 0, false
	}
	mx, my := mean(xs), mean(ys)
	sxx, sxy := 0.0, 0.0
	for i := range xs {
		sxx += (xs[i] - mx) * (xs[i] - mx)
		sxy += (xs[i] - mx) * (ys[i] - my)
	}
	if sxx == 0 {
		return 0, 0, false
	}
	slope = sxy / sxx
	return slope, my - slope*mx, true
}

func mean(v []float64) float64 {
	s := 0.0
	for _, x := range v {
		s += x
	}
	return s / float64(len(v))
}

func sortedCopy(v []float64) []float64 {
	o := append([]float64(nil), v...)
	sort.Float64s(o)
	return o
}

// ---- candles, pies, polar, radar, funnel, gauge ----

type candle struct {
	x, open, high, low, close float64
	up                        bool
	w                         float64
}

// candlesOf are the candles from the series in order open, high, low, close; a category missing any of the four has none.
func candlesOf(c *cht, p bx, sc scale) []*candle {
	n := len(c.categories)
	out := make([]*candle, n)
	if len(c.series) < 4 || n == 0 {
		return out
	}
	slot := (p.r - p.l) / float64(n)
	for i := range n {
		var v [4]float64
		ok := true
		for k := range 4 {
			var has bool
			if v[k], has = c.series[k].at(i); !has {
				ok = false
			}
		}
		if ok {
			out[i] = &candle{p.l + slot*(float64(i)+0.5), yOf(p, sc, v[0]), yOf(p, sc, v[1]), yOf(p, sc, v[2]), yOf(p, sc, v[3]), v[3] >= v[0], slot * 0.5}
		}
	}
	return out
}

type slice struct {
	index               int
	start, sweep, share float64
}

// pieOf are the slices of the first series: only positive values count. Empty if the total is zero.
func pieOf(c *cht) []slice {
	if len(c.series) == 0 {
		return nil
	}
	s := c.series[0]
	vals := make([]float64, len(c.categories))
	total := 0.0
	for i := range vals {
		if v, ok := s.at(i); ok && v > 0 {
			vals[i] = v
			total += v
		}
	}
	if total <= 0 {
		return nil
	}
	a := -math.Pi / 2
	var out []slice
	for i, v := range vals {
		if v > 0 {
			sl := slice{i, a, v / total * 2 * math.Pi, v / total}
			a += sl.sweep
			out = append(out, sl)
		}
	}
	return out
}

type wedge struct {
	index        int
	start, sweep float64
	radius       float64
}

func polarOf(c *cht) []wedge {
	if len(c.series) == 0 || len(c.categories) == 0 {
		return nil
	}
	s, n := c.series[0], len(c.categories)
	big := 0.0
	for i := range n {
		v, _ := s.at(i)
		big = math.Max(big, v)
	}
	if big <= 0 {
		return nil
	}
	sweep := 2 * math.Pi / float64(n)
	out := make([]wedge, n)
	for i := range n {
		v, _ := s.at(i)
		out[i] = wedge{i, -math.Pi/2 + sweep*float64(i), sweep, math.Max(0, v) / big}
	}
	return out
}

// radarOf is a radar's scale and, for each series, a point on every category's spoke at the value's distance from the middle.
func radarOf(c *cht, cx, cy, r float64) (scale, [][]pair) {
	n := len(c.categories)
	lo, hi, ok := valueRange(c, false)
	if !ok {
		lo, hi = 0, 1
	}
	sc := niceScale(lo, hi, 5, true)
	out := make([][]pair, len(c.series))
	for k, s := range c.series {
		for i := range n {
			a := -math.Pi/2 + 2*math.Pi*float64(i)/float64(n)
			v, has := s.at(i)
			if !has {
				v = sc.lo
			}
			d := r * sc.fraction(v)
			out[k] = append(out[k], pair{cx + d*math.Cos(a), cy + d*math.Sin(a)})
		}
	}
	return sc, out
}

type stage struct {
	index         int
	top, bottom   float64
	topW, bottomW float64
}

func funnelOf(c *cht, p bx) []stage {
	if len(c.series) == 0 {
		return nil
	}
	s, n := c.series[0], len(c.categories)
	vals := make([]float64, n)
	big := 0.0
	for i := range n {
		v, _ := s.at(i)
		vals[i] = math.Max(0, v)
		big = math.Max(big, vals[i])
	}
	if n == 0 || big <= 0 {
		return nil
	}
	w, h := p.r-p.l, (p.b-p.t)/float64(n)
	out := make([]stage, n)
	for i, v := range vals {
		next := v * 0.7
		if i+1 < n {
			next = vals[i+1]
		}
		out[i] = stage{i, p.t + h*float64(i), p.t + h*float64(i+1) - h*0.06, w * v / big, w * next / big}
	}
	return out
}

type dial struct {
	value, fraction float64
	target          *float64
}

func gaugeOf(c *cht) *dial {
	if len(c.series) == 0 {
		return nil
	}
	s := c.series[0]
	v, ok := s.at(0)
	if !ok {
		return nil
	}
	lo, hi := c.gaugeRange()
	f := func(x float64) float64 { return math.Min(1, math.Max(0, (x-lo)/(hi-lo))) }
	d := &dial{value: v, fraction: f(v)}
	if t, ok := s.at(1); ok {
		ft := f(t)
		d.target = &ft
	}
	return d
}

// ---- scatter and bubble ----

type dot struct {
	x, y, r float64
	index   int
}

// scatterScales are the scales along the bottom and up the side for the points (neither needs to include zero).
func scatterScales(c *cht) (scale, scale) {
	var xs, ys []float64
	for _, s := range c.series {
		for i := range s.values {
			x, okx := s.xAt(i)
			y, oky := s.at(i)
			if okx && oky {
				e := s.errAt(i)
				xs = append(xs, x)
				ys = append(ys, y-e, y+e)
			}
		}
	}
	if len(xs) == 0 {
		return niceScale(0, 1, 6, false), niceScale(0, 1, 6, false)
	}
	padded := func(v []float64) scale {
		lo, hi := minOf(v), maxOf(v)
		pad := 1.0
		if hi-lo > 0 {
			pad = (hi - lo) * 0.08
		}
		return niceScale(lo-pad, hi+pad, 6, false)
	}
	return padded(xs), padded(ys)
}

func minOf(v []float64) float64 {
	m := v[0]
	for _, x := range v {
		m = math.Min(m, x)
	}
	return m
}

func maxOf(v []float64) float64 {
	m := v[0]
	for _, x := range v {
		m = math.Max(m, x)
	}
	return m
}

// dotsOf are, for each series, its points (nil where one is incomplete); a bubble's radius follows the square root of its size.
func dotsOf(c *cht, p bx, sx, sy scale) [][]*dot {
	big := 0.0
	if c.kind == kBubble {
		for _, s := range c.series {
			for i := range s.values {
				if v, ok := s.sizeAt(i); ok {
					big = math.Max(big, v)
				}
			}
		}
	}
	maxR := math.Min(p.r-p.l, p.b-p.t) * 0.09
	out := make([][]*dot, len(c.series))
	for k, s := range c.series {
		for i := range s.values {
			x, okx := s.xAt(i)
			y, oky := s.at(i)
			if !okx || !oky {
				out[k] = append(out[k], nil)
				continue
			}
			r := 0.0
			if big > 0 {
				v, _ := s.sizeAt(i)
				r = maxR * math.Sqrt(math.Max(0, v)/big)
			}
			out[k] = append(out[k], &dot{p.l + sx.fraction(x)*(p.r-p.l), yOf(p, sy, y), r, i})
		}
	}
	return out
}

// trendXY is the line of best fit through a series' points, y = slope*x + intercept, and its r squared.
func trendXY(s series) (slope, icpt, r2 float64, ok bool) {
	var xs, ys []float64
	for i := range s.values {
		x, okx := s.xAt(i)
		y, oky := s.at(i)
		if okx && oky {
			xs, ys = append(xs, x), append(ys, y)
		}
	}
	if len(xs) < 2 {
		return
	}
	mx, my := mean(xs), mean(ys)
	var sxx, sxy, syy float64
	for i := range xs {
		sxx += (xs[i] - mx) * (xs[i] - mx)
		sxy += (xs[i] - mx) * (ys[i] - my)
		syy += (ys[i] - my) * (ys[i] - my)
	}
	if sxx == 0 {
		return
	}
	slope = sxy / sxx
	r2 = 1
	if syy != 0 {
		r2 = sxy * sxy / (sxx * syy)
	}
	return slope, my - slope*mx, r2, true
}

// ---- histogram ----

type hist struct {
	edges  []float64
	counts []int
}

func histogramOf(c *cht) *hist {
	if len(c.series) == 0 {
		return nil
	}
	s := c.series[0]
	var v []float64
	for i := range s.values {
		if x, ok := s.at(i); ok {
			v = append(v, x)
		}
	}
	if len(v) == 0 {
		return nil
	}
	lo, hi := minOf(v), maxOf(v)
	if hi == lo {
		return &hist{[]float64{lo - 0.5, lo + 0.5}, []int{len(v)}}
	}
	var start, w float64
	var n int
	switch {
	case c.binWidth > 0:
		w = float64(c.binWidth) / 1000
		start = math.Floor(lo/w) * w
		n = min(200, max(1, int(math.Ceil((hi-start)/w-1e-9))))
	case c.bins > 0:
		n = min(200, max(1, c.bins))
		start = lo
		w = (hi - lo) / float64(n)
	default:
		w = nice((hi - lo) / math.Ceil(math.Log2(float64(len(v)))+1))
		start = math.Floor(lo/w+1e-9) * w
		n = min(200, max(1, int(math.Ceil((hi-start)/w-1e-9))))
	}
	counts := make([]int, n)
	for _, x := range v {
		counts[min(n-1, max(0, int(math.Floor((x-start)/w))))]++
	}
	edges := make([]float64, n+1)
	for i := range edges {
		edges[i] = start + w*float64(i)
	}
	return &hist{edges, counts}
}

// ---- box plot ----

type boxStats struct {
	n                                 int
	q1, median, q3, lowW, highW, mean float64
	outliers                          []float64
}

func quantile(sorted []float64, t float64) float64 {
	pos := t * float64(len(sorted)-1)
	i := int(math.Floor(pos))
	if i+1 >= len(sorted) {
		return sorted[len(sorted)-1]
	}
	return sorted[i] + (pos-float64(i))*(sorted[i+1]-sorted[i])
}

func boxStatsOf(s series) *boxStats {
	var raw []float64
	for i := range s.values {
		if x, ok := s.at(i); ok {
			raw = append(raw, x)
		}
	}
	if len(raw) == 0 {
		return nil
	}
	v := sortedCopy(raw)
	q1, q3 := quantile(v, 0.25), quantile(v, 0.75)
	fence := 1.5 * (q3 - q1)
	var inside, out []float64
	for _, x := range v {
		if x >= q1-fence && x <= q3+fence {
			inside = append(inside, x)
		} else {
			out = append(out, x)
		}
	}
	return &boxStats{len(v), q1, quantile(v, 0.5), q3, minOf(inside), maxOf(inside), mean(v), out}
}

func boxScale(c *cht) scale {
	var all []float64
	for _, s := range c.series {
		for i := range s.values {
			if x, ok := s.at(i); ok {
				all = append(all, x)
			}
		}
	}
	if len(all) == 0 {
		return niceScale(0, 1, 6, false)
	}
	return niceScale(minOf(all), maxOf(all), 6, false)
}

type boxShape struct {
	x, w                            float64
	low, q1, median, q3, high, mean float64
	outliers                        []float64
}

func boxesOf(c *cht, p bx, sc scale) []*boxShape {
	m := len(c.series)
	if m == 0 {
		return nil
	}
	slot := (p.r - p.l) / float64(m)
	out := make([]*boxShape, m)
	for j, s := range c.series {
		b := boxStatsOf(s)
		if b == nil {
			continue
		}
		bs := &boxShape{x: p.l + slot*(float64(j)+0.5), w: slot * 0.4, low: yOf(p, sc, b.lowW), q1: yOf(p, sc, b.q1), median: yOf(p, sc, b.median),
			q3: yOf(p, sc, b.q3), high: yOf(p, sc, b.highW), mean: yOf(p, sc, b.mean)}
		for _, o := range b.outliers {
			bs.outliers = append(bs.outliers, yOf(p, sc, o))
		}
		out[j] = bs
	}
	return out
}

// ---- heatmap ----

const (
	heatLowDefault  = 0xFFE3F2FD
	heatHighDefault = 0xFF0D47A1
)

// lerp is the colour t (0 to 1) of the way from a to b, channel by channel.
func lerp(a, b uint32, t float64) uint32 {
	t = math.Min(1, math.Max(0, t))
	ch := func(sh uint) uint32 {
		x, y := float64(a>>sh&0xFF), float64(b>>sh&0xFF)
		return uint32(jround(x+(y-x)*t)) & 0xFF
	}
	return ch(24)<<24 | ch(16)<<16 | ch(8)<<8 | ch(0)
}

func heatColour(c *cht, t float64) uint32 {
	lo, hi := uint32(heatLowDefault), uint32(heatHighDefault)
	if c.heatLow>>24 != 0 {
		lo = c.heatLow
	}
	if c.heatHigh>>24 != 0 {
		hi = c.heatHigh
	}
	return lerp(lo, hi, t)
}

type heatCell struct {
	row, col int
	box      bx
	value    float64
	has      bool
	t        float64
}

func heatCells(c *cht, p bx) []heatCell {
	rows, cols := len(c.categories), len(c.series)
	if rows == 0 || cols == 0 || rows*cols > maxChartCells { // sizes from the page: a few bytes could ask for billions
		return nil
	}
	var all []float64
	for _, s := range c.series {
		for i := range rows {
			if v, ok := s.at(i); ok {
				all = append(all, v)
			}
		}
	}
	lo, hi := 0.0, 0.0
	if len(all) > 0 {
		lo, hi = minOf(all), maxOf(all)
	}
	cw, ch := (p.r-p.l)/float64(cols), (p.b-p.t)/float64(rows)
	gap := math.Min(cw, ch) * 0.04
	var out []heatCell
	for r := range rows {
		for k := range cols {
			v, has := c.series[k].at(r)
			t := 0.0
			if has && hi != lo {
				t = (v - lo) / (hi - lo)
			}
			out = append(out, heatCell{r, k, bx{p.l + cw*float64(k) + gap, p.t + ch*float64(r) + gap, p.l + cw*float64(k+1) - gap, p.t + ch*float64(r+1) - gap}, v, has, t})
		}
	}
	return out
}

// ---- treemap ----

type tile struct {
	index int
	box   bx
	group int
}

type sized struct {
	i int
	v float64
}

// squarify lays items (biggest first) into box in rows along the shorter side, so the tiles stay close to square.
func squarify(items []sized, box bx) []tile {
	total := 0.0
	for _, it := range items {
		total += it.v
	}
	if len(items) == 0 || total <= 0 {
		return nil
	}
	var out []tile
	rem := box
	unit := (box.r - box.l) * (box.b - box.t) / total
	worst := func(row []sized, side float64) float64 {
		a := 0.0
		for _, it := range row {
			a += it.v
		}
		a *= unit
		w := 0.0
		for _, it := range row {
			w = math.Max(w, math.Max(side*side*it.v*unit/(a*a), a*a/(side*side*it.v*unit)))
		}
		return w
	}
	for k := 0; k < len(items); {
		w, h := rem.r-rem.l, rem.b-rem.t
		side := math.Min(w, h)
		var row []sized
		for k < len(items) && (len(row) == 0 || worst(append(append([]sized(nil), row...), items[k]), side) <= worst(row, side)) {
			row = append(row, items[k])
			k++
		}
		a := 0.0
		for _, it := range row {
			a += it.v
		}
		a *= unit
		if w >= h { // a column on the left
			cw := 0.0
			if h > 0 {
				cw = a / h
			}
			y := rem.t
			for _, it := range row {
				rh := 0.0
				if a > 0 {
					rh = h * it.v * unit / a
				}
				out = append(out, tile{it.i, bx{rem.l, y, rem.l + cw, y + rh}, -1})
				y += rh
			}
			rem = bx{rem.l + cw, rem.t, rem.r, rem.b}
		} else { // a strip along the top
			rh := 0.0
			if w > 0 {
				rh = a / w
			}
			x := rem.l
			for _, it := range row {
				rw := 0.0
				if a > 0 {
					rw = w * it.v * unit / a
				}
				out = append(out, tile{it.i, bx{x, rem.t, x + rw, rem.t + rh}, -1})
				x += rw
			}
			rem = bx{rem.l, rem.t + rh, rem.r, rem.b}
		}
	}
	return out
}

func sortDesc(v []sized) []sized {
	o := append([]sized(nil), v...)
	sort.SliceStable(o, func(a, b int) bool { return o[a].v > o[b].v })
	return o
}

// treemapOf are the tiles of the first series (positive sizes only), grouped if the chart has groups: the groups are
// squarified first, then the members inside each.
func treemapOf(c *cht, p bx) []tile {
	if len(c.series) == 0 {
		return nil
	}
	s := c.series[0]
	var items []sized
	for i := range c.categories {
		if v, ok := s.at(i); ok && v > 0 {
			items = append(items, sized{i, v})
		}
	}
	if len(items) == 0 {
		return nil
	}
	names := legendNames(&cht{kind: kTree, groups: c.groups})
	if len(names) == 0 {
		var out []tile
		for _, t := range squarify(sortDesc(items), p) {
			out = append(out, tile{t.index, t.box, -1})
		}
		return out
	}
	groupOf := func(i int) int {
		g := ""
		if i < len(c.groups) && trimSpace(c.groups[i]) != "" {
			g = c.groups[i]
		}
		for k, n := range names {
			if n == g {
				return k
			}
		}
		return -1
	}
	var order []int
	by := map[int][]sized{}
	for _, it := range items {
		g := groupOf(it.i)
		if _, ok := by[g]; !ok {
			order = append(order, g)
		}
		by[g] = append(by[g], it)
	}
	var sums []sized
	for _, g := range order {
		t := 0.0
		for _, it := range by[g] {
			t += it.v
		}
		sums = append(sums, sized{g, t})
	}
	var out []tile
	for _, gt := range squarify(sortDesc(sums), p) {
		g, box := gt.index, gt.box
		pad := math.Min(box.r-box.l, box.b-box.t) * 0.03
		for _, t := range squarify(sortDesc(by[g]), bx{box.l + pad, box.t + pad, box.r - pad, box.b - pad}) {
			out = append(out, tile{t.index, t.box, g})
		}
	}
	return out
}

// ---- Gantt ----

type ganttBar struct {
	index int
	box   bx
	done  float64
}

func (c *cht) ser(k int) *series {
	if k < len(c.series) {
		return &c.series[k]
	}
	return nil
}

func rangeScale(c *cht, pad bool) scale {
	var all []float64
	for i := range c.categories {
		for k := range 2 {
			if s := c.ser(k); s != nil {
				if v, ok := s.at(i); ok {
					all = append(all, v)
				}
			}
		}
	}
	if c.marker != 0 {
		all = append(all, float64(c.marker)/1000)
	}
	if len(all) == 0 {
		return niceScale(0, 1, 6, false)
	}
	lo, hi := minOf(all), maxOf(all)
	if pad {
		p := 1.0
		if hi-lo > 0 {
			p = (hi - lo) * 0.04
		}
		lo, hi = lo-p, hi+p
	}
	return niceScale(lo, hi, 6, false)
}

func ganttScale(c *cht) scale { return rangeScale(c, false) }

func ganttOf(c *cht, p bx, sc scale) []*ganttBar {
	n := len(c.categories)
	if n == 0 {
		return nil
	}
	slot := (p.b - p.t) / float64(n)
	out := make([]*ganttBar, n)
	for i := range n {
		var s, e float64
		var oks, oke bool
		if a := c.ser(0); a != nil {
			s, oks = a.at(i)
		}
		if b := c.ser(1); b != nil {
			e, oke = b.at(i)
		}
		if !oks || !oke {
			continue
		}
		a, b := xOf(p, sc, math.Min(s, e)), xOf(p, sc, math.Max(s, e))
		done := 0.0
		if d := c.ser(2); d != nil {
			v, _ := d.at(i)
			done = math.Min(1, math.Max(0, v/100))
		}
		out[i] = &ganttBar{i, bx{a, p.t + slot*float64(i) + slot*0.2, math.Max(b, a+1), p.t + slot*float64(i+1) - slot*0.2}, done}
	}
	return out
}

// dateLabel is a day number (days since 1970-01-01) as "Dec 1".
func dateLabel(days float64) string {
	return time.Unix(int64(math.Floor(days))*86400, 0).UTC().Format("Jan 2")
}

func parseDate(s string) (float64, bool) {
	t, err := time.Parse("2006-01-02", trimSpace(s))
	if err != nil {
		return 0, false
	}
	return math.Floor(float64(t.Unix()) / 86400), true
}

// ---- error bars ----

type errSpan struct{ x, top, bottom float64 }

// errorBarsOf are, for each series with error bars, a bar for every point that has one: on a bar's middle, or a line's or
// area's point. Stacked and sideways bars have none.
func errorBarsOf(c0 *cht, p bx, sc, sc2 scale) [][]*errSpan {
	c := effective(c0)
	n := len(c.categories)
	out := make([][]*errSpan, len(c.series))
	if c.stacked || c.horizontal || n*len(c.series) > maxChartCells {
		return out
	}
	bars := barsOf(c, p, sc, sc2)
	pts := linePoints(c, p, sc, sc2)
	for j, s := range c.series {
		any := false
		for _, e := range s.errors {
			any = any || e > 0
		}
		if !any {
			continue
		}
		sc0 := sc
		if s.secondary {
			sc0 = sc2
		}
		for i := range n {
			v, ok := s.at(i)
			e := s.errAt(i)
			if !ok || e == 0 {
				out[j] = append(out[j], nil)
				continue
			}
			var x float64
			switch {
			case bars[j][i] != nil:
				x = (bars[j][i].l + bars[j][i].r) / 2
			case pts[j][i].ok:
				x = pts[j][i].x
			default:
				out[j] = append(out[j], nil)
				continue
			}
			out[j] = append(out[j], &errSpan{x, yOf(p, sc0, v+e), yOf(p, sc0, v-e)})
		}
	}
	return out
}

// Caps on what a chart from a page can ask to draw.
const (
	maxChartCells   = 100000   // heatmap cells
	maxCalendarDays = 10 * 366 // a calendar's span
)

// axisTicks are round tick values inside [lo, hi] (multiples of a 1, 2 or 5 step), about maxTicks of them.
func axisTicks(lo, hi float64, maxTicks int) []float64 {
	if !(hi > lo) || math.IsInf(lo, 0) || math.IsInf(hi, 0) { // also NaN
		return []float64{lo}
	}
	e0 := int(math.Floor(math.Log10((hi-lo)/float64(maxTicks)))) - 1
	step := 0.0
search:
	for e := e0; e <= e0+4; e++ {
		for _, m := range []float64{1, 2, 5} {
			st := m * math.Pow(10, float64(e))
			if math.Floor(hi/st+1e-9)-math.Ceil(lo/st-1e-9)+1 <= float64(maxTicks) {
				step = st
				break search
			}
		}
	}
	if step == 0 {
		return []float64{lo, hi}
	}
	// Counted with a whole number and capped: with huge values, adding 1 to a float no longer changes it, and the loop
	// would never end.
	var out []float64
	k0 := math.Ceil(lo/step - 1e-9)
	for i := 0; i <= maxTicks+2; i++ {
		k := k0 + float64(i)
		if k*step > hi+step*1e-9 {
			break
		}
		v := k * step
		if math.Abs(v) < step*1e-9 {
			v = 0
		}
		out = append(out, v)
	}
	return out
}

// ---- function graphs ----

func functionX(c *cht) (float64, float64) {
	if c.xMax > c.xMin {
		return float64(c.xMin) / 1000, float64(c.xMax) / 1000
	}
	return -10, 10
}

func functionSamples(c *cht, n int) [][]pair {
	x0, x1 := functionX(c)
	out := make([][]pair, len(c.series))
	for k, s := range c.series {
		f := parseFormula(s.expr)
		for i := 0; i <= n; i++ {
			x := x0 + (x1-x0)*float64(i)/float64(n)
			y := math.NaN()
			if f != nil {
				y = f(x)
			}
			out[k] = append(out[k], pair{x, y})
		}
	}
	return out
}

func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

func functionY(c *cht) (float64, float64) {
	if c.yMax > c.yMin {
		return float64(c.yMin) / 1000, float64(c.yMax) / 1000
	}
	var all []float64
	for _, s := range functionSamples(c, 200) {
		for _, q := range s {
			if finite(q.b) {
				all = append(all, q.b)
			}
		}
	}
	if len(all) == 0 {
		return -1, 1
	}
	sort.Float64s(all)
	lo, hi := all[int(float64(len(all))*0.02)], all[min(len(all)-1, int(float64(len(all))*0.98))]
	if hi-lo < 1e-9 {
		return lo - 1, hi + 1
	}
	if !finite((hi - lo) * 2) { // more than a number can hold: every point would turn into NaN
		lo, hi = lo/4, hi/4
	}
	return lo - (hi-lo)*0.1, hi + (hi-lo)*0.1
}

// curvesOf are each series' curve as pieces of a polyline in the chart's frame: a piece ends where the formula has no value
// or the curve jumps from one side of the picture to the other (a tangent's asymptote).
func curvesOf(c *cht, p bx) [][][]pair {
	x0, x1 := functionX(c)
	y0, y1 := functionY(c)
	span := y1 - y0
	var out [][][]pair
	for _, samples := range functionSamples(c, 400) {
		var pieces [][]pair
		var cur []pair
		prev, havePrev := 0.0, false
		for _, q := range samples {
			x, y := q.a, q.b
			inside := finite(y) && y > y0-span*5 && y < y1+span*5
			if !(inside && (!havePrev || math.Abs(y-prev) < span*4)) {
				if len(cur) > 1 {
					pieces = append(pieces, cur)
				}
				cur = nil
				if finite(y) {
					prev, havePrev = y, true
				} else {
					havePrev = false
				}
				if !inside {
					continue
				}
			}
			cur = append(cur, pair{p.l + (x-x0)/(x1-x0)*(p.r-p.l), p.b - (y-y0)/span*(p.b-p.t)})
			prev, havePrev = y, true
		}
		if len(cur) > 1 {
			pieces = append(pieces, cur)
		}
		out = append(out, pieces)
	}
	return out
}

// ---- Sankey ----

type sankeyNode struct {
	name  string
	level int
	box   bx
	total float64
}

type sankeyLink struct {
	from, to                  int
	value, x0, y0, x1, y1, th float64
}

type sankeyLayout struct {
	nodes []sankeyNode
	links []sankeyLink
}

type flow struct {
	from, to int
	v        float64
}

func sankeyOf(c *cht, p bx) *sankeyLayout {
	if len(c.series) == 0 {
		return nil
	}
	s := c.series[0]
	var names []string
	node := func(n string) int {
		for i, x := range names {
			if x == n {
				return i
			}
		}
		names = append(names, n)
		return len(names) - 1
	}
	var flows []*flow
	for i := range c.categories {
		a := trimSpace(c.categories[i])
		b := ""
		if i < len(c.groups) {
			b = trimSpace(c.groups[i])
		}
		v, ok := s.at(i)
		if a == "" || b == "" || a == b || !ok || v <= 0 {
			continue
		}
		flows = append(flows, &flow{node(a), node(b), v})
	}
	if len(flows) == 0 {
		return nil
	}
	n := len(names)
	level := make([]int, n)
	for range n {
		for _, f := range flows {
			if level[f.from]+1 > level[f.to] && level[f.from]+1 < n {
				level[f.to] = level[f.from] + 1
			}
		}
	}
	used := append([]int(nil), level...)
	sort.Ints(used)
	used = slices.Compact(used)
	col := make([]int, n)
	for i := range col {
		col[i] = slices.Index(used, level[i])
	}
	cols := len(used)
	inSum, outSum, total := make([]float64, n), make([]float64, n), make([]float64, n)
	for _, f := range flows {
		outSum[f.from] += f.v
		inSum[f.to] += f.v
	}
	for i := range total {
		total[i] = math.Max(inSum[i], outSum[i])
	}
	gap := (p.b - p.t) * 0.04
	members := make([][]int, cols)
	for i := range n {
		members[col[i]] = append(members[col[i]], i)
	}
	unit := math.MaxFloat64
	for _, m := range members {
		sum := 0.0
		for _, i := range m {
			sum += total[i]
		}
		unit = math.Min(unit, ((p.b-p.t)-gap*float64(len(m)-1))/sum)
	}
	centre := make([]float64, n)
	place := func() {
		for _, m := range members {
			y := p.t
			for _, i := range m {
				centre[i] = y + total[i]*unit/2
				y += total[i]*unit + gap
			}
		}
	}
	place()
	for range 4 {
		for k := 1; k < cols; k++ {
			key := func(i int) float64 {
				var num, den float64
				for _, f := range flows {
					if f.to == i && col[f.from] < k {
						num += centre[f.from] * f.v
						den += f.v
					}
				}
				if den == 0 {
					return centre[i]
				}
				return num / den
			}
			keys := map[int]float64{}
			for _, i := range members[k] {
				keys[i] = key(i)
			}
			sort.SliceStable(members[k], func(a, b int) bool { return keys[members[k][a]] < keys[members[k][b]] })
			place()
		}
	}
	nodeW := math.Max((p.r-p.l)*0.03, c.textSize()*0.8)
	step := 0.0
	if cols > 1 {
		step = ((p.r - p.l) - nodeW) / float64(cols-1)
	}
	boxes := make([]bx, n)
	for i := range n {
		top := centre[i] - total[i]*unit/2
		x := (p.l + p.r - nodeW) / 2
		if cols > 1 {
			x = p.l + step*float64(col[i])
		}
		boxes[i] = bx{x, top, x + nodeW, top + total[i]*unit}
	}
	outOf, inOf := map[int][]*flow{}, map[int][]*flow{}
	for _, f := range flows {
		outOf[f.from] = append(outOf[f.from], f)
		inOf[f.to] = append(inOf[f.to], f)
	}
	y0, y1 := map[*flow]float64{}, map[*flow]float64{}
	for i, list := range outOf {
		sort.SliceStable(list, func(a, b int) bool { return centre[list[a].to] < centre[list[b].to] })
		y := boxes[i].t
		for _, f := range list {
			y0[f] = y
			y += f.v * unit
		}
	}
	for i, list := range inOf {
		sort.SliceStable(list, func(a, b int) bool { return centre[list[a].from] < centre[list[b].from] })
		y := boxes[i].t
		for _, f := range list {
			y1[f] = y
			y += f.v * unit
		}
	}
	out := &sankeyLayout{}
	for _, f := range flows {
		out.links = append(out.links, sankeyLink{f.from, f.to, f.v, boxes[f.from].r, y0[f], boxes[f.to].l, y1[f], f.v * unit})
	}
	for i := range n {
		out.nodes = append(out.nodes, sankeyNode{names[i], col[i], boxes[i], total[i]})
	}
	return out
}

// ---- sunburst ----

type arc struct {
	path              []string
	depth             int
	start, sweep, val float64
	top               int
}

type sunNode struct {
	name string
	kids []*sunNode
	own  float64
}

func (n *sunNode) kid(name string) *sunNode {
	for _, k := range n.kids {
		if k.name == name {
			return k
		}
	}
	k := &sunNode{name: name}
	n.kids = append(n.kids, k)
	return k
}

func (n *sunNode) total() float64 {
	if len(n.kids) == 0 {
		return n.own
	}
	s := 0.0
	for _, k := range n.kids {
		s += k.total()
	}
	return math.Max(n.own, s)
}

func sunburstOf(c *cht) []arc {
	if len(c.series) == 0 {
		return nil
	}
	s := c.series[0]
	root := &sunNode{}
	for i, cat := range c.categories {
		v, ok := s.at(i)
		if !ok || v <= 0 {
			continue
		}
		var parts []string
		for _, f := range strings.FieldsFunc(cat, func(r rune) bool { return r == '/' || r == '>' }) {
			if t := trimSpace(f); t != "" {
				parts = append(parts, t)
			}
		}
		if len(parts) == 0 {
			continue
		}
		n := root
		for _, part := range parts {
			n = n.kid(part)
		}
		n.own += v
	}
	var out []arc
	var walk func(n *sunNode, path []string, depth int, start, sweep float64, top int)
	walk = func(n *sunNode, path []string, depth int, start, sweep float64, top int) {
		total := 0.0
		for _, k := range n.kids {
			total += k.total()
		}
		if total <= 0 {
			return
		}
		a := start
		for k, child := range n.kids {
			w := sweep * child.total() / total
			t := top
			if depth == 0 {
				t = k
			}
			p := append(append([]string(nil), path...), child.name)
			out = append(out, arc{p, depth, a, w, child.total(), t})
			walk(child, p, depth+1, a, w, t)
			a += w
		}
	}
	walk(root, nil, 0, -math.Pi/2, 2*math.Pi, 0)
	return out
}

// ---- timeline ----

type timelineEvent struct {
	index int
	x     float64
	x2    *float64
	lane  int
	above bool
}

func timelineScale(c *cht) scale { return rangeScale(c, true) }

// timelineOf places each event with a date along p's width, alternating above and below the line, and puts a label in the
// first lane where it does not run into one already there; events with no date are nil.
func timelineOf(c *cht, p bx, sc scale, labelWidth func(string) float64) []*timelineEvent {
	n := len(c.categories)
	w := p.r - p.l
	var lanes [2][]float64
	out := make([]*timelineEvent, n)
	var order []int
	first := c.ser(0)
	if first == nil {
		return out
	}
	for i := range n {
		if _, ok := first.at(i); ok {
			order = append(order, i)
		}
	}
	sort.SliceStable(order, func(a, b int) bool {
		va, _ := first.at(order[a])
		vb, _ := first.at(order[b])
		return va < vb
	})
	turn := 0
	for _, i := range order {
		v, _ := first.at(i)
		x := p.l + sc.fraction(v)*w
		var x2 *float64
		if s2 := c.ser(1); s2 != nil {
			if v2, ok := s2.at(i); ok {
				t := p.l + sc.fraction(v2)*w
				x2 = &t
			}
		}
		half := labelWidth(c.categories[i]) / 2
		left, right := x-half, x+half
		best, bestLane := turn, 0
		for k, side := range []int{turn, 1 - turn} {
			lane := len(lanes[side])
			for j, end := range lanes[side] {
				if end+half*0.1 <= left {
					lane = j
					break
				}
			}
			if k == 0 || lane < bestLane {
				best, bestLane = side, lane
			}
		}
		if bestLane < len(lanes[best]) {
			lanes[best][bestLane] = right
		} else {
			lanes[best] = append(lanes[best], right)
		}
		out[i] = &timelineEvent{i, x, x2, bestLane, best == 0}
		turn = 1 - best
	}
	return out
}

// ---- calendar heatmap ----

type calDay struct {
	day      int64
	col, row int
	box      bx
	value    float64
	has      bool
	t        float64
}

type calMonth struct {
	col  int
	name string
}

type calendar struct {
	days   []calDay
	months []calMonth
	weeks  int
	cell   float64
}

func epochDate(day int64) time.Time { return time.Unix(day*86400, 0).UTC() }

func mondayOn(d int64) int64 { return d - int64((int(epochDate(d).Weekday())+6)%7) }

func calendarOf(c *cht, p bx) *calendar {
	if len(c.series) == 0 {
		return nil
	}
	s := c.series[0]
	by := map[int64]float64{}
	for i, cat := range c.categories {
		d, ok := parseDate(cat)
		if !ok {
			continue
		}
		if v, has := s.at(i); has {
			by[int64(d)] += v
		}
	}
	if len(by) == 0 {
		return nil
	}
	first, last := int64(math.MaxInt64), int64(math.MinInt64)
	lo, hi := math.MaxFloat64, -math.MaxFloat64
	for d, v := range by {
		first, last = min(first, d), max(last, d)
		lo, hi = math.Min(lo, v), math.Max(hi, v)
	}
	if last-first > maxCalendarDays { // a calendar from year 1 to 9999 is a few bytes on the page and millions of days
		return nil
	}
	start := mondayOn(first)
	weeks := int((mondayOn(last)-start)/7 + 1)
	f := c.textSize()
	left, top := p.l+f*2.6, p.t+f*1.6
	cell := math.Min((p.r-left)/float64(weeks), (p.b-top)/7)
	gap := cell * 0.08
	cal := &calendar{weeks: weeks, cell: cell}
	for d := start; d <= start+int64(weeks*7)-1; d++ {
		k := int(d - start)
		col, row := k/7, k%7
		v, has := by[d]
		t := 0.0
		if has && hi != lo {
			t = (v - lo) / (hi - lo)
		}
		cal.days = append(cal.days, calDay{d, col, row, bx{left + cell*float64(col) + gap, top + cell*float64(row) + gap, left + cell*float64(col+1) - gap, top + cell*float64(row+1) - gap}, v, has, t})
	}
	short := func(day int64) string { return epochDate(day).Format("Jan") }
	seen := map[int]bool{}
	for _, d := range cal.days {
		if epochDate(d.day).Day() == 1 && !seen[d.col] {
			seen[d.col] = true
			cal.months = append(cal.months, calMonth{d.col, short(d.day)})
		}
	}
	if !seen[0] {
		cal.months = append([]calMonth{{0, short(cal.days[0].day)}}, cal.months...)
	}
	return cal
}

// formatNum is a number as the axis shows it: no trailing zeros ("12", "12.5"), at most 3 decimals.
func formatNum(v float64) string {
	r := math.Floor(v*1000+0.5) / 1000
	if r == math.Trunc(r) {
		return strconv.FormatInt(int64(r), 10)
	}
	return strings.TrimRight(strconv.FormatFloat(r, 'f', -1, 64), "0")
}

// formatShort is a number with at most two decimals, for crowded axes.
func formatShort(v float64) string { return formatNum(math.Floor(v*100+0.5) / 100) }
