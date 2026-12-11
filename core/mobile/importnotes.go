package mobile

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"styli/core/internal/importer"
)

// ImportFolder is the folder in the notes folder that notes brought in from
// other apps go to.
const ImportFolder = "Imported"

// importMax is the largest file brought in.
const importMax = 256 << 20

// ImportNotes brings in one file from another note app (a Notability .note, a
// Samsung Notes .sdocx, or a .zip of them) as handwritten notebooks in
// notesDir/Imported. The app copies the picked file to path first (a big file
// is better read here than passed across as bytes); name is the file's own
// name. It needs no Core, so it works before the tablet is paired. The answer
// is JSON:
//
//	{"notes":[{"title":"Lecture 3","folder":"Imported/Lecture 3.ink"}],"skipped":["2 audio recordings"]}
//
// An error's text is a sentence to show; "goodnotes:" or "not_recognised:"
// starts it when the file is one Styli can't read.
func ImportNotes(path, name, notesDir string) (string, error) {
	name = filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	if fi, err := os.Stat(path); err != nil {
		return "", err
	} else if fi.Size() > importMax {
		return "", errors.New("too_large: That file is too large to bring in (over 256 MB).")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	nbs, err := importer.Import(name, data)
	switch {
	case errors.Is(err, importer.ErrGoodNotes):
		return "", errors.New("goodnotes: GoodNotes files can't be brought in yet.")
	case errors.Is(err, importer.ErrNotRecognised):
		return "", errors.New("not_recognised: Styli can bring in Notability (.note) and Samsung Notes (.sdocx) files, or a .zip of them.")
	case err != nil:
		return "", err
	}
	dir := filepath.Join(notesDir, ImportFolder)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	type note struct {
		Title  string `json:"title"`
		Folder string `json:"folder"`
	}
	var out []note
	skipped := map[string]int{}
	writer := importer.NewWriter()
	var firstErr error
	for _, nb := range nbs {
		folder, err := importer.Write(dir, nb, writer)
		if err != nil {
			skipped["note that couldn't be saved"]++
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		out = append(out, note{Title: strings.TrimSuffix(filepath.Base(folder), ".ink"), Folder: ImportFolder + "/" + filepath.Base(folder)})
		for k, n := range nb.Skipped {
			skipped[k] += n
		}
	}
	if len(out) == 0 {
		return "", firstErr
	}
	b, err := json.Marshal(map[string]any{"notes": out, "skipped": importer.SkippedLines(skipped)})
	return string(b), err
}
