package inkdraw

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"html"
	"net/http"
	"strconv"
)

// SVG is a Canvas that writes an SVG picture. A picture inside it is written as a data: URL, since an SVG shown as an
// image cannot load anything else.
type SVG struct {
	b      bytes.Buffer
	clips  int
	opened []int // groups opened by each Save, so Restore closes them
	depth  int
}

func f(v float64) string { return strconv.FormatFloat(v, 'f', 2, 64) }

// NewSVG starts a picture of a w by h page. paper is its colour; x and y are the page's top left (they are not zero for a
// canvas that runs off its start).
func NewSVG(x, y, w, h float64, paper Color) *SVG {
	s := &SVG{}
	fmt.Fprintf(&s.b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="%s %s %s %s" width="%s" height="%s" font-family="Helvetica, Arial, 'Liberation Sans', sans-serif">`, f(x), f(y), f(w), f(h), f(w/10), f(h/10))
	if !paper.None() {
		fmt.Fprintf(&s.b, `<rect x="%s" y="%s" width="%s" height="%s" fill="%s"/>`, f(x), f(y), f(w), f(h), paper.hex())
	}
	return s
}

// Bytes closes the picture and gives it.
func (s *SVG) Bytes() []byte {
	for s.depth > 0 {
		s.Restore()
	}
	return append(s.b.Bytes(), "</svg>"...)
}

func (s *SVG) Save() { s.opened = append(s.opened, 0); s.depth++ }

func (s *SVG) Restore() {
	if len(s.opened) == 0 {
		return
	}
	n := s.opened[len(s.opened)-1]
	s.opened = s.opened[:len(s.opened)-1]
	s.depth--
	for ; n > 0; n-- {
		s.b.WriteString("</g>")
	}
}

func (s *SVG) group(attrs string) {
	if len(s.opened) == 0 {
		s.Save()
	}
	s.opened[len(s.opened)-1]++
	fmt.Fprintf(&s.b, "<g %s>", attrs)
}

func (s *SVG) Transform(m Matrix) {
	s.group(fmt.Sprintf(`transform="matrix(%s %s %s %s %s %s)"`, f6(m.A), f6(m.B), f6(m.C), f6(m.D), f(m.E), f(m.F)))
}

func f6(v float64) string { return strconv.FormatFloat(v, 'f', 6, 64) }

func (s *SVG) Clip(x, y, w, h float64) {
	s.clips++
	fmt.Fprintf(&s.b, `<clipPath id="c%d"><rect x="%s" y="%s" width="%s" height="%s"/></clipPath>`, s.clips, f(x), f(y), f(w), f(h))
	s.group(fmt.Sprintf(`clip-path="url(#c%d)"`, s.clips))
}

func (s *SVG) Path(p Path, st Style) {
	if len(p) == 0 || st.Fill.None() && st.Stroke.None() {
		return
	}
	var d bytes.Buffer
	for _, g := range p {
		switch g.Op {
		case 'M', 'L':
			fmt.Fprintf(&d, "%c%s %s", g.Op, f(g.P[0]), f(g.P[1]))
		case 'C':
			fmt.Fprintf(&d, "C%s %s %s %s %s %s", f(g.P[0]), f(g.P[1]), f(g.P[2]), f(g.P[3]), f(g.P[4]), f(g.P[5]))
		case 'Z':
			d.WriteByte('Z')
		}
	}
	fmt.Fprintf(&s.b, `<path d="%s"`, d.String())
	if st.Fill.None() {
		s.b.WriteString(` fill="none"`)
	} else {
		fmt.Fprintf(&s.b, ` fill="%s"`, st.Fill.hex())
		if st.Fill.A != 255 {
			fmt.Fprintf(&s.b, ` fill-opacity="%s"`, f(st.Fill.opacity()))
		}
		if st.EvenOdd {
			s.b.WriteString(` fill-rule="evenodd"`)
		}
	}
	if !st.Stroke.None() {
		fmt.Fprintf(&s.b, ` stroke="%s" stroke-width="%s"`, st.Stroke.hex(), f(st.Width))
		if st.Stroke.A != 255 {
			fmt.Fprintf(&s.b, ` stroke-opacity="%s"`, f(st.Stroke.opacity()))
		}
		if st.Round {
			s.b.WriteString(` stroke-linecap="round" stroke-linejoin="round"`)
		}
		if len(st.Dash) > 0 {
			s.b.WriteString(` stroke-dasharray="`)
			for i, v := range st.Dash {
				if i > 0 {
					s.b.WriteByte(' ')
				}
				s.b.WriteString(f(v))
			}
			s.b.WriteByte('"')
		}
	}
	if st.Blend != "" {
		fmt.Fprintf(&s.b, ` style="mix-blend-mode:%s"`, st.Blend)
	}
	s.b.WriteString("/>")
}

func (s *SVG) Text(x, y float64, t string, size float64, c Color, bold bool, align int) {
	anchor := [3]string{"start", "middle", "end"}[min(max(align, 0), 2)] // a page can carry a number this build doesn't know
	fmt.Fprintf(&s.b, `<text x="%s" y="%s" font-size="%s" fill="%s"`, f(x), f(y), f(size), c.hex())
	if c.A != 255 {
		fmt.Fprintf(&s.b, ` fill-opacity="%s"`, f(c.opacity()))
	}
	if bold {
		s.b.WriteString(` font-weight="bold"`)
	}
	if align != 0 {
		fmt.Fprintf(&s.b, ` text-anchor="%s"`, anchor)
	}
	fmt.Fprintf(&s.b, ` xml:space="preserve">%s</text>`, html.EscapeString(t))
}

func (s *SVG) Image(img Image, w, h, cx, cy, cw, ch float64) bool {
	mime := http.DetectContentType(img.Data)
	if mime != "image/jpeg" && mime != "image/png" && mime != "image/gif" && mime != "image/webp" || cw <= 0 || ch <= 0 {
		return false
	}
	fw, fh := w/cw, h/ch // the whole picture's size, so that the part picked fills the box
	s.Save()
	s.Clip(0, 0, w, h)
	fmt.Fprintf(&s.b, `<image x="%s" y="%s" width="%s" height="%s" preserveAspectRatio="none" href="data:%s;base64,%s"/>`,
		f(-cx*fw), f(-cy*fh), f(fw), f(fh), mime, base64.StdEncoding.EncodeToString(img.Data))
	s.Restore()
	return true
}
