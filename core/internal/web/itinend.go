package web

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"styli/core/internal/aiqueue"
	"styli/core/internal/syncdev"
)

// A path's ending and its quizzes (DESIGN.md, Itinerarium), written by the chat reader only when the person asks.
// The atrium asks its own reader; a device asks the atrium's. Nothing is saved here: the screen saves an ending into
// the path with PUT /api/itineraria/{id}, and a quiz is never saved.

func pathNotesOK(w http.ResponseWriter, notes []string) bool {
	if len(notes) == 0 || len(notes) > aiqueue.MaxPathNotes {
		fail(w, http.StatusBadRequest, "bad_request", fmt.Sprintf("A path's ending or quiz is of 1 to %d notes.", aiqueue.MaxPathNotes))
		return false
	}
	return true
}

func noSkips(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// writeEnding: POST /api/itineraria/ending {"notes":[ids]} gives {"text","made","skip"}: the reader's ending of a path
// whose stops are the notes, in order, the tag of the text it was written from, and the stops it left out.
func (s *server) writeEnding(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Notes []string `json:"notes"`
	}
	if err := readJSON(w, r, &req); err != nil {
		s.failErr(w, err)
		return
	}
	if !pathNotesOK(w, req.Notes) {
		return
	}
	ctx, stop := context.WithTimeout(r.Context(), overviewTimeout)
	defer stop()
	switch {
	case s.AI != nil:
		text, made, skip, err := s.AI.Ending(ctx, req.Notes)
		if err != nil {
			s.overviewFailed(w, err, "", "endings")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"text": text, "made": made, "skip": noSkips(skip)})
	case s.Sync != nil:
		b, err := s.Sync.Ending(ctx, req.Notes)
		if err != nil {
			s.overviewFailed(w, err, syncdev.OverviewRefusal(err), "endings")
			return
		}
		var ans struct {
			Text, Made string
			Skip       []string
		}
		if json.Unmarshal(b, &ans) != nil {
			s.overviewFailed(w, errors.New("the atrium's answer could not be read"), "", "endings")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"text": ans.Text, "made": ans.Made, "skip": noSkips(ans.Skip)})
	default:
		fail(w, http.StatusConflict, "no_reader", "Set up a reader in Settings, AI to write endings.")
	}
}

// writeQuiz: POST /api/itineraria/quiz {"notes":[ids],"focus":id} gives {"questions":[{"question","choices","answer",
// "why","note"}],"skip"}: a quiz on the notes, in order, focus being the stop the person is at ("" at the ending).
func (s *server) writeQuiz(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Notes []string `json:"notes"`
		Focus string   `json:"focus"`
	}
	if err := readJSON(w, r, &req); err != nil {
		s.failErr(w, err)
		return
	}
	if !pathNotesOK(w, req.Notes) {
		return
	}
	ctx, stop := context.WithTimeout(r.Context(), overviewTimeout)
	defer stop()
	switch {
	case s.AI != nil:
		qs, skip, err := s.AI.Quiz(ctx, req.Notes, req.Focus)
		if err != nil {
			s.overviewFailed(w, err, "", "quizzes")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"questions": qs, "skip": noSkips(skip)})
	case s.Sync != nil:
		b, err := s.Sync.Quiz(ctx, req.Notes, req.Focus)
		if err != nil {
			s.overviewFailed(w, err, syncdev.OverviewRefusal(err), "quizzes")
			return
		}
		var ans struct {
			Questions []aiqueue.QuizQuestion `json:"questions"`
			Skip      []string               `json:"skip"`
		}
		if json.Unmarshal(b, &ans) != nil || ans.Questions == nil {
			s.overviewFailed(w, errors.New("the atrium's answer could not be read"), "", "quizzes")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"questions": ans.Questions, "skip": noSkips(ans.Skip)})
	default:
		fail(w, http.StatusConflict, "no_reader", "Set up a reader in Settings, AI to write quizzes.")
	}
}
