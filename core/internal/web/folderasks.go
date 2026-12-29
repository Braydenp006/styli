package web

import (
	"errors"
	"net/http"

	"styli/core/internal/aiqueue"
)

// folderAsks answers {"asks":[{"id","title","folder"}]}: the folders the AI would make, one per note; none where there
// is no AI queue.
func (s *server) folderAsks(w http.ResponseWriter, r *http.Request) {
	asks := []aiqueue.FolderAsk{}
	if s.AI != nil {
		var err error
		if asks, err = s.AI.FolderAsks(); err != nil {
			s.failErr(w, err)
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"asks": asks})
}

// answerFolder is the person's yes or no to one of them.
func (s *server) answerFolder(yes bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := s.queue(w)
		if q == nil {
			return
		}
		switch err := q.AnswerFolder(r.PathValue("id"), yes); {
		case errors.Is(err, aiqueue.ErrNoFolderAsk):
			fail(w, http.StatusNotFound, "not_found", "The note was moved or deleted, or this was answered already.")
		case errors.Is(err, aiqueue.ErrKept):
			fail(w, http.StatusConflict, "kept", "That note is locked or pinned, so the AI may not move it.")
		case err != nil:
			s.failErr(w, err)
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	}
}
