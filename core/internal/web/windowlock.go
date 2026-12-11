package web

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"styli/core/internal/activity"
	"styli/core/internal/browsers"
	"styli/core/internal/syncdev"
	"styli/core/internal/windowlock"
)

// Atrium lock (window only, see Deps.WindowLock): the desktop window on the
// atrium needs no sign-in, so it can be locked behind the atrium's password.
// While it is locked, every API call from the window is refused with 423,
// except the lock screen's own: the page waits for the unlock and then sends
// its calls again, so nothing typed is lost.

// unlockedRoutes are what a locked window may still call.
var unlockedRoutes = map[string]bool{
	"GET /api/window/lock":    true,
	"POST /api/window/unlock": true,
	"POST /api/window/quit":   true,
}

// windowGate refuses the window's API calls while it is locked. Pages and
// static files hold no notes and still load, so the lock screen can show.
func (s *server) windowGate(next http.Handler) http.Handler {
	if s.Window == "" || s.WindowLock == nil {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") && !unlockedRoutes[r.Method+" "+r.URL.Path] && s.WindowLock.Locked() {
			fail(w, http.StatusLocked, "window_locked", "Styli is locked. Type your atrium's password to unlock it.")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *server) getWindowLock(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.windowLockState())
}

type windowLockDTO struct {
	windowlock.State
	SystemLockSupported bool `json:"system_lock_supported"`
}

func (s *server) windowLockState() windowLockDTO {
	return windowLockDTO{s.WindowLock.State(), s.SystemLockSupported}
}

func (s *server) putWindowLock(w http.ResponseWriter, r *http.Request) {
	var req windowlock.Settings
	if err := readJSON(w, r, &req); err != nil {
		s.failErr(w, err)
		return
	}
	if req.OnSystemLock && !s.SystemLockSupported {
		fail(w, http.StatusBadRequest, "unsupported", "Locking when this computer locks isn't available on this system yet.")
		return
	}
	_, err := s.WindowLock.Set(req)
	switch {
	case errors.Is(err, windowlock.ErrNoPassword):
		fail(w, http.StatusConflict, "no_password", "Set a password for your atrium first, in Settings, Browsers.")
		return
	case errors.Is(err, windowlock.ErrBadSetting):
		fail(w, http.StatusBadRequest, "invalid", "Choose never, every day, every week or every month.")
		return
	case err != nil:
		s.Logf("web: window lock setting: %v", err)
		fail(w, http.StatusInternalServerError, "save_failed", "Couldn't save that. Nothing was changed.")
		return
	}
	writeJSON(w, http.StatusOK, s.windowLockState())
}

// lockWindow is Lock now.
func (s *server) lockWindow(w http.ResponseWriter, r *http.Request) {
	err := s.WindowLock.LockNow()
	if errors.Is(err, windowlock.ErrNoPassword) {
		fail(w, http.StatusConflict, "no_password", "Set a password for your atrium first, in Settings, Browsers.")
		return
	}
	if err != nil {
		s.Logf("web: locking the window: %v", err) // locked all the same, until a restart
	}
	writeJSON(w, http.StatusOK, s.windowLockState())
}

func (s *server) unlockWindow(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Password string `json:"password"`
	}
	if err := readJSON(w, r, &req); err != nil {
		s.failErr(w, err)
		return
	}
	err := s.WindowLock.Unlock(req.Password)
	switch {
	case errors.Is(err, browsers.ErrBadPassword):
		fail(w, http.StatusBadRequest, "wrong_password", "That password isn't right.")
		return
	case errors.Is(err, browsers.ErrLocked):
		fail(w, http.StatusTooManyRequests, "locked", fmt.Sprintf("Too many wrong passwords. Wait %d minutes, then try again.", int(browsers.LockFor.Minutes())))
		return
	case err != nil:
		s.Logf("web: unlocking the window: %v", err) // unlocked all the same
	}
	if s.Activity != nil {
		s.Activity.Add(activity.Browser, "The atrium's window was unlocked.")
	}
	writeJSON(w, http.StatusOK, s.windowLockState())
}

// ---- on a device: locking the atrium's window from here ----

func (s *server) atriumWindow(w http.ResponseWriter, r *http.Request) {
	s.askAtriumWindow(w, r, s.Sync.AtriumWindow)
}

func (s *server) lockAtriumWindow(w http.ResponseWriter, r *http.Request) {
	s.askAtriumWindow(w, r, s.Sync.LockAtriumWindow)
}

func (s *server) askAtriumWindow(w http.ResponseWriter, r *http.Request, ask func(context.Context) ([]byte, error)) {
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	b, err := ask(ctx)
	switch {
	case err == nil:
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Write(b)
	case errors.Is(err, syncdev.ErrNoWindow):
		fail(w, http.StatusConflict, "no_window", "Your atrium isn't run by the desktop app, so it has no window to lock.")
	case errors.Is(err, syncdev.ErrNoPassword):
		fail(w, http.StatusConflict, "no_password", "Your atrium has no password yet, so its window can't be locked.")
	case errors.Is(err, syncdev.ErrRemoteOff):
		fail(w, http.StatusConflict, "remote_off", "Locking from another device is switched off on your atrium.")
	case errors.Is(err, syncdev.ErrOldAtrium):
		fail(w, http.StatusConflict, "old_atrium", "Your atrium is too old for this. Update Styli on it.")
	case errors.Is(err, syncdev.ErrUnreachable):
		fail(w, http.StatusBadGateway, "unreachable", "Can't reach your atrium. Check that it is running, then try again.")
	default:
		s.Logf("web: atrium window: %v", err)
		fail(w, http.StatusBadGateway, "atrium_error", "Your atrium couldn't do that. Try again.")
	}
}
