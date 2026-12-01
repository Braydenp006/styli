package aiqueue

import (
	"fmt"
	"strings"
)

// Assembled is a notebook's Markdown, built from its pages' stored results.
type Assembled struct {
	Markdown string
	// Pending counts pages still waiting for or being read; a caller that wants the finished note waits until it is 0.
	Pending int
	// Failed counts pages whose reading gave up and that have no earlier output to fall back on.
	Failed int
}

// Assemble builds the note for a notebook: each page's result in page order, each under its page marker
// (`<!-- styli:page 2 portrait -->`, as the design says), so the app can show one page at a time.
//
// A page that is waiting, or whose new reading failed, keeps its earlier output until a new one replaces it. A page that
// failed and never had one is a line, `[PAGE n FAILED: ...]`, as in the phase 0b format. A blank page is only its marker.
// shortcut: pages are in file-name order, not in the row and column order the web UI uses for PDF pages; revisit with PDF
// profiles. A page the reader cut off is only warned about in the feed, not marked in the note.
func (q *Queue) Assemble(noteID string) (Assembled, error) {
	rows, err := q.db.Query(`SELECT state, done_version<>'', result, landscape FROM pages WHERE note_id=? AND live=1 ORDER BY name`, noteID)
	if err != nil {
		return Assembled{}, err
	}
	defer rows.Close()
	var a Assembled
	var b strings.Builder
	for n := 1; rows.Next(); n++ {
		var state, md string
		var have, wide int
		if err := rows.Scan(&state, &have, &md, &wide); err != nil {
			return Assembled{}, err
		}
		shape := "portrait"
		if wide != 0 {
			shape = "landscape"
		}
		fmt.Fprintf(&b, "<!-- styli:page %d %s -->\n\n", n, shape)
		switch {
		case state == "pending" || state == "running":
			a.Pending++
		case state == "failed" && have == 0:
			a.Failed++
			fmt.Fprintf(&b, "[PAGE %d FAILED: the reader could not read it; use Convert now to try again]\n\n", n)
			continue
		}
		if md = strings.TrimSpace(md); md != "" {
			b.WriteString(md + "\n\n")
		}
	}
	if err := rows.Err(); err != nil {
		return Assembled{}, err
	}
	a.Markdown = b.String()
	return a, nil
}
