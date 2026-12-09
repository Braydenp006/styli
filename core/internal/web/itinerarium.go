package web

import (
	"errors"
	"net/http"
	"path"

	"styli/core/internal/itinerarium"
	"styli/core/internal/vault"
)

// Itineraria: paths through notes, stored as ordinary Markdown notes (see
// "Itinerarium" in DESIGN.md). Opening one finds each entry's note by ID and,
// when a link has gone stale, saves the fixed links against the version it
// read, so an edit made meanwhile is never overwritten.

// Entry states, as the screens show them.
const (
	entryHere    = "here"     // on this device
	entryNotHere = "not_here" // on the atrium only
	entryTrash   = "trash"    // in the trash: "This note is in the trash", with Restore
	entryMissing = "missing"  // not found by ID or link; the entry is kept as written
)

type itinEntryDTO struct {
	Title   string `json:"title"`
	Path    string `json:"path"`
	ID      string `json:"id"`
	Comment string `json:"comment"`
	State   string `json:"state,omitempty"`
}

type itinDTO struct {
	ID          string         `json:"id"`
	Version     string         `json:"version"`
	Conflict    bool           `json:"conflict"`
	Title       string         `json:"title"`
	Description string         `json:"description"`
	Entries     []itinEntryDTO `json:"entries"`
}

// listItineraria answers {"itineraria":[{"id","title","path","modified"}]}.
func (s *server) listItineraria(w http.ResponseWriter, r *http.Request) {
	hits, err := s.Store.Itineraria()
	if err != nil {
		s.failErr(w, err)
		return
	}
	out := make([]map[string]any, 0, len(hits))
	for _, h := range hits {
		out = append(out, map[string]any{"id": h.ID, "title": h.Title, "path": h.Path, "modified": h.Modified})
	}
	writeJSON(w, http.StatusOK, map[string]any{"itineraria": out})
}

// mainPath is where a link to the group points: its note, a notebook's
// folder, or its first file.
func mainPath(g vault.Group) (string, bool) {
	switch {
	case g.Note != nil:
		return g.Note.Path, true
	case g.Dir != "":
		return g.Dir, true
	case len(g.Files) > 0:
		return g.Files[0].Path, true
	}
	return "", false
}

// readItinerarium loads and parses the note; ok false has already answered.
func (s *server) readItinerarium(w http.ResponseWriter, id string) (g vault.Group, p itinerarium.Path, ver string, ok bool) {
	g, err := s.Vault.Get(id)
	if err != nil {
		s.failErr(w, err)
		return
	}
	text, ver, err := s.Vault.ReadNote(id)
	if err != nil {
		s.failErr(w, err)
		return
	}
	if p, ok = itinerarium.Parse(string(text)); !ok {
		fail(w, http.StatusNotFound, "not_itinerarium", "That note isn't a path.")
	}
	return
}

// getItinerarium answers itinDTO, each entry with its state.
func (s *server) getItinerarium(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	g, p, ver, ok := s.readItinerarium(w, id)
	if !ok {
		return
	}

	// Notes only on the atrium count as found: their links are still right.
	there := map[string]string{} // id -> path
	byPath := map[string]string{}
	if s.Sync != nil {
		l, err := s.Sync.NotHereList()
		if err != nil {
			s.failErr(w, err)
			return
		}
		for _, n := range l {
			there[n.ID], byPath[n.Path] = n.Path, n.ID
		}
	}
	look := itinerarium.Lookup{
		PathOf: func(id string) (string, bool) {
			if p, ok := there[id]; ok {
				return p, true
			}
			if g, err := s.Vault.Get(id); err == nil {
				return mainPath(g)
			}
			return "", false
		},
		IDOf: func(p string) (string, bool) {
			if id, err := s.Store.IDByPath(p); err == nil {
				return id, true
			}
			id, ok := byPath[p]
			return id, ok
		},
	}

	dir := path.Dir(g.Note.Path)
	if dir == "." {
		dir = ""
	}
	before := p.String()
	statuses := p.Resolve(dir, look)
	if after := p.String(); after != before && !g.Conflict {
		// Saved against the version read; if it changed meanwhile, the fix
		// waits for the next open.
		switch v, err := s.Vault.WriteNote(id, []byte(after), ver); {
		case err == nil:
			ver = v
			s.reindex(id)
		case errors.Is(err, vault.ErrConflict):
		default:
			s.Logf("web: fixing links in %s: %v", id, err)
		}
	}

	out := itinDTO{ID: id, Version: ver, Conflict: g.Conflict, Title: p.Title, Description: p.Description, Entries: make([]itinEntryDTO, 0, len(p.Entries))}
	for i, e := range p.Entries {
		st := entryMissing
		switch {
		case statuses[i] == itinerarium.Found && there[e.ID] != "":
			st = entryNotHere
		case statuses[i] == itinerarium.Found:
			st = entryHere
		case e.ID != "":
			// A copy cleared from this device sits in its trash as LocalOnly:
			// not deleted, so never shown as "in the trash".
			if t, err := s.Vault.Trashed(e.ID); err == nil && !t.LocalOnly {
				st = entryTrash
			}
		}
		out.Entries = append(out.Entries, itinEntryDTO{e.Title, e.Path, e.ID, e.Comment, st})
	}
	writeJSON(w, http.StatusOK, out)
}

// saveItinerarium writes the path from {"title","description","entries","base"}
// and answers {"version"}. A path marked as a conflict is refused: its text
// holds both sides of a clash, which the plain editor settles.
func (s *server) saveItinerarium(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Title       string         `json:"title"`
		Description string         `json:"description"`
		Entries     []itinEntryDTO `json:"entries"`
		Base        string         `json:"base"`
	}
	if err := readJSON(w, r, &req); err != nil {
		s.failErr(w, err)
		return
	}
	id := r.PathValue("id")
	g, _, _, ok := s.readItinerarium(w, id)
	if !ok {
		return
	}
	if g.Conflict {
		fail(w, http.StatusConflict, "contested", "This path was changed on two devices. Settle it in the editor first.")
		return
	}
	p := itinerarium.Path{Title: req.Title, Description: req.Description}
	for _, e := range req.Entries {
		p.Entries = append(p.Entries, itinerarium.Entry{Title: e.Title, Path: e.Path, ID: e.ID, Comment: e.Comment})
	}
	if err := p.Check(); err != nil {
		fail(w, http.StatusBadRequest, "bad_entry", sentence(err.Error()))
		return
	}
	ver, err := s.Vault.WriteNote(id, []byte(p.String()), req.Base)
	if err != nil {
		s.failErr(w, err)
		return
	}
	s.reindex(id)
	writeJSON(w, http.StatusOK, map[string]string{"version": ver})
}
