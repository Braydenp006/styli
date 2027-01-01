// Package syncsrv is the atrium's sync API: the change feed devices pull
// from, content downloads, uploads and commits. See "Sync protocol" in
// docs/DESIGN.md. It is served on its own port behind mutual TLS (see
// server.go), and only through Server, so it can never be reached without
// proving which paired device is calling.
package syncsrv

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"strconv"
	"time"

	"styli/core/internal/activity"
	"styli/core/internal/devices"
	"styli/core/internal/handover"
	"styli/core/internal/pairing"
	"styli/core/internal/push"
	"styli/core/internal/recovery"
	"styli/core/internal/settings"
	"styli/core/internal/store"
	"styli/core/internal/vault"
)

// Protocol is the sync protocol version, bumped on any incompatible change.
// 2 added notebooks. A device says which it speaks in ProtocolHeader (none: 1,
// from before there was one), and one that speaks 1 is not shown notebooks.
const Protocol = 2

const ProtocolHeader = "Styli-Protocol"

// ProtocolOf is the protocol a vault's sync speaks. While notebooks are off it
// is the one without them, on an atrium and on a device.
func ProtocolOf(v *vault.Vault) int {
	if !v.Notebooks() {
		return 1
	}
	return Protocol
}

var (
	MaxBody     int64 = 8 << 20 // a commit's JSON
	MaxBlob     int64 = 2 << 30 // one uploaded file
	MaxWait           = 30 * time.Second
	DefaultPage       = 500
	MaxPage           = 1000
)

// Deps is what the handlers need.
type Deps struct {
	Vault   *vault.Vault
	Store   *store.Store // optional; kept in step with commits
	Logf    func(string, ...any)
	Version string // the app's version
	// Observe, if set, is told a line of plain text when a device connects
	// after being quiet for a while (kind "device"). It only watches.
	Observe func(kind, text string)
	// Pairing, if set, serves the pairing endpoints (atrium only).
	Pairing *pairing.Atrium
	// Converter, if set, is the atrium's AI queue (see convert.go).
	Converter Converter
	// Relater, if set, is the atrium's AI queue too (see related.go).
	Relater Relater
	// AIFlags, if set, is the atrium's AI queue too (see aiflags.go).
	AIFlags AIFlags
	// Nexus, if set, is the atrium's AI queue too (see nexus.go).
	Nexus Nexus
	// Suggester, if set, is the atrium's AI queue too (see suggested.go).
	Suggester Suggester
	// PathOverviews, if set, is the atrium's AI queue too (see pathoverview.go).
	PathOverviews PathOverviewer
	// Meaning, if set, is the atrium's AI queue too (see meaning.go).
	Meaning MeaningSearcher
	// Audire, if set, is the atrium's AI queue too (see audire.go).
	Audire AudireFiller
	// Recovery, if set, is the atrium's recovery after a lost atrium: it
	// serves the statement that confirmed it and takes devices' reports (see
	// recover.go).
	Recovery *recovery.State
	// Handover, if set, is the atrium's record of a move to another machine:
	// while it moves, devices may read but not change anything, and its hello
	// tells them where it went (see handover.go).
	Handover *handover.State
	// HandoverSource, if set, serves the copy to the new machine.
	HandoverSource *handover.Source
	// Devices is the paired-device list, sent to devices with every hello so
	// they can check a recovered atrium's statement. NewServer sets it.
	Devices *devices.List
	// Presets, if set, gives the atrium's PDF presets and the ID of the default one (see suggested.go).
	Presets func() ([]settings.PDFPreset, string)
	// WindowLock, if set, is the atrium's desktop window lock (see window.go).
	WindowLock WindowLock
	// Settings, if set, are the atrium's settings, which paired devices may read and change (see atriumsettings.go).
	Settings *settings.Store
	// Password, if set, is the atrium's password, which devices give first when the atrium asks for it.
	Password Password
	// Activity, if set, is the atrium's activity feed, which devices read to show notifications (see activity.go).
	Activity *activity.Log
	// Push, if set, stores paired devices' push tokens for opt-in cloud wake-ups (see push.go).
	Push *push.Store
	// Protocol is the protocol number the atrium reports; 0 means ProtocolOf.
	// Only tests set it, to stand in for an atrium that is newer or older.
	Protocol int
}

