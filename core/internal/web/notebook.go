package web

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"io"
	"mime"
	"net/http"
	"path"
	"sort"
	"strconv"
	"strings"
	"sync"

	"styli/core/internal/aiqueue"
	"styli/core/internal/ink"
	"styli/core/internal/inkdraw"
	"styli/core/internal/vault"
)

// A notebook (a handwritten note, a folder of page logs) is shown as pictures the atrium draws, and exported as a PDF.
// Both are drawn from the logs by internal/inkdraw. Nothing here changes a notebook.

const (
	maxPageLog  = 64 << 20 // a page log over this is shown as unreadable
	maxPicture  = 20 << 20
	maxOriginal = 256 << 20 // an imported PDF put under the ink of an export
)

type nbPage struct {
	index         int // in the group's files
	name          string
	page          *ink.Page // nil if the log could not be read
	err           error
	width, height int
	col, row      int
	pdfPage       int // the page of an imported PDF behind this one, counted from 1; 0 for none
	source        int // that PDF's place in the group's files, -1 if it is not there
}

// pageShape is what a page list needs of a page log, kept by the log's version so that drawing covers reads no logs.
type pageShape struct {
	width, height, col, row, pdfPage, pdfSource int
}

type shapeCache struct {
	mu sync.Mutex
	m  map[string]pageShape
}

func (c *shapeCache) get(k string) (pageShape, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	v, ok := c.m[k]
	return v, ok
}

func (c *shapeCache) put(k string, v pageShape) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.m == nil || len(c.m) >= 8192 { // a page shape is small; start over rather than track age
		c.m = map[string]pageShape{}
	}
	c.m[k] = v
}

// pageLogs is a notebook's pages in reading order: row by row, left to right.
// With ink false the pages carry only their shapes, from the cache where it has them, and page is nil.
func (s *server) pageLogs(g vault.Group, withInk bool) ([]nbPage, error) {
	var out []nbPage
	at := map[string]int{}
	for i, f := range g.Files {
		at[g.Name(f)] = i
	}
	for i, f := range g.Files {
		name := g.Name(f)
		if !vault.Deletable(name) || name == vault.Cover || strings.HasPrefix(name, vault.ConflictPrefix) {
			continue
		}
		p := nbPage{index: i, name: name, width: 21000, height: 29700, source: -1}
		key := g.ID + "/" + f.Version
		sh, cached := s.shapes.get(key)
		if withInk || !cached || f.Version == "" {
			p.page, p.err = s.readPage(g.ID, i)
			sh = pageShape{width: 21000, height: 29700}
			if p.page != nil && p.page.Set != nil && p.page.Set.Width > 0 {
				_, _, w, h := inkdraw.Frame(p.page)
				sh.width, sh.height = int(w), int(h)
				sh.col, sh.row = int(p.page.Set.Col), int(p.page.Set.Row)
				sh.pdfPage, sh.pdfSource = int(p.page.Set.PdfPage), int(p.page.Set.PdfSource)
			}
			if f.Version != "" && p.err == nil { // an unreadable page is read again next time
				s.shapes.put(key, sh)
			}
		}
		p.width, p.height, p.col, p.row, p.pdfPage = sh.width, sh.height, sh.col, sh.row, sh.pdfPage
		if p.pdfPage > 0 {
			src := "source.pdf" // source-2.pdf and on for further PDFs of the note
			if sh.pdfSource > 0 {
				src = "source-" + strconv.Itoa(sh.pdfSource+1) + ".pdf"
			}
			if j, ok := at[src]; ok {
				p.source = j
			}
		}
		out = append(out, p)
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.row != b.row {
			return a.row < b.row
		}
		if a.col != b.col {
			return a.col < b.col
		}
		return a.name < b.name
	})
	return out, nil
}

// noteText is the notebook's converted Markdown (its file at index, -1 if it has none), or "" if it cannot be read.
func (s *server) noteText(id string, index int) string {
	if index < 0 {
		return ""
	}
	f, _, err := s.Vault.OpenFile(id, index)
	if err != nil {
		return ""
	}
	defer f.Close()
	b, _ := io.ReadAll(io.LimitReader(f, 4<<20)) // alt text only: a longer note is cut, not refused
	return string(b)
}

func (s *server) readPage(id string, index int) (*ink.Page, error) {
	f, _, err := s.Vault.OpenFile(id, index)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxPageLog+1))
	if err != nil {
		return nil, err
	}
	if len(b) > maxPageLog {
		return nil, vault.ErrTooLarge
	}
	return ink.ReadPage(b)
}

