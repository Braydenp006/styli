package syncsrv

import (
	"net/http"

	"styli/core/internal/aiqueue"
)

// Converting: a device asks the atrium to read a notebook now, how far it is, and to come back later. None of the calls
// carries anything of a note: the pages reached the atrium by sync, and what is read from them comes back the same way.
//
//	POST /sync/v1/groups/{id}/convert        read it now
//	GET  /sync/v1/groups/{id}/convert        how far it is (aiqueue.Progress)
//	POST /sync/v1/groups/{id}/convert/later  stop, and read it once it is left alone

// Converter is the atrium's AI queue.
type Converter interface {
	ConvertNow(noteID string) (int, error)
	Later(noteID string) error
	NoteProgress(noteID string) (aiqueue.Progress, error)
}

func (s *server) convertRoutes(mux *http.ServeMux) {
	act := func(do func(id string) error) http.HandlerFunc {
		return s.known(func(w http.ResponseWriter, r *http.Request) {
			id := r.PathValue("id")
			g, err := s.Vault.Get(id)
			if err != nil {
				s.failErr(w, err)
				return
			}
			if g.Dir == "" {
				fail(w, http.StatusBadRequest, "bad_request", "only a notebook is converted")
				return
			}
			if s.Converter == nil {
				fail(w, http.StatusConflict, "no_reader", "this atrium does not read handwriting")
				return
			}
			if do != nil {
				p, err := s.Converter.NoteProgress(id)
				if err == nil && !p.Reader {
					fail(w, http.StatusConflict, "no_reader", "no reader is set up on the atrium")
					return
				}
				if err == nil {
					err = do(id)
				}
				if err != nil {
					s.failErr(w, err)
					return
				}
			}
			p, err := s.Converter.NoteProgress(id)
			if err != nil {
				s.failErr(w, err)
				return
			}
			writeJSON(w, http.StatusOK, p)
		})
	}
	mux.HandleFunc("GET /sync/v1/groups/{id}/convert", act(nil))
	mux.HandleFunc("POST /sync/v1/groups/{id}/convert", act(func(id string) error { _, err := s.Converter.ConvertNow(id); return err }))
	mux.HandleFunc("POST /sync/v1/groups/{id}/convert/later", act(func(id string) error { return s.Converter.Later(id) }))
}
