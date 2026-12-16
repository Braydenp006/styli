package mobile

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"styli/core/internal/importer"
	"styli/core/internal/pdfink"
)

// PdfInk is how many strokes of handwriting the PDF at path holds that
// Styli can make editable (ink annotations and lines drawn by hand), so the
// app can ask "This PDF has handwriting. Make it editable?" only when there
// is some. A PDF it can't read has none.
func PdfInk(path string) (int, error) {
	data, err := readImport(path)
	if err != nil {
		return 0, err
	}
	n, err := pdfink.Count(data)
	if err != nil {
		return 0, nil // not readable here: the app imports it as it always has
	}
	return n, nil
}

// ImportPdfEditable makes a notebook of the PDF at path in destDir (a folder
// of the notes folder) with its handwriting as strokes: the PDF itself is
// kept whole as source.pdf, and the pages that had handwriting are drawn on a
// copy without it (see importer.PDFNotebook). name is the file's own name,
// the note's title. The answer is JSON: {"title":"Lecture 3","folder":"Lecture 3.ink","strokes":41},
// folder being the new notebook's folder name in destDir. The app then shows
// it as it does a note brought in by ImportNotes.
// preset is the atrium's PDF preset the person chose ("" none), kept in note.json.
func ImportPdfEditable(path, name, destDir, preset string) (string, error) {
	data, err := readImport(path)
	if err != nil {
		return "", err
	}
	name = filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	nb, err := importer.PDFNotebook(name, data)
	if err != nil {
		return "", errors.New("not_recognised: That file could not be read as a PDF (it may be damaged or protected by a password).")
	}
	nb.Preset = preset
	folder, err := importer.Write(destDir, nb, importer.NewWriter())
	if err != nil {
		return "", err
	}
	strokes := 0
	for _, p := range nb.Pages {
		strokes += len(p.Strokes)
	}
	b, err := json.Marshal(map[string]any{"title": strings.TrimSuffix(filepath.Base(folder), ".ink"), "folder": filepath.Base(folder), "strokes": strokes})
	return string(b), err
}

// readImport reads a picked file the app copied to path, refusing one over importMax.
func readImport(path string) ([]byte, error) {
	if fi, err := os.Stat(path); err != nil {
		return nil, err
	} else if fi.Size() > importMax {
		return nil, errors.New("too_large: That file is too large to bring in (over 256 MB).")
	}
	return os.ReadFile(path)
}

// LiftPdf reads the handwriting of the PDF at path, for an app to make it
// editable in a notebook that already exists (E3: the app writes it through
// its own page writer, one undo step per page). When cleanOut is not "" and
// handwriting was found, the PDF without it is written there (the app keeps
// it as a new PDF of the note); with cleanOut "" nothing is written (a count
// only). The answer is JSON, one entry per page of the PDF:
//
//	{"pages":[{"w":21000,"h":29700,"strokes":[{"tool":"pen","color":-16777216,"width":35,"x":[...],"y":[...]}]}]}
//
// w and h are the PDF page's size in page units (0 when unknown), x and y in
// page units from its top left; tool is "pen" or "highlighter"; color is
// 0xAARRGGBB as a signed 32-bit number (as Kotlin and Swift Ints hold it).
func LiftPdf(path, cleanOut string) (string, error) {
	data, err := readImport(path)
	if err != nil {
		return "", err
	}
	var r *pdfink.Result
	if cleanOut == "" {
		r, err = pdfink.Scan(data)
	} else {
		r, err = pdfink.Lift(data)
	}
	if err != nil {
		return "", errors.New("not_recognised: That PDF could not be read (it may be damaged or protected by a password).")
	}
	type stroke struct {
		Tool  string  `json:"tool"`
		Color int32   `json:"color"`
		Width uint32  `json:"width"`
		X     []int32 `json:"x"`
		Y     []int32 `json:"y"`
	}
	type page struct {
		W       uint32   `json:"w"`
		H       uint32   `json:"h"`
		Strokes []stroke `json:"strokes"`
	}
	out := struct {
		Pages []page `json:"pages"`
	}{Pages: make([]page, len(r.Pages))}
	for i, p := range r.Pages {
		out.Pages[i] = page{W: p.Width, H: p.Height, Strokes: []stroke{}}
		for _, s := range p.Strokes {
			tool := "pen"
			if s.Highlight {
				tool = "highlighter"
			}
			out.Pages[i].Strokes = append(out.Pages[i].Strokes, stroke{tool, int32(s.Color), s.Width, s.X, s.Y})
		}
	}
	if cleanOut != "" && r.Clean != nil {
		if err := os.WriteFile(cleanOut, r.Clean, 0o644); err != nil {
			return "", err
		}
	}
	b, err := json.Marshal(out)
	return string(b), err
}
