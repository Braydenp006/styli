package syncsrv

import (
	"encoding/json"
	"errors"
	"net/http"

	"styli/core/internal/recovery"
	"styli/core/internal/vault"
)

// The recovery endpoints (see recovery and docs/ATRIUM-HANDOVER.md). Like the
// rest of sync, only paired devices reach them.
func (s *server) recoverRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET "+recovery.StatementPath, s.statement)
	mux.HandleFunc("POST "+recovery.ReportPath, s.recoveryReport)
}

// statement answers the statement that confirmed this atrium after the old one
// was lost, so a device that followed the old one can check it and follow.
func (s *server) statement(w http.ResponseWriter, r *http.Request) {
	var st *recovery.Statement
	if s.Recovery != nil {
		st = s.Recovery.Statement()
	}
	if st == nil && s.Handover != nil {
		// A device that only finds the new atrium checks the handover here.
		st = s.Handover.Arrived()
	}
	if st == nil {
		fail(w, http.StatusNotFound, "no_statement", "this atrium was not confirmed as a replacement for another")
		return
	}
	writeJSON(w, http.StatusOK, st)
}

// recoveryReport takes the notes a device knows of but does not hold, for the
// recovery report. With no report open it is thanked and forgotten: a device
// cannot tell, and need not.
func (s *server) recoveryReport(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Notes []recovery.KnownNote `json:"notes"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<20)).Decode(&req); err != nil {
		fail(w, http.StatusBadRequest, "bad_request", "the report is not valid JSON")
		return
	}
	for _, n := range req.Notes {
		if !vault.ValidID(n.ID) || len(n.Path) > 4096 {
			fail(w, http.StatusBadRequest, "bad_request", "the report holds a bad note")
			return
		}
	}
	if s.Recovery == nil {
		writeJSON(w, http.StatusOK, map[string]bool{"kept": false})
		return
	}
	id := DeviceID(r.Context())
	name := ""
	if s.Devices != nil {
		for _, d := range s.Devices.List() {
			if d.ID == id {
				name = d.Name
			}
		}
	}
	err := s.Recovery.AddReport(id, name, req.Notes)
	if errors.Is(err, recovery.ErrNotRecovering) || errors.Is(err, recovery.ErrReportClosed) {
		writeJSON(w, http.StatusOK, map[string]bool{"kept": false})
		return
	}
	if err != nil {
		s.failErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"kept": true})
}
