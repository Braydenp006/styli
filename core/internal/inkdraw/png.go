package inkdraw

import (
	"bytes"
	"cmp"
	"errors"
	"image"
	"image/color"
	"image/draw"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"math"
	"slices"
	"sync"
	"time"

	"github.com/srwiley/rasterx"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"

	"styli/core/internal/ink"
)

// The reader gets the page as the paper shows it: light sheet, dark ink, about 150 dpi (what phase 0b read well).
// Page units are hundredths of a millimetre.
const (
	pngDPI     = 150
	unitPixels = pngDPI / 25.4 / 100
	// DefaultMaxEdge keeps a page near the ~2,000 tokens the design expects of a page image.
	DefaultMaxEdge = 2000
)

// PNGOf is the page as a PNG for the reader, always in the light colours. maxEdge (0 means DefaultMaxEdge) caps the
// longer side in pixels, which is what limits a canvas with no edges.
func PNGOf(pg *ink.Page, o Options, maxEdge int) ([]byte, error) {
	o.Dark = false
	if maxEdge <= 0 {
		maxEdge = DefaultMaxEdge
	}
	x, y, w, h := Frame(pg)
	scale := unitPixels
	if long := math.Max(w, h) * scale; long > float64(maxEdge) {
		scale = float64(maxEdge) / math.Max(w, h)
	}
	if o.Deadline.IsZero() {
		o.Deadline = time.Now().Add(DrawTime)
	}
	c := newPNG(x, y, w, h, scale, PaperFor(pg, o))
	c.deadline = o.Deadline
	if !DrawPage(c, pg, o) || c.late {
		return nil, ErrTooSlow // half a page would be read as the whole page
	}
	var b bytes.Buffer
	if err := png.Encode(&b, c.img); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

type pngState struct {
	m    Matrix
	clip image.Rectangle
}

// PNG is a Canvas that draws into pixels, in pure Go so that every platform the atrium runs on has it.
type PNG struct {
	img    *image.RGBA
	cur    pngState
	stack  []pngState
	scan   *rasterx.ScannerGV
	fill   *rasterx.Filler
	dasher *rasterx.Dasher

	deadline time.Time // one even-odd fill can take longer than a page may, so it looks at the time itself
	late     bool      // and stopped half way
}

func newPNG(x, y, w, h, scale float64, paper Color) *PNG {
	W, H := max(1, int(math.Round(w*scale))), max(1, int(math.Round(h*scale)))
	img := image.NewRGBA(image.Rect(0, 0, W, H))
	draw.Draw(img, img.Bounds(), image.NewUniform(color.NRGBA{paper.R, paper.G, paper.B, 255}), image.Point{}, draw.Src)
	p := &PNG{img: img, cur: pngState{Matrix{scale, 0, 0, scale, -x * scale, -y * scale}, img.Bounds()}}
	p.scan = rasterx.NewScannerGV(W, H, img, img.Bounds())
	p.fill = rasterx.NewFiller(W, H, p.scan)
	p.dasher = rasterx.NewDasher(W, H, p.scan)
	return p
}

func (p *PNG) Save()    { p.stack = append(p.stack, p.cur) }
func (p *PNG) Restore() { p.cur, p.stack = p.stack[len(p.stack)-1], p.stack[:len(p.stack)-1] }

func (m Matrix) then(n Matrix) Matrix { // n is applied first, then m
	return Matrix{
		m.A*n.A + m.C*n.B, m.B*n.A + m.D*n.B,
		m.A*n.C + m.C*n.D, m.B*n.C + m.D*n.D,
		m.A*n.E + m.C*n.F + m.E, m.B*n.E + m.D*n.F + m.F,
	}
}

func (m Matrix) apply(x, y float64) (float64, float64) {
	return m.A*x + m.C*y + m.E, m.B*x + m.D*y + m.F
}

func (p *PNG) Transform(m Matrix) { p.cur.m = p.cur.m.then(m) }

// Clip keeps the box's bounding rectangle: exact for the upright boxes the page uses, a little wide for a turned one.
func (p *PNG) Clip(x, y, w, h float64) {
	x0, y0, x1, y1 := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, c := range [4][2]float64{{x, y}, {x + w, y}, {x, y + h}, {x + w, y + h}} {
		px, py := p.cur.m.apply(c[0], c[1])
		x0, y0, x1, y1 = math.Min(x0, px), math.Min(y0, py), math.Max(x1, px), math.Max(y1, py)
	}
	p.cur.clip = p.cur.clip.Intersect(image.Rect(int(math.Floor(x0)), int(math.Floor(y0)), int(math.Ceil(x1)), int(math.Ceil(y1))))
}

// maxPixel is as far off the picture as anything is drawn. The rasterizer walks every row a line crosses, so a line
// billions of pixels long would keep the atrium busy for hours; past 2^25 px it would wrap around to the other side.
const maxPixel = 1 << 16

func fx(v float64) fixed.Int26_6 {
	if math.IsNaN(v) {
		return 0
	}
	return fixed.Int26_6(math.Round(min(max(v, -maxPixel), maxPixel) * 64))
}

func (p *PNG) pt(x, y float64) fixed.Point26_6 {
	px, py := p.cur.m.apply(x, y)
	return fixed.Point26_6{X: fx(px), Y: fx(py)}
}

// source is the paint: plain colour, or for a darken blend each pixel's darker of the page and the colour.
func (p *PNG) paint(c Color, blend string) {
	n := color.NRGBA{c.R, c.G, c.B, c.A}
	if blend != "darken" {
		p.scan.SetColor(n)
		return
	}
	p.scan.SetColor(rasterx.ColorFunc(func(x, y int) color.Color {
		d := p.img.RGBAAt(x, y)
		return color.NRGBA{min(d.R, c.R), min(d.G, c.G), min(d.B, c.B), c.A}
	}))
}

func (p *PNG) Path(path Path, st Style) {
	if len(path) == 0 || p.cur.clip.Empty() || st.Fill.None() && st.Stroke.None() {
		return
	}
	p.scan.SetClip(p.cur.clip)
	if !st.Fill.None() {
		if st.EvenOdd {
			// rasterx.ScannerGV ignores SetWinding (golang.org/x/image/vector is non-zero only),
			// so even-odd fills use a scanline scanner fed by rasterx.Filler for curve flattening.
			eo := &evenOddScanner{img: p.img, clip: p.cur.clip, col: st.Fill, blend: st.Blend, deadline: p.deadline}
			b := p.img.Bounds()
			f := rasterx.NewFiller(b.Dx(), b.Dy(), eo)
			p.feed(f, path, true)
			f.Draw()
			p.late = p.late || eo.late
		} else {
			p.paint(st.Fill, st.Blend)
			p.feed(p.fill, path, true)
			p.fill.Draw()
			p.fill.Clear()
		}
	}
	if !st.Stroke.None() {
		s := math.Sqrt(math.Abs(p.cur.m.A*p.cur.m.D - p.cur.m.B*p.cur.m.C)) // how far a page unit goes in pixels
		capf, gap, join := rasterx.ButtCap, rasterx.FlatGap, rasterx.MiterClip
		if st.Round {
			capf, gap, join = rasterx.RoundCap, rasterx.RoundGap, rasterx.Round
		}
		dashes := make([]float64, len(st.Dash))
		for i, d := range st.Dash {
			dashes[i] = d * s
		}
		p.dasher.SetStroke(fx(st.Width*s), 4*64, capf, nil, gap, join, dashes, 0)
		p.paint(st.Stroke, st.Blend)
		p.feed(p.dasher, path, false)
		p.dasher.Draw()
		p.dasher.Clear()
	}
}

// feed sends the path to a rasterizer. A fill closes every ring.
func (p *PNG) feed(a rasterx.Adder, path Path, closeAll bool) {
	open := false
	for _, g := range path {
		switch g.Op {
		case 'M':
			if open {
				a.Stop(closeAll)
			}
			a.Start(p.pt(g.P[0], g.P[1]))
			open = true
		case 'L':
			a.Line(p.pt(g.P[0], g.P[1]))
		case 'C':
			a.CubeBezier(p.pt(g.P[0], g.P[1]), p.pt(g.P[2], g.P[3]), p.pt(g.P[4], g.P[5]))
		case 'Z':
			if open {
				a.Stop(true)
				open = false
			}
		}
	}
	if open {
		a.Stop(closeAll)
	}
}

var fonts = func() [2]*sfnt.Font {
	var f [2]*sfnt.Font
	for i, d := range [][]byte{goregular.TTF, gobold.TTF} {
		f[i], _ = sfnt.Parse(d)
	}
	return f
}()

// Text draws each letter's outline as a filled path, so it turns and scales like everything else.
func (p *PNG) Text(x, y float64, s string, size float64, c Color, bold bool, align int) {
	f := fonts[0]
	if bold {
		f = fonts[1]
	}
	ppem := fixed.Int26_6(size * 64)
	var buf sfnt.Buffer
	var path Path
	glyphs := make([]struct {
		segs sfnt.Segments
		adv  float64
	}, 0, len(s))
	total := 0.0
	for _, r := range s {
		i, err := f.GlyphIndex(&buf, r)
		if err != nil {
			continue
		}
		segs, err := f.LoadGlyph(&buf, i, ppem, nil)
		if err != nil {
			continue
		}
		adv, _ := f.GlyphAdvance(&buf, i, ppem, font.HintingNone)
		glyphs = append(glyphs, struct {
			segs sfnt.Segments
			adv  float64
		}{append(sfnt.Segments(nil), segs...), float64(adv) / 64})
		total += float64(adv) / 64
	}
	switch align {
	case 1:
		x -= total / 2
	case 2:
		x -= total
	}
	q := func(v fixed.Point26_6, dx float64) (float64, float64) {
		return x + dx + float64(v.X)/64, y + float64(v.Y)/64
	}
	for _, g := range glyphs {
		open := false
		for _, sg := range g.segs {
			switch sg.Op {
			case sfnt.SegmentOpMoveTo:
				if open {
					path.Close()
				}
				path.Move(q(sg.Args[0], 0))
				open = true
			case sfnt.SegmentOpLineTo:
				path.Line(q(sg.Args[0], 0))
			case sfnt.SegmentOpQuadTo:
				cx, cy := q(sg.Args[0], 0)
				ex, ey := q(sg.Args[1], 0)
				path.Quad(cx, cy, ex, ey)
			case sfnt.SegmentOpCubeTo:
				a, b := q(sg.Args[0], 0)
				cc, d := q(sg.Args[1], 0)
				e, ff := q(sg.Args[2], 0)
				path.Cubic(a, b, cc, d, e, ff)
			}
		}
		if open {
			path.Close()
		}
		x += g.adv
	}
	p.Path(path, Style{Fill: c})
}

// maxPixels is the most pixels a picture may have to be drawn. A file can claim any size in a few bytes, and decoding
// it whole would run the hub out of memory (a 6 MB PNG that says 30000 by 30000 took 900 MB).
const maxPixels = 40 << 20

var errTooManyPixels = errors.New("picture too big to draw")

// decodeImage decodes a picture, after checking from its header that it is not too big.
func decodeImage(data []byte) (image.Image, error) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > maxPixels {
		return nil, errTooManyPixels
	}
	src, _, err := image.Decode(bytes.NewReader(data))
	return src, err
}

