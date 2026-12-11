package mobile

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"styli/core/internal/aiqueue"
	"styli/core/internal/itinerarium"
	"styli/core/internal/syncdev"
)

// The board's piece and overview cards (DESIGN.md, Itinerarium). A piece's part of a note is read here, from this
// tablet's own copy of the note; an overview is written by the atrium's reader.

// NoteHeadingsJSON gives {"headings":[{"level","text"}]}, the headings of the typed note id in order, for a piece card
// to pick from. It must not be called on the UI thread.
func (c *Core) NoteHeadingsJSON(id string) (string, error) {
	b, err := itinerarium.NoteText(c.v, id)
	if err != nil {
		return "", itinPlain(err)
	}
	hs := itinerarium.Headings(string(b))
	if hs == nil {
		hs = []itinerarium.Heading{}
	}
	out, err := json.Marshal(map[string]any{"headings": hs})
	return string(out), err
}

// NoteSectionJSON gives {"found":true,"text":"..."}, the Markdown under heading in the note id as it is now, or
// {"found":false} once the heading is gone. It must not be called on the UI thread.
func (c *Core) NoteSectionJSON(id, heading string) (string, error) {
	b, err := itinerarium.NoteText(c.v, id)
	if err != nil {
		return "", itinPlain(err)
	}
	text, ok := itinerarium.Section(string(b), heading)
	ans := map[string]any{"found": ok}
	if ok {
		ans["text"] = text
	}
	out, err := json.Marshal(ans)
	return string(out), err
}

// overviewWait bounds one overview: the atrium's reader can be a slow local model.
const overviewWait = 3 * time.Minute

// ItinOverviewJSON has the atrium's reader write an overview of the notes in idsJSON (a JSON array of note IDs) and
// gives {"text","made"}, made being the tag of the notes' text it was written from. The newest strokes are synced
// first. Its errors say why in plain words. It must not be called on the UI thread.
func (c *Core) ItinOverviewJSON(idsJSON string) (string, error) {
	var ids []string
	if err := json.Unmarshal([]byte(idsJSON), &ids); err != nil || len(ids) == 0 || len(ids) > aiqueue.MaxOverviewNotes {
		return "", errors.New("an overview is of 1 to 12 notes")
	}
	c.mu.Lock()
	e := c.engine
	c.mu.Unlock()
	if e == nil {
		return "", errors.New("pair this tablet with an atrium to write overviews")
	}
	if err := c.settle(); err != nil {
		return "", err
	}
	if err := c.SyncNow(); err != nil { // the atrium writes from its copy, so it needs the newest text
		return "", errors.New("the newest changes could not be sent to the atrium; try again in a moment")
	}
	ctx, cancel := context.WithTimeout(context.Background(), overviewWait)
	defer cancel()
	b, err := e.Overview(ctx, ids)
	if err != nil {
		return "", overviewPlain(err)
	}
	return string(b), nil
}

// overviewPlain puts why an overview was not written into words, as the web screens say it.
func overviewPlain(err error) error {
	switch {
	case errors.Is(err, syncdev.ErrNoReader):
		return errors.New("set up a reader on the atrium, in Settings, AI, to write overviews")
	case syncdev.OverviewRefusal(err) == "locked":
		return errors.New("one of these notes is locked from the AI, so it isn't sent to the reader")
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
