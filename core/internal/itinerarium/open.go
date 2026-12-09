package itinerarium

import (
	"errors"
	"path"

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
}

// Opened is a path as the screens get it.
type Opened struct {
	ID          string  `json:"id"`
	Path        string  `json:"path"` // the path's own file, from the vault root
	Version     string  `json:"version"`
	Conflict    bool    `json:"conflict"`
	Title       string  `json:"title"`
	Description string  `json:"description"`
	Entries     []Shown `json:"entries"`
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

	out := Opened{ID: id, Path: g.Note.Path, Version: ver, Conflict: g.Conflict, Title: p.Title, Description: p.Description, Entries: make([]Shown, 0, len(p.Entries))}
	for i, e := range p.Entries {
		st := Gone
		switch {
		case statuses[i] == Found && w.NotHere[e.ID] != "":
			st = NotHere
		case statuses[i] == Found:
			st = Here
		case e.ID != "":
			// A copy cleared from this device sits in its trash as LocalOnly:
			// not deleted, so never shown as "in the trash".
			if t, err := v.Trashed(e.ID); err == nil && !t.LocalOnly {
				st = Trash
			}
		}
		out.Entries = append(out.Entries, Shown{e.Title, e.Path, e.ID, e.Comment, st})
	}
	return out, nil
}

// Save writes the path id as given, against base, the version the screen
// read: vault.ErrConflict if the file changed since, and nothing is written.
// It refuses a path marked as a conflict (ErrContested), a note that is not a
// path (ErrNotPath), and entries that cannot be written (BadEntry). It
// returns the new version.
func Save(v *vault.Vault, id, title, description string, entries []Shown, base string) (string, error) {
	g, _, _, err := read(v, id)
	if err != nil {
		return "", err
	}
	if g.Conflict {
		return "", ErrContested
	}
	p := Path{Title: title, Description: description}
	for _, e := range entries {
		p.Entries = append(p.Entries, Entry{Title: e.Title, Path: e.Path, ID: e.ID, Comment: e.Comment})
	}
	if err := p.Check(); err != nil {
		return "", BadEntry{err}
	}
	return v.WriteNote(id, []byte(p.String()), base)
}
