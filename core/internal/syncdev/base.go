package syncdev

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sync"

	"styli/core/internal/atomicfile"
	"styli/core/internal/syncsrv"
	"styli/core/internal/vault"
)

// What a device keeps about sync, inside its own vault so it travels with the
// vault (see "What a device keeps" in DESIGN.md). None of it can be rebuilt,
// so a damaged file stops sync instead of being read as empty.
//
//	<vault>/.ids/sync/state/<id>   the group's base (gzipped JSON)
//	<vault>/.ids/sync/cursor       which atrium changes this device has handled

// Base is the last state of one group that this device and the atrium agreed
// on: the atrium's rev for it, its paths and hashes, and the note's text then
// (a notebook's note.json), which a merge needs.
type Base struct {
	Rev      uint64       `json:"rev"`
	Note     *vault.File  `json:"note,omitempty"`
	Files    []vault.File `json:"files"`
	Dir      string       `json:"dir,omitempty"`
	Gone     []vault.File `json:"gone,omitempty"`
	History  *bool        `json:"history,omitempty"`
	Conflict bool         `json:"conflict,omitempty"`
	Text     []byte       `json:"text,omitempty"`

	// NoteText is a notebook's Markdown then. A merge uses it only if it is the
	// version Files names.
	NoteText []byte `json:"note_text,omitempty"`

	// CardsText is a notebook's cards file then (notecards.NotebookFile), which
	// its card-by-card merge needs. Used only if it is the version Files names.
	CardsText []byte `json:"cards_text,omitempty"`

	// Epoch is the numbering Rev and Deleted belong to. If the atrium's is
	// another now, it was restored from a backup: see Engine.doubts.
	Epoch string `json:"epoch,omitempty"`

	// Choice is the newest choice about a rollback this device knew of when the
	// base was agreed: only a later one can be about losing it.
	Choice string `json:"choice,omitempty"`

	// Parked is set while the engine has moved the group to a spare name to
	// free its old one for another note (a swap of names on the atrium). It is
	// written before the move, so a local copy at these paths is the engine's
	// doing, not a rename to push. The pull that follows writes a new base.
	Parked *Parked `json:"parked,omitempty"`

	// Deleted is the atrium's number for a delete both sides agreed on: the
	// group is in this device's trash (or emptied from it). A push based on
	// it is a restore made here after seeing the delete, which the atrium
	// restores everywhere. The rest of the base is the last live state.
	Deleted uint64 `json:"deleted,omitempty"`

	// SeenAt is the atrium's newest number when a delete it had already forgotten (forgottenDelete) was noticed here:
	// the number to check after a rollback. 0 in a base from before this was kept.
	SeenAt uint64 `json:"seen_at,omitempty"`

	// TrashRev is this device's own number for its trash entry of the group
	// when the delete was agreed. A different entry means someone restored
	// it here and trashed it again since.
	TrashRev uint64 `json:"trash_rev,omitempty"`

	// Cleared means the local copy was removed from this device only (to its
	// trash) after the atrium confirmed it holds exactly this state. Written
	// before the copy moves, so a missing copy is never read as a delete to
	// send. While no copy is here, nothing about the group syncs; a copy that
	// comes back is checked against the atrium again (Engine.cleared).
	Cleared bool `json:"cleared,omitempty"`

	// There is what the atrium holds now for a cleared group with no copy
	// here: kept only to show the note ("not on this device"), never merged
	// against. The base itself stays where it was cleared, since a copy that
	// comes back from this device's trash merges from there. Dropped once a
	// copy is here again.
	There *syncsrv.Group `json:"there,omitempty"`

	// OnlineOnly marks a cleared base for a group that arrived online-only:
	// no copy was ever here, so it has no text and is never merged from.
	OnlineOnly bool `json:"online_only,omitempty"`

	// Wanted marks a cleared group the person asked to download: each pass
	// tries until it is here (Engine.Download), so one asked for offline is
	// queued. Written before anything is fetched.
	Wanted bool `json:"wanted,omitempty"`
}

// Parked is where the engine moved a group's files.
type Parked struct {
	Note  *vault.File  `json:"note,omitempty"`
	Files []vault.File `json:"files"`
	Dir   string       `json:"dir,omitempty"`
	Gone  []vault.File `json:"gone,omitempty"`
}

// isParked reports whether local is the base, moved to its parked paths.
func (b *Base) isParked(local vault.Group) bool {
	if b.Parked == nil {
		return false
	}
	g := vault.Group{Note: b.Parked.Note, Files: b.Parked.Files, Dir: b.Parked.Dir, Gone: b.Parked.Gone, History: b.History, Conflict: b.Conflict}
	return vault.SameState(local, g)
}

// baseOf is the base of a group both sides agree on; text is its note's.
func (e *Engine) baseOf(g vault.Group, text []byte) Base {
	return Base{Epoch: e.epoch, Rev: g.Rev, Note: g.Note, Files: g.Files, Dir: g.Dir, Gone: g.Gone, History: g.History, Conflict: g.Conflict, Text: text}
}

// Group returns the base as a vault group, for comparing states.
func (b *Base) Group(id string) vault.Group {
	return vault.Group{ID: id, Note: b.Note, Files: b.Files, Dir: b.Dir, Gone: b.Gone, History: b.History, Conflict: b.Conflict, Rev: b.Rev}
}

