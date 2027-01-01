package importer

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"math"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"

	"styli/core/internal/ink/inkpb"
)

// Reading Notability's .note files.
//
// A .note file is a zip holding one folder: Session.plist (an NSKeyedArchiver
// binary plist with the whole note), metadata.plist, and the note's PDFs/,
// Images/ and Recordings/. The layout follows the public notes of
// github.com/lh/notability-to-pdf (MIT, docs/NOTABILITY_FORMAT.md and
// docs/NATIVE_PAGES.md) and alicja.dev's 2019 write-up; no code is taken from
// either.
//
// A note is one tall canvas, C points wide, that every page tiles from the
// top. Strokes, text and pictures are placed on that canvas, not on a page, so
// each is given to the page its middle falls on. A page is laid out at its
// export size: 612 points wide on letter paper (595.28 on A4), or a PDF page
// scaled to that width (landscape ones to 792 or 841.89).

const (
	nbDefaultCanvas = 768.0 // the canvas width of the oldest notes, which do not say
	nbLetterW       = 612.0
	nbLetterH       = 803.25 // a native page on letter paper, as Notability exports it
	nbLetterLandW   = 792.0
	nbA4W           = 595.28
	nbA4H           = 841.89
	nbA4LandW       = 841.89
	// Where Notability's own export puts the canvas on a page, in export points:
	// measured against its renders by notability-to-pdf.
	nbOffsetX = 12.0
	nbOffsetY = -4.0
	// Typed text: Notability's default size and line height, and the margins of
	// text that flows down the note.
	nbFontSize    = 12.0
	nbLineHeight  = 1.1641
	nbLeftMargin  = 5.5
	nbRightMargin = 55.0
	nbIntMax      = math.MaxInt64
)

// nbStyle is Notability's tool for a stroke (one byte per stroke).
const (
	nbPen         = 3
	nbHighlighter = 4
)

// readNotability reads every note in a .note zip.
func readNotability(z *zip.Reader) ([]*Notebook, error) {
	var out []*Notebook
	for _, f := range z.File {
		if path.Base(f.Name) != "Session.plist" || strings.HasPrefix(path.Base(path.Dir(f.Name)), "__MACOSX") {
			continue
		}
		nb, err := readNotabilityNote(z, path.Dir(f.Name))
		if err != nil {
			return nil, err
		}
		out = append(out, nb)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%w: no Session.plist in the Notability file", ErrNotRecognised)
	}
	return out, nil
}

// zipFile returns a member's bytes, or nil if it is not there or too big.
func zipFile(z *zip.Reader, name string) []byte {
	for _, f := range z.File {
		if f.Name == name {
			b, err := readMember(f)
			if err != nil {
				return nil
			}
			return b
		}
	}
	return nil
}

// pageDims is the size of each page of a PDF. pdfcpu panics on some damaged files, which must not close the app.
func pageDims(b []byte) (dims []types.Dim, err error) {
	defer func() {
		if x := recover(); x != nil {
			dims, err = nil, fmt.Errorf("malformed PDF: %v", x)
		}
	}()
	return api.PageDims(context.Background(), bytes.NewReader(b), model.NewDefaultConfiguration())
}

type nbPage struct {
	exportW, exportH float64 // the page's size, in points
	scale            float64 // canvas to export points
	top, height      float64 // where the page is on the canvas, in canvas units
}

