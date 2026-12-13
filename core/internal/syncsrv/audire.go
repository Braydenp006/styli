package syncsrv

import (
	"context"
	"errors"
	"net/http"

	"styli/core/internal/aiqueue"
	"styli/core/internal/audire"
	"styli/core/internal/vault"
)

// Audire's filled-out notes (docs/audire-and-nexus-paths-plan.md, Part 4): a device that fills out on the reader asks
// the atrium, after syncing, so the atrium reads the newest note and transcript from its vault and writes the section
// there with the reader's write rules; the device gets it back at its next sync.

// AudireFiller is the atrium's AI queue, as far as Audire goes.
type AudireFiller interface {
	FillOut(ctx context.Context, id string, force bool) (string, error)
}

// audireRoutes: POST /sync/v1/audire/fill?note=ID[&force=1] gives {"made"} once the section is written into the note.
func (s *server) audireRoutes(mux *http.ServeMux) {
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