type server struct {
	Deps
	staged    *staged
	confirmed confirms // devices that gave the atrium's password lately (atriumsettings.go)
}

func (s *server) protocol() int {
	if s.Deps.Protocol != 0 {
		return s.Deps.Protocol
	}
	return ProtocolOf(s.Vault)
}

// notebooks says whether the calling device may be shown notebooks.
func (s *server) notebooks(r *http.Request) bool {
	n, _ := strconv.Atoi(r.Header.Get(ProtocolHeader)) // none or nonsense: an old device
	return n >= 2 && s.protocol() >= 2
}

// known wraps a handler for one group: a notebook is refused to a device that
// does not know notebooks, so it can never change, delete or take one apart.
func (s *server) known(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.notebooks(r) {
			id := r.PathValue("id")
			g, err := s.Vault.Get(id)
			if errors.Is(err, vault.ErrNotFound) {
				var t vault.TrashedGroup
				t, err = s.Vault.Trashed(id)
				g = t.Group
			}
			if err != nil && !errors.Is(err, vault.ErrNotFound) {
				s.failErr(w, err)
				return
			}
			if g.Dir != "" {
				fail(w, http.StatusConflict, "update", "this is a notebook; update Styli on this device, or turn notebooks on")
				return
			}
		}
		h(w, r)
	}
}

// newHandler returns the sync API's handlers, with no checks of who is
// calling: Server puts them behind mutual TLS.
func newHandler(d Deps) http.Handler {
	s := &server{Deps: d, staged: &staged{}}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /sync/v1/hello", s.hello)
	mux.HandleFunc("GET /sync/v1/changes", s.changes)
	mux.HandleFunc("POST /sync/v1/rollback", s.rollback)
	mux.HandleFunc("GET /sync/v1/groups/{id}", s.known(s.getGroup))
	mux.HandleFunc("GET /sync/v1/groups/{id}/note", s.known(s.getNote))
	mux.HandleFunc("GET /sync/v1/groups/{id}/files/{n}", s.known(s.getFile))
	mux.HandleFunc("PUT /sync/v1/blobs/{hash}", s.putBlob)
	mux.HandleFunc("HEAD /sync/v1/blobs/{hash}", s.headBlob)
	mux.HandleFunc("PUT /sync/v1/groups/{id}", s.known(s.commit))
	mux.HandleFunc("DELETE /sync/v1/groups/{id}", s.known(s.deleteGroup))
	mux.HandleFunc("POST /sync/v1/groups/{id}/recovery", s.known(s.recovery))
	s.convertRoutes(mux)
	s.relatedRoutes(mux)
	s.aiFlagRoutes(mux)
	s.historyRoutes(mux)
	s.nexusRoutes(mux)
	s.suggestedRoutes(mux)
	s.pathOverviewRoutes(mux)
	s.audireRoutes(mux)
	s.searchRoutes(mux)
	s.meaningRoutes(mux)
	s.recoverRoutes(mux)
	s.windowRoutes(mux)
	s.settingsRoutes(mux)
	s.activityRoutes(mux)
	s.pushRoutes(mux)
	s.handoverRoutes(mux)
	if d.Pairing != nil {
		s.pairRoutes(mux)
		s.adminPairRoutes(mux)
	}
	h := s.frozen(mux)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Every answer says which epoch its numbers belong to.
		w.Header().Set("Styli-Epoch", s.Vault.Epoch())
		w.Header().Set("Cache-Control", "no-store")
		h.ServeHTTP(w, r)
	})
}