func readNotabilityNote(z *zip.Reader, dir string) (*Notebook, error) {
	join := func(p string) string {
		if dir == "." || dir == "" {
			return p
		}
		return dir + "/" + p
	}
	a, err := newArchive(zipFile(z, join("Session.plist")))
	if err != nil {
		return nil, fmt.Errorf("Notability note %q: %w", path.Base(dir), err)
	}
	root := a.root
	nb := &Notebook{Title: strings.TrimSpace(a.str(a.field(root, "name")))}
	if nb.Title == "" {
		nb.Title = path.Base(dir)
	}
	if t, ok := num(a.path(root, "creationDate", "NS.time")); ok && t > 0 {
		nb.Made = time.Date(2001, 1, 1, 0, 0, 0, 0, time.UTC).Add(time.Duration(t * float64(time.Second)))
	}
	rich := a.field(root, "richText")

	canvas, ok := num(a.path(rich, "reflowState", "pageWidthInDocumentCoordsKey"))
	if !ok || canvas < 50 || canvas > 5000 {
		canvas = nbDefaultCanvas
	}
	a4 := false
	for _, holder := range []any{root, rich} {
		if s := strings.ToLower(a.str(a.path(holder, "documentPaperAttributes", "paperSize"))); s != "" {
			a4 = s == "a4"
		}
	}
	nativeW, nativeH, landW := nbLetterW, nbLetterH, nbLetterLandW
	if a4 {
		nativeW, nativeH, landW = nbA4W, nbA4H, nbA4LandW
	}

	// The PDFs the note's pages are drawn on, each read once.
	pdfIndex := map[string]int{}
	pdfDims := map[string][][2]float64{}
	pdfOf := func(name string) (int, [][2]float64, bool) {
		if name == "" {
			return 0, nil, false
		}
		if i, ok := pdfIndex[name]; ok {
			return i, pdfDims[name], true
		}
		b := zipFile(z, join("PDFs/"+name))
		if b == nil {
			return 0, nil, false
		}
		dims, err := pageDims(b)
		if err != nil || len(dims) == 0 {
			return 0, nil, false
		}
		ds := make([][2]float64, len(dims))
		for i, d := range dims {
			ds[i] = [2]float64{d.Width, d.Height}
		}
		pdfIndex[name] = len(nb.PDFs)
		pdfDims[name] = ds
		nb.PDFs = append(nb.PDFs, b)
		return pdfIndex[name], ds, true
	}

	layout := a.list(a.field(rich, "pageLayoutArray"))
	if len(layout) == 0 {
		layout = a.list(a.path(root, "NBNoteTakingSessionDocumentPaperLayoutModelKey", "pageLayoutArray"))
	}
	var geo []nbPage
	addPage := func(w, h float64, pg Page) {
		s := w / canvas
		top := 0.0
		if n := len(geo); n > 0 {
			top = geo[n-1].top + geo[n-1].height
		}
		geo = append(geo, nbPage{exportW: w, exportH: h, scale: s, top: top, height: h / s})
		pg.Width = clampU32(w * unitsPerPoint)
		pg.Height = clampU32(h * unitsPerPoint)
		nb.Pages = append(nb.Pages, pg)
	}
	for _, entry := range layout {
		if len(geo) >= maxPages {
			break
		}
		d := a.dict(entry)
		name := a.str(d["kPageLayoutPDFFileNameKey"])
		if name == "" {
			name = a.str(a.field(d["kPageLayoutPDFFileKey"], "pdfFileName"))
		}
		pn, _ := num(d["kPageLayoutPDFPageNumberKey"])
		if src, dims, ok := pdfOf(name); ok && pn >= 1 && pn < nbIntMax && int(pn) <= len(dims) {
			sw, sh := dims[int(pn)-1][0], dims[int(pn)-1][1]
			if sw > 0 && sh > 0 {
				w := nativeW
				if sw > sh {
					w = landW
				}
				addPage(w, sh*w/sw, Page{PDFPage: uint32(pn), PDFSource: uint32(src)})
				continue
			}
		}
		addPage(nativeW, nativeH, Page{})
	}

	strokes, err := nbStrokes(a, a.path(rich, "Handwriting Overlay", "SpatialHash"))
	if err != nil {
		return nil, fmt.Errorf("Notability note %q: %w", nb.Title, err)
	}
	type placed struct {
		cy   float64 // the canvas height of its middle
		page func(p *Page, g nbPage)
	}
	var items []placed
	bottom := 0.0
	for _, st := range strokes {
		st := st
		minY, maxY := math.Inf(1), math.Inf(-1)
		for _, y := range st.y {
			minY, maxY = math.Min(minY, y), math.Max(maxY, y)
		}
		bottom = math.Max(bottom, maxY)
		items = append(items, placed{(minY + maxY) / 2, func(p *Page, g nbPage) {
			s := Stroke{Tool: inkpb.Tool_TOOL_PEN, Color: st.color, Width: clampU32(st.width * g.scale * unitsPerPoint)}
			if st.style == nbHighlighter {
				s.Tool = inkpb.Tool_TOOL_HIGHLIGHTER
				if s.Color>>24 > 0x99 {
					s.Color = s.Color&0xFFFFFF | 0x99<<24
				}
			}
			s.X = make([]int32, len(st.x))
			s.Y = make([]int32, len(st.y))
			for k := range st.x {
				s.X[k] = clampI32((st.x[k]*g.scale + nbOffsetX) * unitsPerPoint)
				s.Y[k] = clampI32(((st.y[k]-g.top)*g.scale + nbOffsetY) * unitsPerPoint)
			}
			p.Strokes = append(p.Strokes, s)
		}})
	}

	// Typed text that flows down the note from the top: blank lines are how it
	// was pushed further down, so they set where it starts.
	// shortcut: Notability text keeps its words and lines, not its fonts, sizes or colours.
	if flow := a.str(a.dict(a.field(rich, "attributedString"))["stringKey"]); strings.TrimSpace(flow) != "" {
		lead := len(flow) - len(strings.TrimLeft(flow, "\n\r"))
		lines := strings.Count(flow[:lead], "\n")
		y := float64(lines) * nbFontSize * nbLineHeight
		text := strings.TrimRight(strings.TrimLeft(flow, "\n\r"), "\n\r ")
		bottom = math.Max(bottom, y)
		items = append(items, placed{y + 1, func(p *Page, g nbPage) {
			p.Texts = append(p.Texts, Text{
				X:        clampI32((nbLeftMargin*g.scale + nbOffsetX) * unitsPerPoint),
				Y:        clampI32(((y-g.top)*g.scale + nbOffsetY) * unitsPerPoint),
				Width:    clampU32((canvas - nbLeftMargin - nbRightMargin) * g.scale * unitsPerPoint),
				FontSize: clampU32(nbFontSize * g.scale * unitsPerPoint),
				Text:     text,
			})
		}})
	}

	// Pictures and text boxes placed on the canvas.
	for _, m := range a.list(a.field(rich, "mediaObjects")) {
		origin, okO := nbPair(a.str(a.field(m, "documentOrigin")))
		if store := a.field(m, "textStore"); store != nil {
			text := a.str(a.dict(a.field(store, "attributedString"))["stringKey"])
			if text == "" {
				text = a.str(a.dict(store)["stringKey"])
			}
			size, okS := nbPair(a.str(a.field(m, "unscaledContentSize")))
			if !okO || strings.TrimSpace(text) == "" {
				nb.skip("text box")
				continue
			}
			w := canvas / 2
			if okS && size[0] > 0 {
				w = size[0]
			}
			bottom = math.Max(bottom, origin[1])
			items = append(items, placed{origin[1] + 1, func(p *Page, g nbPage) {
				p.Texts = append(p.Texts, Text{
					X:        clampI32((origin[0]*g.scale + nbOffsetX) * unitsPerPoint),
					Y:        clampI32(((origin[1]-g.top)*g.scale + nbOffsetY) * unitsPerPoint),
					Width:    clampU32(w * g.scale * unitsPerPoint),
					FontSize: clampU32(nbFontSize * g.scale * unitsPerPoint),
					Text:     text,
				})
			}})
			continue
		}
		rel := a.str(a.field(m, "relativePath"))
		if rel == "" {
			rel = a.str(a.path(m, "contentSnapshot", "relativePath"))
		}
		data := zipFile(z, join(rel))
		ext, pw, ph, okI := imageInfo(data)
		size, okS := nbPair(a.str(a.field(m, "unscaledContentSize")))
		if rel == "" || !okI || !okO {
			nb.skip("picture")
			continue
		}
		if !okS || size[0] <= 0 || size[1] <= 0 {
			size = [2]float64{float64(pw), float64(ph)}
		}
		bottom = math.Max(bottom, origin[1]+size[1])
		items = append(items, placed{origin[1] + size[1]/2, func(p *Page, g nbPage) {
			p.Images = append(p.Images, Image{
				X:      clampI32((origin[0]*g.scale + nbOffsetX) * unitsPerPoint),
				Y:      clampI32(((origin[1]-g.top)*g.scale + nbOffsetY) * unitsPerPoint),
				Width:  clampU32(size[0] * g.scale * unitsPerPoint),
				Height: clampU32(size[1] * g.scale * unitsPerPoint),
				Data:   data, Ext: ext, SrcW: uint32(pw), SrcH: uint32(ph),
			})
		}})
	}

	// A note with no page list has as many plain pages as its content needs.
	if len(geo) == 0 {
		addPage(nativeW, nativeH, Page{})
	}
	if len(layout) == 0 {
		for bottom >= geo[len(geo)-1].top+geo[len(geo)-1].height && len(geo) < maxPages {
			addPage(nativeW, nativeH, Page{})
		}
	}
	for _, it := range items {
		k := len(geo) - 1
		for i, g := range geo {
			if it.cy < g.top+g.height {
				k = i
				break
			}
		}
		it.page(&nb.Pages[k], geo[k])
	}

	fixDarkPaperInk(nb)
	for _, f := range z.File {
		if strings.HasPrefix(f.Name, join("Recordings/")) && !strings.HasSuffix(f.Name, "/") && !strings.HasSuffix(f.Name, ".plist") {
			nb.skip("audio recording")
		}
	}
	return nb, nil
}

