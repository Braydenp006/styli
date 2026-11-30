package inkdraw

import (
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"styli/core/internal/ink/inkpb"
)

func near1(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

// ser is a series of these values (thousandths are made here); a NaN is a value it has none for.
func ser(name string, color uint32, vals ...float64) *inkpb.ChartSeries {
	s := &inkpb.ChartSeries{Name: name, Color: color}
	for i, v := range vals {
		if math.IsNaN(v) {
			s.Missing = append(s.Missing, uint32(i))
			s.Values = append(s.Values, 0)
		} else {
			s.Values = append(s.Values, int64(math.Round(v*1000)))
		}
	}
	return s
}

func barChart(series ...*inkpb.ChartSeries) *cht {
	return newChart(&inkpb.ChartSet{Kind: inkpb.ChartKind_CHART_BAR, Width: 400, Height: 300, FontSize: 10, Categories: []string{"a", "b", "c"}, Series: series})
}

// The same numbers as the tablet's own tests (ChartTest.kt), so a chart is laid out as it is there.
func TestChartMathsAsOnTheTablet(t *testing.T) {
	a := niceScale(0, 100, 6, true)
	if a.lo != 0 || a.hi != 100 || a.step != 20 {
		t.Fatal(a)
	}
	if got := a.ticks(); len(got) != 6 || got[5] != 100 {
		t.Fatal(got)
	}
	if b := niceScale(3.2, 9.7, 6, true); b.step != 2 || b.lo != 0 {
		t.Fatal(b)
	}
	if b := niceScale(3.2, 9.7, 6, false); b.step != 2 || b.lo != 2 || b.hi != 10 {
		t.Fatal(b)
	}
	if s := niceScale(4, 4, 6, false); !(s.lo < 4 && s.hi > 4) {
		t.Fatal(s)
	}
	c := barChart(ser("A", 0xFF000000, 5, -2, 3), ser("B", 0xFF000000, 2, 4, math.NaN()))
	c.stacked = true
	if lo, hi, _ := valueRange(c, false); lo != -2 || hi != 7 {
		t.Fatal(lo, hi)
	}
	c.stacked = false
	if lo, hi, _ := valueRange(c, false); lo != -2 || hi != 5 {
		t.Fatal(lo, hi)
	}
	if _, _, ok := valueRange(barChart(), false); ok {
		t.Fatal("a range with no data")
	}
	if s := scaleFor(barChart(), false); s.lo != 0 || s.hi != 1 {
		t.Fatal(s)
	}
	for v, want := range map[float64]string{12: "12", 12.5: "12.5", 0.1254: "0.125", -3: "-3", 1e-4: "0"} {
		if got := formatNum(v); got != want {
			t.Errorf("%v is %q, want %q", v, got, want)
		}
	}
}

func TestBarsAndSlices(t *testing.T) {
	c := barChart(ser("A", 0xFF000000, 10, 0, -5))
	p := bx{0, 0, 300, 100}
	sc := scale{-10, 10, 5}
	bars := barsOf(c, p, sc, sc)
	if bars[0][0].t != 0 || bars[0][0].b != 50 { // 10 is the top of the plot
		t.Fatalf("%+v", bars[0][0])
	}
	if bars[0][2].t != 50 || bars[0][2].b != 75 { // -5 hangs down from zero
		t.Fatalf("%+v", bars[0][2])
	}
	if bars[0][1].t != 50 || bars[0][1].b != 50 {
		t.Fatalf("a flat bar: %+v", bars[0][1])
	}
	if bars[0][0].l < 0 || bars[0][2].r > 300 {
		t.Fatal("bars outside the plot")
	}

	pie := newChart(&inkpb.ChartSet{Kind: inkpb.ChartKind_CHART_PIE, Categories: []string{"a", "b", "c"}, Series: []*inkpb.ChartSeries{ser("S", 0, 1, 3, -2)}})
	sl := pieOf(pie)
	if len(sl) != 2 || !near1(sl[0].share, 0.25) || !near1(sl[1].share, 0.75) || !near1(sl[0].start, -math.Pi/2) || !near1(sl[0].sweep+sl[1].sweep, 2*math.Pi) {
		t.Fatalf("%+v", sl)
	}
	if pieOf(newChart(&inkpb.ChartSet{Kind: inkpb.ChartKind_CHART_PIE, Series: []*inkpb.ChartSeries{ser("S", 0, 0, 0)}})) != nil {
		t.Fatal("a pie of nothing")
	}
}

func TestFormulas(t *testing.T) {
	for text, want := range map[string]map[float64]float64{
		"2x^2 - 3":  {0: -3, 2: 5},
		"2(x+1)":    {1: 4},
		"-2^2":      {0: -4},
		"2^3^2":     {0: 512},
		"sin(x)/x":  {math.Pi / 2: 2 / math.Pi},
		"x(x-1)":    {3: 6},
		"2pi":       {0: 2 * math.Pi},
		"SQRT(x)+e": {4: 2 + math.E},
		"log2(8)":   {0: 3},
		"1e-3*x":    {1000: 1},
	} {
		f := parseFormula(text)
		if f == nil {
			t.Errorf("%q does not read", text)
			continue
		}
		for x, y := range want {
			if got := f(x); math.Abs(got-y) > 1e-9 {
				t.Errorf("%q at %v: %v, want %v", text, x, got, y)
			}
		}
	}
	for _, bad := range []string{"", "(x", "x +", "foo(x)", "x)", "1..2"} {
		if parseFormula(bad) != nil {
			t.Errorf("%q should not read", bad)
		}
	}
}

func TestRoundChartsAndTheRest(t *testing.T) {
	h := histogramOf(newChart(&inkpb.ChartSet{Kind: inkpb.ChartKind_CHART_HISTOGRAM, Series: []*inkpb.ChartSeries{ser("S", 0, 1, 2, 2, 3, 3, 3, 9)}}))
	total := 0
	for _, n := range h.counts {
		total += n
	}
	if total != 7 || len(h.edges) != len(h.counts)+1 {
		t.Fatalf("%+v", h)
	}
	b := boxStatsOf(newChart(&inkpb.ChartSet{Series: []*inkpb.ChartSeries{ser("S", 0, 1, 2, 3, 4, 5, 6, 100)}}).series[0])
	if b.median != 4 || len(b.outliers) != 1 || b.outliers[0] != 100 || b.highW != 6 {
		t.Fatalf("%+v", b)
	}
	// Treemap tiles fill the box in proportion to their sizes.
	tm := newChart(&inkpb.ChartSet{Kind: inkpb.ChartKind_CHART_TREEMAP, Categories: []string{"a", "b", "c"}, Series: []*inkpb.ChartSeries{ser("S", 0, 6, 3, 1)}})
	area := 0.0
	for _, tl := range treemapOf(tm, bx{0, 0, 100, 50}) {
		area += (tl.box.r - tl.box.l) * (tl.box.b - tl.box.t)
	}
	if math.Abs(area-5000) > 1e-6 {
		t.Fatal("tiles cover", area)
	}
	cal := calendarOf(newChart(&inkpb.ChartSet{Kind: inkpb.ChartKind_CHART_CALENDAR, Width: 600, Height: 300, FontSize: 10,
		Categories: []string{"2026-12-02", "2026-12-20"}, Series: []*inkpb.ChartSeries{ser("S", 0, 1, 5)}}), bx{0, 0, 600, 250})
	if cal == nil || cal.weeks != 3 || len(cal.days) != 21 || epochDate(cal.days[0].day).Weekday().String() != "Monday" {
		t.Fatalf("%+v", cal)
	}
	if dateLabel(20423) != "Dec 1" { // 2025-12-01 is day 20423
		t.Fatal(dateLabel(20423))
	}
}

// Every kind of chart draws to well formed SVG and to a PDF a reader opens, with its title, and a chart that has nothing to show
// still draws its frame.
func TestEveryKindOfChartDraws(t *testing.T) {
	cats := []string{"Q1", "Q2", "Q3", "Q4"}
	two := []*inkpb.ChartSeries{ser("Sales", 0xFF1565C0, 12, 19, 7, 15), ser("Costs", 0xFFC62828, 8, 11, 14, math.NaN())}
	date := func(s string) float64 { d, _ := parseDate(s); return d }
	kinds := map[inkpb.ChartKind]*inkpb.ChartSet{
		inkpb.ChartKind_CHART_BAR:         {Categories: cats, Series: two},
		inkpb.ChartKind_CHART_LINE:        {Categories: cats, Series: two, Curve: inkpb.ChartCurve_CURVE_SMOOTH},
		inkpb.ChartKind_CHART_PIE:         {Categories: cats, Series: two[:1]},
		inkpb.ChartKind_CHART_AREA:        {Categories: cats, Series: two, Stacked: true},
		inkpb.ChartKind_CHART_DONUT:       {Categories: cats, Series: two[:1], ShowValues: true},
		inkpb.ChartKind_CHART_RADAR:       {Categories: cats, Series: two, Filled: true},
		inkpb.ChartKind_CHART_POLAR:       {Categories: cats, Series: two[:1]},
		inkpb.ChartKind_CHART_FUNNEL:      {Categories: cats, Series: two[:1]},
		inkpb.ChartKind_CHART_WATERFALL:   {Categories: cats, Series: two[:1], Totals: []uint32{3}},
		inkpb.ChartKind_CHART_COMBO:       {Categories: cats, Series: []*inkpb.ChartSeries{two[0], {Name: "Line", Color: 0xFF2E7D32, Kind: inkpb.ChartKind_CHART_LINE, Secondary: true, Values: []int64{1000, 3000, 2000, 5000}}}},
		inkpb.ChartKind_CHART_GAUGE:       {Categories: []string{"Done"}, Series: []*inkpb.ChartSeries{ser("S", 0xFF2E7D32, 65, 80)}},
		inkpb.ChartKind_CHART_SPARKLINE:   {Categories: cats, Series: two[:1]},
		inkpb.ChartKind_CHART_CANDLESTICK: {Categories: cats, Series: []*inkpb.ChartSeries{ser("O", 0, 10, 12, 11, 14), ser("H", 0, 13, 15, 14, 16), ser("L", 0, 9, 11, 10, 12), ser("C", 0, 12, 11, 13, 15)}},
		inkpb.ChartKind_CHART_SCATTER:     {Categories: cats, Series: []*inkpb.ChartSeries{{Name: "S", Color: 0xFF1565C0, Values: []int64{1000, 3000, 2000, 5000}, Xs: []int64{1000, 2000, 3000, 4000}, Trendline: true}}},
		inkpb.ChartKind_CHART_BUBBLE:      {Categories: cats, Series: []*inkpb.ChartSeries{{Name: "S", Color: 0xFF1565C0, Values: []int64{1000, 3000, 2000, 5000}, Xs: []int64{1000, 2000, 3000, 4000}, Sizes: []int64{1000, 4000, 2000, 3000}}}},
		inkpb.ChartKind_CHART_HISTOGRAM:   {Categories: cats, Series: []*inkpb.ChartSeries{ser("S", 0xFF1565C0, 1, 2, 2, 3, 3, 3, 9)}},
		inkpb.ChartKind_CHART_BOXPLOT:     {Categories: cats, Series: []*inkpb.ChartSeries{ser("A", 0xFF1565C0, 1, 2, 3, 4, 5, 6, 100), ser("B", 0xFFC62828, 2, 3, 4)}, ShowMean: true},
		inkpb.ChartKind_CHART_HEATMAP:     {Categories: cats, Series: two, ShowValues: true},
		inkpb.ChartKind_CHART_TREEMAP:     {Categories: cats, Series: two[:1], Groups: []string{"x", "x", "y", "y"}},
		inkpb.ChartKind_CHART_GANTT:       {Categories: cats, Series: []*inkpb.ChartSeries{ser("S", 0xFF1565C0, 1, 3, 5, 6), ser("E", 0, 4, 6, 9, 8), ser("D", 0, 100, 50, 0, 20)}, Marker: 5000},
		inkpb.ChartKind_CHART_SANKEY:      {Categories: []string{"A", "A", "B"}, Groups: []string{"B", "C", "C"}, Series: []*inkpb.ChartSeries{ser("S", 0, 5, 3, 4)}},
		inkpb.ChartKind_CHART_SUNBURST:    {Categories: []string{"Food/Fruit/Apple", "Food/Fruit/Pear", "Food/Veg", "Drink"}, Series: []*inkpb.ChartSeries{ser("S", 0, 3, 2, 4, 5)}},
		inkpb.ChartKind_CHART_TIMELINE:    {Categories: []string{"Start", "Middle", "End"}, Series: []*inkpb.ChartSeries{ser("S", 0xFF1565C0, 1, 4, 9)}, ShowValues: true},
		inkpb.ChartKind_CHART_CALENDAR:    {Categories: []string{"2026-12-02", "2026-12-09", "2026-12-20"}, Series: []*inkpb.ChartSeries{ser("S", 0, 1, 5, 3)}},
		inkpb.ChartKind_CHART_FUNCTION:    {Series: []*inkpb.ChartSeries{{Name: "f", Color: 0xFF1565C0, Expr: "sin(x)/x"}, {Name: "g", Color: 0xFFC62828, Expr: "tan(x)"}}},
	}
	_ = date
	if len(kinds) != 25 {
		t.Fatal("a kind has no sample:", len(kinds))
	}
	for _, threeD := range []bool{false, true} {
		pdf := NewPDF()
		for kind, m := range kinds {
			m.Kind, m.Width, m.Height, m.FontSize, m.Title, m.ThreeD = kind, 9000, 6000, 300, kind.String(), threeD
			pg := page(t, log(t, ev("", &inkpb.PageSet{Width: 21000, Height: 29700}), ev("c", m)))
			svg := SVGOf(pg, Options{})
			wellFormed(t, svg)
			if kind != inkpb.ChartKind_CHART_SPARKLINE && !strings.Contains(string(svg), kind.String()) || strings.Count(string(svg), "<path") < 3 {
				t.Errorf("%s (3D %v): drawn with %d paths", kind, threeD, strings.Count(string(svg), "<path"))
			}
			if strings.Contains(string(svg), "NaN") || strings.Contains(string(svg), "Inf") {
				t.Errorf("%s: a number that is not one", kind)
			}
			pdf.AddPage(pg, Options{})
		}
		out := pdf.Bytes()
		if dir := os.Getenv("DUMP_CHARTS"); dir != "" {
			os.WriteFile(filepath.Join(dir, map[bool]string{false: "flat", true: "3d"}[threeD]+".pdf"), out, 0o644)
		}
		if bin, err := exec.LookPath("pdftoppm"); err == nil {
			dir := t.TempDir()
			os.WriteFile(filepath.Join(dir, "c.pdf"), out, 0o644)
			if msg, err := exec.Command(bin, "-r", "20", "-png", filepath.Join(dir, "c.pdf"), filepath.Join(dir, "o")).CombinedOutput(); err != nil || len(msg) > 0 {
				t.Fatalf("pdftoppm: %v %s", err, msg)
			}
		}
	}
	// Nothing to show: no panic, and the box is still there.
	for kind := range kinds {
		m := &inkpb.ChartSet{Kind: kind, Width: 9000, Height: 6000}
		svg := SVGOf(page(t, log(t, ev("", &inkpb.PageSet{Width: 21000, Height: 29700}), ev("c", m))), Options{})
		wellFormed(t, svg)
		if strings.Contains(string(svg), "NaN") {
			t.Errorf("%s, empty: a number that is not one", kind)
		}
	}
}
