package web

import (
	"context"
	"errors"
	"net/http"
	"time"

	"styli/core/internal/recovery"
)

// Replacing an atrium that is gone (see recovery). On the new atrium: the
// recovery report, which lists the notes devices know of that no machine sent
// back. On a device: the offer to follow a confirmed new atrium, which only
// the person's tap accepts.

// Mover is a device's side of recovery (see app).
type Mover interface {
	Offer() *recovery.Offer
	LookNow(ctx context.Context) *recovery.Offer
	Follow() (*recovery.Offer, error)
}

func (s *server) recoveryReport(w http.ResponseWriter, r *http.Request) {
	if s.Recovery == nil || !s.Recovery.Started() {
		fail(w, http.StatusNotFound, "not_recovering", "This atrium didn't replace a lost one.")
		return
	}
	var paired []recovery.KnownDevice
	if s.Devices != nil {
		paired = recovery.FromDevices(s.Devices.List())
	}
	has := func(id string) bool { // in its notes or its trash
		if _, err := s.Vault.Get(id); err == nil {
			return true
		}
		_, err := s.Vault.Trashed(id)
		return err == nil
	}
	writeJSON(w, http.StatusOK, s.Recovery.Report(has, paired))
}

func (s *server) closeRecoveryReport(w http.ResponseWriter, r *http.Request) {
	if s.Recovery == nil || !s.Recovery.Started() {
		fail(w, http.StatusNotFound, "not_recovering", "This atrium didn't replace a lost one.")
		return
	}
	switch err := s.Recovery.CloseReport(); {
	case errors.Is(err, recovery.ErrNotRecovering):
		fail(w, http.StatusConflict, "not_confirmed", "Confirm this atrium on one of your devices first.")
		return
	case err != nil:
		s.Logf("web: closing the recovery report: %v", err)
		fail(w, http.StatusInternalServerError, "internal", "Couldn't save that. Try again.")
		return
	}
	s.recoveryReport(w, r)
}

func (s *server) movedAtrium(w http.ResponseWriter, r *http.Request) {
	if s.Moved == nil {
		fail(w, http.StatusNotFound, "not_device", "This is the atrium; it doesn't sync with another one.")
		return
	}
	o := s.Moved.Offer()
	if r.Method == http.MethodPost { // look now, not at the next check
		ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		defer cancel()
		o = s.Moved.LookNow(ctx)
	}
	writeJSON(w, http.StatusOK, map[string]any{"moved": o})
}

func (s *server) followAtrium(w http.ResponseWriter, r *http.Request) {
	if s.Moved == nil {
		fail(w, http.StatusNotFound, "not_device", "This is the atrium; it doesn't sync with another one.")
		return
	}
	o, err := s.Moved.Follow()
	if err != nil {
		s.Logf("web: following a new atrium: %v", err)
		fail(w, http.StatusConflict, "nothing_to_follow", "No new atrium to follow was found. Try looking again.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"followed": o})
}
