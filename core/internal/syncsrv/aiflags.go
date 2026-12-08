package syncsrv

import (
	"net/http"

	"styli/core/internal/vault"
)

// The AI's switches on a notebook, from a device: keep the AI out (lock), keep it in this folder (pin, so the filer
// never moves it), and "not related" for a pair of notes. They live in the atrium's ai.db, not in the notes, so they
// change nothing that syncs: the last switch wins, whether it came from a device or the web. No call carries body.
//
//	GET  /sync/v1/groups/{id}/ai                           {"locked":bool,"pinned":bool}
//	POST /sync/v1/groups/{id}/ai/{lock|unlock|pin|unpin}   the same, after the change
//	POST /sync/v1/groups/{id}/related/{other}/dismiss      never suggest this pair again

// AIFlags is the atrium's AI queue, as far as these switches go.
type AIFlags interface {
	Locked(noteID string) (bool, error)
	SetLocked(noteID string, locked bool) error
	Pinned(noteID string) (bool, error)
	SetPinned(noteID string, pinned bool) error
	Dismiss(a, b string) error
}

func (s *server) aiFlagRoutes(mux *http.ServeMux) {
	flags := func(set func(id string) error) http.HandlerFunc {
		return s.known(func(w http.ResponseWriter, r *http.Request) {
			g, err := s.Vault.Get(r.PathValue("id"))
			if err != nil {
				s.failErr(w, err)
				return
			}
			if g.Dir == "" {
				fail(w, http.StatusBadRequest, "bad_request", "only a notebook has these switches")
				return
			}
			if s.AIFlags == nil {
				fail(w, http.StatusConflict, "no_reader", "this atrium has no AI")
				return
			}
			if set != nil {
				if err := set(g.ID); err != nil {
					s.failErr(w, err)
					return
				}
			}
			locked, err := s.AIFlags.Locked(g.ID)
			var pinned bool
			if err == nil {
				pinned, err = s.AIFlags.Pinned(g.ID)
			}
			if err != nil {
				s.failErr(w, err)
				return
			}
			writeJSON(w, http.StatusOK, map[string]bool{"locked": locked, "pinned": pinned})
		})
	}
	mux.HandleFunc("GET /sync/v1/groups/{id}/ai", flags(nil))
	mux.HandleFunc("POST /sync/v1/groups/{id}/ai/lock", flags(func(id string) error { return s.AIFlags.SetLocked(id, true) }))
	mux.HandleFunc("POST /sync/v1/groups/{id}/ai/unlock", flags(func(id string) error { return s.AIFlags.SetLocked(id, false) }))
	mux.HandleFunc("POST /sync/v1/groups/{id}/ai/pin", flags(func(id string) error { return s.AIFlags.SetPinned(id, true) }))
	mux.HandleFunc("POST /sync/v1/groups/{id}/ai/unpin", flags(func(id string) error { return s.AIFlags.SetPinned(id, false) }))

	mux.HandleFunc("POST /sync/v1/groups/{id}/related/{other}/dismiss", s.known(func(w http.ResponseWriter, r *http.Request) {
		a, err := s.Vault.Get(r.PathValue("id"))
		var b vault.Group
		if err == nil {
			b, err = s.Vault.Get(r.PathValue("other"))
		}
		if err != nil {
			s.failErr(w, err)
			return
		}
		if s.AIFlags == nil {
			fail(w, http.StatusConflict, "no_reader", "this atrium has no AI")
			return
		}
		if err := s.AIFlags.Dismiss(a.ID, b.ID); err != nil {
			s.failErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	}))
}
