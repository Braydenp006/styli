package importer

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"image"
	_ "image/gif"  // pictures in imported notes
	_ "image/jpeg" // pictures in imported notes
	_ "image/png"  // pictures in imported notes
	"io"
	"path"
	"sort"
	"strings"

	"styli/core/internal/ink/inkpb"
)

const (
	// maxMember is the most one file inside a note's zip may hold once
	// unpacked, so a crafted zip cannot fill the memory.
	maxMember = 256 << 20
	// maxPages caps the pages one imported note may have.
	maxPages = 2000
	// maxInZip caps the notes read from one zip of notes.
	maxInZip = 500
)

var (
	// ErrNotRecognised means the file is not a note Styli can bring in.
	ErrNotRecognised = errors.New("Styli can't read this kind of file")
	// ErrGoodNotes means a GoodNotes notebook could not be read: it is damaged,
	// or made by a version laid out in a way Styli doesn't know yet (the
	// format has no public description; see goodnotes.go).
	ErrGoodNotes = errors.New("This GoodNotes notebook can't be read: it may come from a GoodNotes version Styli doesn't know yet. In GoodNotes, export it as PDF and bring that in.")
)

// Import reads one file the user picked: a Notability .note, a Samsung Notes
// .sdocx, a GoodNotes .goodnotes, or a .zip holding any number of them. name is the file's own name,
// used for the note's title where the file itself has none. Every note found
// comes back, each ready for Write.
func Import(name string, data []byte) ([]*Notebook, error) {
	return importFile(name, data, true)
}

func importFile(name string, data []byte, outer bool) ([]*Notebook, error) {
	ext := strings.ToLower(path.Ext(name))
	if IsPDF(data) { // a PDF: a notebook drawn on it, its handwriting editable
		nb, err := PDFNotebook(name, data)
		if err != nil {
			return nil, err
		}
		return []*Notebook{nb}, nil
	}
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		if ext == ".goodnotes" {
			return nil, ErrGoodNotes
		}
		return nil, fmt.Errorf("%w: %s", ErrNotRecognised, name)
	}
	if zipHas(z, func(n string) bool { return n == "pageIdInfo.dat" }) {
		nb, err := readSamsung(z, name)
		if err != nil {
			return nil, err
		}
		return []*Notebook{nb}, nil
	}
	if zipHas(z, func(n string) bool { return path.Base(n) == "Session.plist" }) {
		return readNotability(z)
	}
	if zipHas(z, func(n string) bool { return n == "index.notes.pb" || n == "index.events.pb" }) {
		nb, err := readGoodNotes(z, name)
		if err != nil {
			return nil, err
		}
		return []*Notebook{nb}, nil
	}
	if !outer {
		return nil, fmt.Errorf("%w: %s", ErrNotRecognised, name)
	}
	// A zip of notes, such as a whole Notability or Samsung Notes export.
	var out []*Notebook
	var firstErr error
	bad, over := 0, 0
	for _, f := range z.File {
		inner := strings.ToLower(path.Ext(f.Name))
		if strings.HasPrefix(path.Base(f.Name), "._") || strings.Contains(f.Name, "__MACOSX/") {
			continue
		}
		if inner != ".note" && inner != ".sdocx" && inner != ".goodnotes" {
			continue
		}
		if len(out) >= maxInZip {
			over++
			continue
		}
		b, err := readMember(f)
		if err == nil {
			var nbs []*Notebook
			nbs, err = importFile(path.Base(f.Name), b, false)
			out = append(out, nbs...)
		}
		if err != nil {
			bad++
			if firstErr == nil {
				firstErr = fmt.Errorf("%s: %w", path.Base(f.Name), err)
			}
		}
	}
	if len(out) == 0 {
		if firstErr != nil {
			return nil, firstErr
		}
		return nil, fmt.Errorf("%w: no Notability, Samsung Notes or GoodNotes files in %s", ErrNotRecognised, name)
	}
	if over > 0 {
		out[0].Skipped = addSkip(out[0].Skipped, "note file past the most one zip can bring in", over)
	}
	if bad > 0 {
		out[0].Skipped = addSkip(out[0].Skipped, "note file that couldn't be read", bad)
	}
	return out, nil
}

func addSkip(m map[string]int, what string, n int) map[string]int {
	if m == nil {
		m = map[string]int{}
	}
	m[what] += n
	return m
}

func zipHas(z *zip.Reader, match func(string) bool) bool {
	for _, f := range z.File {
		if match(f.Name) {
			return true
		}
	}
	return false
}

func readMember(f *zip.File) ([]byte, error) {
	if f.UncompressedSize64 > maxMember {
		return nil, errors.New("it is too big to bring in")
	}
	r, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	b, err := io.ReadAll(io.LimitReader(r, maxMember+1))
	if err != nil {
		return nil, err
	}
	if len(b) > maxMember {
		return nil, errors.New("it is too big to bring in")
	}
	return b, nil
}

// imageInfo says what kind of picture data holds and its size in pixels.
func imageInfo(data []byte) (ext string, w, h int, ok bool) {
	if len(data) == 0 {
		return "", 0, 0, false
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
		return "", 0, 0, false
	}
	if format == "jpeg" {
		format = "jpg"
	}
	return format, cfg.Width, cfg.Height, true
}

// fixDarkPaperInk handles a note written on dark paper. Styli keeps ink
// colours as they look on a light page and draws greys as their opposite on
// a dark one, so ink that is mostly white is stored as black: it then shows
// white in dark mode and black in light mode, never white on white.
func fixDarkPaperInk(nb *Notebook) {
	grey := func(c uint32) bool {
		r, g, b := int(c>>16&0xFF), int(c>>8&0xFF), int(c&0xFF)
		return max(r, g, b)-min(r, g, b) <= 10
	}
	light, all := 0, 0
	for _, p := range nb.Pages {
		for _, s := range p.Strokes {
			all++
			if s.Tool == inkpb.Tool_TOOL_PEN && grey(s.Color) && s.Color&0xFF >= 0xE0 {
				light++
			}
		}
	}
	if all == 0 || light*2 <= all {
		return
	}
	for i := range nb.Pages {
		for k, s := range nb.Pages[i].Strokes {
			if s.Tool == inkpb.Tool_TOOL_PEN && grey(s.Color) {
				nb.Pages[i].Strokes[k].Color = s.Color&0xFF000000 | (0xFFFFFF - s.Color&0xFFFFFF)
			}
		}
	}
}

// SkippedLines says what was left out, one line per kind: "2 audio recordings".
func SkippedLines(m map[string]int) []string {
	var out []string
	for k, n := range m {
		if n == 1 {
			out = append(out, "1 "+k)
			continue
		}
		first, rest, _ := strings.Cut(k, " that")
		switch {
		case strings.HasSuffix(first, "x"):
			first += "es"
		default:
			first += "s"
		}
		if rest != "" {
			first += " that" + rest
		}
		out = append(out, fmt.Sprintf("%d %s", n, first))
	}
	sort.Strings(out)
	return out
}
