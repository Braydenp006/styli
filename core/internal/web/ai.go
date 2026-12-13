package web

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"styli/core/internal/aiqueue"
	"styli/core/internal/syncdev"
	"styli/core/internal/vault"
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
		writeJSON(w, http.StatusOK, withProfiles(p))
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
	writeJSON(w, http.StatusOK, withProfiles(p))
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

// setLock: PUT /api/notes/{id}/ai-lock {"locked":bool}, tell the AI to leave a notebook alone, or let it back. Answers
// with the notebook's progress, which says whether it is locked.
func (s *server) setLock(w http.ResponseWriter, r *http.Request) {
	q := s.queue(w)
	if q == nil {
		return
	}
	var req struct {
		Locked bool `json:"locked"`
	}
	if err := readJSON(w, r, &req); err != nil {
		s.failErr(w, err)
		return
	}
	g, err := s.notebook(r.PathValue("id"))
	if err == nil {
		err = q.SetLocked(g.ID, req.Locked)
	}
	var p aiqueue.Progress
	if err == nil {
		p, err = q.NoteProgress(g.ID)
	}
	if err != nil {
		s.failErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, withProfiles(p))
}

// setProfile: PUT /api/notes/{id}/ai-profile {"profile":"slides"}, how the reader is told to read a notebook ("" is the
// default from Settings). Answers with the notebook's progress.
func (s *server) setProfile(w http.ResponseWriter, r *http.Request) {
	q := s.queue(w)
	if q == nil {
		return
	}
	var req struct {
		Profile string `json:"profile"`
	}
	if err := readJSON(w, r, &req); err != nil {
		s.failErr(w, err)
		return
	}
	g, err := s.notebook(r.PathValue("id"))
	if err == nil {
		if req.Profile != "" && !slices.Contains(aiqueue.Profiles, req.Profile) {
			fail(w, http.StatusBadRequest, "bad_request", "That kind of notebook is not known.")
			return
		}
		err = q.SetProfile(g.ID, req.Profile)
	}
	var p aiqueue.Progress
	if err == nil {
		p, err = q.NoteProgress(g.ID)
	}
	if err != nil {
		s.failErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, withProfiles(p))
}

// setPin: PUT /api/notes/{id}/ai-pin {"pinned":bool}, pin a notebook where it is, or hand it back to the AI's filing.
func (s *server) setPin(w http.ResponseWriter, r *http.Request) {
	q := s.queue(w)
	if q == nil {
		return
	}
	var req struct {
		Pinned bool `json:"pinned"`
	}
	if err := readJSON(w, r, &req); err != nil {
		s.failErr(w, err)
		return
	}
	g, err := s.notebook(r.PathValue("id"))
	if err == nil {
		err = q.SetPinned(g.ID, req.Pinned)
	}
	var p aiqueue.Progress
	if err == nil {
		p, err = q.NoteProgress(g.ID)
	}
	if err != nil {
		s.failErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, withProfiles(p))
}

// getMoves: GET /api/ai/moves, what the AI moved, newest first, with each note's title for the list.
func (s *server) getMoves(w http.ResponseWriter, r *http.Request) {
	q := s.queue(w)
	if q == nil {
		return
	}
	ms, err := q.Moves(100)
	if err != nil {
		s.failErr(w, err)
		return
	}
	type row struct {
		aiqueue.Move
		Title string `json:"title"`
	}
	out := []row{}
	for _, m := range ms {
		t := ""
		if g, err := s.Vault.Get(m.NoteID); err == nil {
			t = strings.TrimSuffix(path.Base(g.Dir), ".ink")
			if g.Dir == "" && g.Note != nil {
				t = strings.TrimSuffix(path.Base(g.Note.Path), ".md")
			}
		}
		out = append(out, row{m, t})
	}
	writeJSON(w, http.StatusOK, map[string]any{"moves": out})
}

