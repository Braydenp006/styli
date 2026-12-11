package importer

import (
	"archive/zip"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"path"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf16"

	"styli/core/internal/ink/inkpb"
)

// Reading Samsung Notes' .sdocx files.
//
// The layout follows the reader in github.com/TypeToInk/typetoink
// (src/typetoink/sdocx.py, MIT licence, see NOTICE) and the notes in
// github.com/bxff/samsung-notes-format (MIT). This is a fresh Go port of what
// those describe; nothing is copied from the GPL-licensed twangodev/sdocx.
//
// An .sdocx is a zip: pageIdInfo.dat lists the pages in order, each page is
// <id>.page, and pictures sit in media/ as <media id>@<name>. A page holds
// layers of objects (pen strokes, text, pictures), each object a chain of
// frames. Numbers are little-endian. A page is 1440 canvas units wide.

const (
	sdKindStroke = 1
	sdKindImage  = 3
	// sdMaxDepth caps how deep objects may nest.
	sdMaxDepth = 32
)

var errSamsung = errors.New("its pages are damaged")

// sdReader reads little-endian values and remembers the first overrun.
type sdReader struct {
	b   []byte
	bad bool
}

func (r *sdReader) ok(o, n int) bool {
	if o < 0 || n < 0 || o+n > len(r.b) || o+n < o {
		r.bad = true
		return false
	}
	return true
}
func (r *sdReader) u8(o int) int {
	if !r.ok(o, 1) {
		return 0
	}
	return int(r.b[o])
}
func (r *sdReader) u16(o int) int {
	if !r.ok(o, 2) {
		return 0
	}
	return int(binary.LittleEndian.Uint16(r.b[o:]))
}
func (r *sdReader) u32(o int) uint32 {
	if !r.ok(o, 4) {
		return 0
	}
	return binary.LittleEndian.Uint32(r.b[o:])
}
func (r *sdReader) i32(o int) int32 { return int32(r.u32(o)) }
func (r *sdReader) f32(o int) float64 {
	return float64(math.Float32frombits(r.u32(o)))
}
func (r *sdReader) f64(o int) float64 {
	if !r.ok(o, 8) {
		return 0
	}
	return math.Float64frombits(binary.LittleEndian.Uint64(r.b[o:]))
}

// str16 reads a u16 count of UTF-16 units, then the text.
func (r *sdReader) str16(o int) (string, int) {
	n := r.u16(o)
	if !r.ok(o+2, 2*n) {
		return "", o + 2
	}
	u := make([]uint16, n)
	for i := range u {
		u[i] = binary.LittleEndian.Uint16(r.b[o+2+2*i:])
	}
	return string(utf16.Decode(u)), o + 2 + 2*n
}

// masks reads a property mask and a field mask, each length-prefixed.
func (r *sdReader) masks(o int) (prop, field uint64, next int) {
	read := func(o int) (uint64, int) {
		n := r.u8(o)
		if n > 8 || !r.ok(o+1, n) {
			r.bad = true
			return 0, o + 1
		}
		var v uint64
		for i := n - 1; i >= 0; i-- {
			v = v<<8 | uint64(r.b[o+1+i])
		}
		return v, o + 1 + n
	}
	prop, o = read(o)
	field, o = read(o)
	return prop, field, o
}

type sdObject struct {
	kind     int
	payload  []byte
	children []sdObject
}

func sdParseObject(r *sdReader, o, depth int) (sdObject, int) {
	if depth > sdMaxDepth {
		r.bad = true
		return sdObject{}, o
	}
	kind, nch, size := r.u8(o), r.u16(o+1), int(r.u32(o+3))
	if size < 32 || !r.ok(o+7, size) {
		r.bad = true
		return sdObject{}, o
	}
	ob := sdObject{kind: kind, payload: r.b[o+7 : o+7+size-32]}
	o += 7 + size
	for i := 0; i < nch && !r.bad; i++ {
		var c sdObject
		c, o = sdParseObject(r, o, depth+1)
		ob.children = append(ob.children, c)
	}
	return ob, o
}

