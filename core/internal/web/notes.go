package web

import (
	"bytes"
	"errors"
	"mime"
	"net/http"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"styli/core/internal/aiqueue"
	"styli/core/internal/store"
	"styli/core/internal/syncdev"
	"styli/core/internal/vault"
)

type hitDTO struct {
	ID       string    `json:"id"`
	Title    string    `json:"title"`
	Path     string    `json:"path"`
	Snippet  string    `json:"snippet"`
	Modified time.Time `json:"modified"`
	Conflict bool      `json:"conflict"` // a sync merge left both versions to settle
	Notebook bool      `json:"notebook"`
	Kind     string    `json:"kind"`           // "ink", "markdown" or "pdf": the library's chips pick by this
	Page     int       `json:"page,omitempty"` // a notebook's page the searched words are on, to open it there
}

// listNotes searches or browses: ?q= &folder= &tag= (repeatable) &from= &to= &limit= &offset=
func (s *server) listNotes(w http.ResponseWriter, r *http.Request) {
	qv := r.URL.Query()
	q := store.Query{Text: qv.Get("q"), Folder: qv.Get("folder"), Tags: qv["tag"]}
	var err error
	if q.From, err = parseTime(qv.Get("from"), false); err != nil {
		s.failErr(w, badRequest("from: %v", err))
		return
	}
	if q.To, err = parseTime(qv.Get("to"), true); err != nil {
		s.failErr(w, badRequest("to: %v", err))
		return
	}
	for name, dst := range map[string]*int{"limit": &q.Limit, "offset": &q.Offset} {
		if v := qv.Get(name); v != "" {
			if *dst, err = strconv.Atoi(v); err != nil {
				s.failErr(w, badRequest("%s must be a number", name))
				return
			}
		}
	}
	hits, err := s.Store.Find(q)
	if err != nil {
		s.failErr(w, err)
		return
	}
	out := make([]hitDTO, 0, len(hits))
	for _, h := range hits {
		g, _ := s.Vault.Get(h.ID) // the flag lives in the vault record, not the index
		page := 0
		if q.Text != "" && g.Dir != "" {
			if md, _, err := s.Vault.NotebookNote(h.ID); err == nil {
				page = aiqueue.PageAt(string(md), q.Text)
			}
		}
		out = append(out, hitDTO{h.ID, h.Title, h.Path, h.Snippet, h.Modified, g.Conflict, g.Dir != "", syncdev.Kind(g), page})
	}
	writeJSON(w, http.StatusOK, map[string]any{"notes": out})
}

// parseTime accepts 2026-03-05 or RFC 3339. A bare date as an upper bound
// means the end of that day.
func parseTime(s string, endOfDay bool) (time.Time, error) {
	if s == "" {
		return time.Time{}, nil
	}
	if t, err := time.Parse(time.DateOnly, s); err == nil {
		if endOfDay {
			t = t.Add(24*time.Hour - time.Second)
		}
		return t, nil
	}
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return time.Time{}, errors.New("use 2026-03-05 or 2026-03-05T10:00:00Z")
	}
	return t, nil
}

type fileDTO struct {
	Index int    `json:"index"`
	Name  string `json:"name"`
	Path  string `json:"path"`
}

type noteDTO struct {
	ID             string    `json:"id"`
	Title          string    `json:"title"`
	Modified       time.Time `json:"modified"`
	Tags           []string  `json:"tags"`
	HasNote        bool      `json:"has_note"`
	Path           string    `json:"path"` // "" until the group has a note
	Version        string    `json:"version"`
	Text           string    `json:"text"`
	Files          []fileDTO `json:"files"`
	HistoryEnabled bool      `json:"history_enabled"`
	Conflict       bool      `json:"conflict"` // a sync merge left markers or kept both files
	Notebook       bool      `json:"notebook"` // a handwritten note: shown as pictures, see notebook.go
}

// coverBytes is how much of a note's text GET /api/notes/{id}?cover=1 sends: plenty for the 14 lines a cover shows.
const coverBytes = 16 << 10