// undoMove: POST /api/ai/moves/{id}/undo, put a note back where it was and pin it there.
func (s *server) undoMove(w http.ResponseWriter, r *http.Request) {
	q := s.queue(w)
	if q == nil {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		fail(w, http.StatusBadRequest, "bad_request", "That is not a move.")
		return
	}
	err = q.Undo(id)
	if errors.Is(err, aiqueue.ErrKept) {
		fail(w, http.StatusConflict, "kept", "That note is not where the AI put it any more, or this was already undone.")
		return
	}
	if err != nil {
		s.failErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// withProfiles is a notebook's progress plus the kinds it can be read as, for the select in the notebook.
func withProfiles(p aiqueue.Progress) any {
	return struct {
		aiqueue.Progress
		Profiles []string `json:"profiles"`
	}{p, aiqueue.Profiles}
}

// related: GET /api/notes/{id}/related, the notes the AI found to be about the same thing (and confirmed), best first,
// and how many pairs still wait to be looked at. Any note, not only a notebook.
func (s *server) related(w http.ResponseWriter, r *http.Request) {
	q := s.queue(w)
	if q == nil {
		return
	}
	g, err := s.Vault.Get(r.PathValue("id"))
	if err != nil {
		s.failErr(w, err)
		return
	}
	rel, err := q.Related(g.ID)
	if err != nil {
		s.failErr(w, err)
		return
	}
	waiting, err := q.LinkProgress()
	if err != nil {
		s.failErr(w, err)
		return
	}
	type row struct {
		aiqueue.Related
		Title  string `json:"title"`
		Folder string `json:"folder"`
	}
	out := []row{}
	for _, x := range rel {
		o, err := s.Vault.Get(x.ID)
		if err != nil {
			continue
		}
		t, folder := strings.TrimSuffix(path.Base(o.Dir), ".ink"), path.Dir(o.Dir)
		if o.Dir == "" && o.Note != nil {
			t, folder = strings.TrimSuffix(path.Base(o.Note.Path), ".md"), path.Dir(o.Note.Path)
		}
		out = append(out, row{x, t, folder})
	}
	writeJSON(w, http.StatusOK, map[string]any{"related": out, "waiting": waiting})
}

// dismissRelated: POST /api/notes/{id}/related/{other}/dismiss, never suggest this pair again.
func (s *server) dismissRelated(w http.ResponseWriter, r *http.Request) {
	q := s.queue(w)
	if q == nil {
		return
	}
	a, err := s.Vault.Get(r.PathValue("id"))
	if err == nil {
		var b vault.Group
		if b, err = s.Vault.Get(r.PathValue("other")); err == nil {
			err = q.Dismiss(a.ID, b.ID)
		}
	}
	if err != nil {
		s.failErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// nexus: GET /api/nexus, every note as a node and every link the AI confirmed between two notes as an edge, for the
// Nexus map. Titles and folders only; no note text. A note the map has settled before carries its saved x and y.
func (s *server) nexus(w http.ResponseWriter, r *http.Request) {
	if s.AI == nil && s.Sync != nil {
		s.deviceNexus(w, r)
		return
	}
	q := s.queue(w)
	if q == nil {
		return
	}
	edges, err := q.Edges()
	if err != nil {
		s.failErr(w, err)
		return
	}
	groups, err := s.Vault.List()
	if err != nil {
		s.failErr(w, err)
		return
	}
	saved, err := q.Layout()
	if err != nil {
		s.failErr(w, err)
		return
	}
	type node struct {
		ID     string   `json:"id"`
		Title  string   `json:"title"`
		Folder string   `json:"folder"`
		Kind   string   `json:"kind"` // "note" or "notebook"
		X      *float64 `json:"x,omitempty"`
		Y      *float64 `json:"y,omitempty"`
		Tone   *float64 `json:"tone,omitempty"` // where along the palette its topic's colour sat`
	}
	nodes := []node{}
	for _, g := range groups {
		var n node
		switch {
		case g.Dir != "":
			n = node{ID: g.ID, Title: strings.TrimSuffix(path.Base(g.Dir), ".ink"), Folder: path.Dir(g.Dir), Kind: "notebook"}
		case g.Note != nil:
			n = node{ID: g.ID, Title: strings.TrimSuffix(path.Base(g.Note.Path), ".md"), Folder: path.Dir(g.Note.Path), Kind: "note"}
		default:
			continue
		}
		if p, ok := saved[g.ID]; ok {
			n.X, n.Y = &p[0], &p[1]
			if p[2] >= 0 {
				n.Tone = &p[2]
			}
		}
		nodes = append(nodes, n)
	}
	if edges == nil {
		edges = []aiqueue.Edge{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"nodes": nodes, "edges": edges})
}

// nexusLayout: PUT /api/nexus/layout with {"positions": {"<note id>": [x, y, tone], ...}} saves where the map settled
// each note and where along the palette its topic's colour sat (0..1, or -1 for none; may be left out), replacing what
// was saved. Ids that are not notes are dropped; x and y must be within a million of the centre.
func (s *server) nexusLayout(w http.ResponseWriter, r *http.Request) {
	q := s.queue(w)
	if q == nil {
		return
	}
	var req struct {
		Positions map[string][]float64 `json:"positions"`
	}
	if err := readJSON(w, r, &req); err != nil {
		s.failErr(w, err)
		return
	}
	groups, err := s.Vault.List()
	if err != nil {
		s.failErr(w, err)
		return
	}
	known := make(map[string]bool, len(groups))
	for _, g := range groups {
		known[g.ID] = true
	}
	pos := make(map[string][3]float64, len(req.Positions))
	for id, p := range req.Positions {
		if !known[id] {
			continue
		}
		if len(p) == 2 {
			p = append(p, -1)
		}
		if len(p) != 3 || math.Abs(p[0]) > 1e6 || math.Abs(p[1]) > 1e6 || (p[2] != -1 && (p[2] < 0 || p[2] > 1)) {
			fail(w, http.StatusBadRequest, "invalid", "A position is out of range.")
			return
		}
		pos[id] = [3]float64{p[0], p[1], p[2]}
	}
	if err := q.SaveLayout(pos); err != nil {
		s.failErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// linkNow: POST /api/ai/link-now, have every note embedded and every pair looked at now. It waits for what is still being
// read. Answers like GET /api/ai (linking and link_waiting say how far it is).
func (s *server) linkNow(w http.ResponseWriter, r *http.Request) {
	q := s.queue(w)
	if q == nil {
		return
	}
	if err := q.LinkNow(); err != nil {
		fail(w, http.StatusConflict, "no_linker", err.Error())
		return
	}
	s.getAI(w, r)
}

// nexusTopics: POST /api/nexus/topics with {"topics": [[note ids], ...]} gives {"names": [...]}, the AI's name of each
// topic in the same order, "" for one not named yet (it is named in the background; ask again later), and "icons":
// each topic's icon as SVG path data on the 24 grid (aiqueue.TopicIconPath), drawn as a line.
func (s *server) nexusTopics(w http.ResponseWriter, r *http.Request) {
	device := s.AI == nil && s.Sync != nil
	var q *aiqueue.Queue
	if !device {
		if q = s.queue(w); q == nil {
			return
		}
	}
	var req struct {
		Topics [][]string `json:"topics"`
	}
	if err := readJSON(w, r, &req); err != nil {
		s.failErr(w, err)
		return
	}
	if len(req.Topics) > 500 {
		req.Topics = req.Topics[:500] // shortcut: a map with more topics names only the first 500
	}
	if device { // the names the atrium gave, from the map kept here (deviceNexus has just fetched or read it)
		names, icons := s.Sync.NexusTopicNames(req.Topics)
		writeJSON(w, http.StatusOK, map[string][]string{"names": names, "icons": icons})
		return
	}
	names, icons, err := q.TopicNames(req.Topics)
	if err != nil {
		s.failErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string][]string{"names": names, "icons": icons})
}

// deviceNexus is GET /api/nexus on a paired desktop device, which has no AI of its own: the atrium's map
// (syncdev.Engine.NexusHere, the one kept here while the atrium can't be reached) in the shape the page reads, edges
// naming their notes by ID and each note carrying its topic's tone. "away" says the atrium couldn't be reached; "saved",
// set only on a kept map, is when the atrium sent it, and "synced", on an empty away map, when this device last synced
// (both RFC 3339). The page works out topics and places notes itself, from the spots given, as on the atrium.
func (s *server) deviceNexus(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	b, err := s.Sync.NexusHere(ctx)
	switch {
	case errors.Is(err, syncdev.ErrNoReader):
		fail(w, http.StatusConflict, "no_reader", "Your atrium doesn't find related notes, so there is no Nexus yet.")
		return
	case errors.Is(err, syncdev.ErrOldAtrium):
		fail(w, http.StatusConflict, "old_atrium", "Update Styli on the atrium to see the Nexus here.")
		return
	case errors.Is(err, syncdev.ErrUnreachable):
		fail(w, http.StatusServiceUnavailable, "atrium_unreachable", "Can't reach the atrium right now. Try again in a moment.")
		return
	case err != nil:
		s.failErr(w, err)
		return
	}
	var m struct {
		Nodes []struct {
			ID     string  `json:"id"`
			Title  string  `json:"title"`
			Folder string  `json:"folder"`
			Kind   string  `json:"kind"`
			X      float64 `json:"x"`
			Y      float64 `json:"y"`
			Topic  int     `json:"topic"`
		} `json:"nodes"`
		Edges []struct {
			A      int     `json:"a"`
			B      int     `json:"b"`
			Score  float64 `json:"score"`
			Reason string  `json:"reason"`
		} `json:"edges"`
		Topics []struct {
			Tone float64 `json:"tone"`
		} `json:"topics"`
		Saved  string `json:"saved"`
		Away   bool   `json:"away"`
		Synced string `json:"synced"`
	}
	if err := json.Unmarshal(b, &m); err != nil {
		fail(w, http.StatusBadGateway, "atrium", "The atrium's Nexus map couldn't be read.")
		return
	}
	type node struct {
		ID     string   `json:"id"`
		Title  string   `json:"title"`
		Folder string   `json:"folder"`
		Kind   string   `json:"kind"`
		X      float64  `json:"x"`
		Y      float64  `json:"y"`
		Tone   *float64 `json:"tone,omitempty"`
	}
	type edge struct {
		A      string  `json:"a"`
		B      string  `json:"b"`
		Reason string  `json:"reason"`
		Score  float64 `json:"score"`
	}
	nodes := make([]node, 0, len(m.Nodes))
	for _, n := range m.Nodes {
		nd := node{ID: n.ID, Title: n.Title, Folder: n.Folder, Kind: n.Kind, X: n.X, Y: n.Y}
		if n.Topic >= 0 && n.Topic < len(m.Topics) {
			tone := m.Topics[n.Topic].Tone
			nd.Tone = &tone
		}
		nodes = append(nodes, nd)
	}
	edges := make([]edge, 0, len(m.Edges))
	for _, e := range m.Edges {
		if e.A < 0 || e.A >= len(m.Nodes) || e.B < 0 || e.B >= len(m.Nodes) {
			continue
		}
		edges = append(edges, edge{A: m.Nodes[e.A].ID, B: m.Nodes[e.B].ID, Reason: e.Reason, Score: e.Score})
	}
	out := map[string]any{"nodes": nodes, "edges": edges}
	if m.Saved != "" {
		out["saved"] = m.Saved
	}
	if m.Away {
		out["away"] = true
	}
	if m.Synced != "" {
		out["synced"] = m.Synced
	}
	writeJSON(w, http.StatusOK, out)
}
