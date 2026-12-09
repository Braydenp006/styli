package web

import (
	"errors"
	"net/http"

	"styli/core/internal/itinerarium"
)

// Itineraria: paths through notes, stored as ordinary Markdown notes (see
// "Itinerarium" in DESIGN.md). Opening one finds each entry's note by ID and,
// when a link has gone stale, saves the fixed links against the version it
// read, so an edit made meanwhile is never overwritten.

// Entry states, as the screens show them.
const (
	entryHere    = itinerarium.Here
	entryNotHere = itinerarium.NotHere
	entryTrash   = itinerarium.Trash
	entryMissing = itinerarium.Gone
)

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

// itinFail answers the errors only paths have, and the rest as any note's.
func (s *server) itinFail(w http.ResponseWriter, err error) {
	var bad itinerarium.BadEntry
	switch {
	case errors.Is(err, itinerarium.ErrNotPath):
		fail(w, http.StatusNotFound, "not_itinerarium", "That note isn't a path.")
	case errors.Is(err, itinerarium.ErrContested):
		fail(w, http.StatusConflict, "contested", "This path was changed on two devices. Settle it in the editor first.")
	case errors.As(err, &bad):
		fail(w, http.StatusBadRequest, "bad_entry", sentence(bad.Error()))
	default:
		s.failErr(w, err)
	}
}

// getItinerarium answers itinerarium.Opened, each entry with its state.
func (s *server) getItinerarium(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	where := itinerarium.Where{Logf: s.Logf, IDByPath: func(p string) (string, bool) {
		id, err := s.Store.IDByPath(p)
		return id, err == nil
	}}
	if s.Sync != nil {
		l, err := s.Sync.NotHereList()
		if err != nil {
			s.failErr(w, err)
			return
		}
		where.NotHere = make(map[string]string, len(l))
		for _, n := range l {
			where.NotHere[n.ID] = n.Path
		}
	}
	_, before, _ := s.Vault.ReadNote(id)
	out, err := itinerarium.Open(s.Vault, id, where)
	if err != nil {
		s.itinFail(w, err)
		return
	}
	if out.Version != before {
		s.reindex(id) // links were fixed
	}
	writeJSON(w, http.StatusOK, out)
}

// saveItinerarium writes the path from {"title","description","entries","base"}
// and answers {"version"}. A path marked as a conflict is refused: its text
// holds both sides of a clash, which the plain editor settles.
func (s *server) saveItinerarium(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Title       string              `json:"title"`
		Description string              `json:"description"`
		Entries     []itinerarium.Shown `json:"entries"`
		Base        string              `json:"base"`
	}
	if err := readJSON(w, r, &req); err != nil {
		s.failErr(w, err)
		return
	}
	id := r.PathValue("id")
	ver, err := itinerarium.Save(s.Vault, id, req.Title, req.Description, req.Entries, req.Base)
	if err != nil {
		s.itinFail(w, err)
		return
	}
	s.reindex(id)
	writeJSON(w, http.StatusOK, map[string]string{"version": ver})
}