func (s *server) getNote(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	g, err := s.Vault.Get(id)
	if err != nil {
		s.failErr(w, err)
		return
	}
	if s.Sync != nil {
		// Only marks a cached note as opened now (the note is here), so it is cleared last.
		if err := s.Sync.Open(r.Context(), id); err != nil {
			s.Logf("sync: noting that a note was opened: %v", err)
		}
	}
	n := noteDTO{ID: id, Files: make([]fileDTO, 0, len(g.Files)), Tags: []string{}, Conflict: g.Conflict, Notebook: g.Dir != ""}
	if info, err := s.Store.Note(id); err == nil { // the index may not know it yet; that is fine
		n.Title, n.Modified, n.Tags = info.Title, info.Modified, info.Tags
	}
	for i, f := range g.Files {
		n.Files = append(n.Files, fileDTO{i, path.Base(f.Path), f.Path})
	}
	if g.Note != nil {
		text, ver, err := s.Vault.ReadNote(id)
		if err != nil {
			s.failErr(w, err)
			return
		}
		if r.URL.Query().Get("cover") == "1" && len(text) > coverBytes { // a cover shows the first lines only
			text = text[:coverBytes]
			if i := bytes.LastIndexByte(text, '\n'); i > 0 {
				text = text[:i]
			}
			ver = "" // not the whole text, so not a version to save over
		}
		n.HasNote, n.Path, n.Version, n.Text = true, g.Note.Path, ver, string(text)
	}
	if n.HistoryEnabled, err = s.Vault.HistoryEnabled(id); err != nil {
		s.failErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, n)
}

// reindex brings one note's index entry up to date after a change. If it
// fails the change stands; the next startup reindex repairs the index.
func (s *server) reindex(id string) {
	if err := s.Store.Refresh(s.Vault, id); err != nil {
		s.Logf("web: index %s: %v", id, err)
	}
}

func (s *server) createNote(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path string `json:"path"`
		Text string `json:"text"`
	}
	if err := readJSON(w, r, &req); err != nil {
		s.failErr(w, err)
		return
	}
	g, err := s.Vault.CreateNote(req.Path, []byte(req.Text))
	if err != nil {
		s.failErr(w, err)
		return
	}
	s.reindex(g.ID)
	writeJSON(w, http.StatusCreated, map[string]string{"id": g.ID, "path": g.Note.Path, "version": g.Note.Version})
}

func (s *server) saveNote(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Text string `json:"text"`
		Base string `json:"base"`
		// KeepOld keeps the text being replaced as its own history version,
		// for the moment someone overwrites a version saved elsewhere.
		KeepOld bool `json:"keep_old"`
		// Settle is settling a clash a sync merge left: the text with the
		// markers is kept as a version even when history is off for the note,
		// so the side not chosen is never lost (as the merge itself does).
		Settle bool `json:"settle"`
	}
	if err := readJSON(w, r, &req); err != nil {
		s.failErr(w, err)
		return
	}
	id := r.PathValue("id")
	write := s.Vault.WriteNote
	switch {
	case req.Settle:
		write = func(id string, b []byte, base string) (string, error) {
			return s.Vault.WriteNoteMerged(id, b, base, false)
		}
	case req.KeepOld:
		write = s.Vault.WriteNoteKeepingOld
	}
	ver, err := write(id, []byte(req.Text), req.Base)
	if err != nil {
		s.failErr(w, err)
		return
	}
	s.reindex(id)
	writeJSON(w, http.StatusOK, map[string]string{"version": ver})
}

func (s *server) moveNote(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Folder string `json:"folder"`
	}
	if err := readJSON(w, r, &req); err != nil {
		s.failErr(w, err)
		return
	}
	id := r.PathValue("id")
	if err := s.Vault.Move(id, req.Folder); err != nil {
		s.failErr(w, err)
		return
	}
	s.reindex(id)
	g, _ := s.Vault.Get(id)
	p := ""
	if g.Note != nil {
		p = g.Note.Path
	}
	writeJSON(w, http.StatusOK, map[string]string{"path": p})
}

// renameNote gives a typed note's file a new name in its folder (Audire's Rename): {"name": "Team standup"}.
func (s *server) renameNote(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name string `json:"name"`
	}
	if err := readJSON(w, r, &req); err != nil {
		s.failErr(w, err)
		return
	}
	id := r.PathValue("id")
	p, err := s.Vault.RenameNote(id, req.Name)
	if err != nil {
		s.failErr(w, err)
		return
	}
	s.reindex(id)
	writeJSON(w, http.StatusOK, map[string]string{"path": p})
}

func (s *server) trashNote(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := s.Vault.Trash(id); err != nil {
		s.failErr(w, err)
		return
	}
	if err := s.Store.Remove(id); err != nil {
		s.Logf("web: index remove %s: %v", id, err)
	}
	w.WriteHeader(http.StatusNoContent)
}

