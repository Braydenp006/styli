package web

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"styli/core/internal/importer"
	"styli/core/internal/vault"
)

// ImportFolder is the folder in the vault that notes brought in from other
// apps go to.
const ImportFolder = "Imported"

// importMaxBody is the largest import request: one file of up to 256 MB, sent
// as base64 inside JSON (the guard takes only JSON, see guard).
const importMaxBody = 360 << 20

type importedNote struct {
	ID    string `json:"id,omitempty"`
	Title string `json:"title"`
}

// importNotes brings in one file from another note app: a Notability .note, a
// Samsung Notes .sdocx or a .zip of them. Each note becomes a notebook in the
// Imported folder.
func (s *server) importNotes(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name string `json:"name"`
		Data []byte `json:"data"` // base64 in the JSON
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, importMaxBody))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			fail(w, http.StatusRequestEntityTooLarge, "too_large", "That file is too large to bring in (over 256 MB).")
			return
		}
		if errors.Is(err, io.EOF) {
			err = errors.New("no file")
		}
		s.failErr(w, badRequest("invalid import: %v", err))
		return
	}
	name := filepath.Base(strings.ReplaceAll(req.Name, "\\", "/"))
	if importer.IsEnex(name, req.Data) { // an Evernote export: its notes as Markdown in a folder
		final, rep, err := importer.ImportEnex(name, req.Data, filepath.Join(s.Vault.Root(), ImportFolder), s.Vault.Notebooks())
		s.treeImported(w, name, final, rep, err)
		return
	}
	if importer.IsMarkdownZip(req.Data) { // a zipped vault or Markdown export: brought in as a folder
		final, rep, err := importer.ImportZipTree(name, req.Data, filepath.Join(s.Vault.Root(), ImportFolder), s.Vault.Notebooks())
		s.treeImported(w, name, final, rep, err)
		return
	}
	if !s.Vault.Notebooks() {
		fail(w, http.StatusConflict, "no_notebooks", "This atrium doesn't keep handwritten notebooks, so notes can't be brought in here.")
		return
	}
	nbs, err := importer.Import(name, req.Data)
	if err != nil {
		code, msg := "unreadable", sentence(err.Error())
		switch {
		case errors.Is(err, importer.ErrGoodNotes):
			code, msg = "goodnotes", importer.ErrGoodNotes.Error()
		case errors.Is(err, importer.ErrNotRecognised):
			code, msg = "not_recognised", "Styli can bring in Notability (.note), Samsung Notes (.sdocx), GoodNotes (.goodnotes) and Evernote (.enex) files, PDFs, a Notion export, or a .zip of them."
		}
		fail(w, http.StatusUnprocessableEntity, code, msg)
		return
	}

	dir := filepath.Join(s.Vault.Root(), ImportFolder)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		s.failErr(w, err)
		return
	}
	writer := importer.NewWriter()
	var out []importedNote
	var wrote []string // folders, relative to the vault
	skipped := map[string]int{}
	for _, nb := range nbs {
		folder, err := importer.Write(dir, nb, writer)
		if err != nil {
			s.Logf("web: import %s: %v", name, err)
			skipped["note that couldn't be saved"]++
			continue
		}
		wrote = append(wrote, ImportFolder+"/"+filepath.Base(folder))
		out = append(out, importedNote{Title: strings.TrimSuffix(filepath.Base(folder), ".ink")})
		for k, n := range nb.Skipped {
			skipped[k] += n
		}
	}
	if len(out) == 0 {
		fail(w, http.StatusInternalServerError, "internal", "The notes couldn't be saved. Try again.")
		return
	}

	s.adoptImported()
	if gs, err := s.Vault.List(); err == nil {
		byDir := map[string]string{}
		for _, g := range gs {
			if g.Dir != "" {
				byDir[g.Dir] = g.ID
			}
		}
		for i, d := range wrote {
			out[i].ID = byDir[d]
		}
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"notes":   out,
		"skipped": importer.SkippedLines(skipped),
	})
}