// decoded keeps the last pictures drawn, by their key, so that a page drawn again (each page the reader reads, each
// retry) does not decode its pictures again. It holds at most cachePixels pixels.
var decoded struct {
	sync.Mutex
	keys   []string
	images map[string]*image.NRGBA
	pixels int
}

const cachePixels = 48 << 20

func nrgbaOf(img Image) (*image.NRGBA, error) {
	if img.Key != "" {
		decoded.Lock()
		src, ok := decoded.images[img.Key]
		decoded.Unlock()
		if ok {
			return src, nil
		}
	}
	any, err := decodeImage(img.Data)
	if err != nil {
		return nil, err
	}
	src, ok := any.(*image.NRGBA)
	if !ok {
		src = image.NewNRGBA(any.Bounds())
		draw.Draw(src, src.Bounds(), any, any.Bounds().Min, draw.Src)
	}
	n := src.Bounds().Dx() * src.Bounds().Dy()
	if img.Key == "" || n > cachePixels {
		return src, nil
	}
	decoded.Lock()
	defer decoded.Unlock()
	if decoded.images == nil {
		decoded.images = map[string]*image.NRGBA{}
	}
	if _, ok := decoded.images[img.Key]; !ok {
		for decoded.pixels+n > cachePixels && len(decoded.keys) > 0 { // oldest out first
			old := decoded.images[decoded.keys[0]]
			decoded.pixels -= old.Bounds().Dx() * old.Bounds().Dy()
			delete(decoded.images, decoded.keys[0])
			decoded.keys = decoded.keys[1:]
		}
		decoded.images[img.Key] = src
		decoded.keys = append(decoded.keys, img.Key)
		decoded.pixels += n
	}
	return src, nil
}

