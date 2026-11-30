package inkdraw

import (
	"bytes"
	"compress/zlib"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"strings"
)

// PDF is a Canvas that writes a PDF file: every page is vector drawing (paths, text, and the pictures as they were picked).
// Text is Helvetica, which has no letters past Latin-1: others come out as "?" (shortcut: embed a font when that matters).
type PDF struct {
	out     bytes.Buffer
	offsets []int64 // by object number; 0 is not used
	pages   []int
	// the page being drawn
	content      bytes.Buffer
	depth        int
	gstates      map[string]string // key -> name
	gsOrder      []string
	images       map[string]int // key -> object, for the whole file
	pageImgs     map[int]string // object -> name, for this page
	pageW, pageH float64
}

const k = 72.0 / 2540.0 // points in a page unit

const (
	rootObj  = 1
	treeObj  = 2
	fontObj  = 3 // Helvetica; Helvetica-Bold is the next
	firstObj = 5
)

func NewPDF() *PDF {
	p := &PDF{offsets: make([]int64, firstObj)}
	p.out.WriteString("%PDF-1.4\n%\xe2\xe3\xcf\xd3\n")
	p.begin(fontObj)
	p.out.WriteString("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>\nendobj\n")
	p.begin(fontObj + 1)
	p.out.WriteString("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica-Bold /Encoding /WinAnsiEncoding >>\nendobj\n")
	return p
}

func (p *PDF) begin(n int) {
	for len(p.offsets) <= n {
		p.offsets = append(p.offsets, 0)
	}
	p.offsets[n] = int64(p.out.Len())
	fmt.Fprintf(&p.out, "%d 0 obj\n", n)
}

func (p *PDF) alloc() int { p.offsets = append(p.offsets, 0); return len(p.offsets) - 1 }

func (p *PDF) stream(n int, dict string, data []byte) {
	p.begin(n)
	fmt.Fprintf(&p.out, "<< %s /Length %d >>\nstream\n", dict, len(data))
	p.out.Write(data)
	p.out.WriteString("\nendstream\nendobj\n")
}

func deflate(b []byte) []byte {
	var z bytes.Buffer
	w := zlib.NewWriter(&z)
	w.Write(b)
	w.Close()
	return z.Bytes()
}

// BeginPage starts a page showing the part of the drawing from (x, y), w by h page units, on paper.
func (p *PDF) BeginPage(x, y, w, h float64, paper Color) {
	p.content.Reset()
	p.depth = 0
	p.gstates, p.gsOrder, p.pageImgs = map[string]string{}, nil, map[int]string{}
	p.pageW, p.pageH = w*k, h*k
	fmt.Fprintf(&p.content, "%s 0 0 %s %s %s cm\n", f6(k), f6(-k), f(-x*k), f(h*k+y*k)) // y down, in page units
	if !paper.None() {                                                                  // none where an original PDF page goes under (see Underlay)
		var bg Path
		bg.Rect(x, y, w, h)
		p.Path(bg, Style{Fill: paper})
	}
}

// EndPage writes the page.
func (p *PDF) EndPage() {
	for p.depth > 0 {
		p.Restore()
	}
	body := p.content.Bytes()
	cn := p.alloc()
	p.stream(cn, "/Filter /FlateDecode", deflate(body))
	pn := p.alloc()
	p.begin(pn)
	fmt.Fprintf(&p.out, "<< /Type /Page /Parent %d 0 R /MediaBox [0 0 %s %s] /Contents %d 0 R /Resources << /Font << /F1 %d 0 R /F2 %d 0 R >>", treeObj, f(p.pageW), f(p.pageH), cn, fontObj, fontObj+1)
	if len(p.pageImgs) > 0 {
		p.out.WriteString(" /XObject <<")
		for obj, name := range p.pageImgs {
			fmt.Fprintf(&p.out, " /%s %d 0 R", name, obj)
		}
		p.out.WriteString(" >>")
	}
	if len(p.gsOrder) > 0 {
		p.out.WriteString(" /ExtGState <<")
		for _, d := range p.gsOrder {
			fmt.Fprintf(&p.out, " /%s %s", p.gstates[d], d)
		}
		p.out.WriteString(" >>")
	}
	p.out.WriteString(" >> >>\nendobj\n")
	p.pages = append(p.pages, pn)
}

