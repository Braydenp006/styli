package aiqueue

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"styli/core/internal/nexusmap"
	"styli/core/internal/reader"
	"styli/core/internal/vault"
)

// Suggested paths (DESIGN.md, Itinerarium, "Suggested paths"). Each topic of the Nexus with a few notes becomes a path
// the person may accept: its notes in date order (or the reader's, with the AI path maker on), and a title, a line about
// it and a note per step from the reader. Suggestions are kept in ai.db, known by their set of notes; nothing is written
// into the vault here. Accepting one is the caller's (it writes an ordinary path file).

const (
	minPathNotes   = 3
	maxPathNotes   = 12
	maxPathTitle   = 60  // runes
	maxPathAbout   = 200 // runes
	maxStepNote    = 200 // runes
	maxStepText    = 300 // bytes of each note the reader is shown
	suggestEvery   = 10 * time.Minute
	initSuggesting = `
CREATE TABLE IF NOT EXISTS path_suggestions (
	key     TEXT PRIMARY KEY, -- topicKey of its notes
	notes   TEXT NOT NULL DEFAULT '', -- the note ids in the path's order, one per line
	title   TEXT NOT NULL DEFAULT '',
	about   TEXT NOT NULL DEFAULT '',
	steps   TEXT NOT NULL DEFAULT '[]', -- JSON array: the note about each step, in order
	state   TEXT NOT NULL DEFAULT 'ready', -- ready, dismissed or accepted
	made_at INTEGER NOT NULL DEFAULT 0);
CREATE TABLE IF NOT EXISTS first_seen (
	note_id TEXT PRIMARY KEY,
	at      INTEGER NOT NULL); -- unix seconds the queue first saw the note: a Markdown note's date for the path order
`
)

// Suggestion is a path the atrium proposes. Steps are in the path's order.
type Suggestion struct {
	Key   string          `json:"key"`
	Title string          `json:"title"`
	About string          `json:"about"`
	Steps []SuggestedStep `json:"steps"`
}

// SuggestedStep is one note of a suggestion and the reader's note about it.
type SuggestedStep struct {
	ID   string `json:"id"`
	Note string `json:"note"`
}

// ErrNoSuggestion: no suggestion has that key.
var ErrNoSuggestion = errors.New("aiqueue: no such suggestion")

// pathCandidates finds the sets of notes a path could be made of: each topic (nexusmap.FindTopics, as the Nexus finds
// them) of minPathNotes or more; a bigger one than maxPathNotes keeps its most linked notes (ties by id). Each set is
// sorted by id.
func pathCandidates(ids []string, edges []Edge) [][]string {
	index := make(map[string]int, len(ids))
	for i, id := range ids {
		index[id] = i
	}
	var ne []nexusmap.Edge
	for _, e := range edges {
		a, okA := index[e.A]
		b, okB := index[e.B]
		if okA && okB && a != b {
			ne = append(ne, nexusmap.Edge{A: a, B: b, Score: float64(e.Score)})
		}
	}
	topics := nexusmap.FindTopics(len(ids), ne, 1)
	members := map[int][]int{}
	for i, t := range topics {
		if t >= 0 {
			members[t] = append(members[t], i)
		}
	}
	inside := make([]int, len(ids)) // links within the note's own topic
	for _, e := range ne {
		if topics[e.A] >= 0 && topics[e.A] == topics[e.B] {
			inside[e.A]++
			inside[e.B]++
		}
	}
	var out [][]string
	for _, m := range members {
		if len(m) < minPathNotes {
			continue
		}
		if len(m) > maxPathNotes {
			slices.SortFunc(m, func(a, b int) int {
				if inside[a] != inside[b] {
					return inside[b] - inside[a]
				}
				return strings.Compare(ids[a], ids[b])
			})
			m = m[:maxPathNotes]
		}
		set := make([]string, len(m))
		for i, n := range m {
			set[i] = ids[n]
		}
		slices.Sort(set)
		out = append(out, set)
	}
	slices.SortFunc(out, func(a, b []string) int { return strings.Compare(a[0], b[0]) })
	return out
}

