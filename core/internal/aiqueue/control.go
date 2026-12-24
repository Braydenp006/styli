package aiqueue

import (
	"database/sql"
	"errors"
	"path"
	"strings"
	"time"

	"styli/core/internal/vault"
)

func (q *Queue) poke() {
	select {
	case q.wake <- struct{}{}:
	default:
	}
}

// ConvertNow has a note's waiting, held and failed pages read now, without the idle wait, and returns how many there are.
func (q *Queue) ConvertNow(noteID string) (int, error) {
	if err := q.Scan(); err != nil { // what was written a moment ago is to be read too
		return 0, err
	}
	if q.ai().Conversion.Server == "" {
		return 0, nil
	}
	return q.force(`note_id=? AND state IN ('pending','held','failed')`, 0, noteID)
}

// ConvertAll has every page that is not read yet read now, and returns how many there are.
func (q *Queue) ConvertAll() (int, error) {
	if err := q.Scan(); err != nil {
		return 0, err
	}
	if q.ai().Conversion.Server == "" {
		return 0, nil
	}
	return q.force(`(state='held' OR state='pending' AND force=0)`, 1)
}

func (q *Queue) force(where string, batch int, args ...any) (int, error) {
	where += ` AND note_id NOT IN (SELECT note_id FROM notes WHERE locked=1)` // a locked note is left alone
	tx, err := q.db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	if batch == 1 { // what an earlier one did is not counted again
		if _, err := tx.Exec(`UPDATE pages SET batch=0 WHERE state NOT IN ('pending','running')`); err != nil {
			return 0, err
		}
	}
	if _, err := tx.Exec(`INSERT INTO notes (note_id, dirty) SELECT DISTINCT note_id, 1 FROM pages WHERE live=1 AND `+where+` ON CONFLICT (note_id) DO UPDATE SET dirty=1`, args...); err != nil {
		return 0, err
	}
	// Asked for by itself, a page is not part of "convert all" any more, and stopping that does not stop it.
	mark := "batch=0, swept=0"
	if batch == 1 {
		mark = "batch=1, swept=CASE WHEN state='held' THEN 1 ELSE swept END"
	}
	res, err := tx.Exec(`UPDATE pages SET force=1, state='pending', attempts=0, next_try=0, error='', round=1, `+mark+` WHERE live=1 AND `+where, args...)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	q.poke()
	return int(n), nil
}