func (ob sdObject) walk(f func(sdObject)) {
	f(ob)
	for _, c := range ob.children {
		c.walk(f)
	}
}

type sdFrame struct {
	at, size, kind int
	flex           int // where the flexible fields start, from the frame's start; 0 when there are none
	prop, field    uint64
	fixed          int // where the fixed fields start, in the payload
}

// frames splits an object's payload into its frames.
func (ob sdObject) frames() ([]sdFrame, *sdReader) {
	r := &sdReader{b: ob.payload}
	var out []sdFrame
	for o := 0; o < len(ob.payload); {
		size := int(r.u32(o))
		if size < 12 || !r.ok(o, size) {
			r.bad = true
			break
		}
		f := sdFrame{at: o, size: size, kind: int(int16(r.u16(o + 4))), flex: int(r.u32(o + 6))}
		f.prop, f.field, f.fixed = r.masks(o + 10)
		out = append(out, f)
		o += size
	}
	return out, r
}

// bbox reads the bounds in an object's first (common) frame: left, top,
// right, bottom.
func (ob sdObject) bbox() ([4]float64, bool) {
	fr, r := ob.frames()
	if len(fr) == 0 || fr[0].kind != 0 {
		return [4]float64{}, false
	}
	o := fr[0].fixed
	if r.u16(o+4) != 36 {
		return [4]float64{}, false
	}
	o += 4 + 2 + 36 + 8
	var b [4]float64
	for i := range b {
		b[i] = r.f64(o + 8*i)
	}
	if r.bad || b[2] < b[0] || b[3] < b[1] || math.IsNaN(b[0]+b[1]+b[2]+b[3]) {
		return [4]float64{}, false
	}
	return b, true
}

type sdStroke struct {
	x, y, pressure []float64
	color          uint32
	width          float64
}

func smag(v int) float64 {
	if v&0x8000 != 0 {
		return -float64(v & 0x7FFF)
	}
	return float64(v)
}

// stroke reads a pen stroke from its second frame.
func (ob sdObject) stroke() (sdStroke, bool) {
	fr, r := ob.frames()
	if len(fr) < 2 || fr[1].kind != 1 {
		return sdStroke{}, false
	}
	f := fr[1]
	o := f.fixed
	n := r.u16(o)
	o += 2
	if n == 0 {
		return sdStroke{}, false
	}
	s := sdStroke{color: 0xFF000000, width: 3}
	s.x, s.y, s.pressure = make([]float64, n), make([]float64, n), make([]float64, n)
	if f.prop&1 != 0 {
		x, y := r.f64(o), r.f64(o+8)
		o += 16
		s.x[0], s.y[0] = x, y
		for i := 1; i < n; i++ {
			x += smag(r.u16(o)) / 32
			y += smag(r.u16(o+2)) / 32
			o += 4
			s.x[i], s.y[i] = x, y
		}
		p := r.f32(o)
		o += 4
		s.pressure[0] = p
		for i := 1; i < n; i++ {
			p += smag(r.u16(o)) / 4096
			o += 2
			s.pressure[i] = p
		}
	} else {
		for i := 0; i < n; i++ {
			s.x[i], s.y[i] = r.f64(o+16*i), r.f64(o+16*i+8)
		}
		o += 16 * n
		for i := 0; i < n; i++ {
			s.pressure[i] = r.f32(o + 4*i)
		}
	}
	if r.bad {
		return sdStroke{}, false
	}
	// The style: flexible fields in bit order, colour at bit 2, width at bit 3.
	if f.flex > 0 {
		k := f.at + f.flex
		for bit := 0; bit < 26; bit++ {
			if f.field&(1<<bit) == 0 {
				continue
			}
			if !r.ok(k, 4) || k+4 > f.at+f.size {
				break
			}
			switch bit {
			case 2:
				s.color = r.u32(k)
			case 3:
				if w := r.f32(k); w > 0 && w < 1000 {
					s.width = w
				}
			}
			switch bit {
			case 0, 1, 2, 3, 7, 8, 10, 13:
				k += 4
				continue
			}
			break
		}
	}
	for i := range s.x {
		if math.IsNaN(s.x[i]) || math.IsNaN(s.y[i]) || math.IsInf(s.x[i], 0) || math.IsInf(s.y[i], 0) {
			return sdStroke{}, false
		}
	}
	return s, true
}

