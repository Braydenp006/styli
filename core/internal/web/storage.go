package web

import (
	"context"
	"errors"
	"net/http"

	"styli/core/internal/syncdev"
	"styli/core/internal/vault"
)

// Storage states on a device: the notes on the atrium that are not here,
// bringing them here, and searching the atrium. See "Storage states in phase 5"
// in DESIGN.md. On the atrium itself every note is here.

// notHere lists the notes not on this device:
// {"notes":[{"id","path","kind","downloading"}]}.
func (s *server) notHere(w http.ResponseWriter, r *http.Request) {
	l := []syncdev.NotHere{}
	if s.Sync != nil {
		var err error
		if l, err = s.Sync.NotHereList(); err != nil {
			s.failErr(w, err)
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"notes": l})
}

// downloadNote is "Download to this device": kept here for good.
func (s *server) downloadNote(w http.ResponseWriter, r *http.Request) {
	s.fetchNote(w, r, (*syncdev.Engine).Download)
}

// openNote brings a note that is not here as cached, to be opened.
func (s *server) openNote(w http.ResponseWriter, r *http.Request) {
	s.fetchNote(w, r, (*syncdev.Engine).Open)
}

// fetchNote answers {"here":true}, or {"here":false} when the note comes at a
// later sync (the atrium is out of reach or busy).
func (s *server) fetchNote(w http.ResponseWriter, r *http.Request, do func(*syncdev.Engine, context.Context, string) error) {
	if s.Sync == nil {
		fail(w, http.StatusNotFound, "not_device", "This is the atrium: every note is here.")
		return
	}
	err := do(s.Sync, r.Context(), r.PathValue("id"))
	switch {
	case err == nil:
		writeJSON(w, http.StatusOK, map[string]bool{"here": true})
	case errors.Is(err, syncdev.ErrQueued):
		writeJSON(w, http.StatusAccepted, map[string]bool{"here": false})
	case errors.Is(err, vault.ErrNotFound):
		s.failErr(w, err)
	default:
		s.Logf("web: download %s: %v", r.PathValue("id"), err)
		fail(w, http.StatusConflict, "not_downloaded", sentence(err.Error()))
	}
}

// searchAtrium asks the atrium's search, so notes not here are found too:
// {"hits":[{"id","title","path","snippet"}]}. 503 means only what is here can
// be searched (offline, or an atrium that cannot search for devices).
func (s *server) searchAtrium(w http.ResponseWriter, r *http.Request) {
	if s.Sync == nil {
		fail(w, http.StatusNotFound, "not_device", "This is the atrium: search here covers every note.")
		return
	}
	b, err := s.Sync.Search(r.Context(), r.URL.Query().Get("q"))
	if err != nil {
		s.Logf("web: atrium search: %v", err)
		fail(w, http.StatusServiceUnavailable, "atrium_unreachable", "Can't search the atrium right now; showing notes on this device only.")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Write(b)
}