type nbStroke struct {
	x, y  []float64
	color uint32
	width float64
	style byte
}

// nbStrokes reads the note's ink: every stroke's points in one list of
// float32 pairs, with the count of points per stroke, one width per stroke,
// one colour per stroke (four bytes, red first) and one tool byte per stroke.
func nbStrokes(a *archive, hash any) ([]nbStroke, error) {
	if hash == nil {
		return nil, nil
	}
	n, _ := num(a.field(hash, "numcurves"))
	if n <= 0 {
		return nil, nil
	}
	pts := a.data(a.field(hash, "curvespoints"))
	counts := a.data(a.field(hash, "curvesnumpoints"))
	widths := a.data(a.field(hash, "curveswidth"))
	colors := a.data(a.field(hash, "curvescolors"))
	styles := a.data(a.field(hash, "curvesstyles"))
	curves := int(n)
	if len(counts)/4 < curves {
		curves = len(counts) / 4
	}
	f32 := func(b []byte, i int) float64 {
		return float64(math.Float32frombits(binary.LittleEndian.Uint32(b[4*i:])))
	}
	var out []nbStroke
	at := 0
	total := len(pts) / 8
	for i := 0; i < curves; i++ {
		c := int(int32(binary.LittleEndian.Uint32(counts[4*i:])))
		if c <= 0 || at+c > total {
			return out, fmt.Errorf("its ink is damaged (stroke %d of %d)", i+1, curves)
		}
		s := nbStroke{x: make([]float64, 0, c), y: make([]float64, 0, c), color: 0xFF000000, width: 1.5, style: nbPen}
		for k := 0; k < c; k++ {
			x, y := f32(pts, 2*(at+k)), f32(pts, 2*(at+k)+1)
			if math.IsNaN(x) || math.IsNaN(y) || math.IsInf(x, 0) || math.IsInf(y, 0) {
				continue
			}
			s.x, s.y = append(s.x, x), append(s.y, y)
		}
		at += c
		if i < len(widths)/4 {
			if w := f32(widths, i); w > 0 && w < 500 {
				s.width = w
			}
		}
		switch {
		case len(colors) >= 4*curves:
			r, g, b, al := colors[4*i], colors[4*i+1], colors[4*i+2], colors[4*i+3]
			s.color = uint32(al)<<24 | uint32(r)<<16 | uint32(g)<<8 | uint32(b)
		case len(colors) >= 12*curves: // three floats per stroke in some notes
			c3 := func(k int) uint32 { return uint32(math.Max(0, math.Min(1, f32(colors, 3*i+k)))*255 + 0.5) }
			s.color = 0xFF000000 | c3(0)<<16 | c3(1)<<8 | c3(2)
		}
		if s.color>>24 == 0 {
			s.color |= 0xFF000000
		}
		if i < len(styles) {
			s.style = styles[i]
		}
		if s.style != nbPen && s.style != nbHighlighter {
			continue // an eraser's path or a tool Styli has no match for
		}
		if len(s.x) > 0 {
			out = append(out, s)
		}
	}
	return out, nil
}

// nbPair reads "{12.5, 30}", Notability's way of writing a point or a size.
func nbPair(s string) ([2]float64, bool) {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, "{") || !strings.HasSuffix(s, "}") {
		return [2]float64{}, false
	}
	parts := strings.Split(s[1:len(s)-1], ",")
	if len(parts) != 2 {
		return [2]float64{}, false
	}
	x, err1 := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
	y, err2 := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
	if err1 != nil || err2 != nil || math.IsNaN(x) || math.IsNaN(y) {
		return [2]float64{}, false
	}
	return [2]float64{x, y}, true
}
