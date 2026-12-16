// Package importer brings notes from other note apps into Styli as notebooks
// (DESIGN.md, "Import from other note apps"). Each app's file is read into the
// one middle form below, and one writer turns that into a notebook folder, so
// a new app needs a reader and nothing else.
//
// A notebook is written whole into a hidden folder beside where it goes and
// only then renamed into place, so nothing half-written ever shows in the
// vault or on the tablet, and an existing note is never touched.
package importer

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"styli/core/internal/ink"
	"styli/core/internal/ink/inkpb"
)

// Page sizes are in the ink format's units, 0.01 mm.
const (
	a4W     = 21000
	a4H     = 29700
	letterW = 21590
	// unitsPerPoint turns PDF and iPad points (1/72 inch) into page units.
	unitsPerPoint = 2540.0 / 72.0
)

// Notebook is one note from another app, in the middle form every reader
// makes and the writer takes.
type Notebook struct {
	Title string
	Made  time.Time // zero when the other app did not say
	// Preset is the atrium's PDF preset the person chose for a PDF ("" none),
	// written into note.json as the apps write it.
	Preset string
	// PDFs are the documents pages are drawn on: PDFs[0] becomes source.pdf,
	// PDFs[1] source-2.pdf, and so on.
	PDFs  [][]byte
	Pages []Page
	// Skipped counts what could not be carried over, by kind, in plain words
	// ("audio recording", "text box"), for the person to be told.
	Skipped map[string]int
}

// Page is one page, everything on it in page units from its top left.
type Page struct {
	Width, Height uint32
	Template      inkpb.Template
	Color         uint32 // opaque ARGB paper colour; 0 is the default
	// PDFPage is the page of PDFs[PDFSource] drawn behind the ink, from 1; 0 is none.
	PDFPage   uint32
	PDFSource uint32
	Strokes   []Stroke
	Texts     []Text
	Images    []Image
	// Shapes and Connectors are written as they are, in page units.
	Shapes     []*inkpb.ShapeSet
	Connectors []*inkpb.ConnectorSet
}

// Stroke is one line of ink.
type Stroke struct {
	Tool     inkpb.Tool
	Color    uint32 // 0xAARRGGBB as on a light page
	Width    uint32
	X, Y     []int32
	Pressure []byte // one per point, or empty for full pressure
}

// Text is a typed text box.
type Text struct {
	X, Y     int32
	Width    uint32
	FontSize uint32
	Text     string
	Color    uint32 // 0 is the page's ordinary ink colour
}

// Image is a picture placed on a page.
type Image struct {
	X, Y          int32
	Width, Height uint32
	Data          []byte
	Ext           string // "png" or "jpg"
	SrcW, SrcH    uint32 // the file's own size in pixels
}

func (nb *Notebook) skip(what string) {
	if nb.Skipped == nil {
		nb.Skipped = map[string]int{}
	}
	nb.Skipped[what]++
}

// ErrEmpty means the file held no pages to bring in.
var ErrEmpty = errors.New("the note has no pages")

// Write puts nb into the folder dir as a new notebook and returns the
// notebook folder's path. The name is the note's title, made safe for a file
// name, with " 2", " 3" and so on added if a note of that name (in any case)
// is already there. writer names the events' author, as in every ink log.
func Write(dir string, nb *Notebook, writer string) (string, error) {
	if len(nb.Pages) == 0 {
		return "", ErrEmpty
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	tmp, err := os.MkdirTemp(dir, ".styli-import-")
	if err != nil {
		return "", err
	}
	done := false
	defer func() {
		if !done {
			os.RemoveAll(tmp) // our own hidden folder, never a note
		}
	}()
	if err := writeInto(tmp, nb, writer); err != nil {
		return "", err
	}
	name := SafeName(nb.Title)
	for n := 1; ; n++ {
		try := name
		if n > 1 {
			try = fmt.Sprintf("%s %d", name, n)
		}
		taken, err := nameTaken(dir, try)
		if err != nil {
			return "", err
		}
		if taken {
			continue
		}
		final := filepath.Join(dir, try+".ink")
		// Rename refuses nothing on Linux if final appeared just now as an
		// empty folder, so check once more right before: a note is never
		// replaced.
		if _, err := os.Lstat(final); err == nil {
			continue
		}
		if err := os.Rename(tmp, final); err != nil {
			return "", err
		}
		done = true
		return final, nil
	}
}

// nameTaken says whether dir already holds name as a notebook or Markdown
// note, ignoring case (Android's shared storage, Windows and macOS do).
func nameTaken(dir, name string) (bool, error) {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return false, err
	}
	for _, e := range ents {
		n := e.Name()
		for _, ext := range []string{".ink", ".md"} {
			if strings.EqualFold(n, name+ext) {
				return true, nil
			}
		}
	}
	return false, nil
}

// SafeName turns a title into a name a file can have: no slashes or other
// characters a disk refuses, no leading dot, not empty, not too long.
func SafeName(title string) string {
	var b strings.Builder
	for _, r := range title {
		switch {
		case strings.ContainsRune(`/\:*?"<>|`, r), unicode.IsControl(r):
			b.WriteRune(' ')
		default:
			b.WriteRune(r)
		}
	}
	s := strings.Join(strings.Fields(b.String()), " ")
	s = strings.TrimLeft(s, ". ")
	s = strings.TrimRight(s, ". ")
	if r := []rune(s); len(r) > 100 {
		s = strings.TrimSpace(string(r[:100]))
	}
	if s == "" {
		s = "Imported note"
	}
	return s
}