// mostlyInAPath is whether more than half of set is in one path already; paths lists each path's note ids.
func mostlyInAPath(set []string, paths [][]string) bool {
	for _, p := range paths {
		n := 0
		for _, id := range set {
			if slices.Contains(p, id) {
				n++
			}
		}
		if 2*n > len(set) {
			return true
		}
	}
	return false
}

// byDate orders ids oldest first by when[id], then by title, then by id.
func byDate(ids []string, when map[string]int64, title map[string]string) []string {
	out := slices.Clone(ids)
	slices.SortStableFunc(out, func(a, b string) int {
		switch {
		case when[a] != when[b]:
			if when[a] < when[b] {
				return -1
			}
			return 1
		case title[a] != title[b]:
			return strings.Compare(title[a], title[b])
		}
		return strings.Compare(a, b)
	})
	return out
}

// pathAnswer is what the reader said about a path of n notes: title, about, one note per step (by the number it was
// shown with, from 1), and the order it chose (nil when it gave none that is exactly 1..n).
type pathAnswer struct {
	title, about string
	notes        map[int]string
	order        []int
}

// readPathAnswer reads lines "TITLE: ...", "ABOUT: ...", "<n>: note" and "ORDER: 3, 1, 2". Anything else is ignored;
// a value that is too long, or would not read back in a path file, is dropped.
func readPathAnswer(s string, n int) pathAnswer {
	a := pathAnswer{notes: map[int]string{}}
	for _, line := range strings.Split(s, "\n") {
		k, v, ok := strings.Cut(strings.TrimSpace(line), ":")
		if !ok {
			continue
		}
		k, v = strings.ToUpper(strings.Trim(strings.TrimSpace(k), "*")), cleanLine(v)
		switch k {
		case "TITLE":
			if t := strings.TrimRight(v, "."); t != "" && utf8.RuneCountInString(t) <= maxPathTitle {
				a.title = t
			}
		case "ABOUT":
			if utf8.RuneCountInString(v) <= maxPathAbout {
				a.about = v
			}
		case "ORDER":
			var order []int
			seen := map[int]bool{}
			for _, f := range strings.FieldsFunc(v, func(r rune) bool { return r == ',' || r == ' ' }) {
				i, err := strconv.Atoi(f)
				if err != nil || i < 1 || i > n || seen[i] {
					order = nil
					break
				}
				seen[i] = true
				order = append(order, i)
			}
			if len(order) == n {
				a.order = order
			}
		default:
			if i, err := strconv.Atoi(k); err == nil && i >= 1 && i <= n && v != "" && utf8.RuneCountInString(v) <= maxStepNote {
				a.notes[i] = v
			}
		}
	}
	return a
}

// cleanLine is one line of the reader's answer made safe for a path file: no markup that would read as a link, an
// entry or a comment, and no surrounding quotes.
func cleanLine(s string) string {
	s = strings.Trim(strings.TrimSpace(s), "\"'“”‘’*_` ")
	s = strings.NewReplacer("<!--", "", "-->", "", "[", "", "]", "", "\r", " ", "\t", " ").Replace(s)
	s = strings.Join(strings.Fields(s), " ")
	for i := 0; i < len(s) && s[i] >= '0' && s[i] <= '9'; i++ { // "1. text" would read as an entry
		if i+1 < len(s) && s[i+1] == '.' {
			s = strings.TrimSpace(s[i+2:])
			break
		}
	}
	return s
}

// maxNoteJSON is the most of a notebook's note.json that is read.
const maxNoteJSON = 1 << 20

