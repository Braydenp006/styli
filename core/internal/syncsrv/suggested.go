package syncsrv

import (
	"errors"
	"net/http"
	"path"
	"strings"

	"styli/core/internal/aiqueue"
)

// Suggested paths (DESIGN.md, Itinerarium): a device reads what the atrium proposes, and says Not now or that it made
// the path. It carries no note text: titles, paths and the reader's short notes. The device makes the path file itself.
//
//	GET  /sync/v1/itineraria/suggested                {"suggested":[{"key","title","about","steps":[{"id","title","path","note"}]}]}
//	POST /sync/v1/itineraria/suggested/{key}/dismiss  Not now
//	POST /sync/v1/itineraria/suggested/{key}/accepted the device made it
//	GET  /sync/v1/pdf-presets                         the PDF presets (below)

// Suggester is the atrium's AI queue, as far as suggested paths go.
type Suggester interface {
	Suggestions() ([]aiqueue.Suggestion, error)
	SetSuggestion(key, state string) error
}

func (s *server) suggestedRoutes(mux *http.ServeMux) {
	type step struct {
		ID    string `json:"id"`
		Title string `json:"title"`
		Path  string `json:"path"`
		Note  string `json:"note"`
	}
	type suggestion struct {
		Key   string `json:"key"`
		Title string `json:"title"`
		About string `json:"about"`
		Steps []step `json:"steps"`
	}
	mux.HandleFunc("GET /sync/v1/itineraria/suggested", func(w http.ResponseWriter, r *http.Request) {
		out := []suggestion{}
		if s.Suggester != nil {
			all, err := s.Suggester.Suggestions()
			if err != nil {
				s.failErr(w, err)
				return
			}
		next:
			for _, sg := range all {
				o := suggestion{Key: sg.Key, Title: sg.Title, About: sg.About}
				for _, st := range sg.Steps {
					g, err := s.Vault.Get(st.ID)
					if err != nil {
						continue next // gone since
					}
					p := g.Dir
					if p == "" && g.Note != nil {
						p = g.Note.Path
					}
					if p == "" {
						continue next
					}
					o.Steps = append(o.Steps, step{st.ID, strings.TrimSuffix(strings.TrimSuffix(path.Base(p), ".md"), ".ink"), p, st.Note})
				}
				out = append(out, o)
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{"suggested": out})
	})
	mark := func(state string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if s.Suggester == nil {
				fail(w, http.StatusConflict, "no_reader", "this atrium does not suggest paths")
				return
			}
			switch err := s.Suggester.SetSuggestion(r.PathValue("key"), state); {
			case errors.Is(err, aiqueue.ErrNoSuggestion):
				fail(w, http.StatusNotFound, "not_found", "no such suggestion")
			case err != nil:
				s.failErr(w, err)
			default:
				w.WriteHeader(http.StatusNoContent)
			}
		}
	}
	// The PDF presets, for a device that adds a PDF (DESIGN.md, "PDF presets"): {"presets":[{"id","name","kind",
	// "folder","manual"}],"default":"id"}. Read only.
	mux.HandleFunc("GET /sync/v1/pdf-presets", func(w http.ResponseWriter, r *http.Request) {
		if s.Presets == nil {
			fail(w, http.StatusConflict, "no_reader", "this atrium has no PDF presets")
			return
		}
		ps, def := s.Presets()
		writeJSON(w, http.StatusOK, map[string]any{"presets": ps, "default": def})
	})
	mux.HandleFunc("POST /sync/v1/itineraria/suggested/{key}/dismiss", mark("dismissed"))
	mux.HandleFunc("POST /sync/v1/itineraria/suggested/{key}/accepted", mark("accepted"))
}