// mediaID reads which picture an image object shows: the fill effect in its
// shape frame (type 7), when that frame's flexible fields start with it.
func (ob sdObject) mediaID() (int, bool) {
	fr, r := ob.frames()
	for _, f := range fr {
		if f.kind != 7 || f.flex == 0 || f.field&(1<<5) == 0 || f.field&0x1F != 0 {
			continue
		}
		k := f.at + f.flex
		// u32 size, the effect's kind (2 is a picture), a byte, then the id.
		if r.u8(k+4) != 2 {
			continue
		}
		id := int(r.i32(k + 6))
		if !r.bad && id >= 0 {
			return id, true
		}
	}
	return 0, false
}

type sdPage struct {
	width, height float64
	template      int
	hasTemplate   bool
	layers        [][]sdObject
}

func sdParsePage(b []byte) (sdPage, error) {
	r := &sdReader{b: b}
	layerAt := int(r.u32(0))
	flexAt := int(r.u32(4))
	_, field, o := r.masks(8)
	pg := sdPage{width: float64(r.u32(o + 4)), height: float64(r.u32(o + 8))}
	// The page's flexible fields; the paper is bit 9. Read it only when every
	// earlier field is one whose size is known.
	if flexAt > 0 && field&(1<<9) != 0 && field&0b1_1000_1110 == 0 {
		k := flexAt
		if field&1 != 0 {
			k += 32
		}
		for bit := 4; bit <= 6; bit++ {
			if field&(1<<bit) != 0 {
				k += 4
			}
		}
		if k+4 <= layerAt {
			pg.template, pg.hasTemplate = int(r.i32(k)), true
		}
	}
	nl := r.u16(layerAt)
	o = layerAt + 4
	for i := 0; i < nl && !r.bad; i++ {
		hs := int(r.u32(o))
		if hs < 4 {
			r.bad = true
			break
		}
		o += hs
		n := int(r.u32(o))
		o += 4
		var objs []sdObject
		for j := 0; j < n && !r.bad; j++ {
			var ob sdObject
			ob, o = sdParseObject(r, o, 0)
			objs = append(objs, ob)
		}
		o += 32
		pg.layers = append(pg.layers, objs)
	}
	if r.bad || pg.width <= 0 || pg.height <= 0 {
		return sdPage{}, errSamsung
	}
	return pg, nil
}

// Samsung's papers in the order it numbers them, as Styli's.
var sdTemplates = []inkpb.Template{
	inkpb.Template_TEMPLATE_BLANK,
	inkpb.Template_TEMPLATE_LINED_NARROW, inkpb.Template_TEMPLATE_LINED, inkpb.Template_TEMPLATE_LINED_WIDE,
	inkpb.Template_TEMPLATE_GRID, inkpb.Template_TEMPLATE_GRID_MEDIUM, inkpb.Template_TEMPLATE_GRID_LARGE,
	inkpb.Template_TEMPLATE_DOTS_SMALL, inkpb.Template_TEMPLATE_DOTS, inkpb.Template_TEMPLATE_DOTS,
}

// sdStamp is the date Samsung Notes adds to an exported file's name.
var sdStamp = regexp.MustCompile(`_\d{6}_\d{6}(?: \(\d+\))?$`)

