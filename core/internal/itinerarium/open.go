package itinerarium

import (
	"errors"
	"path"
	"strings"

	"styli/core/internal/vault"
)

// Opening and saving a path in a vault, shared by the web server and the
// tablet so the two never drift apart. Opening finds each entry's note by ID
// and, when a link has gone stale, saves the fixed links against the version
// it read, so an edit made meanwhile is never overwritten.

// Entry states, as the screens show them.
const (
	Here    = "here"     // on this device
	NotHere = "not_here" // on the atrium only
	Trash   = "trash"    // in the trash: "This note is in the trash", with Restore
	Gone    = "missing"  // not found by ID or link; the entry is kept as written
)

var (
	// ErrNotPath: the note is not an Itinerarium.
	ErrNotPath = errors.New("that note isn't a path")
	// ErrContested: the path is marked as a conflict; its text holds both
	// sides of a clash, which the plain editor settles.
	ErrContested = errors.New("this path was changed on two devices. Settle it in the editor first")
)

// BadEntry is Check's refusal of an entry, from Save.
type BadEntry struct{ Err error }

func (b BadEntry) Error() string { return b.Err.Error() }
func (b BadEntry) Unwrap() error { return b.Err }

// Shown is one entry as the screens get it and send it back.
type Shown struct {
	Title   string `json:"title"`
	Path    string `json:"path"`
	ID      string `json:"id"`
	Comment string `json:"comment"`
	State   string `json:"state,omitempty"`
	Part    string `json:"part,omitempty"` // a piece's part of the note (see Entry)
	Area    string `json:"area,omitempty"`
}

// Opened is a path as the screens get it.
type Opened struct {
	ID          string       `json:"id"`
	Path        string       `json:"path"` // the path's own file, from the vault root
	Version     string       `json:"version"`
	Conflict    bool         `json:"conflict"`
	Title       string       `json:"title"`
	Description string       `json:"description"`
	Entries     []Shown      `json:"entries"`
	Ending      *ShownEnding `json:"ending"` // null when the path has none
	Board       []ShownCard  `json:"board"`
}

// ShownEnding is a path's ending as the screens get it and send it back.
type ShownEnding struct {
	Text  string   `json:"text"` // "" sent back removes the ending
	Made  string   `json:"made,omitempty"`
	Skip  []string `json:"skip,omitempty"`  // stops it leaves out, by note ID
	Extra string   `json:"extra,omitempty"` // marker settings this version does not know; send them back as they came
	// Stale: the stops it covers changed since it was written (a note's text,
	// or a stop added, removed or moved). Only set when every one of them can be
	// read on this device. Never saved.
	Stale bool `json:"stale,omitempty"`
}

// ShownCard is one card of the board as the screens get it and send it back.
// A tied card's x and y are measured from its stop.
type ShownCard struct {
	ID    string  `json:"id"`
	Kind  string  `json:"kind"`
	On    string  `json:"on"`
	X     int     `json:"x"`
	Y     int     `json:"y"`
	Text  string  `json:"text"`
	Items []Item  `json:"items"`
	Notes []Shown `json:"notes"`
	Made  string  `json:"made,omitempty"`
	Extra string  `json:"extra,omitempty"` // header settings this version does not know; send them back as they came
	// Stale: an overview whose notes changed since it was written. Only set
	// when every one of them can be read on this device. Never saved.
	Stale bool `json:"stale,omitempty"`
}

// Where tells Open about notes beyond this device's own records.
type Where struct {
	NotHere  map[string]string                // id -> path of notes on the atrium only
	IDByPath func(p string) (string, bool)    // a note of this device at p (vault-root slash path)
	Logf     func(format string, args ...any) // why a link fix could not be saved
}

// MainPath is where a link to the group points: its note, a notebook's
// folder, or its first file.
func MainPath(g vault.Group) (string, bool) {
	switch {
	case g.Note != nil:
		return g.Note.Path, true
	case g.Dir != "":
		return g.Dir, true
	case len(g.Files) > 0:
		return g.Files[0].Path, true
	}
	return "", false
}

func read(v *vault.Vault, id string) (vault.Group, Path, string, error) {
	g, err := v.Get(id)
	if err != nil {
		return g, Path{}, "", err
	}
	text, ver, err := v.ReadNote(id)
	if err != nil {
		return g, Path{}, "", err
	}
	p, ok := Parse(string(text))
	if !ok {
		return g, p, "", ErrNotPath
	}
	return g, p, ver, nil
}

