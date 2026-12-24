package web

import "net/http"

// The desktop app's last crash (window only, see Deps.Crashes): the page offers to send the report, then clears it.
// Nothing is sent from here.

func (s *server) getCrash(w http.ResponseWriter, r *http.Request) {
	report, err := s.Crashes.Report()
	if err != nil {
		s.failErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"report": report})
}

func (s *server) clearCrash(w http.ResponseWriter, r *http.Request) {
	if err := s.Crashes.Clear(); err != nil {
		s.failErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