func readSamsung(z *zip.Reader, name string) (*Notebook, error) {
	title := strings.TrimSuffix(path.Base(name), path.Ext(name))
	title = strings.TrimSpace(sdStamp.ReplaceAllString(title, ""))
	if title == "" {
		title = "Samsung note"
	}
	nb := &Notebook{Title: title}

	info := zipFile(z, "pageIdInfo.dat")
	r := &sdReader{b: info}
	count := r.u16(32)
	var ids []string
	for i, o := 0, 34; i < count && !r.bad; i++ {
		var id string
		id, o = r.str16(o)
		o += 32
		ids = append(ids, id)
	}
	if r.bad || len(ids) == 0 {
		return nil, fmt.Errorf("Samsung note %q: %w", title, errSamsung)
	}
	if len(ids) > maxPages {
		ids = ids[:maxPages]
	}

	media := map[int]string{}
	for _, f := range z.File {
		dir, base := path.Split(f.Name)
		if dir != "media/" {
			continue
		}
		if at := strings.IndexByte(base, '@'); at > 0 {
			if id, err := strconv.Atoi(base[:at]); err == nil {
				media[id] = f.Name
			}
		}
	}

	for _, id := range ids {
		raw := zipFile(z, id+".page")
		if raw == nil {
			return nil, fmt.Errorf("Samsung note %q: a page is missing", title)
		}
		sp, err := sdParsePage(raw)
		if err != nil {
			return nil, fmt.Errorf("Samsung note %q: %w", title, err)
		}
		scale := float64(a4W) / sp.width
		pg := Page{Width: a4W, Height: clampU32(sp.height * scale)}
		if sp.hasTemplate && sp.template >= 0 && sp.template < len(sdTemplates) {
			pg.Template = sdTemplates[sp.template]
		}
		for _, layer := range sp.layers {
			for _, top := range layer {
				top.walk(func(ob sdObject) {
					switch ob.kind {
					case sdKindStroke:
						st, ok := ob.stroke()
						if !ok {
							nb.skip("stroke")
							return
						}
						pg.Strokes = append(pg.Strokes, sdToStroke(st, scale))
					case sdKindImage:
						box, okB := ob.bbox()
						mid, okM := ob.mediaID()
						var data []byte
						if okM {
							if f, ok := media[mid]; ok {
								data = zipFile(z, f)
							}
						}
						ext, w, h, okI := imageInfo(data)
						if !okB || !okI {
							nb.skip("picture")
							return
						}
						pg.Images = append(pg.Images, Image{
							X: clampI32(box[0] * scale), Y: clampI32(box[1] * scale),
							Width: clampU32((box[2] - box[0]) * scale), Height: clampU32((box[3] - box[1]) * scale),
							Data: data, Ext: ext, SrcW: uint32(w), SrcH: uint32(h),
						})
					case 2:
						// shortcut: Samsung text boxes are counted, not read; their text is in a rich-text block not decoded yet.
						nb.skip("text box")
					}
				})
			}
		}
		nb.Pages = append(nb.Pages, pg)
	}
	fixDarkPaperInk(nb)
	return nb, nil
}

func sdToStroke(st sdStroke, scale float64) Stroke {
	s := Stroke{Tool: inkpb.Tool_TOOL_PEN, Color: st.color, Width: clampU32(st.width * scale)}
	if a := st.color >> 24; a < 0xFF {
		s.Tool = inkpb.Tool_TOOL_HIGHLIGHTER
		if a == 0 {
			s.Color |= 0x99 << 24
		}
	}
	s.X = make([]int32, len(st.x))
	s.Y = make([]int32, len(st.y))
	s.Pressure = make([]byte, len(st.x))
	full := true
	for i := range st.x {
		s.X[i] = clampI32(st.x[i] * scale)
		s.Y[i] = clampI32(st.y[i] * scale)
		p := st.pressure[i]
		if math.IsNaN(p) {
			p = 1
		}
		s.Pressure[i] = byte(math.Max(1, math.Min(255, math.Round(p*255))))
		if s.Pressure[i] != 255 {
			full = false
		}
	}
	if full {
		s.Pressure = nil
	}
	return s
}
