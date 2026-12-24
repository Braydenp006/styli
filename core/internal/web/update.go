package web

import (
	"context"
	"errors"
	"net/http"

	"styli/core/internal/recorder"
)

// Updating the desktop app (window only, see Deps.Updates). Checks run by themselves; nothing is installed without a
// press in the window.

func (s *server) getUpdate(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.Updates.State())
}

func (s *server) putUpdate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Auto bool `json:"auto"`
	}
	if err := readJSON(w, r, &req); err != nil {
		s.failErr(w, err)
		return
	}
	if err := s.Updates.SetAuto(req.Auto); err != nil {
		s.Logf("web: update setting: %v", err)
		fail(w, http.StatusInternalServerError, "save_failed", "Couldn't save that. Nothing was changed.")
		return
	}
	s.getUpdate(w, r)
}

func (s *server) checkUpdate(w http.ResponseWriter, r *http.Request) {
	if _, err := s.Updates.Check(r.Context()); err != nil {
		s.Logf("web: checking for an update: %v", err)
		fail(w, http.StatusBadGateway, "check_failed", "Couldn't check for updates: "+err.Error()+".")
		return
	}
	s.getUpdate(w, r)
}

func (s *server) updateOffered(w http.ResponseWriter, r *http.Request) {
	if err := s.Updates.Offered(); err != nil {
		s.failErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) installUpdate(w http.ResponseWriter, r *http.Request) {
	if err := s.canUpdate(r.Context()); err != nil {
		fail(w, http.StatusConflict, "not_now", err.Error())
		return
	}
	go s.Updates.Install(context.WithoutCancel(r.Context()), s.recordingNow) // the page follows it with getUpdate
	w.WriteHeader(http.StatusAccepted)
}

// canUpdate says why an update has to wait, for the person to read.
func (s *server) canUpdate(ctx context.Context) error {
	rel := s.Updates.Found()
	if rel == nil {
		return errors.New("There is no newer version.")
	}
	if err := s.recordingNow(); err != nil {
		return err
	}
	if s.Sync == nil {
		return nil // the atrium goes first
	}
	ready, err := s.Sync.AtriumTakes(ctx, rel.Sync)
	if err != nil {
		return errors.New("This version syncs in a newer way, so your atrium has to be updated first, and it can't be reached to check. Try again when it can.")
	}
	if !ready {
		return errors.New("Update your atrium first. This version syncs in a newer way, and this computer would stop syncing until your atrium has it too.")
	}
	return nil
}

func (s *server) recordingNow() error {
	if s.Recorder == nil {
		return nil
	}
	return recordingIn(s.Recorder.Status())
}

func recordingIn(st recorder.Status) error {
	if st.Live != nil {
		return errors.New("Audire is recording. Update when the recording is done.")
	}
	for _, j := range st.Jobs {
		if j.Error == "" {
			return errors.New("Audire is writing down a recording. Update when it's done.")
		}
	}
	return nil
}
