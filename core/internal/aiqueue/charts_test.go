package aiqueue

import (
	"bytes"
	"strings"
	"testing"

	"google.golang.org/protobuf/encoding/protodelim"

	"styli/core/internal/ink"
	"styli/core/internal/ink/inkpb"
)

// chartPage is an A4 page with these charts on it.
func chartPage(t *testing.T, charts ...*inkpb.ChartSet) *ink.Page {
	t.Helper()
	var b bytes.Buffer
	rec := func(r *inkpb.Record) {
		if _, err := protodelim.MarshalTo(&b, r); err != nil {
			t.Fatal(err)
		}
	}
	rec(&inkpb.Record{Body: &inkpb.Record_Header{Header: &inkpb.Header{Version: 1}}})
	rec(&inkpb.Record{Body: &inkpb.Record_Event{Event: &inkpb.Event{Device: "t", Seq: 1, Kind: &inkpb.Event_PageSet{PageSet: &inkpb.PageSet{Width: 21000, Height: 29700}}}}})
	for i, c := range charts {
		rec(&inkpb.Record{Body: &inkpb.Record_Event{Event: &inkpb.Event{Device: "t", Seq: uint64(i + 2), Id: []byte{'c', byte('0' + i)}, Kind: &inkpb.Event_ChartSet{ChartSet: c}}}})
	}
	pg, err := ink.ReadPage(b.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	return pg
}

func pieOf(title string, y int32) *inkpb.ChartSet {
	return &inkpb.ChartSet{Kind: inkpb.ChartKind_CHART_PIE, X: 1000, Y: y, Width: 8000, Height: 6000, Title: title,
		Categories: []string{"Rent", "Food"}, Series: []*inkpb.ChartSeries{{Name: "Spend", Values: []int64{900000, 300500}}}}
}

func TestChartsAreListedTopToBottomWithTheirData(t *testing.T) {
	cs := pageCharts(chartPage(t, pieOf("Lower", 20000), pieOf("Upper", 1000)))
	if len(cs) != 2 || cs[0].title != "Upper" || cs[1].title != "Lower" {
		t.Fatalf("%+v", cs)
	}
	if cs[0].where != "top left" || cs[1].where != "bottom left" {
		t.Fatal(cs[0].where, cs[1].where)
	}
	if !strings.Contains(cs[0].md, `"Food" : 300.5`) {
		t.Fatal(cs[0].md)
	}
	p := chartPrompt(cs)
	if !strings.Contains(p, `[CHART 1]: the chart at the top left of the page, titled "Upper"`) || !strings.Contains(p, "[CHART 2]") {
		t.Fatal(p)
	}
	if chartPrompt(nil) != "" || len(pageCharts(chartPage(t))) != 0 {
		t.Fatal("a page with no charts says nothing about them")
	}
}

func TestChartMarkersAreReplacedAndMissingOnesAdded(t *testing.T) {
	cs := make([]pageChart, 10)
	for i := range cs {
		cs[i] = pageChart{md: "<chart " + string(rune('A'+i)) + ">"}
	}
	got := placeCharts("# Notes\n\nIntro\n[CHART 1]\nMiddle [CHART 10] end", cs)
	if !strings.HasPrefix(got, "# Notes\n\nIntro\n\n<chart A>\n\nMiddle\n\n<chart J>\n\nend") {
		t.Fatal(got)
	}
	if !strings.HasSuffix(got, "<chart B>\n\n<chart C>\n\n<chart D>\n\n<chart E>\n\n<chart F>\n\n<chart G>\n\n<chart H>\n\n<chart I>") {
		t.Fatal("the charts the reader left out come at the end, in order:", got)
	}
	if got := placeCharts("", cs[:1]); got != "<chart A>" {
		t.Fatal(got)
	}
}
