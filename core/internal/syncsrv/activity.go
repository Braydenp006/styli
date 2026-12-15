package syncsrv

import (
	"net/http"
	"time"
)

// Devices show their own notifications from the atrium's activity feed (docs/NOTIFICATIONS.md): each asks for what
// came after the newest event it has shown. The feed holds kinds, times and short texts, never a note's text.

// activityMax caps one answer: a device away for long gets the newest, which it groups by kind anyway.
const activityMax = 100

func (s *server) activityRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /sync/v1/activity", func(w http.ResponseWriter, r *http.Request) {
		events := s.Activity.Recent(activityMax) // a nil feed gives none
		if since, err := time.Parse(time.RFC3339Nano, r.URL.Query().Get("since")); err == nil {
			n := 0
			for n < len(events) && events[n].Time.After(since) {
				n++
			}
			events = events[:n]
		}
		writeJSON(w, http.StatusOK, map[string]any{"events": events})
	})
}