// Cursor is the newest atrium change this device has handled, and which epoch
// (numbering) that rev belongs to.
type Cursor struct {
	Epoch string `json:"epoch"`
	Since uint64 `json:"since"`

	// Protocol is what this device spoke when it got this far (0: 1). A lower
	// one may not have been shown everything up to Since.
	Protocol int `json:"protocol,omitempty"`

	// Until is set when a rollback is seen: what the atrium numbered up to it is
	// surely from before the rollback. Rolling is set until the full check is over.
	Until   uint64 `json:"until,omitempty"`
	Rolling bool   `json:"rolling,omitempty"`

	// Known is where each of the atrium's ranges started, when this device last
	// synced: those it still has after a rollback are from before it.
	Known []uint64 `json:"known,omitempty"`
}

type records struct {
	dir   string     // <vault>/.ids/sync
	at    *atriumNow // shared by every copy: a pass sets it while other calls read records
	clean *cleanMemo // shared too
}

// cleanMemo remembers the groups a pass found unchanged since they synced:
// the local Rev it saw, the base file as it was then, and what the atrium's
// numbers were. While all three are the same the next pass skips the group
// without unzipping its base.
type cleanMemo struct {
	mu sync.Mutex
	m  map[string]cleanEntry
}

type cleanEntry struct {
	rev uint64
	fi  os.FileInfo
	key string
}

// isClean reports whether group id at local rev rev was found clean with the
// same base file and key.
func (r records) isClean(id string, rev uint64, key string) bool {
	r.clean.mu.Lock()
	c, ok := r.clean.m[id]
	r.clean.mu.Unlock()
	if !ok || c.rev != rev || c.key != key {
		return false
	}
	if !vault.ValidID(id) {
		return false
	}
	fi, err := os.Stat(r.basePath(id))
	return err == nil && os.SameFile(fi, c.fi) && fi.Size() == c.fi.Size() && fi.ModTime().Equal(c.fi.ModTime())
}

func (r records) markClean(id string, rev uint64, fi os.FileInfo, key string) {
	r.clean.mu.Lock()
	defer r.clean.mu.Unlock()
	if r.clean.m == nil || len(r.clean.m) > 1<<17 {
		r.clean.m = map[string]cleanEntry{}
	}
	r.clean.m[id] = cleanEntry{rev, fi, key}
}

// atriumNow is the atrium's epoch and newest choice, as of this pass.
type atriumNow struct {
	mu            sync.Mutex
	epoch, choice string
}

func (a *atriumNow) get() (epoch, choice string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.epoch, a.choice
}

func (a *atriumNow) set(epoch, choice string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.epoch, a.choice = epoch, choice
}

func newRecords(vaultRoot string) records {
	return records{dir: filepath.Join(vaultRoot, ".ids", "sync"), at: &atriumNow{}, clean: &cleanMemo{}}
}

// errBadID is a group ID that is not one: its base would land outside the
// sync folder ("../../x"), so nothing is read, written or removed for it.
var errBadID = errors.New("sync: not a valid note ID")

// basePath is where group id's base is kept. Callers check vault.ValidID first:
// IDs come from the atrium, and a joined "../" would leave the vault.
func (r records) basePath(id string) string { return filepath.Join(r.dir, "state", id) }

// base returns the group's base, or nil if it has never synced.
func (r records) base(id string) (*Base, error) {
	b, _, err := r.baseInfo(id)
	return b, err
}

// baseInfo is base with the base file's details, for markClean.
func (r records) baseInfo(id string) (*Base, os.FileInfo, error) {
	if !vault.ValidID(id) {
		return nil, nil, nil // no note has that ID, so none has a base; nothing is opened
	}
	f, err := os.Open(r.basePath(id))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return nil, nil, err
	}
	b, err := decodeBase(id, f)
	return b, fi, err
}

func decodeBase(id string, f io.Reader) (*Base, error) {
	zr, err := gzip.NewReader(f)
	if err != nil {
		return nil, fmt.Errorf("sync: base of %s is damaged: %w", id, err)
	}
	var b Base
	// Capped, so a damaged or planted record cannot unzip into more memory
	// than two notes' text (base64 in JSON) and the rest of the record need.
	if err := json.NewDecoder(io.LimitReader(zr, 3*vault.MaxNoteSize+1<<20)).Decode(&b); err != nil {
		return nil, fmt.Errorf("sync: base of %s is damaged: %w", id, err)
	}
	return &b, nil
}

func (r records) saveBase(id string, b Base) error {
	if !vault.ValidID(id) {
		return errBadID
	}
	if epoch, choice := r.at.get(); b.Epoch != "" && b.Epoch == epoch {
		b.Choice = choice
	}
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	if err := json.NewEncoder(zw).Encode(b); err != nil {
		return err
	}
	if err := zw.Close(); err != nil {
		return err
	}
	_, err := atomicfile.Write(r.basePath(id), &buf, true)
	return err
}

func (r records) removeBase(id string) error {
	if !vault.ValidID(id) {
		return errBadID
	}
	if err := os.Remove(r.basePath(id)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// baseIDs lists every group that has a base.
func (r records) baseIDs() ([]string, error) {
	ents, err := os.ReadDir(filepath.Join(r.dir, "state"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, e := range ents {
		if e.Type().IsRegular() && len(e.Name()) == 26 { // skips leftover temp files
			ids = append(ids, e.Name())
		}
	}
	return ids, nil
}

// cursor returns the saved cursor; a device that never synced has the zero one.
func (r records) cursor() (Cursor, error) {
	var c Cursor
	b, err := os.ReadFile(filepath.Join(r.dir, "cursor"))
	if errors.Is(err, fs.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	if err := json.Unmarshal(b, &c); err != nil {
		return c, fmt.Errorf("sync: the cursor is damaged: %w", err)
	}
	return c, nil
}

func (r records) saveCursor(c Cursor) error {
	b, err := json.Marshal(c)
	if err != nil {
		return err
	}
	_, err = atomicfile.Write(filepath.Join(r.dir, "cursor"), bytes.NewReader(b), true)
	return err
}