// clearNote is "Delete from this device only": the note goes to this
// device's trash and stays on the atrium. Only a device can do it, and only
// once its atrium confirms it holds this exact version (syncdev.Clear).
func (s *server) clearNote(w http.ResponseWriter, r *http.Request) {
	if s.Sync == nil {
		fail(w, http.StatusNotFound, "not_device", "This is the atrium: it holds the full copy, so a note here can only be deleted everywhere.")
		return
	}
	err := s.Sync.Clear(r.Context(), r.PathValue("id"))
	switch {
	case err == nil:
		w.WriteHeader(http.StatusNoContent)
	case errors.Is(err, syncdev.ErrUnsynced):
		fail(w, http.StatusConflict, "unsynced", "This note has changes the atrium doesn't have yet. Nothing was removed; try again once it has synced.")
	case errors.Is(err, syncdev.ErrAtriumDiffers):
		fail(w, http.StatusConflict, "atrium_differs", "The atrium has a different version of this note. Nothing was removed; it syncs here first, then try again.")
	case errors.Is(err, syncdev.ErrNewerDevice):
		fail(w, http.StatusConflict, "newer_device", "This device is newer than the atrium. Update the atrium first; nothing was removed.")
	case errors.Is(err, syncdev.ErrUnreachable):
		s.Logf("web: clear %s: %v", r.PathValue("id"), err)
		fail(w, http.StatusServiceUnavailable, "atrium_unreachable", "Can't reach the atrium to confirm it has this version. Nothing was removed.")
	default:
		s.failErr(w, err)
	}
}

// inlineTypes may be shown in the browser. Everything else is a download:
// SVG and HTML in particular can run scripts, so they never open inline.
var inlineTypes = map[string]string{
	".pdf": "application/pdf", ".png": "image/png", ".jpg": "image/jpeg",
	".jpeg": "image/jpeg", ".gif": "image/gif", ".webp": "image/webp",
	".opus": "audio/ogg", ".vtt": "text/vtt; charset=utf-8",
}

// getFile streams one of the group's attached files, with range support so a
// big PDF can open at a given page. The file is chosen by its position in the
// group's record, never by a path from the request.
func (s *server) getFile(w http.ResponseWriter, r *http.Request) {
	n, err := strconv.Atoi(r.PathValue("n"))
	if err != nil {
		s.failErr(w, vault.ErrNotFound)
		return
	}
	f, p, err := s.Vault.OpenFile(r.PathValue("id"), n)
	if err != nil {
		s.failErr(w, err)
		return
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		s.failErr(w, err)
		return
	}
	name := path.Base(p)
	h := w.Header()
	if ct, ok := inlineTypes[strings.ToLower(path.Ext(name))]; ok {
		h.Set("Content-Type", ct)
		h.Set("Content-Disposition", mime.FormatMediaType("inline", map[string]string{"filename": name}))
	} else {
		h.Set("Content-Type", "application/octet-stream")
		h.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	}
	// Whatever is inside the file, it may not run scripts or touch the page.
	h.Set("Content-Security-Policy", "sandbox; default-src 'none'")
	h.Set("Cache-Control", "private, no-cache")
	http.ServeContent(w, r, name, fi.ModTime(), f)
}

type versionDTO struct {
	ID   string    `json:"id"`
	Time time.Time `json:"time"`
}

func (s *server) listVersions(w http.ResponseWriter, r *http.Request) {
	vs, err := s.Vault.History(r.PathValue("id"))
	if err != nil {
		s.failErr(w, err)
		return
	}
	out := make([]versionDTO, 0, len(vs))
	for _, v := range vs {
		out = append(out, versionDTO{v.ID, v.Time})
	}
	writeJSON(w, http.StatusOK, map[string]any{"versions": out})
}

func (s *server) getVersion(w http.ResponseWriter, r *http.Request) {
	b, err := s.Vault.ReadVersion(r.PathValue("id"), r.PathValue("vid"))
	if err != nil {
		s.failErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"text": string(b)})
}

func (s *server) restoreVersion(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Base string `json:"base"`
	}
	if err := readJSON(w, r, &req); err != nil {
		s.failErr(w, err)
		return
	}
	id := r.PathValue("id")
	ver, err := s.Vault.RestoreVersion(id, r.PathValue("vid"), req.Base)
	if err != nil {
		s.failErr(w, err)
		return
	}
	s.reindex(id)
	writeJSON(w, http.StatusOK, map[string]string{"version": ver})
}

