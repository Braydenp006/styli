package aiqueue

import (
	"fmt"
	"strings"
)

// Assembled is a notebook's Markdown, built from its pages' stored results.
type Assembled struct {
	Parts []Part
	// Pending counts pages still waiting to be read, being read, or held; the note is written once it is 0.
	Pending int
	// Failed counts pages whose reading gave up and that have no earlier output to fall back on.
	Failed int
}

// Markdown is the note the pages make.
func (a Assembled) Markdown() string { return render(a.Parts) }

// Assemble builds the note for a notebook: each page's result in page order, each under its page marker
// (`<!-- styli:page 2 portrait -->`, as the design says), so the app can show one page at a time.
//
// A page that is waiting, or whose new reading failed, keeps its earlier output until a new one replaces it. A page that
// failed and never had one is a line, `[PAGE n FAILED: ...]`, as in the phase 0b format. A blank page is only its marker.
// Pages are in the notebook's grid order (row, then column), as each was when last read; a page not read yet sorts first,
// with no text. A page the reader cut off is only warned about in the feed, not marked in the note.
func (q *Queue) Assemble(noteID string) (Assembled, error) {
	rows, err := q.db.Query(`SELECT name, state, done_version<>'', result, landscape FROM pages WHERE note_id=? AND live=1 ORDER BY grid_row, grid_col, name`, noteID)
	if err != nil {
		return Assembled{}, err
	}
	defer rows.Close()
	var a Assembled
	for n := 1; rows.Next(); n++ {
		var p Part
		var state string
		var have int
		if err := rows.Scan(&p.Name, &state, &have, &p.Text, &p.Wide); err != nil {
			return Assembled{}, err
		}
		p.Text = strings.Trim(p.Text, "\n")
		switch {
		case state == "failed" && have == 0:
			a.Failed++
			p.Text = fmt.Sprintf("[PAGE %d FAILED: the reader could not read it; use Convert now to try again]", n)
		case state != "done" && state != "failed":
			a.Pending++
		}
		a.Parts = append(a.Parts, p)
	}
	return a, rows.Err()
}
