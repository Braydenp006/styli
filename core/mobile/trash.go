package mobile

import (
	"context"
	"encoding/json"
	"errors"
	"path"
	"time"
)

// Deleting a synced Markdown file goes through the core's trash, because the sync protocol's delete markers come from
// it (DESIGN.md, Deletes and trash). The app asks IDForPath first: "" means the core has no record of that file (never
// scanned, so never synced), and the app then uses its own trash as before.

// IDForPath is the ID of the note at rel (a path inside the notes folder, with slashes), or "" if the core has none.
func (c *Core) IDForPath(rel string) (string, error) {
	if _, _, err := c.v.Rescan(); err != nil {
		return "", err
	}
	gs, err := c.v.List()
	if err != nil {
		return "", err
	}
	for _, g := range gs {
		if g.Note != nil && g.Note.Path == rel {
			return g.ID, nil
		}
	}
	return "", nil
}

// DeleteEverywhere moves the note to this device's trash. The delete reaches the atrium, and through it the other
// devices, on the next sync. Edits not scanned yet are recorded first, so the trashed copy is the one the person saw.
func (c *Core) DeleteEverywhere(id string) error {
	if _, _, err := c.v.Rescan(); err != nil {
		return err
	}
	return c.v.Trash(id)
}

// ClearHere removes the note from this device only, and only if the atrium confirms, now, that it holds exactly this
// version. Otherwise nothing is removed and the error says why, in a sentence for the person.
func (c *Core) ClearHere(id string) error {
	c.mu.Lock()
	e := c.engine
	c.mu.Unlock()
	if e == nil {
		return errors.New("this device is not paired with an atrium yet")
	}
	if _, _, err := c.v.Rescan(); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return e.Clear(ctx, id)
}

type trashedJS struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Path      string `json:"path"`
	Folder    string `json:"folder"`
	DeletedAt string `json:"deleted_at"`
	LocalOnly bool   `json:"local_only"` // removed from this device only: still on the atrium
}

// TrashJSON lists this device's trash as a JSON array of
// {"id","name","path","folder","deleted_at" (RFC3339),"local_only"}. Only notes with a Markdown file are listed.
func (c *Core) TrashJSON() (string, error) {
	ts, err := c.v.ListTrash()
	if err != nil {
		return "", err
	}
	out := []trashedJS{}
	for _, t := range ts {
		if t.Group.Note == nil {
			continue
		}
		p := t.Group.Note.Path
		out = append(out, trashedJS{t.Group.ID, path.Base(p), p, t.Folder, t.DeletedAt.Format(time.RFC3339), t.LocalOnly})
	}
	b, err := json.Marshal(out)
	return string(b), err
}

// RestoreTrashed puts a trashed note back where it was and returns its path. It refuses rather than overwrite a name
// that is taken.
func (c *Core) RestoreTrashed(id string) (string, error) {
	if err := c.v.Restore(id, ""); err != nil {
		return "", err
	}
	g, err := c.v.Get(id)
	if err != nil || g.Note == nil {
		return "", errors.New("restored, but the note's file could not be found")
	}
	return g.Note.Path, nil
}

// DeleteForever destroys one trashed note for good. The app asks the person first.
func (c *Core) DeleteForever(id string) error { return c.v.DeleteForever(id) }