// picture finds a picture of a page among the notebook's own files, by the name the page gives it and its hash.
func (s *server) pictures(g vault.Group) func(string, []byte) (inkdraw.Image, bool) {
	return func(file string, sum []byte) (inkdraw.Image, bool) {
		for i, f := range g.Files {
			if g.Name(f) != path.Clean(file) || path.Dir(g.Name(f)) != "pictures" {
				continue
			}
			r, _, err := s.Vault.OpenFile(g.ID, i)
			if err != nil {
				return inkdraw.Image{}, false
			}
			defer r.Close()
			b, err := io.ReadAll(io.LimitReader(r, maxPicture+1))
			if err != nil || len(b) > maxPicture {
				return inkdraw.Image{}, false
			}
			if h := sha256.Sum256(b); len(sum) == sha256.Size && !bytes.Equal(h[:], sum) {
				return inkdraw.Image{}, false
			}
			return inkdraw.Image{Key: f.Version, Data: b}, true
		}
		return inkdraw.Image{}, false
	}
}

func (s *server) notebook(id string) (vault.Group, error) {
	g, err := s.Vault.Get(id)
	if err != nil {
		return g, err
	}
	if g.Dir == "" {
		return g, vault.ErrNotFound
	}
	return g, nil
}

type nbPageDTO struct {
	Index   int    `json:"index"`
	Name    string `json:"name"`
	Width   int    `json:"width"` // page units, 0.01 mm
	Height  int    `json:"height"`
	PdfPage int    `json:"pdf_page,omitempty"`
	Source  int    `json:"source"` // that PDF's place in the files, -1 if it is not there
	Version string `json:"version"`
	// SourceVersion is that PDF's version, so the web UI knows when a thumbnail it kept of the PDF page is out of date.
	SourceVersion string `json:"source_version,omitempty"`
	Error         string `json:"error,omitempty"`
	// Text is the page's converted text, if the reader has turned it into text: the page picture's alt text.
	Text string `json:"text,omitempty"`
}

// listPages: GET /api/notes/{id}/pages
func (s *server) listPages(w http.ResponseWriter, r *http.Request) {
	g, err := s.notebook(r.PathValue("id"))
	if err != nil {
		s.failErr(w, err)
		return
	}
	pages, err := s.pageLogs(g, false)
	if err != nil {
		s.failErr(w, err)
		return
	}
	out := make([]nbPageDTO, 0, len(pages))
	pdf, cover, md := -1, -1, -1
	for i, f := range g.Files {
		switch g.Name(f) {
		case "source.pdf":
			pdf = i
		case vault.Cover:
			cover = i
		case vault.NoteMD:
			md = i
		}
	}
	texts := aiqueue.PageTexts(s.noteText(g.ID, md))
	for n, p := range pages {
		d := nbPageDTO{Index: p.index, Name: p.name, Width: p.width, Height: p.height, Version: g.Files[p.index].Version, PdfPage: p.pdfPage, Source: p.source}
		if p.source >= 0 && p.source < len(g.Files) {
			d.SourceVersion = g.Files[p.source].Version
		}
		if p.err != nil {
			d.Error = "This page could not be read."
		}
		d.Text = texts[n+1] // the pages are listed in grid order, as the reader numbers them
		out = append(out, d)
	}
	writeJSON(w, http.StatusOK, map[string]any{"pages": out, "pdf": pdf, "cover": cover, "conflict": g.Conflict})
}

// getPage: GET /api/notes/{id}/pages/{n}?dark=1, one page as an SVG picture. n is the page's place in the notebook's files.
func (s *server) getPage(w http.ResponseWriter, r *http.Request) {
	g, err := s.notebook(r.PathValue("id"))
	n, nerr := strconv.Atoi(r.PathValue("n"))
	if err != nil || nerr != nil || n < 0 || n >= len(g.Files) || !vault.Deletable(g.Name(g.Files[n])) {
		s.failErr(w, vault.ErrNotFound)
		return
	}
	dark := r.URL.Query().Get("dark") == "1"
	behind := r.URL.Query().Get("behind") == "1"
	ver := g.Files[n].Version
	if len(ver) > 16 {
		ver = ver[:16]
	}
	tag := `"` + ver + strconv.FormatBool(dark) + strconv.FormatBool(behind) + `"`
	h := w.Header()
	h.Set("Content-Security-Policy", "sandbox; default-src 'none'; style-src 'unsafe-inline'; img-src data:")
	h.Set("Cache-Control", "private, no-cache")
	h.Set("ETag", tag)
	if r.Header.Get("If-None-Match") == tag { // the picture is made from the page's log alone, so its version says whether it changed
		w.WriteHeader(http.StatusNotModified)
		return
	}
	pg, err := s.readPage(g.ID, n)
	if err != nil {
		s.failErr(w, err)
		return
	}
	svg, whole := inkdraw.SVGWithin(pg, inkdraw.Options{Dark: dark, Picture: s.pictures(g), PDFBehind: behind})
	if !whole {
		h.Set("Cache-Control", "private, no-store") // not the whole page: draw it again next time
		h.Del("ETag")
	}
	h.Set("Content-Type", "image/svg+xml")
	w.Write(svg)
}