// Image draws the picked part of img into the box (0, 0, w, h), sampling each pixel back through the current transform.
func (p *PNG) Image(img Image, w, h, cx, cy, cw, ch float64) bool {
	src, err := nrgbaOf(img)
	if err != nil || cw <= 0 || ch <= 0 || w <= 0 || h <= 0 {
		return false
	}
	m := p.cur.m
	det := m.A*m.D - m.B*m.C
	if det == 0 {
		return true
	}
	sb := src.Bounds()
	x0, y0, x1, y1 := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, c := range [4][2]float64{{0, 0}, {w, 0}, {0, h}, {w, h}} {
		px, py := m.apply(c[0], c[1])
		x0, y0, x1, y1 = math.Min(x0, px), math.Min(y0, py), math.Max(x1, px), math.Max(y1, py)
	}
	r := image.Rect(int(math.Floor(x0)), int(math.Floor(y0)), int(math.Ceil(x1)), int(math.Ceil(y1))).Intersect(p.cur.clip)
	for py := r.Min.Y; py < r.Max.Y; py++ {
		for px := r.Min.X; px < r.Max.X; px++ {
			dx, dy := float64(px)+0.5-m.E, float64(py)+0.5-m.F
			u, v := (m.D*dx-m.C*dy)/det, (-m.B*dx+m.A*dy)/det
			if u < 0 || v < 0 || u >= w || v >= h {
				continue
			}
			sx := float64(sb.Min.X) + (cx+u/w*cw)*float64(sb.Dx()) - 0.5
			sy := float64(sb.Min.Y) + (cy+v/h*ch)*float64(sb.Dy()) - 0.5
			p.img.SetRGBA(px, py, over(p.img.RGBAAt(px, py), bilinear(src, sx, sy)))
		}
	}
	return true
}