// adoptImported makes what an import wrote notes now, rather than at the next
// scan. A file too fresh to read is picked up by the scan that follows.
func (s *server) adoptImported() {
	changes, _, err := s.Vault.Rescan()
	if err != nil {
		s.Logf("web: import scan: %v", err)
		return
	}
	for _, c := range changes {
		if c.Kind != vault.WentMissing {
			s.reindex(c.ID)
		}
	}
}

// treeImported answers for a whole folder brought in (ImportTree's result).
func (s *server) treeImported(w http.ResponseWriter, name, final string, rep *importer.TreeReport, err error) {
	switch {
	case errors.Is(err, importer.ErrTooBig), errors.Is(err, importer.ErrInsideNotes):
		fail(w, http.StatusUnprocessableEntity, "refused", err.Error())
		return
	case errors.Is(err, importer.ErrNotRecognised):
		fail(w, http.StatusUnprocessableEntity, "not_recognised", "There are no notes in "+name+" that Styli can bring in.")
		return
	case err != nil:
		s.Logf("web: import %s: %v", name, err)
		fail(w, http.StatusInternalServerError, "internal", "The notes couldn't be saved. Try again.")
		return
	}
	s.adoptImported()
	writeJSON(w, http.StatusCreated, map[string]any{
		"folder":     ImportFolder + "/" + filepath.Base(final),
		"notes":      []importedNote{},
		"md_notes":   rep.Notes,
		"notebooks":  rep.Notebooks,
		"files":      rep.Files,
		"links_kept": rep.LinksKept,
		"renamed":    rep.Renamed,
		"skipped":    rep.SkippedLines(),
	})
}

// Folders on this computer (the desktop window only, see importFolderRoutes):
// a browser elsewhere must never make the atrium look through its disk.
func (s *server) importFolderRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/import/scan", s.importScan)
	mux.HandleFunc("POST /api/import/detect", s.importDetect)
	mux.HandleFunc("POST /api/import/folder", s.importFolder)
	mux.HandleFunc("POST /api/import/pick", s.importPick)
}

// importPick asks for a folder with the system's own dialog. path is "" when it was closed.
func (s *server) importPick(w http.ResponseWriter, r *http.Request) {
	if s.PickFolder == nil {
		fail(w, http.StatusNotFound, "no_dialog", "This window can't show a folder dialog.")
		return
	}
	p, err := s.PickFolder()
	if err != nil {
		s.failErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"path": p})
}

// importScan looks for other apps' note folders in the usual places on this computer.
func (s *server) importScan(w http.ResponseWriter, r *http.Request) {
	home, err := os.UserHomeDir()
	if err != nil {
		s.failErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"found": nonNil(importer.Detect(importer.KnownRoots(home, runtime.GOOS), s.Vault.Root()))})
}

func readFolderReq(w http.ResponseWriter, r *http.Request) (string, bool) {
	var req struct {
		Path string `json:"path"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil || !filepath.IsAbs(req.Path) {
		fail(w, http.StatusBadRequest, "bad_request", "Pick a folder on this computer.")
		return "", false
	}
	return filepath.Clean(req.Path), true
}

// importDetect says what note folders are in the folder the person picked (it, or ones inside it).
func (s *server) importDetect(w http.ResponseWriter, r *http.Request) {
	p, ok := readFolderReq(w, r)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"found": nonNil(importer.Detect(map[string]int{p: 3}, s.Vault.Root()))})
}

// importFolder copies one folder into Imported. The folder itself is only read.
func (s *server) importFolder(w http.ResponseWriter, r *http.Request) {
	p, ok := readFolderReq(w, r)
	if !ok {
		return
	}
	final, rep, err := importer.ImportFolder(p, filepath.Join(s.Vault.Root(), ImportFolder), s.Vault.Root(), s.Vault.Notebooks())
	if errors.Is(err, os.ErrNotExist) {
		fail(w, http.StatusNotFound, "not_found", "That folder isn't there any more.")
		return
	}
	s.treeImported(w, filepath.Base(p), final, rep, err)
}

func nonNil(f []importer.Found) []importer.Found {
	if f == nil {
		return []importer.Found{}
	}
	return f
}