// exportPDF: GET /api/notes/{id}/export.pdf?pages=3,5,9, the notebook as a PDF, a page for each page, each its own size.
// pages, if given, keeps only those pages (each page's index, as /pages lists them), still in the notebook's order.
func (s *server) exportPDF(w http.ResponseWriter, r *http.Request) {
	g, err := s.notebook(r.PathValue("id"))
	if err != nil {
		s.failErr(w, err)
		return
	}
	pages, err := s.pageLogs(g, true)
	if err != nil {
		s.failErr(w, err)
		return
	}
	if q := r.URL.Query(); q.Has("pages") {
		var ok bool
		if pages, ok = onlyPages(pages, q.Get("pages")); !ok {
			fail(w, http.StatusUnprocessableEntity, "pages", "Some of the pages chosen are not in this notebook any more. Choose the pages again.")
			return
		}
	}
	for _, p := range pages {
		if p.err != nil {
			fail(w, http.StatusUnprocessableEntity, "unreadable", "A page of this notebook could not be read, so nothing was exported: "+p.name)
			return
		}
	}
	if len(pages) == 0 {
		fail(w, http.StatusUnprocessableEntity, "empty", "This notebook has no pages to export yet.")
		return
	}
	b, err := s.buildPDF(g, pages, true)
	if err != nil { // an original PDF that cannot be put under the ink (it needs a password, say): the pages go out without it, and say so
		s.Logf("web: export %s: %v", g.ID, err)
		b, err = s.buildPDF(g, pages, false)
	}
	if err != nil {
		s.failErr(w, err)
		return
	}
	name := strings.TrimSuffix(path.Base(g.Dir), path.Ext(g.Dir))
	h := w.Header()
	h.Set("Content-Type", "application/pdf")
	h.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name + ".pdf"}))
	h.Set("Content-Security-Policy", "sandbox; default-src 'none'")
	h.Set("Cache-Control", "private, no-store")
	h.Set("Content-Length", strconv.Itoa(len(b)))
	w.Write(b)
}

// onlyPages keeps the pages whose index is in want, a comma-separated list ("3,5,9"), in their own order. False if the
// list is empty or names anything that is not one of the pages, so a list made before the notebook changed never
// quietly exports less than was chosen.
func onlyPages(pages []nbPage, want string) ([]nbPage, bool) {
	keep := map[int]bool{}
	for _, f := range strings.Split(want, ",") {
		n, err := strconv.Atoi(strings.TrimSpace(f))
		if err != nil {
			return nil, false
		}
		keep[n] = true
	}
	out := make([]nbPage, 0, len(keep))
	for _, p := range pages {
		if keep[p.index] {
			out = append(out, p)
			delete(keep, p.index)
		}
	}
	return out, len(keep) == 0 && len(out) > 0
}

// ---- settling a notebook's conflicts (DESIGN.md, Settling a conflict): the same choices as on the tablet ----

type clashDTO struct {
	Copy        string `json:"copy"`
	CopyVersion string `json:"copy_version"`
	CopyIndex   int    `json:"copy_index"` // the copy's place in the notebook's files, to draw it with /pages/{n}
	Page        string `json:"page"`
	PageVersion string `json:"page_version"` // "" if the page is not in the note any more
	PageIndex   int    `json:"page_index"`   // -1 then
	Deleted     bool   `json:"deleted"`      // the page was deleted on one side and changed on the other
	Cover       bool   `json:"cover"`
	CanMerge    bool   `json:"can_merge"`
}

func clashesOf(g vault.Group) []clashDTO {
	at := map[string]int{}
	for i, f := range g.Files {
		at[g.Name(f)] = i
	}
	out := []clashDTO{}
	for _, c := range g.Clashes() {
		d := clashDTO{Copy: c.Copy, CopyVersion: c.CopyVersion, CopyIndex: at[c.Copy], Page: c.Page, PageVersion: c.PageVersion, PageIndex: -1, Deleted: c.Deleted, Cover: c.Page == vault.Cover}
		if i, ok := at[c.Page]; ok && c.PageVersion != "" {
			d.PageIndex = i
		}
		d.CanMerge = !c.Deleted && !d.Cover && c.PageVersion != ""
		out = append(out, d)
	}
	return out
}