func bilinear(src *image.NRGBA, x, y float64) color.NRGBA {
	b := src.Bounds()
	x0, y0 := math.Floor(x), math.Floor(y)
	fx, fy := x-x0, y-y0
	at := func(i, j int) [4]float64 { // read straight from the pixels: no interface call or colour conversion per sample
		o := src.PixOffset(min(max(i, b.Min.X), b.Max.X-1), min(max(j, b.Min.Y), b.Max.Y-1))
		px := src.Pix[o : o+4 : o+4]
		return [4]float64{float64(px[0]), float64(px[1]), float64(px[2]), float64(px[3])}
	}
	a, bb, c, d := at(int(x0), int(y0)), at(int(x0)+1, int(y0)), at(int(x0), int(y0)+1), at(int(x0)+1, int(y0)+1)
	var o [4]uint8
	for k := range o {
		o[k] = uint8(math.Round((a[k]*(1-fx)+bb[k]*fx)*(1-fy) + (c[k]*(1-fx)+d[k]*fx)*fy))
	}
	return color.NRGBA{o[0], o[1], o[2], o[3]}
}

func over(dst color.RGBA, s color.NRGBA) color.RGBA {
	a := float64(s.A) / 255
	mix := func(d, c uint8) uint8 { return uint8(math.Round(float64(d)*(1-a) + float64(c)*a)) }
	return color.RGBA{mix(dst.R, s.R), mix(dst.G, s.G), mix(dst.B, s.B), 255}
}

type eoEdge struct{ x0, y0, x1, y1 float64 }

