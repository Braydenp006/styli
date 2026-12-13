package mobile

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"styli/core/internal/paths"
	"styli/core/internal/syncdev"
	"styli/core/internal/vault"
)

// Paths: routes through notes, shown in the Nexus (DESIGN.md, Nexus paths). The opening and saving is the web server's own code
// (paths.Open and Save); this tablet has no index, so it finds paths and notes from the core's records.

type pathListed struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Path     string `json:"path"`
	Modified string `json:"modified"` // RFC3339
	Stops    int    `json:"stops"`
	About    string `json:"about"` // the description's first line
}

// PathsJSON lists the paths on this tablet as a JSON array of {"id","title","path","modified" (RFC3339),"stops",
// "about"}, by title: about is the description's first line. A path that can't be read now is listed with no stops. It must not be called on the UI thread.
func (c *Core) PathsJSON() (string, error) {
	if err := c.settle(); err != nil {
		return "", err
	}
	gs, err := c.v.List()
	if err != nil {
		return "", err
	}
	out := []pathListed{}
	for _, g := range gs {
		if g.Note == nil || !strings.HasSuffix(g.Note.Path, ".md") {
			continue
		}
		title, mod, ok := c.pathHead(g.Note.Path)
		if !ok {
			continue
		}
		if title == "" {
			title = strings.TrimSuffix(path.Base(g.Note.Path), ".md")
		}
		stops, about := 0, ""
		if b, err := os.ReadFile(filepath.Join(c.v.Root(), filepath.FromSlash(g.Note.Path))); err == nil {
			if p, ok := paths.Parse(string(b)); ok {
				stops = len(p.Entries)
				about, _, _ = strings.Cut(strings.TrimSpace(p.Description), "\n")
			}
		}
		out = append(out, pathListed{g.ID, title, g.Note.Path, mod.Format(time.RFC3339), stops, about})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Title != out[j].Title {
			return out[i].Title < out[j].Title
		}
		return out[i].ID < out[j].ID
	})
	b, err := json.Marshal(out)
	return string(b), err
}

// pathHead reads only the top of a note: the marker must be its first non-blank line (the file format puts it
// there), and the title is the first "# " line after it.
func (c *Core) pathHead(rel string) (title string, mod time.Time, ok bool) {
	f, err := os.Open(filepath.Join(c.v.Root(), filepath.FromSlash(rel)))
	if err != nil {
		return "", mod, false
	}
	defer f.Close()
	if st, err := f.Stat(); err == nil {
		mod = st.ModTime()
	}
	sc := bufio.NewScanner(f)
	for n := 0; sc.Scan() && n < 20; n++ {
		line := strings.TrimSpace(sc.Text())
		switch {
		case line == "":
		case !ok && line != paths.Marker:
			return "", mod, false
		case !ok:
			ok = true
		case strings.HasPrefix(line, "# "):
			return strings.TrimSpace(line[2:]), mod, true
		default:
			return "", mod, true
		}
	}
	return "", mod, ok
}

// PathJSON opens the path id: {"id","path","version","conflict","title","description","entries":[{"title","path",
// "id","comment","state"}],"overview":{"text","made","skip","stale"} or null}, state being "here", "not_here", "trash" or "missing". Links to notes that were moved or
// renamed are fixed and saved, unless the path is marked as a conflict. It must not be called on the UI thread.
func (c *Core) PathJSON(id string) (string, error) {
	if err := c.settle(); err != nil {
		return "", err
	}
	gs, err := c.v.List()
	if err != nil {
		return "", err
	}
	byPath := map[string]string{}
	for _, g := range gs {
		if p, ok := paths.MainPath(g); ok {
			byPath[p] = g.ID
		}
		for _, f := range g.Files {
			if _, taken := byPath[f.Path]; !taken {
				byPath[f.Path] = g.ID
			}
		}
	}
	w := paths.Where{Logf: c.logf, IDByPath: func(p string) (string, bool) { id, ok := byPath[p]; return id, ok }}
	if e := c.eng(); e != nil {
		l, err := e.NotHereList()
		if err != nil {
			return "", err
		}
		w.NotHere = make(map[string]string, len(l))
		for _, n := range l {
			w.NotHere[n.ID] = n.Path
		}
	}
	o, err := paths.Open(c.v, id, w)
	if err != nil {
		return "", pathPlain(err)
	}
	b, err := json.Marshal(o)
	return string(b), err
}

