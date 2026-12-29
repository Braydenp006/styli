package inkdraw

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"

	"styli/core/internal/ink/inkpb"
)

func decode(t *testing.T, b []byte) image.Image {
	t.Helper()
	img, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	return img
}

func dark(c color.Color) bool { r, g, b, _ := c.RGBA(); return r+g+b < 3*0x8000 }

func TestPNGOfAStroke(t *testing.T) {
	pg := page(t, log(t,
		ev("", &inkpb.PageSet{Width: 21000, Height: 29700, Template: inkpb.Template_TEMPLATE_BLANK}),
		ev("s", &inkpb.StrokeAdded{Color: 0xFF000000, Width: 400, X0: 2000, Y0: 5000, Dx: []int32{6000}, Dy: []int32{0}}),
	))
	b, err := PNGOf(pg, Options{Dark: true}, 0) // dark is ignored: the reader always gets the light page
	if err != nil {
		t.Fatal(err)
	}
	img := decode(t, b)
	if got := img.Bounds().Size(); got != (image.Point{1240, 1754}) {
		t.Fatalf("A4 at 150 dpi should be 1240x1754, got %v", got)
	}
	px := func(x, y float64) color.Color { return img.At(int(x*unitPixels), int(y*unitPixels)) }
	if dark(px(5000, 5000)) != true {
		t.Error("no ink on the stroke")
	}
	if dark(px(5000, 9000)) || dark(px(100, 100)) {
		t.Error("ink or dark paper where there is none")
	}
	if again, _ := PNGOf(pg, Options{}, 0); !bytes.Equal(b, again) {
		t.Error("the same page gave different bytes")
	}
}

func TestPNGOfEverythingHasInkAndText(t *testing.T) {
	b, err := PNGOf(page(t, everything(t)), Options{}, 0)
	if err != nil {
		t.Fatal(err)
	}
	img := decode(t, b)
	inked := func(x0, y0, x1, y1 float64) bool { // any dark pixel in a rectangle of page units
		for y := int(y0 * unitPixels); y < int(y1*unitPixels); y++ {
			for x := int(x0 * unitPixels); x < int(x1*unitPixels); x++ {
				if dark(img.At(x, y)) {
					return true
				}
			}
		}
		return false
	}
	for name, r := range map[string][4]float64{
		"text box":    {8000, 2000, 14000, 3500},
		"table":       {3000, 6000, 9000, 7800},
		"shape text":  {3000, 12000, 7000, 14000},
		"chart title": {12000, 9000, 18000, 9800},
	} {
		if !inked(r[0], r[1], r[2], r[3]) {
			t.Errorf("nothing drawn for the %s", name)
		}
	}
}

func TestPNGOfEvenOddFillHasHole(t *testing.T) {
	pg := page(t, log(t,
		ev("", &inkpb.PageSet{Width: 21000, Height: 29700, Template: inkpb.Template_TEMPLATE_BLANK}),
		ev("f", &inkpb.FillSet{Color: 0xFF000000, Rings: []*inkpb.Ring{
			{X0: 2000, Y0: 2000, Dx: []int32{6000, 0, -6000}, Dy: []int32{0, 6000, 0}}, // the outer square, clockwise
			{X0: 4000, Y0: 4000, Dx: []int32{2000, 0, -2000}, Dy: []int32{0, 2000, 0}}, // the hole, the same way round
		}}),
	))
	b, err := PNGOf(pg, Options{}, 0)
	if err != nil {
		t.Fatal(err)
	}
	img := decode(t, b)
	px := func(x, y float64) color.Color { return img.At(int(x*unitPixels), int(y*unitPixels)) }
	if !dark(px(3000, 3000)) {
		t.Error("no ink in the fill")
	}
	if dark(px(5000, 5000)) {
		t.Error("the hole in the fill is inked")
	}
}

func TestPNGOfPressureStrokeVariesWidth(t *testing.T) {
	dx := make([]int32, 10)
	for i := range dx {
		dx[i] = 1000 // 2000, 3000, ... 12000 across the page
	}
	press := append(bytes.Repeat([]byte{10}, 6), bytes.Repeat([]byte{255}, 5)...)
	pg := page(t, log(t,
		ev("", &inkpb.PageSet{Width: 21000, Height: 29700, Template: inkpb.Template_TEMPLATE_BLANK}),
		ev("s", &inkpb.StrokeAdded{Color: 0xFF000000, Width: 1000, X0: 2000, Y0: 5000, Dx: dx, Dy: make([]int32, len(dx)), Pressure: press}),
	))
	b, err := PNGOf(pg, Options{}, 0)
	if err != nil {
		t.Fatal(err)
	}
	img := decode(t, b)
	thick := func(x float64) int { // the dark pixels down a column through the stroke
		n := 0
		y0, y1 := 4000.0, 6000.0
		for y := int(y0 * unitPixels); y < int(y1*unitPixels); y++ {
			if dark(img.At(int(x*unitPixels), y)) {
				n++
			}
		}
		return n
	}
	light, hard := thick(4000), thick(10000)
	if light == 0 || hard == 0 {
		t.Fatalf("no ink on the stroke: %d pixels at x=4000, %d at x=10000", light, hard)
	}
	if float64(hard) <= 1.5*float64(light) {
		t.Errorf("a hard press should be wider than a light one: %d pixels at x=10000, %d at x=4000", hard, light)
	}
	if svg := SVGOf(pg, Options{}); len(svg) == 0 {
		t.Error("no SVG for a pressure stroke")
	}
	NewPDF().AddPage(pg, Options{})
}

func TestPNGOfACanvasIsCapped(t *testing.T) {
	pg := page(t, log(t,
		ev("", &inkpb.PageSet{Width: 21000, Height: 29700, Infinite: true}),
		ev("s", &inkpb.StrokeAdded{Color: 0xFF000000, Width: 100, X0: 0, Y0: 0, Dx: []int32{200000}, Dy: []int32{200000}}),
	))
	b, err := PNGOf(pg, Options{}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if s := decode(t, b).Bounds().Size(); max(s.X, s.Y) > DefaultMaxEdge {
		t.Fatalf("too big: %v", s)
	}
}