// StopAll ends "convert all". Pages that it took from being held are held again; those that would have been read anyway
// wait for their note to be left alone, as before. What is being read now is dropped if it is part of it, and what is read
// already stays read. A note is written only when all of its pages are read.
func (q *Queue) StopAll() error {
	tx, err := q.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var note, page string
	err = tx.QueryRow(`SELECT note_id, name FROM pages WHERE batch=1 AND state='running'`).Scan(&note, &page)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	for _, s := range []struct {
		sql  string
		args []any
	}{
		{`UPDATE pages SET state='held', force=0, attempts=0, next_try=0, error='', round=0 WHERE batch=1 AND swept=1 AND state IN ('pending','running')`, nil},
		{`UPDATE pages SET state='pending', force=0, next_try=0, seen_at=? WHERE batch=1 AND state IN ('pending','running')`, []any{q.now().Unix()}},
		{`UPDATE pages SET round=0 WHERE batch=1 AND note_id IN (SELECT note_id FROM pages WHERE state='held' AND live=1)`, nil},
		{`UPDATE pages SET batch=0, swept=0 WHERE batch=1`, nil},
	} {
		if _, err := tx.Exec(s.sql, s.args...); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	// Only now: a reading that ends before this finds that its page is not running any more, and is dropped.
	q.mu.Lock()
	if page != "" && q.nowID == note && q.now1 == page && q.cancel != nil {
		q.cancel()
	}
	q.mu.Unlock()
	q.poke()
	return nil
}

// Later stops the reading of a note, for a person who is writing in it. It is read once it has been left alone for the idle
// time, counted from now. Pages read already are not read again.
func (q *Queue) Later(noteID string) error {
	q.mu.Lock()
	if q.nowID == noteID && q.cancel != nil {
		q.cancel()
	}
	q.mu.Unlock()
	if err := q.later(noteID); err != nil {
		return err
	}
	q.poke()
	return nil
}

func (q *Queue) later(noteID string) error {
	_, err := q.db.Exec(`UPDATE pages SET state='pending', force=0, next_try=0, batch=0, swept=0, seen_at=? WHERE note_id=? AND state IN ('pending','running')`, q.now().Unix(), noteID)
	return err
}

// Progress is how far the reading of something is. Pages that failed count as done.
type Progress struct {
	Reader bool `json:"reader"` // whether one is set
	// Converting is whether it is being read now or is next: not while it waits to be left alone.
	Converting bool `json:"converting"`
	Waiting    bool `json:"waiting"` // it is to be read, later
	Done       int  `json:"done"`
	Total      int  `json:"total"`
	Failed     int  `json:"failed"`
	// Retrying: the reader gave no answer (or no good one) for a page, which is tried again by itself.
	Retrying bool `json:"retrying,omitempty"`
	// Held, for all notes only, is how many notebooks have never been read and will not be by themselves.
	Held int `json:"held,omitempty"`
	// Locked: the person told the AI to leave this note alone, so nothing is read or written until they unlock it.
	Locked bool `json:"locked,omitempty"`
	// Current, for all notes only, is the title of the notebook being read now, if one is.
	Current string `json:"current,omitempty"`
	// Linking, for all notes only: "find related notes now" is on; LinkWaiting is how many pairs wait to be looked at.
	Linking     bool `json:"linking,omitempty"`
	LinkWaiting int  `json:"link_waiting,omitempty"`
	// LinkTrouble, for all notes only: why the last linking pass failed, so Settings can say so.
	LinkTrouble string `json:"link_trouble,omitempty"`
	// Profile is the kind of notebook the person chose for it ("" means the default; aiqueue.Profiles lists them).
	Pinned  bool   `json:"pinned,omitempty"` // the person took charge of where it lives, so the AI never moves it
	Profile string `json:"profile,omitempty"`
}

// EffectiveProfile is the profile a note is read with: its own, else the default from settings (the PDF one for a
// notebook made from a PDF), else "page" ("slides" for a PDF).
func (q *Queue) EffectiveProfile(noteID string, pdf bool) string {
	var own string
	q.db.QueryRow(`SELECT profile FROM notes WHERE note_id=?`, noteID).Scan(&own)
	ai := q.ai()
	def, fallback := ai.DefaultProfile, Profiles[0]
	var preset string // a PDF notebook's preset's kind, between its own and the default (DESIGN.md, "PDF presets")
	if pdf {
		def, fallback = ai.DefaultPDFProfile, "slides"
		if g, err := q.v.Get(noteID); err == nil {
			if _, id := q.noteInfo(g); id != "" {
				if p, ok := ai.Preset(id); ok {
					preset = p.Kind
				}
			}
		}
	}
	for _, c := range []string{own, preset, def} {
		if validProfile(c) {
			return c
		}
	}
	return fallback
}

func validProfile(p string) bool {
	for _, c := range Profiles {
		if p == c {
			return true
		}
	}
	return false
}

// SetProfile chooses how a note is read; "" goes back to the default. It applies to the next page read, and does not
// have pages already read read again.
func (q *Queue) SetProfile(noteID, profile string) error {
	if profile != "" && !validProfile(profile) {
		return errors.New("unknown profile " + profile)
	}
	_, err := q.db.Exec(`INSERT INTO notes (note_id, profile) VALUES (?, ?) ON CONFLICT (note_id) DO UPDATE SET profile=excluded.profile`, noteID, profile)
	return err
}

// Locked is whether the AI is told to leave a note alone.
func (q *Queue) Locked(noteID string) (bool, error) {
	var n int
	err := q.db.QueryRow(`SELECT coalesce(max(locked), 0) FROM notes WHERE note_id=?`, noteID).Scan(&n)
	return n == 1, err
}

// lockedNotes is every locked note, for a pass over the whole vault.
func (q *Queue) lockedNotes() (map[string]bool, error) {
	return q.ids(`SELECT note_id FROM notes WHERE locked=1`)
}

// ids is the set of notes a query gives, one ID a row.
func (q *Queue) ids(query string) (map[string]bool, error) {
	rows, err := q.db.Query(query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

// SetLocked locks or unlocks a note. Unlocking pokes the loop, so what waited is written or read at once.
func (q *Queue) SetLocked(noteID string, locked bool) error {
	if _, err := q.db.Exec(`INSERT INTO notes (note_id, locked, dirty) VALUES (?, ?, ?) ON CONFLICT (note_id) DO UPDATE SET locked=excluded.locked, dirty=CASE WHEN excluded.locked=0 THEN 1 ELSE dirty END`, noteID, b2i(locked), 0); err != nil {
		return err
	}
	q.poke()
	return nil
}

// NoteProgress is the progress of one note.
func (q *Queue) NoteProgress(noteID string) (Progress, error) {
	ai := q.ai()
	p := Progress{Reader: ai.Conversion.Server != ""}
	now := q.now().Unix()
	var left, due int
	err := q.db.QueryRow(`SELECT
		coalesce(sum(round), 0),
		coalesce(sum(state IN ('pending','running') AND round=1), 0),
		coalesce(sum(state='running' OR state='pending' AND next_try<=?1 AND (force=1 OR
			(SELECT max(seen_at) FROM pages WHERE note_id=?3 AND live=1)+?2<=?1)), 0),
		coalesce(sum(state='failed'), 0),
		coalesce(sum(state='pending' AND attempts>0), 0) > 0
		FROM pages WHERE note_id=?3 AND live=1`, now, int64(ai.Idle()/time.Second), noteID).Scan(&p.Total, &left, &due, &p.Failed, &p.Retrying)
	p.Done = p.Total - left
	p.Converting = p.Reader && due > 0
	if err == nil && p.Reader && p.Total > 0 && left == 0 { // read, and about to be written: it is not over until the text is there
		var ready bool
		err = q.db.QueryRow(`SELECT EXISTS (SELECT 1 FROM notes WHERE note_id=?1 AND dirty=1)
			AND EXISTS (SELECT 1 FROM pages WHERE note_id=?1 AND live=1 AND done_version<>'')
			AND NOT EXISTS (SELECT 1 FROM pages WHERE note_id=?1 AND live=1 AND state NOT IN ('done','failed'))`, noteID).Scan(&ready)
		if g, gerr := q.v.Get(noteID); ready && gerr == nil && !g.Conflict { // a conflict holds the writing up for as long as it takes
			p.Converting = true
		}
	}
	p.Waiting = p.Reader && left > 0 && due == 0
	if err != nil {
		return p, err
	}
	p.Pinned, _ = q.Pinned(noteID)
	q.db.QueryRow(`SELECT profile FROM notes WHERE note_id=?`, noteID).Scan(&p.Profile)
	if p.Locked, err = q.Locked(noteID); p.Locked {
		p.Converting, p.Waiting = false, false
	}
	return p, err
}

// AllProgress is the progress of "convert all", and how much there is for it to do.
func (q *Queue) AllProgress() (Progress, error) {
	p := Progress{Reader: q.ai().Conversion.Server != ""}
	if err := q.Scan(); err != nil {
		return p, err
	}
	var left int
	err := q.db.QueryRow(`SELECT coalesce(sum(batch), 0),
		coalesce(sum(batch=1 AND state IN ('pending','running')), 0),
		coalesce(sum(batch=1 AND state='failed'), 0),
		count(DISTINCT CASE WHEN state='held' THEN note_id END),
		coalesce(sum(batch=1 AND state='pending' AND attempts>0), 0) > 0 FROM pages WHERE live=1`).Scan(&p.Total, &left, &p.Failed, &p.Held, &p.Retrying)
	p.Done = p.Total - left
	p.Converting = p.Reader && left > 0
	p.Linking, p.LinkWaiting, p.LinkTrouble = q.Forced(), q.LinkWaiting(), q.LinkTrouble()
	if err == nil && p.Converting {
		var id string
		if q.db.QueryRow(`SELECT note_id FROM pages WHERE state='running' AND live=1 LIMIT 1`).Scan(&id) == nil {
			if g, gerr := q.v.Get(id); gerr == nil {
				p.Current = strings.TrimSuffix(path.Base(g.Dir), ".ink")
			}
		}
	}
	return p, err
}

// manual is whether a PDF notebook's preset says to read it only when asked.
func (q *Queue) manual(g vault.Group) bool {
	_, id := q.noteInfo(g)
	if id == "" {
		return false
	}
	p, ok := q.ai().Preset(id)
	return ok && p.Manual
}
