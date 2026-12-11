package syncsrv

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"styli/core/internal/aiqueue"
)

// Overview cards on an Itinerarium board (DESIGN.md, Itinerarium): a device asks the atrium's chat reader to sum up
// some notes, since only the atrium has a reader.

// Overviewer is the atrium's AI queue, as far as overviews go.
type Overviewer interface {
	Overview(ctx context.Context, ids []string) (text, made string, err error)
}

// overviewRoutes: POST /sync/v1/itineraria/overview?notes=id,id gives {"text","made"} (see aiqueue.Queue.Overview).
// The ids are in the query, since an ask to the atrium from a device carries no body here.
func (s *server) overviewRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /sync/v1/itineraria/overview", func(w http.ResponseWriter, r *http.Request) {
		if s.Overviews == nil {
			fail(w, http.StatusConflict, "no_reader", "this atrium has no reader")
			return
		}
		ids := strings.Split(r.URL.Query().Get("notes"), ",")
		text, made, err := s.Overviews.Overview(r.Context(), ids)
		switch {
		case errors.Is(err, aiqueue.ErrNoReader):
			fail(w, http.StatusConflict, "no_reader", "no reader is set up on the atrium")
		case errors.Is(err, aiqueue.ErrLockedNote):
			fail(w, http.StatusConflict, "locked", "one of these notes is locked from the AI")
		case errors.Is(err, aiqueue.ErrNoText):
			fail(w, http.StatusConflict, "no_text", "one of these notes has not been read yet")
		case err != nil:
			s.failErr(w, err)
		default:
			writeJSON(w, http.StatusOK, map[string]string{"text": text, "made": made})
		}
	})
}
