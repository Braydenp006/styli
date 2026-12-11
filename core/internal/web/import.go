package web

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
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
	if !s.Vault.Notebooks() {
		fail(w, http.StatusConflict, "no_notebooks", "This atrium doesn't keep handwritten notebooks, so notes can't be brought in here.")
		return
	}
	nbs, err := importer.Import(name, req.Data)
	if err != nil {
		code, msg := "unreadable", sentence(err.Error())
		switch {
		case errors.Is(err, importer.ErrGoodNotes):
			code, msg = "goodnotes", "GoodNotes files can't be brought in yet."
		case errors.Is(err, importer.ErrNotRecognised):
			code, msg = "not_recognised", "Styli can bring in Notability (.note) and Samsung Notes (.sdocx) files, or a .zip of them."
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

	// Make the new notebooks notes now, rather than at the next scan. A file
	// too fresh to read is picked up by the scan that follows.
	if changes, _, err := s.Vault.Rescan(); err != nil {
		s.Logf("web: import scan: %v", err)
	} else {
		for _, c := range changes {
			if c.Kind != vault.WentMissing {
				s.reindex(c.ID)
			}
		}
	}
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
