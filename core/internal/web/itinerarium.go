package web

import (
	"errors"
	"net/http"
	"path"
	"slices"
	"strings"

	"styli/core/internal/aiqueue"
	"styli/core/internal/itinerarium"
	"styli/core/internal/vault"
)

// Itineraria: paths through notes, stored as ordinary Markdown notes (see
// "Itinerarium" in DESIGN.md). Opening one finds each entry's note by ID and,
// when a link has gone stale, saves the fixed links against the version it
// read, so an edit made meanwhile is never overwritten.

// Entry states, as the screens show them.
const (
	entryHere    = itinerarium.Here
	entryNotHere = itinerarium.NotHere
	entryTrash   = itinerarium.Trash
	entryMissing = itinerarium.Gone
)

// listItineraria answers {"itineraria":[{"id","title","path","modified"}]}.
func (s *server) listItineraria(w http.ResponseWriter, r *http.Request) {
	hits, err := s.Store.Itineraria()
	if err != nil {
		s.failErr(w, err)
		return
	}
	out := make([]map[string]any, 0, len(hits))
	for _, h := range hits {
		out = append(out, map[string]any{"id": h.ID, "title": h.Title, "path": h.Path, "modified": h.Modified})
	}
	writeJSON(w, http.StatusOK, map[string]any{"itineraria": out})
}

// itinFail answers the errors only paths have, and the rest as any note's.
func (s *server) itinFail(w http.ResponseWriter, err error) {
	var bad itinerarium.BadEntry
	switch {
	case errors.Is(err, itinerarium.ErrNotPath):
		fail(w, http.StatusNotFound, "not_itinerarium", "That note isn't a path.")
	case errors.Is(err, itinerarium.ErrContested):
		fail(w, http.StatusConflict, "contested", "This path was changed on two devices. Settle it in the editor first.")
	case errors.As(err, &bad):
		fail(w, http.StatusBadRequest, "bad_entry", sentence(bad.Error()))
	default:
		s.failErr(w, err)
	}
}

// getItinerarium answers itinerarium.Opened, each entry with its state.
func (s *server) getItinerarium(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	where := itinerarium.Where{Logf: s.Logf, IDByPath: func(p string) (string, bool) {
		id, err := s.Store.IDByPath(p)
		return id, err == nil
	}}
	if s.Sync != nil {
		l, err := s.Sync.NotHereList()
		if err != nil {
			s.failErr(w, err)
			return
		}
		where.NotHere = make(map[string]string, len(l))
		for _, n := range l {
			where.NotHere[n.ID] = n.Path
		}
	}
	_, before, _ := s.Vault.ReadNote(id)
	out, err := itinerarium.Open(s.Vault, id, where)
	if err != nil {
		s.itinFail(w, err)
		return
	}
	if out.Version != before {
		s.reindex(id) // links were fixed
	}
	writeJSON(w, http.StatusOK, out)
}

// saveItinerarium writes the path from {"title","description","entries","ending","board","base"}
// ("board" or "ending" left out keeps it as the file has it; an ending with no text removes it)
// and answers {"version"}. A path marked as a conflict is refused: its text
// holds both sides of a clash, which the plain editor settles.
func (s *server) saveItinerarium(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Title       string                   `json:"title"`
		Description string                   `json:"description"`
		Entries     []itinerarium.Shown      `json:"entries"`
		Ending      *itinerarium.ShownEnding `json:"ending"` // absent or null: the ending is kept as it is
		Board       *[]itinerarium.ShownCard `json:"board"`  // absent: the board is kept as it is
		Base        string                   `json:"base"`
	}
	if err := readJSON(w, r, &req); err != nil {
		s.failErr(w, err)
		return
	}
	id := r.PathValue("id")
	ver, err := itinerarium.Save(s.Vault, id, req.Title, req.Description, req.Entries, req.Ending, req.Board, req.Base)
	if err != nil {
		s.itinFail(w, err)
		return
	}
	s.reindex(id)
	writeJSON(w, http.StatusOK, map[string]string{"version": ver})
}

// Suggested paths (aiqueue.Suggestions): what the atrium proposes, until it is accepted or put off.

type suggestedStepDTO struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Path  string `json:"path"` // the note's main path from the vault root
	Note  string `json:"note"`
}

type suggestedDTO struct {
	Key   string             `json:"key"`
	Title string             `json:"title"`
	About string             `json:"about"`
	Steps []suggestedStepDTO `json:"steps"`
}

// suggestedSteps fills in each step's title and path; ok is false when a note is gone since.
func suggestedSteps(v *vault.Vault, sg aiqueue.Suggestion) (out []suggestedStepDTO, ok bool) {
	for _, st := range sg.Steps {
		g, err := v.Get(st.ID)
		if err != nil {
			return nil, false
		}
		p, found := itinerarium.MainPath(g)
		if !found {
			return nil, false
		}
		out = append(out, suggestedStepDTO{st.ID, strings.TrimSuffix(strings.TrimSuffix(path.Base(p), ".md"), ".ink"), p, st.Note})
	}
	return out, true
}

// suggestedItineraria answers {"suggested":[{"key","title","about","steps":[{"id","title","path","note"}]}]}; none
// where there is no AI queue.
func (s *server) suggestedItineraria(w http.ResponseWriter, r *http.Request) {
	out := []suggestedDTO{}
	if s.AI != nil {
		all, err := s.AI.Suggestions()
		if err != nil {
			s.failErr(w, err)
			return
		}
		for _, sg := range all {
			if steps, ok := suggestedSteps(s.Vault, sg); ok {
				out = append(out, suggestedDTO{sg.Key, sg.Title, sg.About, steps})
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"suggested": out})
}

// acceptSuggested makes the suggested path an ordinary path file in Itineraria/ (a free name) and answers {"id"}.
func (s *server) acceptSuggested(w http.ResponseWriter, r *http.Request) {
	q := s.queue(w)
	if q == nil {
		return
	}
	all, err := q.Suggestions()
	if err != nil {
		s.failErr(w, err)
		return
	}
	key := r.PathValue("key")
	i := slices.IndexFunc(all, func(sg aiqueue.Suggestion) bool { return sg.Key == key })
	if i < 0 {
		fail(w, http.StatusNotFound, "not_found", "That suggestion is no longer there.")
		return
	}
	steps, ok := suggestedSteps(s.Vault, all[i])
	if !ok {
		fail(w, http.StatusNotFound, "not_found", "A note of that suggestion is no longer there.")
		return
	}
	var made []itinerarium.Step
	for _, st := range steps {
		made = append(made, itinerarium.Step{Title: st.Title, Target: st.Path, ID: st.ID, Comment: st.Note})
	}
	g, err := itinerarium.Create(s.Vault, all[i].Title, all[i].About, made, true)
	if err != nil {
		s.itinFail(w, err)
		return
	}
	s.reindex(g.ID)
	if err := q.SetSuggestion(key, "accepted"); err != nil {
		s.Logf("web: marking suggestion %s accepted: %v", key, err) // the path is made; it may be offered once more
	}
	writeJSON(w, http.StatusOK, map[string]string{"id": g.ID})
}

// dismissSuggested is Not now.
func (s *server) dismissSuggested(w http.ResponseWriter, r *http.Request) {
	q := s.queue(w)
	if q == nil {
		return
	}
	switch err := q.SetSuggestion(r.PathValue("key"), "dismissed"); {
	case errors.Is(err, aiqueue.ErrNoSuggestion):
		fail(w, http.StatusNotFound, "not_found", "That suggestion is no longer there.")
	case err != nil:
		s.failErr(w, err)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}
