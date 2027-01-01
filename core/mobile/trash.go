package mobile

import (
	"context"
	"encoding/json"
	"errors"
	"path"
	"time"

	"styli/core/internal/vault"
)

// Deleting a synced note (a Markdown file, or a notebook's folder) goes through the core's trash, because the sync protocol's delete markers come from
// it (DESIGN.md, Deletes and trash). The app asks IDForPath first: "" means the core has no record of it (never
// scanned, so never synced), and the app then uses its own trash as before.

// IDForPath is the ID of the note at rel (a path inside the notes folder, with slashes), or "" if the core has none.
func (c *Core) IDForPath(rel string) (string, error) {
	if err := c.settle(); err != nil {
		return "", err
	}
	id, _ := c.v.IDForPath(rel)
	return id, nil
}

// NoteIDsJSON is IDForPath for every note at once: {"path":"id"}, each note's path and each notebook's folder. Screens
// that need the ID of many files ask this once: IDForPath settles the whole folder on every call. This one only looks.
func (c *Core) NoteIDsJSON() (string, error) {
	if err := c.look(); err != nil {
		return "", err
	}
	gs, err := c.v.List()
	if err != nil {
		return "", err
	}
	out := map[string]string{}
	for _, g := range gs {
		if g.Dir != "" {
			out[g.Dir] = g.ID
		}
		if g.Note != nil {
			out[g.Note.Path] = g.ID
		}
	}
	b, err := json.Marshal(out)
	return string(b), err
}

// DeleteEverywhere moves the note to this device's trash. The delete reaches the atrium, and through it the other
// devices, on the next sync. Edits not scanned yet are recorded first, so the trashed copy is the one the person saw.
func (c *Core) DeleteEverywhere(id string) error {
	if err := c.settle(); err != nil {
		return err
	}
	g, err := c.v.Get(id)
	if err != nil {
		return err
	}
	err = c.v.TrashEverywhereIfVerified(id, g.Rev)
	if errors.Is(err, vault.ErrConflict) {
		return errBusy
	}
	return plain(err)
}

// plain puts what the app's own lock refused into words for the person.
func plain(err error) error {
	if errors.Is(err, vault.ErrInUse) {
		return errors.New("it is open, or still being saved; try again in a moment")
	}
	return err
}

var errBusy = errors.New("a file in the folder is still being written; try again in a moment")

// settle scans until nothing is too fresh to read (see vault.Settle), so the records match what is on disk.
func (c *Core) settle() error {
	for range 4 {
		_, pending, err := c.v.Rescan()
		if err != nil || !pending {
			return err
		}
		time.Sleep(vault.Settle + 50*time.Millisecond)
	}
	return errBusy
}

// look scans once, for calls that only read: a file still too fresh to read shows at the next look. Waiting for it, as
// settle does before a change, held a page up for two seconds after any save, and for as long as notes kept arriving.
func (c *Core) look() error {
	_, _, err := c.v.Rescan()
	return err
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
	if err := c.settle(); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return plain(e.Clear(ctx, id))
}

type trashedJS struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Path      string `json:"path"`
	Folder    string `json:"folder"`
	DeletedAt string `json:"deleted_at"`
	Dir       string `json:"dir"`        // a notebook's folder in the trash, inside the notes folder; "" for a Markdown file
	LocalOnly bool   `json:"local_only"` // removed from this device only: still on the atrium
}

// TrashJSON lists this device's trash as a JSON array of
// {"id","name","path","folder","dir","deleted_at" (RFC3339),"local_only"}. Only Markdown notes and notebooks are listed.
func (c *Core) TrashJSON() (string, error) {
	ts, err := c.v.ListTrash()
	if err != nil {
		return "", err
	}
	out := []trashedJS{}
	for _, t := range ts {
		var p, dir string
		switch {
		case t.Group.Dir != "":
			p = t.Group.Dir
			dir = c.v.TrashedDir(t.Group)
		case t.Group.Note != nil:
			p = t.Group.Note.Path
		default:
			continue
		}
		out = append(out, trashedJS{t.Group.ID, path.Base(p), p, t.Folder, t.DeletedAt.Format(time.RFC3339), dir, t.LocalOnly})
	}
	b, err := json.Marshal(out)
	return string(b), err
}

// RestoreTrashed puts a trashed note back where it was and returns its path (a notebook's folder). It refuses rather than overwrite a name
// that is taken.
func (c *Core) RestoreTrashed(id string) (string, error) {
	if err := c.v.Restore(id, ""); err != nil {
		return "", plain(err)
	}
	g, err := c.v.Get(id)
	if err == nil && g.Dir != "" {
		return g.Dir, nil
	}
	if err != nil || g.Note == nil {
		return "", errors.New("restored, but the note's file could not be found")
	}
	return g.Note.Path, nil
}

// DeleteForever destroys one trashed note for good. The app asks the person first.
func (c *Core) DeleteForever(id string) error { return c.v.DeleteForever(id) }