// Open reads the path id, fixes stale links (saved only when one changed and
// the path is not marked as a conflict), and gives each entry its state.
func Open(v *vault.Vault, id string, w Where) (Opened, error) {
	g, p, ver, err := read(v, id)
	if err != nil {
		return Opened{}, err
	}
	byPath := make(map[string]string, len(w.NotHere))
	for nid, np := range w.NotHere {
		byPath[np] = nid
	}
	look := Lookup{
		// Notes only on the atrium count as found: their links are still right.
		PathOf: func(nid string) (string, bool) {
			if np, ok := w.NotHere[nid]; ok {
				return np, true
			}
			if g, err := v.Get(nid); err == nil {
				return MainPath(g)
			}
			return "", false
		},
		IDOf: func(np string) (string, bool) {
			if w.IDByPath != nil {
				if nid, ok := w.IDByPath(np); ok {
					return nid, true
				}
			}
			nid, ok := byPath[np]
			return nid, ok
		},
	}

	dir := path.Dir(g.Note.Path)
	if dir == "." {
		dir = ""
	}
	before := p.String()
	statuses := p.Resolve(dir, look)
	boardStatuses := p.BoardStatus(dir, look)
	if after := p.String(); after != before && !g.Conflict {
		// Saved against the version read; if it changed meanwhile, the fix
		// waits for the next open.
		switch nv, err := v.WriteNote(id, []byte(after), ver); {
		case err == nil:
			ver = nv
		case errors.Is(err, vault.ErrConflict):
		default:
			if w.Logf != nil {
				w.Logf("itinerarium: fixing links in %s: %v", id, err)
			}
		}
	}

	out := Opened{ID: id, Path: g.Note.Path, Version: ver, Conflict: g.Conflict, Title: p.Title, Description: p.Description,
		Entries: make([]Shown, 0, len(p.Entries)), Board: make([]ShownCard, 0, len(p.Board))}
	state := func(e Entry, s Status) string {
		switch {
		case s == Found && w.NotHere[e.ID] != "":
			return NotHere
		case s == Found:
			return Here
		case e.ID != "":
			// A copy cleared from this device sits in its trash as LocalOnly:
			// not deleted, so never shown as "in the trash".
			if t, err := v.Trashed(e.ID); err == nil && !t.LocalOnly {
				return Trash
			}
		}
		return Gone
	}
	for i, e := range p.Entries {
		out.Entries = append(out.Entries, Shown{Title: e.Title, Path: e.Path, ID: e.ID, Comment: e.Comment, State: state(e, statuses[i])})
	}
	if strings.TrimSpace(p.Ending.Text) != "" {
		se := &ShownEnding{Text: p.Ending.Text, Made: p.Ending.Made, Skip: append([]string{}, p.Ending.Skip...), Extra: p.Ending.Extra}
		if ids := p.EndingNotes(); se.Made != "" && len(ids) > 0 {
			if tag, ok := SourceTag(v, ids); ok && tag != se.Made {
				se.Stale = true
			}
		}
		out.Ending = se
	}
	for i, c := range p.Board {
		sc := ShownCard{ID: c.ID, Kind: c.Kind, On: c.On, X: c.X, Y: c.Y, Text: c.Text,
			Items: append([]Item{}, c.Items...), Notes: make([]Shown, 0, len(c.Notes)), Made: c.Made, Extra: c.Extra}
		ids := make([]string, 0, len(c.Notes))
		for j, n := range c.Notes {
			sc.Notes = append(sc.Notes, Shown{Title: n.Title, Path: n.Path, ID: n.ID, State: state(n, boardStatuses[i][j]), Part: n.Part, Area: n.Area})
			ids = append(ids, n.ID)
		}
		if c.Kind == Overview && c.Made != "" {
			if tag, ok := SourceTag(v, ids); ok && tag != c.Made {
				sc.Stale = true
			}
		}
		out.Board = append(out.Board, sc)
	}
	return out, nil
}

// Save writes the path id as given, against base, the version the screen
// read: vault.ErrConflict if the file changed since, and nothing is written.
// It refuses a path marked as a conflict (ErrContested), a note that is not a
// path (ErrNotPath), and entries or cards that cannot be written (BadEntry).
// board nil keeps the board as the file has it, so a screen that knows nothing
// of the board (an older page, the tablet's list) never drops it; ending nil
// keeps the ending the same way, and an ending with no text removes it. It
// returns the new version.
func Save(v *vault.Vault, id, title, description string, entries []Shown, ending *ShownEnding, board *[]ShownCard, base string) (string, error) {
	g, old, _, err := read(v, id)
	if err != nil {
		return "", err
	}
	if g.Conflict {
		return "", ErrContested
	}
	p := Path{Title: title, Description: description, Ending: old.Ending, Board: old.Board, BoardLead: old.BoardLead}
	if ending != nil {
		p.Ending = Ending{Text: strings.TrimSpace(ending.Text), Made: ending.Made, Skip: ending.Skip, Extra: ending.Extra}
	}
	for _, e := range entries {
		p.Entries = append(p.Entries, Entry{Title: e.Title, Path: e.Path, ID: e.ID, Comment: e.Comment})
	}
	if board != nil {
		p.Board = nil
		for _, sc := range *board {
			c := Card{ID: sc.ID, Kind: sc.Kind, On: sc.On, X: sc.X, Y: sc.Y, Text: sc.Text, Items: sc.Items, Made: sc.Made, Extra: sc.Extra}
			for _, n := range sc.Notes {
				c.Notes = append(c.Notes, Entry{Title: n.Title, Path: n.Path, ID: n.ID, Part: n.Part, Area: n.Area})
			}
			p.Board = append(p.Board, c)
		}
	}
	if err := p.Check(); err != nil {
		return "", BadEntry{err}
	}
	return v.WriteNote(id, []byte(p.String()), base)
}
