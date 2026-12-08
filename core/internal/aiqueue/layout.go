package aiqueue

// Where each note sits on the Nexus map, as the web page last settled it, so the map opens settled instead of
// being laid out again on every visit, and the tone of its topic's colour, so topics keep their colours. Only
// positions and tones: no note text.

// Layout gives each note's saved [x, y, tone] by note id; tone is -1 when it had none.
func (q *Queue) Layout() (map[string][3]float64, error) {
	rows, err := q.db.Query(`SELECT id, x, y, tone FROM nexus_layout`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][3]float64{}
	for rows.Next() {
		var id string
		var p [3]float64
		if err := rows.Scan(&id, &p[0], &p[1], &p[2]); err != nil {
			return nil, err
		}
		out[id] = p
	}
	return out, rows.Err()
}

// SaveLayout replaces the saved layout with pos, so notes that are gone drop out of it.
func (q *Queue) SaveLayout(pos map[string][3]float64) error {
	tx, err := q.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM nexus_layout`); err != nil {
		return err
	}
	st, err := tx.Prepare(`INSERT INTO nexus_layout (id, x, y, tone) VALUES (?, ?, ?, ?)`)
	if err != nil {
		return err
	}
	defer st.Close()
	for id, p := range pos {
		if _, err := st.Exec(id, p[0], p[1], p[2]); err != nil {
			return err
		}
	}
	return tx.Commit()
}
