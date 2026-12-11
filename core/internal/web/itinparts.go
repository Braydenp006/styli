package web

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"styli/core/internal/aiqueue"
	"styli/core/internal/itinerarium"
	"styli/core/internal/syncdev"
)

// What the Itinerarium board's piece and overview cards need (DESIGN.md, Itinerarium): a note's headings and one
// section of it, and an overview written by the chat reader.

// noteHeadings: GET /api/notes/{id}/headings gives {"headings":[{"level","text"}]}, for picking a piece of a typed note
// (or of the text the reader made of a handwritten one).
func (s *server) noteHeadings(w http.ResponseWriter, r *http.Request) {
	b, err := itinerarium.NoteText(s.Vault, r.PathValue("id"))
	if err != nil {
		s.failErr(w, err)
		return
	}
	hs := itinerarium.Headings(string(b))
	if hs == nil {
		hs = []itinerarium.Heading{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"headings": hs})
}

// noteSection: GET /api/notes/{id}/section?heading=Text gives {"found":true,"text":"..."}, the part of the note under
// that heading, as a piece card shows it live; {"found":false} once the heading is gone.
func (s *server) noteSection(w http.ResponseWriter, r *http.Request) {
	b, err := itinerarium.NoteText(s.Vault, r.PathValue("id"))
	if err != nil {
		s.failErr(w, err)
		return
	}
	text, ok := itinerarium.Section(string(b), r.URL.Query().Get("heading"))
	if !ok {
		writeJSON(w, http.StatusOK, map[string]any{"found": false})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"found": true, "text": text})
}

// overviewTimeout bounds one overview: a local model can be slow, but not forever.
const overviewTimeout = 3 * time.Minute

// writeOverview: POST /api/itineraria/overview {"notes":[ids]} gives {"text","made"}: the chat reader's overview of the
// notes, and the tag of their text it was written from. The atrium asks its own reader; a device asks the atrium's.
func (s *server) writeOverview(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Notes []string `json:"notes"`
	}
	if err := readJSON(w, r, &req); err != nil {
		s.failErr(w, err)
		return
	}
	if len(req.Notes) == 0 || len(req.Notes) > aiqueue.MaxOverviewNotes {
		fail(w, http.StatusBadRequest, "bad_request", fmt.Sprintf("An overview is of 1 to %d notes.", aiqueue.MaxOverviewNotes))
		return
	}
	ctx, stop := context.WithTimeout(r.Context(), overviewTimeout)
	defer stop()
	switch {
	case s.AI != nil:
		text, made, err := s.AI.Overview(ctx, req.Notes)
		if err != nil {
			s.overviewFailed(w, err, "", "overviews")
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"text": text, "made": made})
	case s.Sync != nil:
		b, err := s.Sync.Overview(ctx, req.Notes)
		if err != nil {
			s.overviewFailed(w, err, syncdev.OverviewRefusal(err), "overviews")
			return
		}
		var ans struct{ Text, Made string }
		if json.Unmarshal(b, &ans) != nil {
			s.overviewFailed(w, errors.New("the atrium's answer could not be read"), "", "overviews")
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"text": ans.Text, "made": ans.Made})
	default:
		fail(w, http.StatusConflict, "no_reader", "Set up a reader in Settings, AI to write overviews.")
	}
}

// overviewFailed answers why no overview (or ending, or quiz) came, in words for the card. refusal is the atrium's
// code, on a device; what names the thing in the plural ("overviews").
func (s *server) overviewFailed(w http.ResponseWriter, err error, refusal, what string) {
	switch {
	case errors.Is(err, aiqueue.ErrNoReader), errors.Is(err, syncdev.ErrNoReader):
		fail(w, http.StatusConflict, "no_reader", "Set up a reader in Settings, AI to write "+what+".")
	case errors.Is(err, aiqueue.ErrLockedNote), refusal == "locked":
		fail(w, http.StatusConflict, "locked", "One of these notes is locked from the AI, so it isn't sent to the reader.")
	case errors.Is(err, aiqueue.ErrNoText), refusal == "no_text":
		fail(w, http.StatusConflict, "no_text", "One of these notebooks hasn't been read yet. Convert it first.")
	case errors.Is(err, syncdev.ErrOldAtrium):
		fail(w, http.StatusConflict, "old_atrium", "Update Styli on the atrium to write "+what+" from here.")
	case errors.Is(err, aiqueue.ErrNothingToRead), refusal == "nothing_to_read":
		fail(w, http.StatusConflict, "nothing_to_read", "None of these notes can go to the reader: they're locked from the AI, or notebooks not read yet.")
	case errors.Is(err, aiqueue.ErrBadQuiz), refusal == "bad_quiz":
		fail(w, http.StatusBadGateway, "bad_quiz", "The reader's answer couldn't be made into a quiz. Try again.")
	case errors.Is(err, syncdev.ErrUnreachable):
		fail(w, http.StatusServiceUnavailable, "atrium_unreachable", "Can't reach the atrium. Try again when it's on.")
	case errors.Is(err, context.DeadlineExceeded):
		fail(w, http.StatusGatewayTimeout, "slow_reader", "The reader took too long. Try again, or with fewer notes.")
	default:
		s.failErr(w, err)
	}
}