func writeInto(dir string, nb *Notebook, writer string) error {
	kind := "ink"
	if len(nb.PDFs) > 0 {
		kind = "pdf"
	}
	meta := map[string]any{"title": SafeName(nb.Title), "kind": kind}
	meta["made"] = time.Now().UnixMilli()
	if nb.Preset != "" {
		meta["preset"] = nb.Preset
	}
	if !nb.Made.IsZero() {
		meta["made"] = nb.Made.UnixMilli()
	}
	mb, err := json.Marshal(meta)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "note.json"), mb, 0o644); err != nil {
		return err
	}
	for i, pdf := range nb.PDFs {
		name := "source.pdf"
		if i > 0 {
			name = fmt.Sprintf("source-%d.pdf", i+1)
		}
		if err := os.WriteFile(filepath.Join(dir, name), pdf, 0o644); err != nil {
			return err
		}
	}
	at := time.Now().UnixMilli()
	if !nb.Made.IsZero() {
		at = nb.Made.UnixMilli()
	}
	var seq uint64
	ev := func(id []byte) *inkpb.Event {
		seq++
		return &inkpb.Event{Id: id, Device: writer, Seq: seq, AtMs: at}
	}
	for i, pg := range nb.Pages {
		events := []*inkpb.Event{}
		e := ev(nil)
		e.Kind = &inkpb.Event_PageSet{PageSet: &inkpb.PageSet{
			Width: max(pg.Width, 1), Height: max(pg.Height, 1), Template: pg.Template, Row: int32(i),
			PdfPage: pg.PDFPage, PdfSource: pg.PDFSource, Color: pg.Color,
		}}
		events = append(events, e)
		for _, im := range pg.Images {
			sum := sha256.Sum256(im.Data)
			file := "pictures/" + hex.EncodeToString(sum[:]) + "." + im.Ext
			if err := os.MkdirAll(filepath.Join(dir, "pictures"), 0o755); err != nil {
				return err
			}
			if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(file)), im.Data, 0o644); err != nil {
				return err
			}
			e := ev(newID())
			e.Kind = &inkpb.Event_ImageSet{ImageSet: &inkpb.ImageSet{
				X: im.X, Y: im.Y, Width: max(im.Width, 1), Height: max(im.Height, 1),
				File: file, Sha256: sum[:], SrcWidth: im.SrcW, SrcHeight: im.SrcH,
			}}
			events = append(events, e)
		}
		for _, s := range pg.Strokes {
			if len(s.X) == 0 || len(s.X) != len(s.Y) {
				continue
			}
			sa := &inkpb.StrokeAdded{Tool: s.Tool, Color: s.Color, Width: max(s.Width, 1), X0: s.X[0], Y0: s.Y[0]}
			sa.Dx = make([]int32, len(s.X)-1)
			sa.Dy = make([]int32, len(s.Y)-1)
			for k := 1; k < len(s.X); k++ {
				sa.Dx[k-1] = s.X[k] - s.X[k-1]
				sa.Dy[k-1] = s.Y[k] - s.Y[k-1]
			}
			if len(s.Pressure) == len(s.X) {
				sa.Pressure = s.Pressure
			}
			e := ev(newID())
			e.Kind = &inkpb.Event_StrokeAdded{StrokeAdded: sa}
			events = append(events, e)
		}
		for _, t := range pg.Texts {
			if strings.TrimSpace(t.Text) == "" {
				continue
			}
			e := ev(newID())
			e.Kind = &inkpb.Event_TextBoxSet{TextBoxSet: &inkpb.TextBoxSet{
				X: t.X, Y: t.Y, Width: max(t.Width, 1), FontSize: max(t.FontSize, 1), Text: t.Text, Color: t.Color,
			}}
			events = append(events, e)
		}
		for _, sh := range pg.Shapes {
			e := ev(newID())
			e.Kind = &inkpb.Event_ShapeSet{ShapeSet: sh}
			events = append(events, e)
		}
		for _, c := range pg.Connectors {
			e := ev(newID())
			e.Kind = &inkpb.Event_ConnectorSet{ConnectorSet: c}
			events = append(events, e)
		}
		name := fmt.Sprintf("page-%03d-%s.stylog", i+1, randHex(8))
		if err := ink.Append(filepath.Join(dir, name), events...); err != nil {
			return err
		}
	}
	return nil
}

func newID() []byte {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic(err) // crypto/rand does not fail on any system Styli runs on
	}
	return b
}

func randHex(n int) string { return hex.EncodeToString(newID()[:n]) }

// NewWriter returns a fresh writer name for one import's events, so its
// (writer, number) pairs can never clash with a device's.
func NewWriter() string { return "import-" + randHex(8) }

// clampI32 rounds f to a whole number inside the range of an int32.
func clampI32(f float64) int32 {
	switch {
	case f != f:
		return 0
	case f > 2e9:
		return 2e9
	case f < -2e9:
		return -2e9
	}
	if f < 0 {
		return int32(f - 0.5)
	}
	return int32(f + 0.5)
}

func clampU32(f float64) uint32 {
	if f != f || f < 0 {
		return 0
	}
	if f > 4e9 {
		return 4e9
	}
	return uint32(f + 0.5)
}
