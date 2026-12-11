package inkdraw

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/png"
	"strings"
	"testing"
	"time"

	"styli/core/internal/ink"
	"styli/core/internal/ink/inkpb"
)

// Pages can come from another device, so a few crafted bytes must not hang or
// crash whatever draws them.

func TestAxisTicksEndWithHugeValues(t *testing.T) {
	done := make(chan []float64, 1)
	go func() { done <- axisTicks(1e18, 1e18+1e4, 5) }()
	select {
	case ticks := <-done:
		if len(ticks) > 8 {
			t.Fatalf("%d ticks", len(ticks))
		}
	case <-time.After(5 * time.Second):
		t.Fatal("axisTicks did not end")
	}
	for _, c := range [][2]float64{{0, 10}, {-3, 7}, {0.001, 0.009}} {
		if ts := axisTicks(c[0], c[1], 6); len(ts) < 2 || len(ts) > 6 {
			t.Errorf("%v: %v", c, ts)
		}
	}
}

func TestDeeplyNestedFormulaIsRefused(t *testing.T) {
	deep := strings.Repeat("(", 100000) + "x" + strings.Repeat(")", 100000)
	if parseFormula(deep) != nil {
		t.Fatal("a formula nested 100000 deep was parsed")
	}
	if parseFormula(strings.Repeat("x+", 50000)+"x") != nil {
		t.Fatal("a formula of 50000 terms was parsed")
	}
	if f := parseFormula("((x+1)*(x-1))"); f == nil || f(3) != 8 {
		t.Fatal("a normal formula no longer works")
	}
}

func TestPictureClaimingHugeSizeIsNotDecoded(t *testing.T) {
	// A real PNG header that claims 30000 by 30000 pixels.
	var b bytes.Buffer
	png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 1, 1)))
	data := b.Bytes()
	// IHDR width and height are bytes 16 to 23.
	copy(data[16:24], []byte{0, 0, 0x75, 0x30, 0, 0, 0x75, 0x30})
	binary.BigEndian.PutUint32(data[29:33], crc32.ChecksumIEEE(data[12:29]))
	if _, err := decodeImage(data); err != errTooManyPixels {
		t.Fatalf("got %v, want errTooManyPixels", err)
	}
	var ok bytes.Buffer
	png.Encode(&ok, image.NewNRGBA(image.Rect(0, 0, 20, 10)))
	if img, err := decodeImage(ok.Bytes()); err != nil || img.Bounds().Dx() != 20 {
		t.Fatalf("a small picture: %v", err)
	}
}

func TestHugeTableHeatmapAndCalendarStayCheap(t *testing.T) {
	sides := make([]uint32, 300000)
	for i := range sides {
		sides[i] = 10
	}
	m := &inkpb.TableSet{ColWidths: sides, RowHeights: sides, Color: 0xFF000000}
	start := time.Now()
	table(NewSVG(0, 0, 1000, 1000, Color{}), m, false)
	if d := time.Since(start); d > 5*time.Second {
		t.Fatalf("a 300000 by 300000 table took %v", d)
	}

	cats := make([]string, 200000)
	for i := range cats {
		cats[i] = "x"
	}
	heat := newChart(&inkpb.ChartSet{Kind: inkpb.ChartKind_CHART_HEATMAP, Categories: cats, Series: []*inkpb.ChartSeries{ser("a", 0, 1), ser("b", 0, 1)}})
	if heatCells(heat, bx{0, 0, 100, 100}) != nil {
		t.Fatal("400000 heatmap cells were made")
	}

	cal := newChart(&inkpb.ChartSet{Kind: inkpb.ChartKind_CHART_CALENDAR, Width: 600, Height: 300, FontSize: 10,
		Categories: []string{"0001-01-01", "9999-12-31"}, Series: []*inkpb.ChartSeries{ser("S", 0, 1, 5)}})
	if calendarOf(cal, bx{0, 0, 600, 250}) != nil {
		t.Fatal("a calendar spanning 9999 years was laid out")
	}
}

func TestDrawingStopsAtTheDeadline(t *testing.T) {
	pg := &ink.Page{}
	for i := 0; i < 50; i++ {
		pg.Layers = append(pg.Layers, ink.Object{Kind: "stroke", Msg: &inkpb.StrokeAdded{Width: 10, Dx: []int32{0, 100}, Dy: []int32{0, 100}}})
	}
	past := Options{Deadline: time.Now().Add(-time.Second)}
	if _, whole := SVGWithin(pg, past); whole {
		t.Error("a page past its deadline was said to be drawn whole")
	}
	if _, err := PNGOf(pg, past, 0); !errors.Is(err, ErrTooSlow) {
		t.Errorf("PNGOf past the deadline: got %v, want ErrTooSlow", err)
	}
	if _, whole := SVGWithin(pg, Options{}); !whole {
		t.Error("an ordinary page was cut short")
	}
}

// A picture whose name is not one the apps make is drawn as missing, and the drawing never asks for that file.
func TestPictureWithABadNameIsNotLookedUp(t *testing.T) {
	pg := &ink.Page{Set: &inkpb.PageSet{Width: 1000, Height: 1000}}
	pg.Layers = append(pg.Layers, ink.Object{ID: "p", Kind: "image", Msg: &inkpb.ImageSet{File: "pictures/../../Download/x.apk", Width: 100, Height: 100}})
	asked := false
	SVGOf(pg, Options{Picture: func(string, []byte) (Image, bool) { asked = true; return Image{}, false }})
	if asked {
		t.Fatal("the bad name was looked up")
	}
}
