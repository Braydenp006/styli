package mobile

import (
	"context"
	"encoding/json"
	"errors"

	"styli/core/internal/aiqueue"
	"styli/core/internal/syncdev"
)

// A path's ending and its quizzes (DESIGN.md, Itinerarium), written by the atrium's reader when the person asks. The
// tablet saves an ending into the path with SaveItinerarium; a quiz is never saved.

// ItinEndingJSON has the atrium's reader write the ending of a path whose stops are idsJSON (a JSON array of note IDs,
// in order) and gives {"text","made","skip"}: made is the tag of the notes' text it was written from, skip the stops it
// left out (locked from the AI, or notebooks not read yet). The newest strokes are synced first. Its errors say why in
// plain words. It must not be called on the UI thread.
func (c *Core) ItinEndingJSON(idsJSON string) (string, error) {
	ids, e, err := c.pathAsk(idsJSON, "endings")
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(context.Background(), overviewWait)
	defer cancel()
	b, err := e.Ending(ctx, ids)
	if err != nil {
		return "", pathEndPlain(err, "endings")
	}
	return string(b), nil
}

// ItinQuizJSON has the atrium's reader write a quiz on the stops idsJSON (in order), focus being the stop the person is
// at ("" at the ending), and gives {"questions":[{"question","choices","answer","why","note"}],"skip"}. As
// ItinEndingJSON, it syncs first, answers its errors in words and must not be called on the UI thread.
func (c *Core) ItinQuizJSON(idsJSON, focus string) (string, error) {
	ids, e, err := c.pathAsk(idsJSON, "quizzes")
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(context.Background(), overviewWait)
	defer cancel()
	b, err := e.Quiz(ctx, ids, focus)
	if err != nil {
		return "", pathEndPlain(err, "quizzes")
	}
	return string(b), nil
}

// pathAsk reads the stops and readies the atrium: paired, and sent this tablet's newest changes.
func (c *Core) pathAsk(idsJSON, what string) ([]string, *syncdev.Engine, error) {
	var ids []string
	if err := json.Unmarshal([]byte(idsJSON), &ids); err != nil || len(ids) == 0 || len(ids) > aiqueue.MaxPathNotes {
		return nil, nil, errors.New("a path's ending or quiz is of 1 to 60 notes")
	}
	c.mu.Lock()
	e := c.engine
	c.mu.Unlock()
	if e == nil {
		return nil, nil, errors.New("pair this tablet with an atrium to write " + what)
	}
	if err := c.settle(); err != nil {
		return nil, nil, err
	}
	if err := c.SyncNow(); err != nil { // the atrium writes from its copy, so it needs the newest text
		return nil, nil, errors.New("the newest changes could not be sent to the atrium; try again in a moment")
	}
	return ids, e, nil
}

// pathEndPlain puts why no ending or quiz came into words, as the web screens say it.
func pathEndPlain(err error, what string) error {
	switch {
	case syncdev.OverviewRefusal(err) == "nothing_to_read":
		return errors.New("none of these notes can go to the reader: they're locked from the AI, or notebooks not read yet")
	case syncdev.OverviewRefusal(err) == "bad_quiz":
		return errors.New("the reader's answer couldn't be made into a quiz; try again")
	case errors.Is(err, syncdev.ErrNoReader):
		return errors.New("set up a reader on the atrium, in Settings, AI, to write " + what)
	case errors.Is(err, syncdev.ErrOldAtrium):
		return errors.New("update Styli on the atrium to write " + what + " from here")
	}
	return overviewPlain(err)
}
