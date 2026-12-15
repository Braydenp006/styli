package syncsrv

import (
	"encoding/json"
	"errors"
	"net/http"

	"styli/core/internal/push"
)

// Opt-in cloud push registration (docs/NOTIFICATIONS.md, step 7).
// Behind mutual TLS, a paired device registers (or clears, with an empty token)
// its APNs or FCM push token. The atrium sends empty wake-up pings to the relay
// when activity occurs; no note content or notification text ever leaves the atrium.

func (s *server) pushRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /sync/v1/push", func(w http.ResponseWriter, r *http.Request) {
		devID := DeviceID(r.Context())
		reg, ok := s.Push.Get(devID)
		writeJSON(w, http.StatusOK, map[string]any{
			"relay":      s.Push.Available(),
			"registered": ok,
			"platform":   reg.Platform,
		})
	})

	mux.HandleFunc("POST /sync/v1/push", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Platform string `json:"platform"`
			Token    string `json:"token"`
		}
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&req); err != nil || dec.More() {
			fail(w, http.StatusBadRequest, "bad_request", "invalid JSON")
			return
		}
		devID := DeviceID(r.Context())
		if err := s.Push.Register(devID, req.Platform, req.Token); err != nil {
			switch {
			case errors.Is(err, push.ErrBadPlatform), errors.Is(err, push.ErrBadToken):
				fail(w, http.StatusBadRequest, "invalid", err.Error())
			default:
				s.failErr(w, err)
			}
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":    true,
			"relay": s.Push.Available(),
		})
	})
}
