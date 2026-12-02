package syncsrv

import (
	"net/http"
	"path"
	"strings"

	"styli/core/internal/aiqueue"
)

// Related notes: a device asks the atrium which notes the AI found to be about the same thing as one note. Read only, and
// it carries no note text, only titles, folders and the AI's short reason.
//
//	GET /sync/v1/groups/{id}/related

// Relater is the atrium's AI queue, as far as related notes go.
type Relater interface {
	Related(noteID string) ([]aiqueue.Related, error)
	LinkProgress() (int, error)
}

func (s *server) relatedRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /sync/v1/groups/{id}/related", s.known(func(w http.ResponseWriter, r *http.Request) {
		g, err := s.Vault.Get(r.PathValue("id"))
		if err != nil {
			s.failErr(w, err)
			return
		}
		if s.Relater == nil {
			fail(w, http.StatusConflict, "no_reader", "this atrium does not find related notes")
			return
		}
		rel, err := s.Relater.Related(g.ID)
		if err != nil {
			s.failErr(w, err)
			return
		}
		waiting, err := s.Relater.LinkProgress()
		if err != nil {
			s.failErr(w, err)
			return
		}
		type row struct {
			aiqueue.Related
			Title  string `json:"title"`
			Folder string `json:"folder"`
		}
		out := []row{}
		for _, x := range rel {
			o, err := s.Vault.Get(x.ID)
			if err != nil {
				continue
			}
			t, folder := strings.TrimSuffix(path.Base(o.Dir), ".ink"), path.Dir(o.Dir)
			if o.Dir == "" && o.Note != nil {
				t, folder = strings.TrimSuffix(path.Base(o.Note.Path), ".md"), path.Dir(o.Note.Path)
			}
			out = append(out, row{x, t, folder})
		}
		writeJSON(w, http.StatusOK, map[string]any{"related": out, "waiting": waiting})
	}))
}