// Group is a group as it travels over the wire.
type Group struct {
	ID       string       `json:"id"`
	Rev      uint64       `json:"rev"`
	Note     *vault.File  `json:"note,omitempty"`
	Files    []vault.File `json:"files"`
	Dir      string       `json:"dir,omitempty"`  // a notebook's folder
	Gone     []vault.File `json:"gone,omitempty"` // its deleted pages
	History  *bool        `json:"history,omitempty"`
	Conflict bool         `json:"conflict,omitempty"`
	// Deleted marks a deletion: the group as it was when trashed, and Rev is
	// the delete's number.
	Deleted bool `json:"deleted,omitempty"`
}

func wire(g vault.Group) Group {
	if g.Files == nil {
		g.Files = []vault.File{}
	}
	return Group{g.ID, g.Rev, g.Note, g.Files, g.Dir, g.Gone, g.History, g.Conflict, g.Deleted}
}

func deletion(t vault.TrashedGroup) Group {
	g := t.Group
	g.Rev, g.Deleted = t.DeletedRev, true
	return wire(g)
}

func (s *server) hello(w http.ResponseWriter, r *http.Request) {
	choices, err := s.Vault.Choices()
	if err != nil {
		s.failErr(w, err)
		return
	}
	out := map[string]any{
		"choices":  choices, // what to do about rollbacks
		"protocol": s.protocol(), "version": s.Version, "epoch": s.Vault.Epoch(), "seq": s.Vault.Seq(),
		"forgotten": s.Vault.Forgotten(), // a device whose cursor is below this does a full check
		"ranges":    s.Vault.Ranges(),    // a device that has seen a number in none of them knows of a rollback
	}
	if s.Devices != nil {
		// Every device keeps this, so it can tell which device may confirm a
		// new atrium if this one is lost (see recovery).
		out["devices"] = recovery.FromDevices(s.Devices.List())
	}
	if s.Handover != nil {
		if i := s.Handover.Info(); i.Phase != "" {
			out["handover"] = i
			if i.Statement != nil {
				// This device now knows where the atrium went.
				if id := DeviceID(r.Context()); s.paired(id) {
					s.Handover.Followed(id)
				}
			}
		}
	}
	writeJSON(w, http.StatusOK, out)
}

