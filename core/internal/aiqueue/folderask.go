package aiqueue

import (
	"database/sql"
	"errors"
	"path"

	"styli/core/internal/vault"
)

// A new folder is only asked about: what the filer reads is a note's own text, which could name any folder. The note
// stays where it is until the person says yes. Folders that exist need no asking.

const initFolderAsks = `
CREATE TABLE IF NOT EXISTS folder_asks (
	note_id TEXT PRIMARY KEY,
	folder  TEXT NOT NULL,
	from_dir TEXT NOT NULL)` // where the note was then: moved since, the question is over

// FolderAsk is a folder the AI would make for a note.
type FolderAsk struct {
	ID     string `json:"id"` // the note
	Title  string `json:"title"`
	Folder string `json:"folder"`
}

// ErrNoFolderAsk: nothing is asked about that note (any more).
var ErrNoFolderAsk = errors.New("aiqueue: no folder is asked about for that note")

func (q *Queue) askFolder(noteID, title, folder string) error {
	g, err := q.v.Get(noteID)
	if err != nil {
		return err
	}
	if _, err := q.db.Exec(`INSERT INTO folder_asks (note_id, folder, from_dir) VALUES (?,?,?)
		ON CONFLICT (note_id) DO UPDATE SET folder=excluded.folder, from_dir=excluded.from_dir`, noteID, folder, folderOf(g)); err != nil {
		return err
	}
	q.log("ai", "Would put “"+title+"” in a new folder, “"+folder+"”: say yes or no in the Tabularium")
	return nil
}

// FolderAsks lists what is asked about, for notes still where they were, neither pinned nor locked.
func (q *Queue) FolderAsks() ([]FolderAsk, error) {
	rows, err := q.db.Query(`SELECT note_id, folder, from_dir FROM folder_asks ORDER BY folder, note_id`)
	if err != nil {
		return nil, err
	}
	type ask struct{ id, folder, from string }
	var all []ask
	for rows.Next() {
		var a ask
		if err := rows.Scan(&a.id, &a.folder, &a.from); err != nil {
			rows.Close()
			return nil, err
		}
		all = append(all, a)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, err
	}
	out := []FolderAsk{}
	for _, a := range all {
		g, err := q.v.Get(a.id)
		if errors.Is(err, vault.ErrNotFound) {
			continue // in the trash: asked again only if it comes back
		} else if err != nil {
			return nil, err
		}
		pinned, err := q.Pinned(a.id)
		if err != nil {
			return nil, err
		}
		locked, err := q.Locked(a.id)
		if err != nil {
			return nil, err
		}
		if folderOf(g) == a.from && !pinned && !locked {
			out = append(out, FolderAsk{a.id, path.Base(noteTitle(g)), a.folder})
		}
	}
	return out, nil
}

// AnswerFolder makes the folder and files the note in it, or leaves the note where it is. Either way the question is over.
func (q *Queue) AnswerFolder(noteID string, yes bool) error {
	var folder, from string
	err := q.db.QueryRow(`SELECT folder, from_dir FROM folder_asks WHERE note_id=?`, noteID).Scan(&folder, &from)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNoFolderAsk
	} else if err != nil {
		return err
	}
	if yes {
		g, err := q.v.Get(noteID)
		if errors.Is(err, vault.ErrNotFound) || err == nil && folderOf(g) != from {
			return ErrNoFolderAsk
		} else if err != nil {
			return err
		}
		if err := q.Put(noteID, folder); err != nil {
			return err // still asked, so it can be tried again
		}
	}
	_, err = q.db.Exec(`DELETE FROM folder_asks WHERE note_id=?`, noteID)
	return err
}
