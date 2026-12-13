package mobile

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"styli/core/internal/aiqueue"
	"styli/core/internal/syncdev"
)

// A path's overview (DESIGN.md, Nexus paths), written by the atrium's reader when the person taps "Write an
// overview". The tablet saves it into the path with SavePath.

// overviewWait bounds one overview: the atrium's reader can be a slow local model.
const overviewWait = 3 * time.Minute

// PathOverviewJSON has the atrium's reader write the overview of a path whose stops are idsJSON (a JSON array of note
// IDs, in order) and gives {"text","made","skip"}: made is the tag of the notes' text it was written from, skip the
// stops it left out (locked from the AI, or notebooks not read yet). The newest strokes are synced first. Its errors
// say why in plain words. It must not be called on the UI thread.
func (c *Core) PathOverviewJSON(idsJSON string) (string, error) {
	var ids []string
	if err := json.Unmarshal([]byte(idsJSON), &ids); err != nil || len(ids) == 0 || len(ids) > aiqueue.MaxPathNotes {
		return "", errors.New("a path's overview is of 1 to 60 notes")
	}
	c.mu.Lock()
	e := c.engine
	c.mu.Unlock()
	if e == nil {
		return "", errors.New("pair this device with an atrium to write overviews")
	}
	if err := c.settle(); err != nil {
		return "", err
	}
	if err := c.SyncNow(); err != nil { // the atrium writes from its copy, so it needs the newest text
		return "", errors.New("the newest changes could not be sent to the atrium; try again in a moment")
	}
	ctx, cancel := context.WithTimeout(context.Background(), overviewWait)
	defer cancel()
	b, err := e.PathOverview(ctx, ids)
	if err != nil {
		return "", overviewPlain(err)
	}
	return string(b), nil
}

// overviewPlain puts why no overview came into words, as the web screens say it.
func overviewPlain(err error) error {
	switch {
	case errors.Is(err, syncdev.ErrNoReader):
		return errors.New("set up a reader on the atrium, in Settings, AI, to write overviews")
	case syncdev.OverviewRefusal(err) == "nothing_to_read":
		return errors.New("none of these notes can go to the reader: they're locked from the AI, or notebooks not read yet")
	case syncdev.OverviewRefusal(err) == "no_text":
		return errors.New("one of these notebooks hasn't been read yet; convert it first")
	case errors.Is(err, syncdev.ErrOldAtrium):
		return errors.New("update Styli on the atrium to write overviews from here")
	case errors.Is(err, syncdev.ErrUnreachable):
		return errors.New("the atrium couldn't be reached; try again when it's on")
	case errors.Is(err, context.DeadlineExceeded):
		return errors.New("the reader took too long; try again, or with fewer notes")
	}
	return err
}