// Bytes finishes the file. At least one page is needed.
func (p *PDF) Bytes() []byte {
	p.begin(treeObj)
	fmt.Fprintf(&p.out, "<< /Type /Pages /Count %d /Kids [", len(p.pages))
	for _, n := range p.pages {
		fmt.Fprintf(&p.out, "%d 0 R ", n)
	}
	p.out.WriteString("] >>\nendobj\n")
	p.begin(rootObj)
	fmt.Fprintf(&p.out, "<< /Type /Catalog /Pages %d 0 R >>\nendobj\n", treeObj)
	xref := p.out.Len()
	fmt.Fprintf(&p.out, "xref\n0 %d\n0000000000 65535 f \n", len(p.offsets))
	for _, o := range p.offsets[1:] {
		fmt.Fprintf(&p.out, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&p.out, "trailer\n<< /Size %d /Root %d 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(p.offsets), rootObj, xref)
	return p.out.Bytes()
}

func (p *PDF) Save() { p.content.WriteString("q\n"); p.depth++ }
func (p *PDF) Restore() {
	if p.depth > 0 {
		p.content.WriteString("Q\n")
		p.depth--
	}
}

func (p *PDF) Transform(m Matrix) {
	fmt.Fprintf(&p.content, "%s %s %s %s %s %s cm\n", f6(m.A), f6(m.B), f6(m.C), f6(m.D), f(m.E), f(m.F))
}

func (p *PDF) Clip(x, y, w, h float64) {
	fmt.Fprintf(&p.content, "%s %s %s %s re W n\n", f(x), f(y), f(w), f(h))
}

func rgb(c Color, op string) string {
	return fmt.Sprintf("%s %s %s %s\n", f6(float64(c.R)/255), f6(float64(c.G)/255), f6(float64(c.B)/255), op)
}

// gs gives the name of a graphics state with these alphas and blend, and makes sure the page has it.
func (p *PDF) gs(fill, stroke float64, blend string) string {
	d := fmt.Sprintf("<< /ca %s /CA %s", f(fill), f(stroke))
	if blend == "darken" {
		d += " /BM /Darken"
	}
	d += " >>"
	if _, ok := p.gstates[d]; !ok {
		p.gstates[d] = fmt.Sprintf("G%d", len(p.gstates)+1)
		p.gsOrder = append(p.gsOrder, d)
	}
	return p.gstates[d]
}

func (p *PDF) Path(path Path, st Style) {
	if len(path) == 0 || st.Fill.None() && st.Stroke.None() {
		return
	}
	c := &p.content
	c.WriteString("q\n")
	fa, sa := st.Fill.opacity(), st.Stroke.opacity()
	if st.Fill.None() {
		fa = 1
	}
	if st.Stroke.None() {
		sa = 1
	}
	if fa != 1 || sa != 1 || st.Blend != "" {
		fmt.Fprintf(c, "/%s gs\n", p.gs(fa, sa, st.Blend))
	}
	if !st.Fill.None() {
		c.WriteString(rgb(st.Fill, "rg"))
	}
	if !st.Stroke.None() {
		c.WriteString(rgb(st.Stroke, "RG"))
		fmt.Fprintf(c, "%s w\n", f(st.Width))
		if st.Round {
			c.WriteString("1 J 1 j\n")
		}
		if len(st.Dash) > 0 {
			c.WriteString("[")
			for _, v := range st.Dash {
				c.WriteString(f(v) + " ")
			}
			c.WriteString("] 0 d\n")
		}
	}
	for _, g := range path {
		switch g.Op {
		case 'M':
			fmt.Fprintf(c, "%s %s m\n", f(g.P[0]), f(g.P[1]))
		case 'L':
			fmt.Fprintf(c, "%s %s l\n", f(g.P[0]), f(g.P[1]))
		case 'C':
			fmt.Fprintf(c, "%s %s %s %s %s %s c\n", f(g.P[0]), f(g.P[1]), f(g.P[2]), f(g.P[3]), f(g.P[4]), f(g.P[5]))
		case 'Z':
			c.WriteString("h\n")
		}
	}
	star := ""
	if st.EvenOdd {
		star = "*"
	}
	switch {
	case !st.Fill.None() && !st.Stroke.None():
		c.WriteString("B" + star + "\n")
	case !st.Fill.None():
		c.WriteString("f" + star + "\n")
	default:
		c.WriteString("S\n")
	}
	c.WriteString("Q\n")
}

// winAnsi is s as a PDF string in Latin-1; anything else is "?".
func winAnsi(s string) string {
	var b strings.Builder
	b.WriteByte('(')
	for _, r := range s {
		switch {
		case r == '(' || r == ')' || r == '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case r >= ' ' && r <= '~':
			b.WriteRune(r)
		case r >= 0xA0 && r <= 0xFF:
			fmt.Fprintf(&b, "\\%03o", r)
		default:
			b.WriteByte('?')
		}
	}
	b.WriteByte(')')
	return b.String()
}

func (p *PDF) Text(x, y float64, s string, size float64, col Color, bold bool, align int) {
	if align != 0 {
		w := Width(s, size, bold)
		if align == 1 {
			w /= 2
		}
		x -= w
	}
	font := "F1"
	if bold {
		font = "F2"
	}
	c := &p.content
	c.WriteString("q\n")
	if col.A != 255 {
		fmt.Fprintf(c, "/%s gs\n", p.gs(col.opacity(), 1, ""))
	}
	c.WriteString(rgb(col, "rg"))
	// The page is drawn y down, so the text matrix turns the letters back up.
	fmt.Fprintf(c, "BT /%s %s Tf 1 0 0 -1 %s %s Tm %s Tj ET\nQ\n", font, f(size), f(x), f(y), winAnsi(s))
}

// pdfImage is a picture ready to go in the file.
type pdfImage struct {
	w, h   int
	space  string
	filter string
	data   []byte
}

func prepare(data []byte) (pdfImage, bool) {
	if cfg, err := jpeg.DecodeConfig(bytes.NewReader(data)); err == nil {
		switch cfg.ColorModel {
		case color.YCbCrModel:
			return pdfImage{cfg.Width, cfg.Height, "/DeviceRGB", "/DCTDecode", data}, true
		case color.GrayModel:
			return pdfImage{cfg.Width, cfg.Height, "/DeviceGray", "/DCTDecode", data}, true
		}
		return pdfImage{}, false // CMYK
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return pdfImage{}, false
	}
	b := img.Bounds()
	flat := image.NewRGBA(b) // transparent parts go on white (shortcut: no soft mask)
	draw.Draw(flat, b, image.NewUniform(color.White), image.Point{}, draw.Src)
	draw.Draw(flat, b, img, b.Min, draw.Over)
	raw := make([]byte, 0, b.Dx()*b.Dy()*3)
	for i := 0; i < len(flat.Pix); i += 4 {
		raw = append(raw, flat.Pix[i], flat.Pix[i+1], flat.Pix[i+2])
	}
	return pdfImage{b.Dx(), b.Dy(), "/DeviceRGB", "/FlateDecode", deflate(raw)}, true
}

func (p *PDF) Image(img Image, w, h, cx, cy, cw, ch float64) bool {
	if cw <= 0 || ch <= 0 {
		return false
	}
	obj, ok := p.images[img.Key]
	if !ok {
		pi, good := prepare(img.Data)
		if !good {
			return false
		}
		if p.images == nil {
			p.images = map[string]int{}
		}
		obj = p.alloc()
		p.stream(obj, fmt.Sprintf("/Type /XObject /Subtype /Image /Width %d /Height %d /ColorSpace %s /BitsPerComponent 8 /Filter %s", pi.w, pi.h, pi.space, pi.filter), pi.data)
		p.images[img.Key] = obj
	}
	name, ok := p.pageImgs[obj]
	if !ok {
		name = fmt.Sprintf("Im%d", len(p.pageImgs)+1)
		p.pageImgs[obj] = name
	}
	fw, fh := w/cw, h/ch
	p.Save()
	p.Clip(0, 0, w, h)
	fmt.Fprintf(&p.content, "%s 0 0 %s %s %s cm /%s Do\n", f(fw), f(-fh), f(-cx*fw), f(-cy*fh+fh), name)
	p.Restore()
	return true
}
