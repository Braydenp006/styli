package syncsrv

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"styli/core/internal/aiqueue"
)

// A path's overview (DESIGN.md, Nexus paths): a device asks the atrium's chat reader, since only the atrium has a
// reader. Read only: nothing is saved here; the device saves the overview into the path itself.

// PathOverviewer is the atrium's AI queue, as far as path overviews go.
type PathOverviewer interface {
	PathOverview(ctx context.Context, ids []string) (text, made string, skip []string, err error)
}

// pathOverviewRoutes: POST /sync/v1/itineraria/ending?notes=id,id gives {"text","made","skip"} (see
// aiqueue.Queue.PathOverview). The route keeps its old name so that devices and atriums of either age still meet.
func (s *server) pathOverviewRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /sync/v1/itineraria/ending", func(w http.ResponseWriter, r *http.Request) {
		if s.PathOverviews == nil {
			fail(w, http.StatusConflict, "no_reader", "this atrium has no reader")
			return
		}
		ids := strings.Split(r.URL.Query().Get("notes"), ",")
		text, made, skip, err := s.PathOverviews.PathOverview(r.Context(), ids)
		switch {
		case errors.Is(err, aiqueue.ErrNoReader):
			fail(w, http.StatusConflict, "no_reader", "no reader is set up on the atrium")
		case errors.Is(err, aiqueue.ErrNothingToRead):
			fail(w, http.StatusConflict, "nothing_to_read", "none of these notes can go to the reader")
		case errors.Is(err, aiqueue.ErrNoText):
			fail(w, http.StatusConflict, "no_text", "one of these notes has not been read yet")
		case err != nil:
			s.failErr(w, err)
		default:
			writeJSON(w, http.StatusOK, map[string]any{"text": text, "made": made, "skip": nonNil(skip)})
		}
	})
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
