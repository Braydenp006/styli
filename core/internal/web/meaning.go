package web

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"styli/core/internal/aiqueue"
	"styli/core/internal/store"
	"styli/core/internal/syncdev"
)

// searchMeaning: GET /api/search/meaning?q=words. The notes closest in meaning to the words, best first, in the shape
// of GET /api/notes. Only the atrium keeps the notes' vectors, so on a device the atrium is asked.
func (s *server) searchMeaning(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if q == "" || len(q) > 500 {
		s.failErr(w, badRequest("search for 1 to 500 bytes of text"))
		return
	}
	const noReader = "Searching by meaning needs a linking reader on the atrium (Settings, AI)."
	out := []hitDTO{}
	switch {
	case s.Sync != nil:
		b, err := s.Sync.SearchMeaning(r.Context(), q)
		if syncdev.NoMeaning(err) {
			fail(w, http.StatusConflict, "no_reader", noReader)
			return
		}
		if err != nil {
			s.Logf("web: search by meaning: %v", err)
			fail(w, http.StatusServiceUnavailable, "atrium_unreachable", "Can't reach the atrium to search by meaning right now.")
			return
		}
		var ans struct {
			Hits []struct{ ID, Title, Path string } `json:"hits"`
		}
		if err := json.Unmarshal(b, &ans); err != nil {
			s.failErr(w, err)
			return
		}
		for _, h := range ans.Hits {
			out = append(out, s.meaningHit(h.ID, h.Title, h.Path))
		}
	case s.AI != nil:
		found, err := s.AI.SearchMeaning(r.Context(), q, 50)
		if errors.Is(err, aiqueue.ErrNoMeaning) {
			fail(w, http.StatusConflict, "no_reader", noReader)
			return
		}
		if err != nil {
			s.failErr(w, err)
			return
		}
		for _, m := range found {
			if hits, err := s.Store.Find(store.Query{ID: m.ID, Limit: 1}); err == nil && len(hits) == 1 {
				out = append(out, s.meaningHit(m.ID, hits[0].Title, hits[0].Path))
			}
		}
	default:
		fail(w, http.StatusConflict, "no_reader", noReader)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"notes": out})
}

// meaningHit is a found note as GET /api/notes lists it, with this device's own details when the note is here.
func (s *server) meaningHit(id, title, path string) hitDTO {
	h := hitDTO{ID: id, Title: title, Path: path}
	if mine, err := s.Store.Find(store.Query{ID: id, Limit: 1}); err == nil && len(mine) == 1 {
		h.Modified = mine[0].Modified
	}
	if g, err := s.Vault.Get(id); err == nil {
		h.Conflict, h.Notebook, h.Kind = g.Conflict, g.Dir != "", syncdev.Kind(g)
	}
	return h
}