// noteInfo is what a notebook's note.json says that the queue uses: its own date ("made", milliseconds, given here in
// seconds) and the PDF preset it was added with. Zero values when it has none or it cannot be read.
func (q *Queue) noteInfo(g vault.Group) (made int64, preset string) {
	if g.Dir == "" {
		return 0, ""
	}
	// note.json is a few fields: a symlink or a big file is not one.
	p := filepath.Join(q.v.Root(), filepath.FromSlash(path.Join(g.Dir, "note.json")))
	if fi, err := os.Lstat(p); err != nil || !fi.Mode().IsRegular() || fi.Size() > maxNoteJSON {
		return 0, ""
	}
	f, err := os.Open(p)
	if err != nil {
		return 0, ""
	}
	b, err := io.ReadAll(io.LimitReader(f, maxNoteJSON))
	f.Close()
	if err != nil {
		return 0, ""
	}
	var m struct {
		Made   int64  `json:"made"`
		Preset string `json:"preset"`
	}
	if json.Unmarshal(b, &m) != nil {
		return 0, ""
	}
	return max(m.Made, 0) / 1000, m.Preset
}

// pathsInVault is the note ids of each path (an Itinerarium note) in the vault, found by the marker on the first line.
func (q *Queue) pathsInVault(groups []vault.Group) [][]string {
	var out [][]string
	for _, g := range groups {
		if g.Note == nil || g.Dir != "" {
			continue
		}
		text, _, err := q.v.ReadNote(g.ID)
		if err != nil || !strings.HasPrefix(strings.TrimLeft(string(text), " \t\r\n"), "<!-- styli:itinerarium -->") {
			continue
		}
		var ids []string
		for _, m := range strings.Split(string(text), "<!-- styli:id=")[1:] {
			if id, _, ok := strings.Cut(m, " -->"); ok {
				ids = append(ids, strings.TrimSpace(id))
			}
		}
		out = append(out, ids)
	}
	return out
}

// suggestPaths is one pass: it drops ready suggestions that are no longer a candidate, and makes at most one new one.
// It runs only while linking is on and a reader can word it.
func (q *Queue) suggestPaths(ctx context.Context) error {
	ai := q.set.Hub().AI
	cfg := checker(ai)
	if !ai.LinkerOn || cfg.Server == "" {
		return nil
	}
	groups, err := q.v.List()
	if err != nil {
		return err
	}
	now := q.now().Unix()
	tx, err := q.db.Begin()
	if err != nil {
		return err
	}
	var ids []string
	byID := map[string]vault.Group{}
	for _, g := range groups {
		if g.Dir == "" && g.Note == nil {
			continue
		}
		ids = append(ids, g.ID)
		byID[g.ID] = g
		if _, err := tx.Exec(`INSERT INTO first_seen (note_id, at) VALUES (?, ?) ON CONFLICT (note_id) DO NOTHING`, g.ID, now); err != nil {
			tx.Rollback()
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	edges, err := q.Edges()
	if err != nil {
		return err
	}
	paths := q.pathsInVault(groups)
	var sets [][]string
	for _, set := range pathCandidates(ids, edges) {
		if !mostlyInAPath(set, paths) {
			sets = append(sets, set)
		}
	}
	keep := map[string]bool{}
	for _, set := range sets {
		keep[topicKey(set)] = true
	}
	rows, err := q.db.Query(`SELECT key FROM path_suggestions WHERE state='ready'`)
	if err != nil {
		return err
	}
	var stale []string
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			rows.Close()
			return err
		}
		if !keep[k] {
			stale = append(stale, k)
		}
	}
	if err := rows.Close(); err != nil {
		return err
	}
	for _, k := range stale {
		if _, err := q.db.Exec(`DELETE FROM path_suggestions WHERE key=?`, k); err != nil {
			return err
		}
	}

	for _, set := range sets {
		key := topicKey(set)
		var n int
		if err := q.db.QueryRow(`SELECT count(*) FROM path_suggestions WHERE key=?`, key).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			continue
		}
		when, title := map[string]int64{}, map[string]string{}
		for _, id := range set {
			g := byID[id]
			title[id] = filingTitle(g)
			at, _ := q.noteInfo(g)
			if at == 0 {
				q.db.QueryRow(`SELECT at FROM first_seen WHERE note_id=?`, id).Scan(&at)
			}
			when[id] = at
		}
		order := byDate(set, when, title)

		var b strings.Builder
		for i, id := range order {
			t, text, ok := q.noteText(byID[id])
			if !ok {
				t, text = title[id], ""
			}
			b.WriteString(strconv.Itoa(i+1) + ". Title: " + t + "\n" + clip(text, maxStepText) + "\n\n")
		}
		prompt := promptFor("path")
		if ai.PathOrderByAI {
			prompt += "\n" + promptFor("pathorder")
		}
		answer, err := q.client.Ask(ctx, reader.Config{Server: cfg.Server, Model: cfg.Model, APIKey: cfg.APIKey}, prompt, b.String())
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err // asked again on a later pass
		}
		a := readPathAnswer(answer, len(order))
		notes := make([]string, len(order))
		for i := range order {
			notes[i] = a.notes[i+1]
		}
		if ai.PathOrderByAI && a.order != nil {
			reordered, renoted := make([]string, len(order)), make([]string, len(order))
			for i, n := range a.order {
				reordered[i], renoted[i] = order[n-1], notes[n-1]
			}
			order, notes = reordered, renoted
		}
		if a.title == "" {
			a.title = title[order[0]] // the reader gave none: the first note names it
		}
		steps, _ := json.Marshal(notes)
		_, err = q.db.Exec(`INSERT INTO path_suggestions (key, notes, title, about, steps, state, made_at) VALUES (?,?,?,?,?,'ready',?)`,
			key, strings.Join(order, "\n"), a.title, a.about, string(steps), now)
		return err // one per pass
	}
	return nil
}

