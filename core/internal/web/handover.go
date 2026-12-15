package web

import (
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"styli/core/internal/handover"
)

// Moving the atrium to another machine (see handover). On the atrium: the
// machines it can move to, the move as it goes, and who has followed since.
// On a device: whether the atrium is moving, and the copy when it moves here.

// HostSeen is how recently a device must have said it can be an atrium to be
// offered as one: it must be running to copy the vault.
var HostSeen = 7 * 24 * time.Hour

type handoverHost struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	LastSeen time.Time `json:"last_seen,omitzero"`
}

type handoverFollower struct {
	ID   string    `json:"id"`
	Name string    `json:"name"`
	At   time.Time `json:"at,omitzero"` // when it was shown where the atrium went; zero: not yet
}

func (s *server) handoverState(w http.ResponseWriter, r *http.Request) {
	switch {
	case s.Handover != nil:
		writeJSON(w, http.StatusOK, s.atriumHandover())
	case s.Sync != nil:
		st := s.Sync.Status()
		_, canConfirm := s.Moved.(Confirmer)
		out := map[string]any{"role": "device", "phase": "", "here": false, "can_recover_here": s.RecoverHere != nil, "can_confirm": s.Window != "" && canConfirm}
		if h := st.Handover; h != nil {
			out["phase"], out["to_name"], out["since"] = h.Phase, h.ToName, h.Since
			out["here"] = s.HandoverCopy != nil && s.HandoverCopy.ID == h.To
		}
		if s.HandoverCopy != nil {
			out["copy"] = s.HandoverCopy.Progress()
		}
		writeJSON(w, http.StatusOK, out)
	default:
		fail(w, http.StatusNotFound, "no_sync", "Sync is off, so there is nothing to move.")
	}
}

func (s *server) atriumHandover() map[string]any {
	i := s.Handover.Info()
	out := map[string]any{"role": "atrium", "phase": i.Phase, "to": i.To, "to_name": i.ToName, "since": i.Since}
	hosts := []handoverHost{}
	followers := []handoverFollower{}
	if s.Devices != nil {
		seen := s.Handover.Hosts()
		followed := s.Handover.Followers()
		for _, d := range s.Devices.List() {
			if d.RevokedAt != nil {
				continue
			}
			if at, ok := seen[d.ID]; ok && time.Since(at) < HostSeen {
				hosts = append(hosts, handoverHost{d.ID, d.Name, d.LastSeen})
			}
			if i.Phase == handover.Moved && d.ID != i.To {
				followers = append(followers, handoverFollower{d.ID, d.Name, followed[d.ID]})
			}
		}
	}
	slices.SortFunc(hosts, func(a, b handoverHost) int { return b.LastSeen.Compare(a.LastSeen) })
	out["hosts"], out["followers"] = hosts, followers
	return out
}

func (s *server) beginHandover(w http.ResponseWriter, r *http.Request) {
	if s.Handover == nil {
		fail(w, http.StatusNotFound, "not_atrium", "Only the atrium can move.")
		return
	}
	var req struct {
		To string `json:"to"`
	}
	if err := readJSON(w, r, &req); err != nil {
		s.failErr(w, err)
		return
	}
	hosts, _ := s.atriumHandover()["hosts"].([]handoverHost)
	i := slices.IndexFunc(hosts, func(h handoverHost) bool { return h.ID == req.To })
	if i < 0 {
		fail(w, http.StatusBadRequest, "not_host", "That machine can't take over as the atrium. Open Styli on it and let it sync first.")
		return
	}
	switch err := s.Handover.Begin(req.To, hosts[i].Name); {
	case errors.Is(err, handover.ErrBusy):
		fail(w, http.StatusConflict, "busy", "The atrium is already moving.")
		return
	case err != nil:
		s.Logf("web: starting the move: %v", err)
		fail(w, http.StatusInternalServerError, "internal", "Couldn't start the move. Try again.")
		return
	}
	s.Logf("handover: moving the atrium to %s", hosts[i].Name)
	writeJSON(w, http.StatusOK, s.atriumHandover())
}

func (s *server) cancelHandover(w http.ResponseWriter, r *http.Request) {
	if s.Handover == nil {
		fail(w, http.StatusNotFound, "not_atrium", "Only the atrium can move.")
		return
	}
	switch err := s.Handover.Cancel(); {
	case errors.Is(err, handover.ErrMoved):
		fail(w, http.StatusConflict, "moved", "The atrium has already moved, so the move can't be stopped.")
		return
	case errors.Is(err, handover.ErrNotMoving):
	case err != nil:
		s.Logf("web: stopping the move: %v", err)
		fail(w, http.StatusInternalServerError, "internal", "Couldn't stop the move. Try again.")
		return
	}
	writeJSON(w, http.StatusOK, s.atriumHandover())
}

// recoverHere makes this device the atrium that replaces a lost one: its key
// is retired, its sync records go aside and it starts again as an atrium with
// a new key, waiting to be confirmed on another device (see app/recovery.go).
// Its notes stay.
func (s *server) recoverHere(w http.ResponseWriter, r *http.Request) {
	if s.RecoverHere == nil {
		fail(w, http.StatusNotFound, "not_offered", "Only the desktop app on a paired computer can become the new atrium this way.")
		return
	}
	if err := s.RecoverHere(); err != nil {
		s.Logf("web: making this computer the new atrium: %v", err)
		fail(w, http.StatusInternalServerError, "internal", "Couldn't save that. Nothing changed. Try again.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// stillWhileMoving are the changes the atrium's page may still make while the
// atrium moves: the move itself, and signing in. Nothing in the vault changes.
var stillWhileMoving = []string{"/api/handover", "/api/signin", "/api/signout", "/api/join", "/api/password", "/api/browsers", "/api/open-link", "/api/window", "/api/render"}

// readOnly turns the atrium's page read-only while it moves, and for good once
// it has: the vault being copied must not change.
func (s *server) readOnly(next http.Handler) http.Handler {
	if s.Handover == nil {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
		default:
			if s.Handover.Frozen() && !slices.ContainsFunc(stillWhileMoving, func(p string) bool {
				return r.URL.Path == p || strings.HasPrefix(r.URL.Path, p+"/")
			}) {
				msg := "The atrium is moving to another machine, so nothing can be changed here until it has."
				if s.Handover.Info().Phase == handover.Moved {
					msg = "The atrium has moved to another machine. Make changes there."
				}
				fail(w, http.StatusConflict, "moving", msg)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}
