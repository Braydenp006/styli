package syncsrv

import (
	"net/http"
	"strings"

	"styli/core/internal/store"
)

// Search: a device asks the atrium's search index, so notes that are not on
// the device are found too. Read only. Each hit carries a snippet of the
// note's text, as the device's own search does.
//
//	GET /sync/v1/search?q=words

const maxSearch = 500 // longest query, in bytes

func (s *server) searchRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /sync/v1/search", func(w http.ResponseWriter, r *http.Request) {
		if s.Store == nil {
			fail(w, http.StatusConflict, "no_search", "this atrium has no search index")
			return
		}
		q := strings.TrimSpace(r.URL.Query().Get("q"))
		if q == "" || len(q) > maxSearch {
			fail(w, http.StatusBadRequest, "bad_query", "search for 1 to 500 bytes of text")
			return
		}
		hits, err := s.Store.Find(store.Query{Text: q, Limit: 50})
		if err != nil {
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
		for _, h := range hits {
			if !nb { // an older device is never shown a notebook
				if g, err := s.Vault.Get(h.ID); err != nil || g.Dir != "" {
					continue
				}
			}
			out = append(out, hit{h.ID, h.Title, h.Path, h.Snippet})
		}
		writeJSON(w, http.StatusOK, map[string]any{"hits": out})
	})
}
