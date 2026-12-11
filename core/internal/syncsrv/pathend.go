package syncsrv

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"styli/core/internal/aiqueue"
)

// A path's ending and its quizzes (DESIGN.md, Itinerarium): a device asks the atrium's chat reader, since only the
// atrium has a reader. Read only: nothing is saved here; the device saves an ending into the path itself.

// PathEnder is the atrium's AI queue, as far as endings and quizzes go.
type PathEnder interface {
	Ending(ctx context.Context, ids []string) (text, made string, skip []string, err error)
	Quiz(ctx context.Context, ids []string, focus string) ([]aiqueue.QuizQuestion, []string, error)
}

// pathEndRoutes: POST /sync/v1/itineraria/ending?notes=id,id gives {"text","made","skip"}, and
// POST /sync/v1/itineraria/quiz?notes=id,id&focus=id gives {"questions","skip"} (see aiqueue.Queue.Ending and Quiz).
func (s *server) pathEndRoutes(mux *http.ServeMux) {
	ids := func(r *http.Request) []string { return strings.Split(r.URL.Query().Get("notes"), ",") }
	refuse := func(w http.ResponseWriter, err error) {
		switch {
		case errors.Is(err, aiqueue.ErrNoReader):
			fail(w, http.StatusConflict, "no_reader", "no reader is set up on the atrium")
		case errors.Is(err, aiqueue.ErrNothingToRead):
			fail(w, http.StatusConflict, "nothing_to_read", "none of these notes can go to the reader")
		case errors.Is(err, aiqueue.ErrNoText):
			fail(w, http.StatusConflict, "no_text", "one of these notes has not been read yet")
		case errors.Is(err, aiqueue.ErrBadQuiz):
			fail(w, http.StatusBadGateway, "bad_quiz", "the reader's answer could not be made into a quiz")
		default:
			s.failErr(w, err)
		}
	}
	mux.HandleFunc("POST /sync/v1/itineraria/ending", func(w http.ResponseWriter, r *http.Request) {
		if s.PathEnds == nil {
			fail(w, http.StatusConflict, "no_reader", "this atrium has no reader")
			return
		}
		text, made, skip, err := s.PathEnds.Ending(r.Context(), ids(r))
		if err != nil {
			refuse(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"text": text, "made": made, "skip": nonNil(skip)})
	})
	mux.HandleFunc("POST /sync/v1/itineraria/quiz", func(w http.ResponseWriter, r *http.Request) {
		if s.PathEnds == nil {
			fail(w, http.StatusConflict, "no_reader", "this atrium has no reader")
			return
		}
		qs, skip, err := s.PathEnds.Quiz(r.Context(), ids(r), r.URL.Query().Get("focus"))
		if err != nil {
			refuse(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"questions": qs, "skip": nonNil(skip)})
	})
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
