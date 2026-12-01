package aiqueue

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"path"
	"strings"

	"styli/core/internal/vault"
)

type execer interface {
	Exec(string, ...any) (sql.Result, error)
}

func markDirty(db execer, noteID string) error {
	_, err := db.Exec(`INSERT INTO notes (note_id, dirty) VALUES (?,1) ON CONFLICT (note_id) DO UPDATE SET dirty=1`, noteID)
	return err
}

// record is a row of notes.
type record struct {
	base, intent       []Part // nil: none
	after, aside, told string
}

func (q *Queue) record(noteID string) (record, error) {
	var r record
	var base, intent string
	err := q.db.QueryRow(`SELECT base, intent, after, aside, told FROM notes WHERE note_id=?`, noteID).Scan(&base, &intent, &r.after, &r.aside, &r.told)
	if errors.Is(err, sql.ErrNoRows) {
		return r, nil
	}
	for text, to := range map[*string]*[]Part{&base: &r.base, &intent: &r.intent} {
		if err == nil && *text != "" {
			err = json.Unmarshal([]byte(*text), to)
		}
	}
	return r, err
}

// wroteParts records that the note holds these parts now: the base of the next merge.
func (q *Queue) wroteParts(noteID string, parts []Part) error {
	b, err := json.Marshal(parts)
	if err != nil {
		return err
	}
	tx, err := q.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`UPDATE notes SET base=?, intent='', after='', aside='', told='', dirty=0 WHERE note_id=?`, string(b), noteID); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE pages SET round=0 WHERE note_id=?`, noteID); err != nil {
		return err
	}
	return tx.Commit()
}

// settled is the end of a note's round that wrote nothing, for a reason the person is told of once.
func (q *Queue) settled(noteID, told, text string) error {
	if _, err := q.db.Exec(`UPDATE pages SET round=0 WHERE note_id=?`, noteID); err != nil {
		return err
	}
	if _, err := q.db.Exec(`UPDATE notes SET dirty=0, told=? WHERE note_id=?`, told, noteID); err != nil {
		return err
	}
	if text != "" {
		q.log("ai", text)
	}
	return nil
}

// writeAll writes every note whose pages are all read and that has something new. One that cannot be written now (its
// conflict is not settled, or it is open, or an edit of it is not scanned yet) is tried again next time.
func (q *Queue) writeAll(ctx context.Context) error {
	if q.set.Hub().AI.Conversion.Server == "" {
		return nil
	}
	rows, err := q.db.Query(`SELECT note_id FROM notes n WHERE dirty=1
		AND EXISTS (SELECT 1 FROM pages WHERE note_id=n.note_id AND live=1 AND done_version<>'')
		AND NOT EXISTS (SELECT 1 FROM pages WHERE note_id=n.note_id AND live=1 AND state NOT IN ('done','failed'))`)
	if err != nil {
		return err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	var errs []error
	for _, id := range ids {
		if ctx.Err() != nil {
			break
		}
		switch err := q.write(id); {
		case err == nil, errors.Is(err, vault.ErrConflict), errors.Is(err, vault.ErrInUse), errors.Is(err, vault.ErrNotFound), errors.Is(err, vault.ErrMissingFile):
		default: // the other notes are still written
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func sum(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

// write puts what the AI made of a notebook's pages into its Markdown, keeping the person's edits.
//
// What will be written is recorded first (intent, and the version the note will have). If the program stops in between,
// the note's version tells which of the two it is at: the write was made, and intent is the base now, or it was not.
func (q *Queue) write(noteID string) error {
	if locked, err := q.Locked(noteID); err != nil || locked {
		return err // the person locked it: nothing is written, and what was read waits
	}
	a, err := q.Assemble(noteID)
	if err != nil || a.Pending > 0 || len(a.Parts) == 0 {
		return err
	}
	g, err := q.v.Get(noteID)
	if err != nil {
		return err
	}
	if g.Conflict {
		return nil // the person settles it first
	}
	rec, err := q.record(noteID)
	if err != nil {
		return err
	}
	title := strings.TrimSuffix(path.Base(g.Dir), path.Ext(g.Dir))
	fresh := render(a.Parts)
	cur, ver, err := q.v.NotebookNote(noteID)
	if rec.after != "" && err == nil {
		if ver == rec.after {
			rec.base = rec.intent
		}
	}
	switch {
	case errors.Is(err, vault.ErrNoNote) && rec.base == nil:
		ver = ""
	case errors.Is(err, vault.ErrNoNote), errors.Is(err, fs.ErrNotExist):
		if rec.told == "gone" {
			return q.settled(noteID, "gone", "")
		}
		return q.settled(noteID, "gone", "The Markdown of "+title+" is missing, so its new reading was not written")
	case err != nil:
		return err
	case string(cur) == fresh:
		return q.wroteParts(noteID, a.Parts)
	case rec.base == nil:
		return q.beside(g, title, fresh, rec)
	}
	text, clash := fresh, false
	if ver != "" {
		text, clash = merge(string(cur), rec.base, a.Parts)
	}
	if ver != "" && text == string(cur) && !clash { // what is new in the reading, the person has changed already
		return q.wroteParts(noteID, a.Parts)
	}
	intent, err := json.Marshal(a.Parts)
	if err != nil {
		return err
	}
	base := ""
	if rec.base != nil {
		b, err := json.Marshal(rec.base)
		if err != nil {
			return err
		}
		base = string(b)
	}
	if _, err := q.db.Exec(`UPDATE notes SET base=?, intent=?, after=? WHERE note_id=?`, base, string(intent), sum(text), noteID); err != nil {
		return err
	}
	var also []byte
	if clash {
		also = []byte(fresh)
	}
	if _, err := q.v.WriteNotebookNoteKeeping(noteID, []byte(text), ver, also); errors.Is(err, vault.ErrExists) {
		return q.beside(g, title, fresh, rec) // a file no scan has seen yet is in its place
	} else if err != nil {
		return err
	}
	q.wrote(noteID)
	if clash {
		q.log("ai", "Kept your edits in "+title+" where the new reading differs; the reading is in its history")
	}
	return q.wroteParts(noteID, a.Parts)
}

// beside puts the reading in a file of its own, because the note is not one the AI wrote, or it is not known what the AI
// wrote there. It is replaced by the next reading only while it is as the AI left it.
func (q *Queue) beside(g vault.Group, title, text string, rec record) error {
	name := title + " (AI version).md"
	has := map[string]string{}
	for _, f := range g.Files {
		has[strings.ToLower(g.Name(f))] = f.Version
	}
	want := sum(text)
	if rec.aside != "" && rec.aside == want {
		return q.settled(g.ID, rec.told, "")
	}
	base := has[strings.ToLower(name)]
	if base != "" && base != rec.aside {
		name, base = title+" (AI version "+want[:8]+").md", "" // the person wrote in the other one
		if has[strings.ToLower(name)] == want {
			base = want
		}
	}
	if _, err := q.v.PutNotebookFile(g.ID, name, []byte(text), base); err != nil && !errors.Is(err, vault.ErrExists) {
		return err
	} else if err != nil {
		return vault.ErrConflict // a file no scan has seen: it is looked at again
	}
	if _, err := q.db.Exec(`UPDATE notes SET aside=?, intent='', after='' WHERE note_id=?`, want, g.ID); err != nil {
		return err
	}
	q.wrote(g.ID)
	return q.settled(g.ID, "beside", "The Markdown of "+title+" is not the AI's, so its reading was put beside it as “"+name+"”")
}
