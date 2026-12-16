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
	return ImportNotesInto(path, name, notesDir, filepath.Join(notesDir, ImportFolder))
}

// ImportNotesInto is ImportNotes into destDir, a folder inside notesDir (the
// folder the person is in when they import from the plus button); the
// answer's folders are still relative to notesDir.
func ImportNotesInto(path, name, notesDir, destDir string) (string, error) {
	rel, err := filepath.Rel(notesDir, destDir)
	if err != nil || !filepath.IsLocal(rel) && rel != "." {
		return "", errors.New("the folder to bring the notes into is not in the notes folder")
	}
	at := func(folder string) string { return filepath.ToSlash(filepath.Join(rel, filepath.Base(folder))) }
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
	enex := importer.IsEnex(name, data)
	if enex || importer.IsMarkdownZip(data) { // an Evernote export or a zipped folder (a Notion export, a vault): one folder, answered as one note
		var final string
		var rep *importer.TreeReport
		if enex {
			final, rep, err = importer.ImportEnex(name, data, destDir, true)
		} else {
			final, rep, err = importer.ImportZipTree(name, data, destDir, true)
		}
		switch {
		case errors.Is(err, importer.ErrNotRecognised) && enex:
			return "", errors.New("not_recognised: That Evernote export has no notes Styli can read.")
		case errors.Is(err, importer.ErrNotRecognised):
			return "", errors.New("not_recognised: That zip has no notes Styli can read.")
		case errors.Is(err, importer.ErrTooBig):
			return "", errors.New("too_large: " + importer.ErrTooBig.Error())
		case err != nil:
			return "", err
		}
		b, err := json.Marshal(map[string]any{"notes": []map[string]string{{"title": filepath.Base(final), "folder": at(final)}}, "skipped": rep.SkippedLines()})
		return string(b), err
	}
	nbs, err := importer.Import(name, data)
	switch {
	case errors.Is(err, importer.ErrGoodNotes):
		return "", errors.New("goodnotes: " + importer.ErrGoodNotes.Error())
	case errors.Is(err, importer.ErrNotRecognised):
		return "", errors.New("not_recognised: Styli can bring in Notability (.note), Samsung Notes (.sdocx), GoodNotes (.goodnotes) and Evernote (.enex) files, PDFs, a Notion export, or a .zip of them.")
	case err != nil:
		return "", err
	}
	dir := destDir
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
		out = append(out, note{Title: strings.TrimSuffix(filepath.Base(folder), ".ink"), Folder: at(folder)})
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

// FindNoteFolders looks for other apps' note folders (Obsidian and Logseq
// vaults, Markdown exports, folders of Notability or Samsung Notes files)
// under root, depth folders down, never inside notesDir. Android passes its
// shared storage with depth 3 to look on its own; iOS passes the folder the
// person picked (while it holds its security scope). The answer is JSON:
//
//	{"found":[{"path":"/storage/emulated/0/Documents/Uni","name":"Uni","app":"obsidian","notes":120,"bytes":5400000,"can_import":true}]}
//
// app is obsidian, logseq, joplin, markdown, notability, samsung, goodnotes or
// collanote; can_import false comes with why, a sentence to show.
func FindNoteFolders(root string, depth int, notesDir string) (string, error) {
	found := importer.Detect(map[string]int{root: depth}, notesDir)
	if found == nil {
		found = []importer.Found{}
	}
	b, err := json.Marshal(map[string]any{"found": found})
	return string(b), err
}

// ImportNoteFolder copies the folder src into notesDir/Imported as a new
// folder: Markdown notes with their [[links]] made relative links,
// Notability and Samsung Notes files as notebooks, other files as they are.
// src itself is only read. The answer is JSON:
//
//	{"folder":"Imported/Uni","md_notes":118,"notebooks":2,"files":40,"links_kept":3,"renamed":1,"skipped":["1 GoodNotes file"]}
//
// An error's text is a sentence to show; "refused:" starts it when the folder
// is too big or holds the notes folder.
func ImportNoteFolder(src, notesDir string) (string, error) {
	final, rep, err := importer.ImportFolder(src, filepath.Join(notesDir, ImportFolder), notesDir, true)
	switch {
	case errors.Is(err, importer.ErrTooBig), errors.Is(err, importer.ErrInsideNotes):
		return "", errors.New("refused: " + err.Error())
	case errors.Is(err, importer.ErrNotRecognised):
		return "", errors.New("not_recognised: There are no notes in that folder that Styli can bring in.")
	case err != nil:
		return "", err
	}
	b, err := json.Marshal(map[string]any{
		"folder": ImportFolder + "/" + filepath.Base(final), "md_notes": rep.Notes, "notebooks": rep.Notebooks,
		"files": rep.Files, "links_kept": rep.LinksKept, "renamed": rep.Renamed, "skipped": rep.SkippedLines(),
	})
	return string(b), err
}
