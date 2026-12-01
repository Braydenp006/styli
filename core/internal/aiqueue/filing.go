package aiqueue

import (
	"database/sql"
	"errors"
	"path"

	"styli/core/internal/vault"
)

// The record of where the AI put notes (design: "AI conversion rules", the filer). It lives in ai.db and is not synced:
// a note counts as pinned when it is found somewhere the AI did not put it, so moving a note by hand, or on a device that
// syncs, needs no change to the vault or to sync.

const initFiling = `
CREATE TABLE IF NOT EXISTS meta (k TEXT PRIMARY KEY, v TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS filed (
	note_id TEXT PRIMARY KEY,
	ai_path TEXT NOT NULL DEFAULT '', -- the folder the AI last put it in
	pinned  INTEGER NOT NULL DEFAULT 0);
CREATE TABLE IF NOT EXISTS moves (
	id      INTEGER PRIMARY KEY AUTOINCREMENT,
	note_id TEXT NOT NULL,
	from_dir TEXT NOT NULL,
	to_dir   TEXT NOT NULL,
	at      INTEGER NOT NULL,
	undone  INTEGER NOT NULL DEFAULT 0)`

// Move is one thing the AI did, for the person to look at and undo.
type Move struct {
	ID     int64  `json:"id"`
	NoteID string `json:"note_id"`
	From   string `json:"from"`
	To     string `json:"to"`
	At     int64  `json:"at"`
	Undone bool   `json:"undone,omitempty"`
}

// folderOf is the folder a group is in ("." for the vault root).
func folderOf(g vault.Group) string {
	switch {
	case g.Dir != "":
		return path.Dir(g.Dir)
	case g.Note != nil:
		return path.Dir(g.Note.Path)
	case len(g.Files) > 0:
		return path.Dir(g.Files[0].Path)
	}
	return "."
}

// Put moves a note into folder because the AI chose to, and records it. A pinned or locked note is refused, so the AI
// can never move what the person took charge of.
func (q *Queue) Put(noteID, folder string) error {
	if folder == "" {
		folder = "."
	}
	if locked, err := q.Locked(noteID); err != nil || locked {
		return errOr(err, ErrKept)
	}
	if pinned, err := q.Pinned(noteID); err != nil || pinned {
		return errOr(err, ErrKept)
	}
	g, err := q.v.Get(noteID)
	if err != nil {
		return err
	}
	from := folderOf(g)
	if from == folder {
		return nil
	}
	if err := q.v.Move(noteID, folder); err != nil {
		return err
	}
	// Recorded after the move: a crash in between leaves the note somewhere the AI did not record, which reads as a
	// move by the person (pinned), the safe way round.
	tx, err := q.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`INSERT INTO moves (note_id, from_dir, to_dir, at) VALUES (?,?,?,?)`, noteID, from, folder, q.now().Unix()); err != nil {
		return err
	}
	if _, err := tx.Exec(`INSERT INTO filed (note_id, ai_path) VALUES (?,?) ON CONFLICT (note_id) DO UPDATE SET ai_path=excluded.ai_path`, noteID, folder); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	q.log("ai", "Moved “"+path.Base(noteTitle(g))+"” from "+from+" to "+folder)
	return nil
}

// ErrKept is why Put or Undo did nothing: the note is locked or pinned, or is no longer where the AI put it.
var ErrKept = errors.New("the AI may not move this note")

func errOr(err, def error) error {
	if err != nil {
		return err
	}
	return def
}

func noteTitle(g vault.Group) string {
	if g.Dir != "" {
		return g.Dir
	}
	if g.Note != nil {
		return g.Note.Path
	}
	return g.ID
}

// Pinned is whether the person took charge of where a note lives.
func (q *Queue) Pinned(noteID string) (bool, error) {
	var n int
	err := q.db.QueryRow(`SELECT coalesce(max(pinned), 0) FROM filed WHERE note_id=?`, noteID).Scan(&n)
	return n == 1, err
}

// SetPinned pins a note, or hands it back to the AI.
func (q *Queue) SetPinned(noteID string, pinned bool) error {
	_, err := q.db.Exec(`INSERT INTO filed (note_id, pinned) VALUES (?,?) ON CONFLICT (note_id) DO UPDATE SET pinned=excluded.pinned`, noteID, b2i(pinned))
	return err
}

// TrackMoves pins every note the AI put somewhere and that is now somewhere else: the person moved it. Run after a scan.
func (q *Queue) TrackMoves() error {
	groups, err := q.v.List()
	if err != nil {
		return err
	}
	here := map[string]string{}
	for _, g := range groups {
		here[g.ID] = folderOf(g)
	}
	rows, err := q.db.Query(`SELECT note_id, ai_path FROM filed WHERE ai_path<>'' AND pinned=0`)
	if err != nil {
		return err
	}
	var moved []string
	for rows.Next() {
		var id, ai string
		if err := rows.Scan(&id, &ai); err != nil {
			rows.Close()
			return err
		}
		if now, ok := here[id]; ok && now != ai { // a note not in the vault (trashed) is not a move
			moved = append(moved, id)
		}
	}
	if err := rows.Close(); err != nil {
		return err
	}
	for _, id := range moved {
		if err := q.SetPinned(id, true); err != nil {
			return err
		}
	}
	return nil
}

// Moves is what the AI moved, newest first.
func (q *Queue) Moves(limit int) ([]Move, error) {
	rows, err := q.db.Query(`SELECT id, note_id, from_dir, to_dir, at, undone FROM moves ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Move
	for rows.Next() {
		var m Move
		var u int
		if err := rows.Scan(&m.ID, &m.NoteID, &m.From, &m.To, &m.At, &u); err != nil {
			return nil, err
		}
		m.Undone = u == 1
		out = append(out, m)
	}
	return out, rows.Err()
}

// Undo puts a note back where it was before the AI moved it, and pins it there so the AI does not do it again. It is
// refused if the move is already undone or the note is not in the folder the AI put it in (the person moved it since).
func (q *Queue) Undo(moveID int64) error {
	var m Move
	var u int
	err := q.db.QueryRow(`SELECT id, note_id, from_dir, to_dir, undone FROM moves WHERE id=?`, moveID).Scan(&m.ID, &m.NoteID, &m.From, &m.To, &u)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrKept
	}
	if err != nil || u == 1 {
		return errOr(err, ErrKept)
	}
	g, err := q.v.Get(m.NoteID)
	if err != nil {
		return err
	}
	if folderOf(g) != m.To {
		return ErrKept
	}
	if err := q.v.Move(m.NoteID, m.From); err != nil {
		return err
	}
	if _, err := q.db.Exec(`UPDATE moves SET undone=1 WHERE id=?`, moveID); err != nil {
		return err
	}
	if _, err := q.db.Exec(`INSERT INTO filed (note_id, ai_path, pinned) VALUES (?, '', 1) ON CONFLICT (note_id) DO UPDATE SET ai_path='', pinned=1`, m.NoteID); err != nil {
		return err
	}
	q.log("ai", "Put “"+path.Base(noteTitle(g))+"” back in "+m.From+" (undone), and left it there")
	return nil
}