type clashReq struct {
	Copy        string `json:"copy"`
	CopyVersion string `json:"copy_version"`
	Page        string `json:"page"`
	PageVersion string `json:"page_version"`
	Choice      string `json:"choice"`
}

func (q clashReq) clash() vault.Clash {
	return vault.Clash{Copy: q.Copy, CopyVersion: q.CopyVersion, Page: q.Page, PageVersion: q.PageVersion, Deleted: strings.HasPrefix(q.Copy, vault.ConflictPrefix+"deleted-")}
}

// clashMerged: GET /api/notes/{id}/clash/merged?copy=&copy_version=&page=&page_version=, the page as "merge together" would make it.
func (s *server) clashMerged(w http.ResponseWriter, r *http.Request) {
	g, err := s.notebook(r.PathValue("id"))
	if err != nil {
		s.failErr(w, err)
		return
	}
	q := r.URL.Query()
	b, err := s.Vault.Merged(g.ID, clashReq{q.Get("copy"), q.Get("copy_version"), q.Get("page"), q.Get("page_version"), ""}.clash())
	if err != nil {
		s.settleErr(w, err)
		return
	}
	pg, err := ink.ReadPage(b)
	if err != nil {
		s.failErr(w, err)
		return
	}
	h := w.Header()
	h.Set("Content-Security-Policy", "sandbox; default-src 'none'; style-src 'unsafe-inline'; img-src data:")
	h.Set("Cache-Control", "private, no-store")
	h.Set("Content-Type", "image/svg+xml")
	w.Write(inkdraw.SVGOf(pg, inkdraw.Options{Dark: q.Get("dark") == "1", Picture: s.pictures(g)}))
}

// settleClash: POST /api/notes/{id}/clash/settle. Nothing is done if what the person saw is not what is there now.
func (s *server) settleClash(w http.ResponseWriter, r *http.Request) {
	var req clashReq
	if err := readJSON(w, r, &req); err != nil {
		s.failErr(w, err)
		return
	}
	id := r.PathValue("id")
	if _, err := s.notebook(id); err != nil {
		s.failErr(w, err)
		return
	}
	if _, err := s.Vault.SettleClash(id, req.clash(), vault.ClashChoice(req.Choice)); err != nil {
		s.settleErr(w, err)
		return
	}
	s.reindex(id)
	g, _ := s.Vault.Get(id)
	writeJSON(w, http.StatusOK, map[string]any{"clashes": clashesOf(g), "conflict": g.Conflict})
}

func (s *server) settleErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, vault.ErrConflict), errors.Is(err, vault.ErrMissingFile):
		fail(w, http.StatusConflict, "changed", "This changed since you looked at it. Nothing was changed; it is shown again as it is now.")
	case errors.Is(err, vault.ErrCannotSettle):
		fail(w, http.StatusUnprocessableEntity, "cannot", "One of the two versions cannot be read, so only the other choices are possible.")
	case errors.Is(err, vault.ErrBadChoice):
		fail(w, http.StatusBadRequest, "bad_choice", "That choice is not possible for this one.")
	case errors.Is(err, vault.ErrInUse):
		fail(w, http.StatusConflict, "in_use", "The notebook is open on this device. Try again in a moment.")
	default:
		s.failErr(w, err)
	}
}

// buildPDF is the notebook's pages as a PDF. With originals, the page of each imported PDF goes under the ink of its page.
func (s *server) buildPDF(g vault.Group, pages []nbPage, originals bool) ([]byte, error) {
	pdf := inkdraw.NewPDF()
	opts := inkdraw.Options{Picture: s.pictures(g)}
	under := map[int]inkdraw.Source{}
	files := map[int][]byte{} // each original once
	for i, p := range pages {
		o := opts
		if originals && p.pdfPage > 0 && p.source >= 0 {
			b, ok := files[p.source]
			if !ok {
				f, _, err := s.Vault.OpenFile(g.ID, p.source)
				if err != nil {
					return nil, err
				}
				b, err = io.ReadAll(io.LimitReader(f, maxOriginal+1))
				f.Close()
				if err != nil || len(b) > maxOriginal {
					return nil, errors.New("the original PDF is too large or cannot be read")
				}
				files[p.source] = b
			}
			o.PDFBehind = true
			under[i+1] = inkdraw.Source{PDF: b, Page: p.pdfPage}
		}
		pdf.AddPage(p.page, o)
	}
	return inkdraw.Underlay(pdf.Bytes(), under)
}
