package mobile

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"styli/core/internal/syncdev"
	"styli/core/internal/vault"
)

// Notes whose files were all removed from the notes folder outside the app. The core never deletes them by itself
// (DESIGN.md, "Deleted outside the app"): the person gets one back from the atrium or deletes it everywhere.

type missingJS struct {
	ID    string   `json:"id"`
	Paths []string `json:"paths"`
}

// MissingJSON lists the notes with every file gone from the notes folder: [{"id","paths":[..]}]. A note with only
// some files gone is not listed (it syncs, or waits, as usual). It must not be called on the UI thread.
func (c *Core) MissingJSON() (string, error) {
	if err := c.settle(); err != nil {
		return "", err
	}
	ms, err := c.v.Missing()
	if err != nil {
		return "", err
	}
	out := []missingJS{}
	for _, m := range ms {
		if all, err := c.v.AllMissing(m.ID); err == nil && all {
			out = append(out, missingJS{m.ID, m.Paths})
		}
	}
	b, err := json.Marshal(out)
	return string(b), err
}

// GetBack brings a missing note back from the atrium: it comes down on the sync this starts. The error says why not
// (out of reach, deleted everywhere, never synced, its files are here). It must not be called on the UI thread.
func (c *Core) GetBack(id string) error {
	e := c.eng()
	if e == nil {
		return errors.New("this device is not paired with an atrium yet")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if err := e.GetBack(ctx, id); err != nil {
		if errors.Is(err, syncdev.ErrUnreachable) {
			return errors.New("the atrium could not be reached; try again when it can be")
		}
		return plain(err)
	}
	c.bg.Add(1)
	go func() {
		defer c.bg.Done()
		if err := c.SyncNow(); err != nil {
			c.logf("sync: bringing back a missing note: %v", err)
		}
	}()
	return nil
}

// DeleteMissing deletes a missing note everywhere: its record goes to this device's trash, and the delete reaches the
// atrium on the next sync. An edit made on another device meanwhile is kept there. It must not be called on the UI
// thread.
func (c *Core) DeleteMissing(id string) error {
	if err := c.settle(); err != nil {
		return err
	}
	g, err := c.v.Get(id)
	if err != nil {
		return err
	}
	err = c.v.TrashMissing(id, g.Rev)
	switch {
	case errors.Is(err, vault.ErrNotMissing):
		return errors.New("its files are here again, so it is no longer missing")
	case errors.Is(err, vault.ErrConflict):
		return errBusy
	}
	return plain(err)
}
