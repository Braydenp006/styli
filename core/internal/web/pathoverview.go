package web

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"styli/core/internal/aiqueue"
	"styli/core/internal/syncdev"
)

// A path's overview (DESIGN.md, Nexus paths), written by the chat reader only when the person taps "Write an
// overview". The atrium asks its own reader; a device asks the atrium's. Nothing is saved here: the screen saves the
// overview into the path with PUT /api/paths/{id}.

// overviewTimeout bounds one overview: a local model can be slow, but not forever.
const overviewTimeout = 3 * time.Minute

func noSkips(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// writePathOverview: POST /api/paths/overview {"notes":[ids]} gives {"text","made","skip"}: the reader's overview of a
// path whose stops are the notes, in order, the tag of the text it was written from, and the stops it left out.
func (s *server) writePathOverview(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Notes []string `json:"notes"`
	}
	if err := readJSON(w, r, &req); err != nil {
		s.failErr(w, err)
		return
	}
	if len(req.Notes) == 0 || len(req.Notes) > aiqueue.MaxPathNotes {
		fail(w, http.StatusBadRequest, "bad_request", fmt.Sprintf("A path's overview is of 1 to %d notes.", aiqueue.MaxPathNotes))
		return
	}
	ctx, stop := context.WithTimeout(r.Context(), overviewTimeout)
	defer stop()
	switch {
	case s.AI != nil:
		text, made, skip, err := s.AI.PathOverview(ctx, req.Notes)
		if err != nil {
			s.overviewFailed(w, err, "")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"text": text, "made": made, "skip": noSkips(skip)})
	case s.Sync != nil:
		b, err := s.Sync.PathOverview(ctx, req.Notes)
		if err != nil {
			s.overviewFailed(w, err, syncdev.OverviewRefusal(err))
			return
		}
		var ans struct {
			Text, Made string
			Skip       []string
		}
		if json.Unmarshal(b, &ans) != nil {
			s.overviewFailed(w, errors.New("the atrium's answer could not be read"), "")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"text": ans.Text, "made": ans.Made, "skip": noSkips(ans.Skip)})
	default:
		fail(w, http.StatusConflict, "no_reader", "Set up a reader in Settings, AI to write overviews.")
	}
}

// overviewFailed answers why no overview came, in words for the screen. refusal is the atrium's code, on a device.
func (s *server) overviewFailed(w http.ResponseWriter, err error, refusal string) {
	switch {
	case errors.Is(err, aiqueue.ErrNoReader), errors.Is(err, syncdev.ErrNoReader):
		fail(w, http.StatusConflict, "no_reader", "Set up a reader in Settings, AI to write overviews.")
	case errors.Is(err, aiqueue.ErrNoText), refusal == "no_text":
		fail(w, http.StatusConflict, "no_text", "One of these notebooks hasn't been read yet. Convert it first.")
	case errors.Is(err, syncdev.ErrOldAtrium):
		fail(w, http.StatusConflict, "old_atrium", "Update Styli on the atrium to write overviews from here.")
	case errors.Is(err, aiqueue.ErrNothingToRead), refusal == "nothing_to_read":
		fail(w, http.StatusConflict, "nothing_to_read", "None of these notes can go to the reader: they're locked from the AI, or notebooks not read yet.")
	case errors.Is(err, syncdev.ErrUnreachable):
		fail(w, http.StatusServiceUnavailable, "atrium_unreachable", "Can't reach the atrium. Try again when it's on.")
	case errors.Is(err, context.DeadlineExceeded):
		fail(w, http.StatusGatewayTimeout, "slow_reader", "The reader took too long. Try again, or with fewer notes.")
	default:
		s.failErr(w, err)
	}
}