// evenOddScanner implements rasterx.Scanner with the even-odd winding rule and 4x vertical supersampling.
type evenOddScanner struct {
	img   *image.RGBA
	clip  image.Rectangle
	col   Color
	blend string
	cur   fixed.Point26_6
	edges []eoEdge

	deadline time.Time // zero for none
	late     bool      // the deadline passed half way
}

func (s *evenOddScanner) Start(a fixed.Point26_6)          { s.cur = a }
func (s *evenOddScanner) SetBounds(w, h int)               {}
func (s *evenOddScanner) SetColor(any)                     {}
func (s *evenOddScanner) SetWinding(bool)                  {}
func (s *evenOddScanner) SetClip(r image.Rectangle)        { s.clip = r }
func (s *evenOddScanner) Clear()                           { s.edges = s.edges[:0] }
func (s *evenOddScanner) GetPathExtent() fixed.Rectangle26_6 { return fixed.Rectangle26_6{} }

func (s *evenOddScanner) Line(b fixed.Point26_6) {
	a := s.cur
	s.cur = b
	if a.Y == b.Y {
		return
	}
	x0, y0, x1, y1 := float64(a.X)/64, float64(a.Y)/64, float64(b.X)/64, float64(b.Y)/64
	if y0 > y1 {
		x0, y0, x1, y1 = x1, y1, x0, y0
	}
	s.edges = append(s.edges, eoEdge{x0, y0, x1, y1})
}

func (s *evenOddScanner) Draw() {
	if len(s.edges) == 0 || s.clip.Empty() {
		return
	}
	slices.SortFunc(s.edges, func(a, b eoEdge) int { return cmp.Compare(a.y0, b.y0) })
	minY, maxY := s.edges[0].y0, s.edges[0].y1
	for _, e := range s.edges[1:] {
		maxY = math.Max(maxY, e.y1)
	}
	yStart := max(s.clip.Min.Y, int(math.Floor(minY)))
	yEnd := min(s.clip.Max.Y, int(math.Ceil(maxY)))
	if yStart >= yEnd {
		return
	}
	minX, maxX := s.clip.Min.X, s.clip.Max.X
	cov := make([]float64, maxX-minX)
	var xs []float64
	var active []eoEdge // the edges the row may cross: added as the rows reach them, dropped once past
	next := 0
	for y := yStart; y < yEnd; y++ {
		if !s.deadline.IsZero() && time.Now().After(s.deadline) {
			s.late = true
			return
		}
		clear(cov)
		for sub := range 4 {
			sy := float64(y) + (float64(sub)+0.5)/4
			xs = xs[:0]
			for ; next < len(s.edges) && s.edges[next].y0 <= sy; next++ {
				active = append(active, s.edges[next])
			}
			active = slices.DeleteFunc(active, func(e eoEdge) bool { return e.y1 <= sy })
			for _, e := range active {
				xs = append(xs, e.x0+(sy-e.y0)*(e.x1-e.x0)/(e.y1-e.y0))
			}
			slices.Sort(xs)
			for i := 0; i+1 < len(xs); i += 2 {
				x0, x1 := math.Max(xs[i], float64(minX)), math.Min(xs[i+1], float64(maxX))
				if x0 >= x1 {
					continue
				}
				lx, rx := int(math.Floor(x0)), int(math.Floor(x1))
				if lx == rx {
					if lx < maxX {
						cov[lx-minX] += x1 - x0
					}
					continue
				}
				cov[lx-minX] += float64(lx+1) - x0
				for x := lx + 1; x < rx; x++ {
					cov[x-minX] += 1
				}
				if rx < maxX && x1 > float64(rx) {
					cov[rx-minX] += x1 - float64(rx)
				}
			}
		}
		for i, v := range cov {
			if v <= 0 {
				continue
			}
			a := uint8(math.Round(float64(s.col.A) * math.Min(v/4, 1)))
			if a == 0 {
				continue
			}
			x := minX + i
			d := s.img.RGBAAt(x, y)
			sr, sg, sb := s.col.R, s.col.G, s.col.B
			if s.blend == "darken" {
				sr, sg, sb = min(d.R, sr), min(d.G, sg), min(d.B, sb)
			}
			s.img.SetRGBA(x, y, over(d, color.NRGBA{sr, sg, sb, a}))
		}
	}
}