// SavePath writes the path id from {"title","description","entries":[{"title","path","id","comment"}],"overview"
// (optional: left out, it is kept as the file has it; an overview with no text removes it),"base"}, base being the
// version PathJSON gave, and returns the new version. The path's own cards are always kept. If the file changed since,
// nothing is written and the error says so. It must not be called on the UI thread.
func (c *Core) SavePath(id, js string) (string, error) {
	var in struct {
		Title       string               `json:"title"`
		Description string               `json:"description"`
		Entries     []paths.Shown        `json:"entries"`
		Overview    *paths.ShownOverview `json:"overview"` // absent or null: the overview is kept as it is
		Base        string               `json:"base"`
	}
	if err := json.Unmarshal([]byte(js), &in); err != nil {
		return "", errors.New("the path could not be read")
	}
	// Edits made in the folder are recorded first, so the version check sees them.
	if err := c.settle(); err != nil {
		return "", err
	}
	ver, err := paths.Save(c.v, id, in.Title, in.Description, in.Entries, in.Overview, in.Base)
	if err != nil {
		return "", pathPlain(err)
	}
	c.Rescan()
	return ver, nil
}

// NewPath makes a new path called title in the Paths folder and returns its ID. It refuses a name that
// is taken. It must not be called on the UI thread.
func (c *Core) NewPath(title string) (string, error) {
	if err := c.settle(); err != nil {
		return "", err
	}
	g, err := paths.Create(c.v, title, "", nil, false)
	if err != nil {
		return "", pathPlain(err)
	}
	c.Rescan()
	return g.ID, nil
}

// pathPlain puts the vault's refusals into words for the person.
func pathPlain(err error) error {
	switch {
	case errors.Is(err, vault.ErrConflict):
		return errors.New("this path changed since it was opened; open it again")
	case errors.Is(err, vault.ErrExists), errors.Is(err, vault.ErrHasNote):
		return errors.New("a path with that name is already there")
	case errors.Is(err, vault.ErrNotFound), errors.Is(err, vault.ErrNoNote):
		return errors.New("that path wasn't found")
	}
	return plain(err)
}

// SuggestedJSON is the paths the atrium suggests: {"suggested":[{"key","title","about","steps":[{"id","title","path",
// "note"}]}]}, path being the note's path on the atrium. An unpaired tablet, or an atrium that cannot be reached or
// suggests none, gives an error or an empty list. It must not be called on the UI thread.
func (c *Core) SuggestedJSON() (string, error) {
	return c.asks(func(e *syncdev.Engine, ctx context.Context) ([]byte, error) { return e.Suggested(ctx) })
}

// DismissSuggested is Not now: the atrium does not offer that suggestion again while its notes stay the same.
func (c *Core) DismissSuggested(key string) error {
	_, err := c.asks(func(e *syncdev.Engine, ctx context.Context) ([]byte, error) {
		return nil, e.MarkSuggested(ctx, key, "dismissed")
	})
	return err
}

// AcceptSuggested makes the suggested path here, as an ordinary path in the Paths folder (a free name), tells the
// atrium, and returns the new path's ID. Its notes need not be on this tablet. It must not be called on the UI thread.
func (c *Core) AcceptSuggested(key string) (string, error) {
	js, err := c.SuggestedJSON()
	if err != nil {
		return "", err
	}
	var in struct {
		Suggested []struct {
			Key, Title, About string
			Steps             []struct{ ID, Title, Path, Note string }
		}
	}
	if err := json.Unmarshal([]byte(js), &in); err != nil {
		return "", errors.New("the atrium's answer could not be read")
	}
	for _, sg := range in.Suggested {
		if sg.Key != key {
			continue
		}
		var steps []paths.Step
		for _, st := range sg.Steps {
			steps = append(steps, paths.Step{Title: st.Title, Target: st.Path, ID: st.ID, Comment: st.Note})
		}
		if err := c.settle(); err != nil {
			return "", err
		}
		g, err := paths.Create(c.v, sg.Title, sg.About, steps, true)
		if err != nil {
			return "", pathPlain(err)
		}
		c.Rescan()
		if _, err := c.asks(func(e *syncdev.Engine, ctx context.Context) ([]byte, error) {
			return nil, e.MarkSuggested(ctx, key, "accepted")
		}); err != nil {
			c.logf("paths: telling the atrium suggestion %s was made: %v", key, err) // the path is made; it may be offered again
		}
		return g.ID, nil
	}
	return "", errors.New("that suggestion is no longer there")
}
