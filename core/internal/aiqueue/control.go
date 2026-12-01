package aiqueue

import "time"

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
	if q.set.Hub().AI.Conversion.Server == "" {
		return 0, nil
	}
	return q.force(`note_id=? AND state IN ('pending','held','failed')`, 0, noteID)
}

// ConvertAll has every page that is not read yet read now, and returns how many there are.
func (q *Queue) ConvertAll() (int, error) {
	if err := q.Scan(); err != nil {
		return 0, err
	}
	if q.set.Hub().AI.Conversion.Server == "" {
		return 0, nil
	}
	return q.force(`state IN ('pending','held')`, 1)
}

func (q *Queue) force(where string, batch int, args ...any) (int, error) {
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
	res, err := tx.Exec(`UPDATE pages SET force=1, state='pending', attempts=0, next_try=0, error='', round=1, batch=max(batch,`+[]string{"0", "1"}[batch]+`) WHERE live=1 AND `+where, args...)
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
	_, err := q.db.Exec(`UPDATE pages SET state='pending', force=0, next_try=0, batch=0, seen_at=? WHERE note_id=? AND state IN ('pending','running')`, q.now().Unix(), noteID)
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
	// Held, for all notes only, is how many notebooks have never been read and will not be by themselves.
	Held int `json:"held,omitempty"`
}

// NoteProgress is the progress of one note.
func (q *Queue) NoteProgress(noteID string) (Progress, error) {
	ai := q.set.Hub().AI
	p := Progress{Reader: ai.Conversion.Server != ""}
	now := q.now().Unix()
	var left, due int
	err := q.db.QueryRow(`SELECT
		coalesce(sum(round), 0),
		coalesce(sum(state IN ('pending','running') AND round=1), 0),
		coalesce(sum(state='running' OR state='pending' AND next_try<=?1 AND (force=1 OR
			(SELECT max(seen_at) FROM pages WHERE note_id=?3 AND live=1)+?2<=?1)), 0),
		coalesce(sum(state='failed'), 0)
		FROM pages WHERE note_id=?3 AND live=1`, now, int64(ai.Idle()/time.Second), noteID).Scan(&p.Total, &left, &due, &p.Failed)
	p.Done = p.Total - left
	p.Converting = p.Reader && due > 0
	p.Waiting = p.Reader && left > 0 && due == 0
	return p, err
}

// AllProgress is the progress of "convert all", and how much there is for it to do.
func (q *Queue) AllProgress() (Progress, error) {
	p := Progress{Reader: q.set.Hub().AI.Conversion.Server != ""}
	if err := q.Scan(); err != nil {
		return p, err
	}
	var left int
	err := q.db.QueryRow(`SELECT coalesce(sum(batch), 0),
		coalesce(sum(batch=1 AND state IN ('pending','running')), 0),
		coalesce(sum(batch=1 AND state='failed'), 0),
		count(DISTINCT CASE WHEN state='held' THEN note_id END) FROM pages WHERE live=1`).Scan(&p.Total, &left, &p.Failed, &p.Held)
	p.Done = p.Total - left
	p.Converting = p.Reader && left > 0
	return p, err
}
