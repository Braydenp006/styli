package inkdraw

import (
	"math"
	"strings"
	"testing"

	"styli/core/internal/ink/inkpb"
)

func TestChartsAsMarkdown(t *testing.T) {
	md := func(m *inkpb.ChartSet) string { t.Helper(); return ChartMarkdown(m) }
	pie := md(&inkpb.ChartSet{Kind: inkpb.ChartKind_CHART_DONUT, Title: "Spend \"May\"", Categories: []string{"Rent", "Food", "Gone"},
		Series: []*inkpb.ChartSeries{ser("S", 0, 900, 300.5, 0)}})
	if want := "**Spend \"May\"**\n\n```mermaid\npie\n    title Spend 'May'\n    \"Rent\" : 900\n    \"Food\" : 300.5\n```"; pie != want {
		t.Fatalf("%q", pie)
	}
	bar := md(&inkpb.ChartSet{Kind: inkpb.ChartKind_CHART_BAR, Horizontal: true, XLabel: "Month", Categories: []string{"Jan", "Feb"}, Series: []*inkpb.ChartSeries{ser("Sales", 0, 3, 4.25)}})
	if !strings.Contains(bar, "xychart-beta horizontal\n    x-axis \"Month\" [\"Jan\", \"Feb\"]\n    bar [3, 4.25]\n") {
		t.Fatal(bar)
	}
	// Two series, or a gap, cannot be told apart in Mermaid's xychart: a table instead, with the gap left empty.
	tbl := md(&inkpb.ChartSet{Kind: inkpb.ChartKind_CHART_LINE, Categories: []string{"a|b", "c"}, Series: []*inkpb.ChartSeries{ser("One", 0, 1, math.NaN()), ser("Two", 0, 2, 3)}})
	if tbl != "| Category | One | Two |\n| --- | ---: | ---: |\n| a\\|b | 1 | 2 |\n| c |  | 3 |" {
		t.Fatalf("%q", tbl)
	}
	sc := md(&inkpb.ChartSet{Kind: inkpb.ChartKind_CHART_SCATTER, Categories: []string{"p", "q"}, Series: []*inkpb.ChartSeries{{Name: "Set", Values: []int64{2000, 5000}, Xs: []int64{1000, 1500}}}})
	if !strings.Contains(sc, "| Category | Set X | Set Y |") || !strings.Contains(sc, "| q | 1.5 | 5 |") {
		t.Fatal(sc)
	}
	gantt := md(&inkpb.ChartSet{Kind: inkpb.ChartKind_CHART_GANTT, DateAxis: true, Categories: []string{"Build: v1"},
		Series: []*inkpb.ChartSeries{{Name: "Start", Values: []int64{20423000}}, {Name: "End", Values: []int64{20426000}}}})
	if !strings.Contains(gantt, "    dateFormat YYYY-MM-DD\n    Build v1 : 2025-12-01, 2025-12-04\n") {
		t.Fatal(gantt)
	}
	sankey := md(&inkpb.ChartSet{Kind: inkpb.ChartKind_CHART_SANKEY, Categories: []string{"Pay", "Pay, net"}, Groups: []string{"Pay, net", "Rent"},
		Series: []*inkpb.ChartSeries{ser("Flow", 0, 10, 4)}})
	if !strings.Contains(sankey, "sankey-beta\nPay,\"Pay, net\",10\n\"Pay, net\",Rent,4\n") {
		t.Fatal(sankey)
	}
	fn := md(&inkpb.ChartSet{Kind: inkpb.ChartKind_CHART_FUNCTION, Series: []*inkpb.ChartSeries{{Name: "f", Expr: "sin(x)"}}})
	if fn != "- f: y = sin(x)\n\nDrawn for x from -10 to 10." {
		t.Fatalf("%q", fn)
	}
	wf := md(&inkpb.ChartSet{Kind: inkpb.ChartKind_CHART_WATERFALL, Categories: []string{"Start", "End"}, Totals: []uint32{1}, Series: []*inkpb.ChartSeries{ser("Step", 0, 5, 0)}})
	if !strings.Contains(wf, "| End | 0 | yes |") {
		t.Fatal(wf)
	}
	var long []string
	for range 250 {
		long = append(long, "x")
	}
	if h := md(&inkpb.ChartSet{Kind: inkpb.ChartKind_CHART_HISTOGRAM, Categories: long, Series: []*inkpb.ChartSeries{{Name: "Samples", Values: make([]int64, 250)}}}); !strings.HasSuffix(h, "(50 more rows not shown)") || strings.Count(h, "\n| 0 |") != 200 {
		t.Fatal(h[len(h)-80:])
	}
}
