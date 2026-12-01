package web

import (
	"net/http"

	"styli/core/internal/aiqueue"
)

// The reader in the web UI: a notebook's Markdown, converting one now or later, and all of them.

// getMarkdown: GET /api/notes/{id}/markdown, a notebook's Markdown. {"exists":false} if it has none.
func (s *server) getMarkdown(w http.ResponseWriter, r *http.Request) {
	g, err := s.notebook(r.PathValue("id"))
	if err != nil {
		s.failErr(w, err)
		return
	}
	has := false
	for _, f := range g.Files {
		has = has || g.Name(f) == "note.md"
	}
	if !has {
		writeJSON(w, http.StatusOK, map[string]any{"exists": false})
		return
	}
	text, ver, err := s.Vault.NotebookNote(g.ID)
	if err != nil {
		s.failErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"exists": true, "text": string(text), "version": ver, "conflict": g.Conflict})
}

// saveMarkdown: PUT /api/notes/{id}/markdown {"text","base","keep_old","settle"}, as saveNote. It never makes one: only the
// reader does.
func (s *server) saveMarkdown(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Text    string `json:"text"`
		Base    string `json:"base"`
		KeepOld bool   `json:"keep_old"`
		Settle  bool   `json:"settle"`
	}
	if err := readJSON(w, r, &req); err != nil {
		s.failErr(w, err)
		return
	}
	g, err := s.notebook(r.PathValue("id"))
	if err != nil {
		s.failErr(w, err)
		return
	}
	if req.Base == "" {
		fail(w, http.StatusBadRequest, "bad_request", "This notebook has no Markdown to save.")
		return
	}
	write := s.Vault.WriteNotebookNote
	if req.KeepOld || req.Settle {
		write = func(id string, b []byte, base string) (string, error) {
			return s.Vault.WriteNotebookNoteKeeping(id, b, base, nil)
		}
	}
	ver, err := write(g.ID, []byte(req.Text), req.Base)
	if err != nil {
		s.failErr(w, err)
		return
	}
	s.reindex(g.ID)
	writeJSON(w, http.StatusOK, map[string]string{"version": ver})
}

// queue answers for a machine that has no AI queue (a device), and returns nil then.
func (s *server) queue(w http.ResponseWriter) *aiqueue.Queue {
	if s.AI == nil {
		fail(w, http.StatusConflict, "no_reader", "Only the atrium reads handwriting.")
	}
	return s.AI
}

// convert makes a handler that does something about a notebook's reading, and answers how far it is.
func (s *server) convert(do func(q *aiqueue.Queue, id string) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := s.queue(w)
		if q == nil {
			return
		}
		g, err := s.notebook(r.PathValue("id"))
		if err == nil && do != nil {
			if s.Settings.Hub().AI.Conversion.Server == "" {
				fail(w, http.StatusConflict, "no_reader", "No reader is set up yet. Add one in Settings, AI.")
				return
			}
			err = do(q, g.ID)
		}
		var p aiqueue.Progress
		if err == nil {
			p, err = q.NoteProgress(g.ID)
		}
		if err != nil {
			s.failErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, p)
	}
}

// getAI: GET /api/ai, whether a reader is set, how far "convert all" is, and how many notebooks it would be for (held).
func (s *server) getAI(w http.ResponseWriter, r *http.Request) {
	q := s.queue(w)
	if q == nil {
		return
	}
	p, err := q.AllProgress()
	if err != nil {
		s.failErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

// stopAll: POST /api/ai/stop, ends "convert all".
func (s *server) stopAll(w http.ResponseWriter, r *http.Request) {
	q := s.queue(w)
	if q == nil {
		return
	}
	if err := q.StopAll(); err != nil {
		s.failErr(w, err)
		return
	}
	s.getAI(w, r)
}

// convertAll: POST /api/ai/convert-all
func (s *server) convertAll(w http.ResponseWriter, r *http.Request) {
	q := s.queue(w)
	if q == nil {
		return
	}
	if s.Settings.Hub().AI.Conversion.Server == "" {
		fail(w, http.StatusConflict, "no_reader", "No reader is set up yet. Add one in Settings, AI.")
		return
	}
	if _, err := q.ConvertAll(); err != nil {
		s.failErr(w, err)
		return
	}
	s.getAI(w, r)
}
