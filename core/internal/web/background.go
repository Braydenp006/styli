package web

import (
	"errors"
	"net/http"

	"styli/core/internal/background"
)

// The desktop window's own choices (window only, see Deps.Background): keep
// running with the window closed, open at sign-in, and Quit Styli.

func (s *server) getBackground(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.Background.State())
}

func (s *server) putBackground(w http.ResponseWriter, r *http.Request) {
	var req struct {
		KeepRunning *bool `json:"keep_running"`
		OpenAtLogin *bool `json:"open_at_login"`
	}
	if err := readJSON(w, r, &req); err != nil {
		s.failErr(w, err)
		return
	}
	st, err := s.Background.Set(req.KeepRunning, req.OpenAtLogin)
	if errors.Is(err, background.ErrUnsupported) {
		fail(w, http.StatusBadRequest, "unsupported", "Opening Styli when you sign in isn't available on this system yet.")
		return
	}
	if err != nil {
		s.Logf("web: desktop background setting: %v", err)
		fail(w, http.StatusInternalServerError, "save_failed", "Couldn't save that. Nothing was changed.")
		return
	}
	writeJSON(w, http.StatusOK, st)
}

// quitApp closes the app for real: the window, the sync and the core. The
// answer goes first, so the page is not left waiting on a request that dies.
func (s *server) quitApp(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusNoContent)
	if f, ok := w.(http.Flusher); ok {
		f.Flush()
	}
	go s.Background.Quit()
}
