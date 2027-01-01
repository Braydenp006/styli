package syncsrv

import (
	"net/http"
)

// Pairing a new device from a paired one: a device with "Can pair new devices" on runs the atrium's side of a pairing
// (the words, the emoji, approve, cancel) as the atrium's Devices card does. These are sync paths, so only a paired
// device reaches them (the device being paired reaches /pair/v1/ only); each request also checks the switch, so turning
// it off or revoking the device stops it at once. See "Pairing from an app already paired" in DESIGN.md.
func (s *server) adminPairRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /sync/v1/pairing", s.pairAdmin(func(w http.ResponseWriter, r *http.Request, id string) {
		writeJSON(w, http.StatusOK, s.Pairing.Status())
	}))
	// One under way is shown rather than replaced, as File, Pair new device does.
	mux.HandleFunc("POST /sync/v1/pairing/open", s.pairAdmin(func(w http.ResponseWriter, r *http.Request, id string) {
		if s.Pairing.Underway() {
			writeJSON(w, http.StatusOK, s.Pairing.Status())
			return
		}
		writeJSON(w, http.StatusOK, s.Pairing.OpenBy(id))
	}))
	// The status says what happened; a device never gives the new one the switch.
	mux.HandleFunc("POST /sync/v1/pairing/approve", s.pairAdmin(func(w http.ResponseWriter, r *http.Request, id string) {
		st, _ := s.Pairing.ApproveAtrium(false, s.deviceName(id))
		writeJSON(w, http.StatusOK, st)
	}))
	mux.HandleFunc("POST /sync/v1/pairing/cancel", s.pairAdmin(func(w http.ResponseWriter, r *http.Request, id string) {
		s.Pairing.Cancel("")
		writeJSON(w, http.StatusOK, s.Pairing.Status())
	}))
}

// pairAdmin lets through only a device with "Can pair new devices" on, and never while confirming a recovered atrium
// (that is for the atrium's own screen).
func (s *server) pairAdmin(h func(w http.ResponseWriter, r *http.Request, id string)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := DeviceID(r.Context())
		if s.Devices == nil || !s.Devices.Admin(id) {
			fail(w, http.StatusForbidden, "not_admin", "This device can't pair new devices. Turn on Can pair new devices for it in the atrium's device list.")
			return
		}
		if s.Pairing.Status().Recovery {
			fail(w, http.StatusConflict, "recovery", "This atrium is being confirmed as the replacement for a lost one. Pair from the atrium itself.")
			return
		}
		h(w, r, id)
	}
}

func (s *server) deviceName(id string) string {
	if s.Devices == nil {
		return "a device"
	}
	for _, d := range s.Devices.List() {
		if d.ID == id {
			return d.Name
		}
	}
	return "a device"
}
