package syncsrv

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"styli/core/internal/aiqueue"
	"styli/core/internal/audire"
	"styli/core/internal/speak"
	"styli/core/internal/vault"
)

// Audire's filled-out notes (docs/audire-and-nexus-paths-plan.md, Part 4): a device that fills out on the reader asks
// the atrium, after syncing, so the atrium reads the newest note and transcript from its vault and writes the section
// there with the reader's write rules; the device gets it back at its next sync.

// AudireFiller is the atrium's AI queue, as far as Audire goes.
type AudireFiller interface {
	FillOut(ctx context.Context, id string, force bool) (string, error)
	AddSpoken(ctx context.Context, id, words string, place speak.Place) (speak.Addition, error)
}

// SpeakRequest is what a device asks to have written up: words spoken into a note, and where in it.
type SpeakRequest struct {
	Note  string      `json:"note"`
	Words string      `json:"words"`
	Place speak.Place `json:"place"`
}

// audireRoutes: POST /sync/v1/audire/fill?note=ID[&force=1] gives {"made"} once the section is written into the note.
// POST /sync/v1/audire/speak {"note","words","place"} gives the speak.Addition written from the words; nothing is kept or
// changed here, so it can't meet a change made meanwhile: the device puts it in the note itself.
func (s *server) audireRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /sync/v1/audire/speak", func(w http.ResponseWriter, r *http.Request) {
		if s.Audire == nil {
			fail(w, http.StatusConflict, "no_reader", "this atrium has no reader")
			return
		}
		var req SpeakRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil || !vault.ValidID(req.Note) || strings.TrimSpace(req.Words) == "" {
			fail(w, http.StatusBadRequest, "bad_request", "no spoken words given")
			return
		}
		add, err := s.Audire.AddSpoken(r.Context(), req.Note, req.Words, req.Place)
		switch {
		case err == nil:
			writeJSON(w, http.StatusOK, add)
		case errors.Is(err, aiqueue.ErrNoReader):
			fail(w, http.StatusConflict, "no_reader", "no reader is set up on the atrium")
		case errors.Is(err, aiqueue.ErrLockedNote):
			fail(w, http.StatusConflict, "locked", "this note is kept from the AI")
		default:
			s.failErr(w, err)
		}
	})
	mux.HandleFunc("POST /sync/v1/audire/fill", func(w http.ResponseWriter, r *http.Request) {
		if s.Audire == nil {
			fail(w, http.StatusConflict, "no_reader", "this atrium has no reader")
			return
		}
		id := r.URL.Query().Get("note")
		if !vault.ValidID(id) {
			fail(w, http.StatusBadRequest, "bad_request", "no note given")
			return
		}
		made, err := s.Audire.FillOut(r.Context(), id, r.URL.Query().Get("force") == "1")
		switch {
		case err == nil:
			writeJSON(w, http.StatusOK, map[string]any{"made": made})
		case errors.Is(err, aiqueue.ErrNoReader):
			fail(w, http.StatusConflict, "no_reader", "no reader is set up on the atrium")
		case errors.Is(err, aiqueue.ErrLockedNote):
			fail(w, http.StatusConflict, "locked", "this note is kept from the AI")
		case errors.Is(err, aiqueue.ErrEdited):
			fail(w, http.StatusConflict, "edited", "the filled-out notes were edited by hand")
		case errors.Is(err, audire.ErrNoTranscript):
			fail(w, http.StatusConflict, "no_transcript", "the recording has no transcript on the atrium yet")
		case errors.Is(err, audire.ErrNoRecording):
			fail(w, http.StatusConflict, "no_recording", "the note has no recording on the atrium yet")
		case errors.Is(err, audire.ErrNotebook):
			fail(w, http.StatusConflict, "notebook", "recordings into a notebook are not supported yet")
		case errors.Is(err, vault.ErrNotFound):
			fail(w, http.StatusNotFound, "not_found", "the atrium does not have this note")
		default:
			s.failErr(w, err)
		}
	})
}