// rollback takes a device's count of the notes that differ since a rollback.
func (s *server) rollback(w http.ResponseWriter, r *http.Request) {
	var d vault.Differs
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&d); err != nil {
		fail(w, http.StatusBadRequest, "bad_request", "the report is not valid JSON")
		return
	}
	if err := s.Vault.ReportRollback(DeviceID(r.Context()), d); err != nil {
		s.failErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// changes lists groups changed after ?since=N, oldest change first. With
// ?wait=S it holds the request up to S seconds until something changes.
func (s *server) changes(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	since, err := uintParam(q.Get("since"), 0)
	limit, err2 := uintParam(q.Get("limit"), uint64(DefaultPage))
	wait, err3 := uintParam(q.Get("wait"), 0)
	if err := errors.Join(err, err2, err3); err != nil || limit == 0 {
		fail(w, http.StatusBadRequest, "bad_request", "since, limit and wait must be whole numbers")
		return
	}
	limit = min(limit, uint64(MaxPage))
	deadline := time.Now().Add(min(time.Duration(wait)*time.Second, MaxWait))
	for {
		changed := s.Vault.Changed() // before reading, so no change slips in between
		gs, more, err := s.Vault.Changes(since, int(limit))
		if err != nil {
			s.failErr(w, err)
			return
		}
		out := []Group{}
		next := since
		for _, g := range gs {
			next = g.Rev
			if g.Dir == "" || s.notebooks(r) {
				out = append(out, wire(g))
			}
		}
		left := time.Until(deadline)
		if len(out) == 0 && len(gs) > 0 && left > 0 {
			since = next // only changes this device is not shown: look further
			continue
		}
		if len(out) > 0 || left <= 0 {
			writeJSON(w, http.StatusOK, map[string]any{"groups": out, "next": next, "more": more})
			return
		}
		t := time.NewTimer(left)
		select {
		case <-changed:
		case <-t.C:
		case <-r.Context().Done():
			t.Stop()
			return
		}
		t.Stop()
	}
}

// getGroup confirms what the atrium holds of one group right now, checked
// against the files on disk: its state, its deletion if it is in the trash,
// or not_found. A device clears its local copy only if this equals it. An
// edit here not scanned yet is "changed": nothing can be confirmed until then.
func (s *server) getGroup(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	g, err := s.Vault.Verify(id)
	switch {
	case err == nil:
		writeJSON(w, http.StatusOK, wire(g))
	case errors.Is(err, vault.ErrConflict):
		fail(w, http.StatusConflict, "changed", "the group is being changed on the atrium; try again")
	case errors.Is(err, vault.ErrNotFound):
		t, terr := s.Vault.Trashed(id)
		if terr != nil {
			s.failErr(w, terr) // not found: emptied from the trash, or never here
			return
		}
		writeJSON(w, http.StatusOK, deletion(t))
	default:
		s.failErr(w, err)
	}
}

// getNote sends the note's text if it still has the hash in ?version.
func (s *server) getNote(w http.ResponseWriter, r *http.Request) {
	b, ver, err := s.Vault.ReadNote(r.PathValue("id"))
	if err != nil {
		s.failErr(w, err)
		return
	}
	if ver != r.URL.Query().Get("version") {
		fail(w, http.StatusConflict, "changed", "the note has changed; pull again")
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(b))
}

// getFile sends the group's n-th attached file if its record still has the
// hash in ?version. Ranges are supported so a large download can resume. The
// device checks the hash of what it received.
func (s *server) getFile(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	n, err := strconv.Atoi(r.PathValue("n"))
	if err != nil {
		fail(w, http.StatusNotFound, "not_found", "no such file")
		return
	}
	g, err := s.Vault.Get(id)
	if err != nil {
		s.failErr(w, err)
		return
	}
	if n < 0 || n >= len(g.Files) {
		fail(w, http.StatusNotFound, "not_found", "no such file")
		return
	}
	if g.Files[n].Version != r.URL.Query().Get("version") {
		fail(w, http.StatusConflict, "changed", "the file has changed; pull again")
		return
	}
	f, _, err := s.Vault.OpenFile(id, n)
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
	w.Header().Set("Content-Type", "application/octet-stream")
	http.ServeContent(w, r, "", fi.ModTime(), f)
}

// headBlob tells a device how much of an upload the atrium already holds, so a
// cut-off upload can carry on: Upload-Offset is the bytes staged so far, and
// Upload-Complete is set when the whole blob is already here.
func (s *server) headBlob(w http.ResponseWriter, r *http.Request) {
	hash := r.PathValue("hash")
	size, whole, err := s.Vault.BlobStaged(hash)
	if err == nil && !whole {
		size, err = s.Vault.BlobPartSize(hash)
	}
	if err != nil {
		s.failErr(w, err)
		return
	}
	w.Header().Set("Upload-Offset", strconv.FormatInt(size, 10))
	if whole {
		w.Header().Set("Upload-Complete", "1")
	}
	w.WriteHeader(http.StatusNoContent)
}

// putBlob stages an upload. A plain PUT carries the whole file. With
// Content-Range: bytes N-(T-1)/T it carries the rest of a file of T bytes from
// byte N, which must be where the atrium's staged part ends (409 offset
// otherwise, with Upload-Offset saying where it does end).
func (s *server) putBlob(w http.ResponseWriter, r *http.Request) {
	hash := r.PathValue("hash")
	if r.ContentLength > MaxBlob {
		fail(w, http.StatusRequestEntityTooLarge, "too_large", "that file is too large")
		return
	}
	if r.ContentLength < 0 {
		// A chunked upload has no size, so the per-device and free-space limits
		// would count it as 0 bytes. Styli's devices always send the size.
		fail(w, http.StatusLengthRequired, "length_required", "send the file's size with the upload")
		return
	}
	cr := r.Header.Get("Content-Range")
	if cr == "" {
		if err := s.reserve(DeviceID(r.Context()), hash, r.ContentLength); err != nil {
			s.failErr(w, err)
			return
		}
		if err := s.Vault.StageBlob(hash, r.Body, MaxBlob); err != nil {
			s.failErr(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}
	var from, to, total int64
	if n, err := fmt.Sscanf(cr, "bytes %d-%d/%d", &from, &to, &total); err != nil || n != 3 ||
		from < 0 || to < from || total != to+1 {
		fail(w, http.StatusBadRequest, "bad_request", "Content-Range must say the rest of the file: bytes N-(T-1)/T")
		return
	}
	if total > MaxBlob {
		fail(w, http.StatusRequestEntityTooLarge, "too_large", "that file is too large")
		return
	}
	if r.ContentLength != total-from {
		fail(w, http.StatusBadRequest, "bad_request", "the body must be exactly the bytes Content-Range names")
		return
	}
	if err := s.reserve(DeviceID(r.Context()), hash, total); err != nil {
		s.failErr(w, err)
		return
	}
	err := s.Vault.StageBlobAt(hash, from, r.Body, MaxBlob)
	if errors.Is(err, vault.ErrOffset) {
		have, _ := s.Vault.BlobPartSize(hash)
		w.Header().Set("Upload-Offset", strconv.FormatInt(have, 10))
		fail(w, http.StatusConflict, "offset", "the atrium holds a different amount of this upload; ask where to carry on")
		return
	}
	if err != nil {
		s.failErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// groupPortable reports whether every valid path in want is safe on Windows.
// Invalid paths (like "../a.md") return true so vault.Apply refuses them as bad_request.
func groupPortable(want vault.Group) bool {
	ok := func(p string) bool { return !fs.ValidPath(p) || vault.PortablePath(p) }
	if want.Note != nil && !ok(want.Note.Path) {
		return false
	}
	if want.Dir != "" && !ok(want.Dir) {
		return false
	}
	for _, f := range want.Files {
		if !ok(f.Path) {
			return false
		}
	}
	for _, f := range want.Gone { // a notebook's deleted pages: Windows devices must be able to name them too
		if !ok(f.Path) {
			return false
		}
	}
	return true
}

// allowed refuses a notebook from a device, or to an atrium, without them, and
// deleted pages of anything else.
func (s *server) allowed(w http.ResponseWriter, r *http.Request, want vault.Group) bool {
	switch {
	case want.Dir == "" && len(want.Gone) > 0:
		fail(w, http.StatusBadRequest, "bad_request", "only a notebook has deleted pages")
		return false
	case want.Dir != "" && !s.notebooks(r):
		fail(w, http.StatusConflict, "update", "this is a notebook; update Styli on both sides, or turn notebooks on")
		return false
	}
	return true
}

func (s *server) commit(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Base     uint64       `json:"base"`
		Note     *vault.File  `json:"note"`
		Files    []vault.File `json:"files"`
		Dir      string       `json:"dir"`
		Gone     []vault.File `json:"gone"`
		History  *bool        `json:"history"`
		Conflict bool         `json:"conflict"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, MaxBody))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil || dec.More() {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			fail(w, http.StatusRequestEntityTooLarge, "too_large", "the commit is too large")
			return
		}
		fail(w, http.StatusBadRequest, "bad_request", "the commit is not valid JSON")
		return
	}
	if req.Files == nil {
		req.Files = []vault.File{}
	}
	id := r.PathValue("id")
	want := vault.Group{Note: req.Note, Files: req.Files, Dir: req.Dir, Gone: req.Gone, History: req.History, Conflict: req.Conflict}
	if !s.allowed(w, r, want) {
		return
	}
	if !groupPortable(want) {
		fail(w, http.StatusBadRequest, "not_portable", "This note's name can't be used on Windows")
		return
	}
	// A new pair is refused: Android, Windows and macOS can't hold one. One that is here already may still be edited.
	if cur, _ := s.Vault.Get(id); want.HasTwins() && !cur.HasTwins() {
		fail(w, http.StatusConflict, "twin_names", "two of its files have names that differ only in capitals")
		return
	}
	apply := s.Vault.Apply
	if r.URL.Query().Has("keep") { // chosen after a rollback: what it replaces is kept
		apply = s.Vault.ApplyKeeping
	}
	g, err := apply(id, req.Base, want)
	if errors.Is(err, vault.ErrConflict) {
		// The device pulls this, merges and pushes again.
		writeJSON(w, http.StatusConflict, map[string]any{"code": "conflict", "error": "the group changed on the atrium", "current": wire(g)})
		return
	}
	if err != nil {
		s.failErr(w, err)
		return
	}
	if s.Store != nil {
		if err := s.Store.Refresh(s.Vault, id); err != nil {
			s.Logf("sync: index %s: %v", id, err) // the commit stands; a restart reindexes
		}
	}
	writeJSON(w, http.StatusOK, wire(g))
}

// deleteGroup trashes the group: a delete everywhere from a device, which last
// saw it at rev ?base. The delete always stands; if the group changed here
// since, this version is first kept as a recovery candidate. A group already
// in the trash is answered as deleted, so a retry whose reply was lost is
// harmless. An edit here not scanned yet is refused for now ("changed").
func (s *server) deleteGroup(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	base, err := uintParam(r.URL.Query().Get("base"), 0)
	if err != nil || base == 0 {
		fail(w, http.StatusBadRequest, "bad_request", "base must be the rev the device last saw")
		return
	}
	err = s.Vault.TrashKeeping(id, base, DeviceID(r.Context()))
	switch {
	case errors.Is(err, vault.ErrConflict):
		fail(w, http.StatusConflict, "changed", "the group is being changed on the atrium; try again")
		return
	case err != nil && !errors.Is(err, vault.ErrNotFound):
		s.failErr(w, err)
		return
	}
	t, err := s.Vault.Trashed(id)
	if err != nil {
		s.failErr(w, err) // not found: emptied from the trash already, or never here
		return
	}
	if s.Store != nil {
		if err := s.Store.Remove(id); err != nil {
			s.Logf("sync: index %s: %v", id, err) // a restart reindexes
		}
	}
	writeJSON(w, http.StatusOK, deletion(t))
}

// recovery keeps a device's copy of a group deleted everywhere, edited there
// after the delete, as a recovery candidate. Its content is uploaded first.
// A group that is live here again is refused with its current state, so the
// device syncs it normally. Sending the same copy again is harmless.
func (s *server) recovery(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Note     *vault.File  `json:"note"`
		Files    []vault.File `json:"files"`
		Dir      string       `json:"dir"`
		Gone     []vault.File `json:"gone"`
		History  *bool        `json:"history"`
		Conflict bool         `json:"conflict"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, MaxBody))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil || dec.More() {
		fail(w, http.StatusBadRequest, "bad_request", "the candidate is not valid JSON")
		return
	}
	if req.Files == nil {
		req.Files = []vault.File{}
	}
	id := r.PathValue("id")
	want := vault.Group{Note: req.Note, Files: req.Files, Dir: req.Dir, Gone: req.Gone, History: req.History, Conflict: req.Conflict}
	if !s.allowed(w, r, want) {
		return
	}
	if s.unknown(id) {
		if many, err := s.tooManyUnknown(DeviceID(r.Context())); err != nil {
			s.failErr(w, err)
			return
		} else if many {
			busy(w)
			return
		}
	}
	if many, err := s.tooManyOfOne(DeviceID(r.Context()), id); err != nil {
		s.failErr(w, err)
		return
	} else if many {
		busy(w)
		return
	}
	if r.URL.Query().Has("replaced") {
		if err := s.Vault.AddReplaced(id, want, DeviceID(r.Context())); err != nil {
			s.failErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
		return
	}
	c, err := s.Vault.AddCandidate(id, want, DeviceID(r.Context()), vault.EditedAfterDelete)
	if errors.Is(err, vault.ErrConflict) {
		writeJSON(w, http.StatusConflict, map[string]any{"code": "conflict", "error": "the group is live on the atrium", "current": wire(c.Group)})
		return
	}
	if err != nil {
		s.failErr(w, err)
		return
	}
	var deletedRev uint64 // 0: the delete is no longer in the trash here
	if t, err := s.Vault.Trashed(id); err == nil {
		deletedRev = t.DeletedRev
	}
	writeJSON(w, http.StatusOK, map[string]any{"key": c.Key, "deleted_rev": deletedRev})
}

func uintParam(s string, def uint64) (uint64, error) {
	if s == "" {
		return def, nil
	}
	return strconv.ParseUint(s, 10, 64)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

// fail answers with an error code the device acts on, and a message for logs.
func fail(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, map[string]string{"code": code, "error": msg})
}

func (s *server) failErr(w http.ResponseWriter, err error) {
	var tooBig *http.MaxBytesError
	switch {
	case errors.As(err, &tooBig), errors.Is(err, vault.ErrTooLarge):
		fail(w, http.StatusRequestEntityTooLarge, "too_large", "too large")
	case errors.Is(err, vault.ErrNotFound), errors.Is(err, vault.ErrNoNote):
		fail(w, http.StatusNotFound, "not_found", "no such group")
	case errors.Is(err, vault.ErrTrashed):
		fail(w, http.StatusGone, "deleted", "the group is in the atrium's trash")
	case errors.Is(err, vault.ErrExists):
		fail(w, http.StatusConflict, "path_taken", "another file already has that name")
	case errors.Is(err, vault.ErrMissingFile), errors.Is(err, fs.ErrNotExist):
		fail(w, http.StatusConflict, "missing", "a file of this group is missing from the atrium's vault folder")
	case errors.Is(err, vault.ErrMissingBlob):
		fail(w, http.StatusUnprocessableEntity, "missing_blob", "upload the content first")
	case errors.Is(err, vault.ErrHashMismatch):
		fail(w, http.StatusUnprocessableEntity, "hash_mismatch", "the content does not match its hash")
	case errors.Is(err, vault.ErrNotPortable):
		fail(w, http.StatusBadRequest, "not_portable", "This note's name can't be used on Windows")
	case errors.Is(err, vault.ErrShortcut):
		fail(w, http.StatusBadRequest, "shortcut", "Styli doesn't sync Windows shortcut files")
	case errors.Is(err, vault.ErrBadPath), errors.Is(err, vault.ErrBadGroup):
		fail(w, http.StatusBadRequest, "bad_request", err.Error())
	case errors.Is(err, errBusy):
		busy(w)
	case errors.Is(err, vault.ErrInUse): // the app on a tablet atrium has the notebook open; the device tries again later
		fail(w, http.StatusConflict, "in_use", "the notebook is open on the atrium")
	default:
		if errors.Is(err, io.ErrUnexpectedEOF) {
			fail(w, http.StatusBadRequest, "bad_request", "the upload was cut short")
			return
		}
		s.Logf("sync: internal error: %v", err)
		fail(w, http.StatusInternalServerError, "internal", "something went wrong on the atrium")
	}
}
