package syncsrv

import (
	"errors"
	"net/http"

	"styli/core/internal/windowlock"
)

// Atrium lock from another device: a paired device can lock the atrium's
// desktop window (never unlock it: only the password at the window does).
// Only an atrium run by the desktop app has a window, and the person turns
// this on in its settings.
//
//	GET  /sync/v1/window       {"available","remote","locked"}
//	POST /sync/v1/window/lock  the same, after locking it

// WindowLock is the atrium's window lock, as far as other devices go.
type WindowLock interface {
	State() windowlock.State
	RemoteLock() error
}

func (s *server) windowRoutes(mux *http.ServeMux) {
	answer := func(w http.ResponseWriter) {
		st := s.WindowLock.State()
		writeJSON(w, http.StatusOK, map[string]bool{"available": st.Available, "remote": st.Remote, "locked": st.Locked})
	}
	mux.HandleFunc("GET /sync/v1/window", func(w http.ResponseWriter, r *http.Request) {
		if s.WindowLock == nil {
			fail(w, http.StatusConflict, "no_window", "the atrium has no window to lock")
			return
		}
		answer(w)
	})
	mux.HandleFunc("POST /sync/v1/window/lock", func(w http.ResponseWriter, r *http.Request) {
		if s.WindowLock == nil {
			fail(w, http.StatusConflict, "no_window", "the atrium has no window to lock")
			return
		}
		switch err := s.WindowLock.RemoteLock(); {
		case errors.Is(err, windowlock.ErrNoPassword):
			fail(w, http.StatusConflict, "no_password", "the atrium has no password, so its window can't be locked")
			return
		case errors.Is(err, windowlock.ErrRemoteOff):
			fail(w, http.StatusConflict, "remote_off", "locking from another device is switched off on the atrium")
			return
		case err != nil:
			s.Logf("sync: locking the window for device %s: %v", DeviceID(r.Context()), err)
			// RemoteLock locks in memory even when saving fails, so still answer the state.
		}
		s.Logf("sync: device %s locked the atrium's window", DeviceID(r.Context()))
		answer(w)
	})
}