// Suggestions is every ready suggestion whose notes are all still in the vault and not locked, newest first.
func (q *Queue) Suggestions() ([]Suggestion, error) {
	rows, err := q.db.Query(`SELECT key, notes, title, about, steps FROM path_suggestions WHERE state='ready' ORDER BY made_at DESC, key`)
	if err != nil {
		return nil, err
	}
	type row struct{ key, notes, title, about, steps string }
	var all []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.key, &r.notes, &r.title, &r.about, &r.steps); err != nil {
			rows.Close()
			return nil, err
		}
		all = append(all, r)
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	out := []Suggestion{}
	for _, r := range all {
		var notes []string
		json.Unmarshal([]byte(r.steps), &notes)
		s := Suggestion{Key: r.key, Title: r.title, About: r.about}
		ok := true
		for i, id := range strings.Split(r.notes, "\n") {
			if _, err := q.v.Get(id); err != nil {
				ok = false
				break
			}
			if locked, err := q.Locked(id); err != nil || locked {
				ok = false
				break
			}
			step := SuggestedStep{ID: id}
			if i < len(notes) {
				step.Note = notes[i]
			}
			s.Steps = append(s.Steps, step)
		}
		if ok {
			out = append(out, s)
		}
	}
	return out, nil
}

// SetSuggestion marks a suggestion "dismissed" (Not now) or "accepted"; either way it is not offered again while its
// set of notes stays the same.
func (q *Queue) SetSuggestion(key, state string) error {
	if state != "dismissed" && state != "accepted" {
		return errors.New("aiqueue: a suggestion is dismissed or accepted")
	}
	res, err := q.db.Exec(`UPDATE path_suggestions SET state=? WHERE key=?`, state, key)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNoSuggestion
	}
	return nil
}

// AddSuggestion stores a ready suggestion as given, known by its notes. Only for other packages' tests: the loop makes
// real ones.
func (q *Queue) AddSuggestion(s Suggestion) (string, error) {
	var ids, notes []string
	for _, st := range s.Steps {
		ids, notes = append(ids, st.ID), append(notes, st.Note)
	}
	steps, _ := json.Marshal(notes)
	key := topicKey(ids)
	_, err := q.db.Exec(`INSERT INTO path_suggestions (key, notes, title, about, steps, state, made_at) VALUES (?,?,?,?,?,'ready',?)`,
		key, strings.Join(ids, "\n"), s.Title, s.About, string(steps), q.now().Unix())
	return key, err
}
