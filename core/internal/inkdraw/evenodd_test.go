package inkdraw

import (
	"errors"
	"image"
	"image/draw"
	"math"
	"math/rand/v2"
	"testing"
	"time"

	"golang.org/x/image/math/fixed"

	"styli/core/internal/ink"
	"styli/core/internal/ink/inkpb"
)

// The rows agree with asking every edge, for random shapes that reach past the picture.
func TestEvenOddFillMatchesAskingEveryEdge(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	for range 50 {
		const w, h = 40, 30
		img := image.NewRGBA(image.Rect(0, 0, w, h))
		draw.Draw(img, img.Bounds(), image.Black, image.Point{}, draw.Src)
		s := &evenOddScanner{img: img, clip: img.Bounds(), col: Color{255, 255, 255, 255}}
		pt := func() fixed.Point26_6 {
			return fixed.Point26_6{X: fixed.Int26_6(r.IntN(60*64) - 10*64), Y: fixed.Int26_6(r.IntN(50*64) - 10*64)}
		}
		first := pt()
		s.Start(first)
		for range 3 + r.IntN(20) {
			s.Line(pt())
		}
		s.Line(first)
		edges := append([]eoEdge(nil), s.edges...)
		s.Draw()
		for y := range h {
			for x := range w {
				// How much of the pixel is inside: even-odd along 4 lines, sampled finely.
				in := 0
				for sub := range 4 {
					sy := float64(y) + (float64(sub)+0.5)/4
					for k := range 64 {
						sx, left := float64(x)+(float64(k)+0.5)/64, 0
						for _, e := range edges {
							if e.y0 <= sy && sy < e.y1 && e.x0+(sy-e.y0)*(e.x1-e.x0)/(e.y1-e.y0) <= sx {
								left++
							}
						}
						in += left % 2
					}
				}
				if got, want := float64(img.RGBAAt(x, y).R)/255, float64(in)/256; math.Abs(got-want) > 0.1 {
					t.Fatalf("pixel %d,%d is %.2f inked, want %.2f", x, y, got, want)
				}
			}
		}
	}
}

func fillOf(n int, dy func(i int) int32) *ink.Page {
	dx, dys := make([]int32, n), make([]int32, n)
	for i := range dx {
		dx[i], dys[i] = int32(i%3)-1, dy(i)
	}
	pg := &ink.Page{Set: &inkpb.PageSet{Width: 21000, Height: 29700}}
	pg.Layers = append(pg.Layers, ink.Object{ID: "f", Kind: "fill", Msg: &inkpb.FillSet{Color: 0xFF000000, Rings: []*inkpb.Ring{{X0: 9000, Y0: 100, Dx: dx, Dy: dys}}}})
	return pg
}

// A fill with very many corners is drawn quickly, and one that can't be stops at the page's deadline.
func TestFillWithManyCornersKeepsToTheDeadline(t *testing.T) {
	start := time.Now()
	if _, err := PNGOf(fillOf(100_000, func(i int) int32 { // small steps, up and down the page
		if i/250%2 == 0 {
			return 100
		}
		return -100
	}), Options{}, 0); err != nil {
		t.Fatal(err)
	}
	if d := time.Since(start); d > 5*time.Second { // it took 25 s before
		t.Fatalf("took %v", d)
	}
	start = time.Now()
	_, err := PNGOf(fillOf(1_000_000, func(i int) int32 { return []int32{29000, -29000}[i%2] }), Options{Deadline: start.Add(300 * time.Millisecond)}, 0)
	if d := time.Since(start); !errors.Is(err, ErrTooSlow) || d > 5*time.Second {
		t.Fatalf("every edge in every row: %v after %v", err, d)
	}
}
