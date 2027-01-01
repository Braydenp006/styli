package syncsrv

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"styli/core/internal/handover"
	"styli/core/internal/recovery"
)

// The handover endpoints (see handover and docs/ATRIUM-HANDOVER.md): the new
// machine copies the vault over its own sync connection.
func (s *server) handoverRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST "+handover.StartPath, s.handoverStart)
	mux.HandleFunc("GET "+handover.ManifestPath, s.handoverManifest)
	mux.HandleFunc("GET "+handover.FilePath, s.handoverFile)
	mux.HandleFunc("POST "+handover.DonePath, s.handoverDone)
	mux.HandleFunc("POST "+handover.DeclinePath, s.handoverDecline)
}

// frozen keeps a moving atrium as it is: while the atrium moves, a device may
// read but not change anything (the new machine may until it starts the
// copy), and once it has moved only the hello and the statement are answered,
// so every device learns where the atrium went.
func (s *server) frozen(next http.Handler) http.Handler {
	if s.Handover == nil {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := DeviceID(r.Context())
		if r.Header.Get(handover.CanHostHeader) == "1" && s.paired(id) {
			s.Handover.CanHost(id)
		}
		p := r.URL.Path
		if p == "/sync/v1/hello" || strings.HasPrefix(p, "/pair/v1/") {
			next.ServeHTTP(w, r)
			return
		}
		i := s.Handover.Info()
		switch {
		case i.Phase == handover.Moved:
			if r.Method == http.MethodGet && p == recovery.StatementPath {
				break
			}
			fail(w, http.StatusGone, "moved", "the atrium has moved to another machine")
			return
		case i.Phase != "" && !strings.HasPrefix(p, "/handover/v1/"):
			if r.Method != http.MethodGet && r.Method != http.MethodHead && s.Handover.FrozenFor(id) {
				fail(w, http.StatusServiceUnavailable, "moving", "the atrium is moving to another machine; changes wait until it has")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func (s *server) handoverErr(w http.ResponseWriter, err error) {
	switch {
	case s.HandoverSource == nil, errors.Is(err, handover.ErrNotMoving):
		fail(w, http.StatusConflict, "not_moving", "the atrium is not moving")
	case errors.Is(err, handover.ErrNotTarget):
		fail(w, http.StatusForbidden, "not_target", "the atrium is moving to another machine")
	case errors.Is(err, handover.ErrWrongPhase):
		fail(w, http.StatusConflict, "wrong_phase", err.Error())
	case errors.Is(err, handover.ErrChanged):
		fail(w, http.StatusConflict, "changed", err.Error())
	case errors.Is(err, handover.ErrBadPath):
		fail(w, http.StatusBadRequest, "bad_path", err.Error())
	case errors.Is(err, handover.ErrMoved):
		fail(w, http.StatusGone, "moved", err.Error())
	default:
		s.failErr(w, err)
	}
}

func (s *server) handoverStart(w http.ResponseWriter, r *http.Request) {
	if s.HandoverSource == nil {
		s.handoverErr(w, nil)
		return
	}
	if err := s.HandoverSource.Start(DeviceID(r.Context())); err != nil {
		s.handoverErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *server) handoverDecline(w http.ResponseWriter, r *http.Request) {
	if s.HandoverSource == nil {
		s.handoverErr(w, nil)
		return
	}
	name := s.Handover.Info().ToName
	if err := s.Handover.Decline(DeviceID(r.Context())); err != nil {
		s.handoverErr(w, err)
		return
	}
	s.Logf("handover: %s said no to becoming the atrium; the move is stopped", name)
	if s.Observe != nil {
		s.Observe("device", "“"+name+"” said no to becoming the atrium, so the move stopped. Nothing was copied.")
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *server) handoverManifest(w http.ResponseWriter, r *http.Request) {
	if s.HandoverSource == nil {
		s.handoverErr(w, nil)
		return
	}
	m, err := s.HandoverSource.Manifest(DeviceID(r.Context()))
	if err != nil {
		s.handoverErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, m)
}

func (s *server) handoverFile(w http.ResponseWriter, r *http.Request) {
	if s.HandoverSource == nil {
		s.handoverErr(w, nil)
		return
	}
	f, err := s.HandoverSource.Open(DeviceID(r.Context()), r.URL.Query().Get("path"))
	if err != nil {
		s.handoverErr(w, err)
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", "application/octet-stream")
	w.WriteHeader(http.StatusOK)
	io.Copy(w, f)
}

func (s *server) handoverDone(w http.ResponseWriter, r *http.Request) {
	if s.HandoverSource == nil {
		s.handoverErr(w, nil)
		return
	}
	var req struct {
		Digest string   `json:"digest"`
		Addrs  []string `json:"addrs"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil {
		fail(w, http.StatusBadRequest, "bad_request", "not valid JSON")
		return
	}
	st, err := s.HandoverSource.Done(DeviceID(r.Context()), req.Digest, req.Addrs)
	if err != nil {
		s.handoverErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}