func (s *server) setHistoryEnabled(w http.ResponseWriter, r *http.Request) {
	var req struct {
		On *bool `json:"on"` // null or absent: follow the atrium's default
	}
	if err := readJSON(w, r, &req); err != nil {
		s.failErr(w, err)
		return
	}
	id := r.PathValue("id")
	if err := s.Vault.SetHistory(id, req.On); err != nil {
		s.failErr(w, err)
		return
	}
	on, err := s.Vault.HistoryEnabled(id)
	if err != nil {
		s.failErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"history_enabled": on})
}

type conflictDTO struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Path  string `json:"path"`
	Text  string `json:"text"` // with the merge's conflict markers; "" if only attached files clashed
	// Version is the text's, of a notebook: it is saved with PUT /api/notes/{id}/markdown.
	Version string `json:"version,omitempty"`
	// A notebook has text only if its Markdown has markers. Its pages that were changed on two devices at once, to choose between from pictures (see notebook.go).
	Notebook bool       `json:"notebook"`
	Clashes  []clashDTO `json:"clashes,omitempty"`
}

// listConflicts returns every flagged note with its text, for the Conflicts screen.
func (s *server) listConflicts(w http.ResponseWriter, r *http.Request) {
	groups, err := s.Vault.List()
	if err != nil {
		s.failErr(w, err)
		return
	}
	if r.URL.Query().Get("count") == "1" { // the tab's number, checked every minute: no texts
		n := 0
		for _, g := range groups {
			if g.Conflict {
				n++
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{"count": n})
		return
	}
	out := []conflictDTO{}
	for _, g := range groups {
		if !g.Conflict {
			continue
		}
		c := conflictDTO{ID: g.ID}
		if info, err := s.Store.Note(g.ID); err == nil {
			c.Title = info.Title
		}
		if g.Dir != "" {
			c.Notebook, c.Path, c.Clashes = true, g.Dir, clashesOf(g)
			if text, ver, err := s.Vault.NotebookNote(g.ID); err == nil && vault.Marked(text) {
				c.Text, c.Version = string(text), ver
			}
			out = append(out, c)
			continue
		}
		if g.Note != nil {
			c.Path = g.Note.Path
			text, _, err := s.Vault.ReadNote(g.ID)
			if err != nil {
				s.failErr(w, err)
				return
			}
			c.Text = string(text)
		}
		out = append(out, c)
	}
	writeJSON(w, http.StatusOK, map[string]any{"conflicts": out})
}

// clearConflict is "mark resolved": the person has sorted out the markers.
func (s *server) clearConflict(w http.ResponseWriter, r *http.Request) {
	if err := s.Vault.SetConflict(r.PathValue("id"), false); err != nil {
		s.failErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"conflict": false})
}

// listFolders is every folder a note can be put in: the ones with notes in them, and the empty ones, which are on
// disk but not in the index until a note is in them.
func (s *server) listFolders(w http.ResponseWriter, r *http.Request) {
	fs, err := s.Store.Folders()
	if err != nil {
		s.failErr(w, err)
		return
	}
	disk, err := s.Vault.Folders()
	if err != nil {
		s.failErr(w, err)
		return
	}
	set := make(map[string]bool, len(fs)+len(disk))
	for _, f := range append(fs, disk...) {
		set[f] = true
	}
	out := make([]string, 0, len(set))
	for f := range set {
		out = append(out, f)
	}
	slices.Sort(out)
	writeJSON(w, http.StatusOK, map[string]any{"folders": out})
}

// createFolder makes an empty folder: {"path": "Maths/2026"}. It is this device's until a note is moved into it.
func (s *server) createFolder(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path string `json:"path"`
	}
	if err := readJSON(w, r, &req); err != nil {
		s.failErr(w, err)
		return
	}
	p, err := s.Vault.CreateFolder(req.Path)
	if err != nil {
		s.failErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"path": p})
}

func (s *server) listTags(w http.ResponseWriter, r *http.Request) {
	type tagDTO struct {
		Tag   string `json:"tag"`
		Count int    `json:"count"`
	}
	ts, err := s.Store.Tags()
	if err != nil {
		s.failErr(w, err)
		return
	}
	out := make([]tagDTO, 0, len(ts))
	for _, t := range ts {
		out = append(out, tagDTO{t.Tag, t.Count})
	}
	writeJSON(w, http.StatusOK, map[string]any{"tags": out})
}
