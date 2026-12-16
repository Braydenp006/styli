package syncsrv

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"styli/core/internal/aiqueue"
	"styli/core/internal/store"
)

// Search by meaning (DESIGN.md, phase 8): a device asks the atrium, since only the atrium keeps the notes' vectors and
// has the linking reader. Read only. The answer has the shape of GET /sync/v1/search, with no snippet.
//
//	GET /sync/v1/search/meaning?q=words

// MeaningSearcher is the atrium's AI queue, as far as searching by meaning goes.
type MeaningSearcher interface {
	SearchMeaning(ctx context.Context, words string, limit int) ([]aiqueue.MeaningHit, error)
}

func (s *server) meaningRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /sync/v1/search/meaning", func(w http.ResponseWriter, r *http.Request) {
		if s.Meaning == nil || s.Store == nil {
			fail(w, http.StatusConflict, "no_meaning", "this atrium cannot search by meaning")
			return
		}
		q := strings.TrimSpace(r.URL.Query().Get("q"))
		if q == "" || len(q) > maxSearch {
			fail(w, http.StatusBadRequest, "bad_query", "search for 1 to 500 bytes of text")
			return
		}
		found, err := s.Meaning.SearchMeaning(r.Context(), q, 50)
		switch {
		case errors.Is(err, aiqueue.ErrNoMeaning):
			fail(w, http.StatusConflict, "no_meaning", "no linking reader is set up on the atrium")
			return
		case err != nil:
			s.failErr(w, err)
			return
		}
		type hit struct {
			ID      string `json:"id"`
			Title   string `json:"title"`
			Path    string `json:"path"`
			Snippet string `json:"snippet"`
		}
		out := []hit{}
		nb := s.notebooks(r)
		for _, m := range found {
			g, err := s.Vault.Get(m.ID)
			if err != nil || (!nb && g.Dir != "") { // an older device is never shown a notebook
				continue
			}
			hits, err := s.Store.Find(store.Query{ID: m.ID, Limit: 1})
			if err != nil || len(hits) == 0 {
				continue
			}
			out = append(out, hit{m.ID, hits[0].Title, hits[0].Path, ""})
		}
		writeJSON(w, http.StatusOK, map[string]any{"hits": out})
	})
}
