package mobile

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"styli/core/internal/syncdev"
)

// Converting a notebook: the atrium's reader does it, and the Markdown comes back by sync, into the notebook's folder under
// the folder's name. A notebook that is open gets it once it is closed.

func (c *Core) asks(do func(e *syncdev.Engine, ctx context.Context) ([]byte, error)) (string, error) {
	c.mu.Lock()
	e := c.engine
	c.mu.Unlock()
	if e == nil {
		return "", errors.New("this device is not paired with an atrium yet")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	b, err := do(e, ctx)
	if errors.Is(err, syncdev.ErrUnreachable) {
		err = errors.New("the atrium couldn't be reached")
	}
	return string(b), err
}

// ConvertNow syncs, so that the atrium has the newest strokes, and has it read the notebook now. Like the other two it
// returns {"reader":bool,"converting":bool,"waiting":bool,"done":n,"total":n,"failed":n}. It must not be called on the UI thread.
func (c *Core) ConvertNow(id string) (string, error) {
	if c.convertsHere() {
		return c.convertNowHere(id)
	}
	if err := c.settle(); err != nil {
		return "", err
	}
	if err := c.SyncNow(); err != nil {
		return "", errors.New("the newest strokes could not be sent to the atrium; try again in a moment")
	}
	return c.asks(func(e *syncdev.Engine, ctx context.Context) ([]byte, error) { return e.Convert(ctx, id) })
}

// Conversion is how far the reading of the notebook is.
func (c *Core) Conversion(id string) (string, error) {
	if c.convertsHere() {
		q, err := c.hereQueue()
		if err != nil {
			return "", err
		}
		return convertHere(q, id, nil)
	}
	return c.asks(func(e *syncdev.Engine, ctx context.Context) ([]byte, error) { return e.Conversion(ctx, id) })
}

// ConvertLater stops the reading of the notebook; the reader comes back once it has been left alone.
func (c *Core) ConvertLater(id string) (string, error) {
	if c.convertsHere() {
		q, err := c.hereQueue()
		if err != nil {
			return "", err
		}
		return convertHere(q, id, func() error { return q.Later(id) })
	}
	return c.asks(func(e *syncdev.Engine, ctx context.Context) ([]byte, error) { return e.ConvertLater(ctx, id) })
}

// Related is what the atrium's AI found to be about the same thing as the note: {"related":[{"id","title","folder",
// "reason","score"}],"waiting":n}. Read only. It must not be called on the UI thread.
func (c *Core) Related(id string) (string, error) {
	if c.RelatedHere() {
		return c.relatedHere(id)
	}
	return c.asks(func(e *syncdev.Engine, ctx context.Context) ([]byte, error) { return e.Related(ctx, id) })
}

// Nexus is the atrium's Nexus map: {"nodes":[{"id","title","folder","kind","x","y","topic"}],"edges":[{"a","b","score",
// "reason"}],"topics":[{"name","tone","icon"}],"saved"}, a and b and topic being indices. Read only for the notes. When
// the atrium can't be reached it is the map kept on this device (see syncdev.Engine.NexusHere), fitted to the notes
// here now, and "saved" is when the atrium sent it (RFC 3339); a live map has no "saved". It must not be called on the
// UI thread: the atrium may first arrange notes it has not placed yet.
//
// With the on-device linking model (Settings, On-device AI, Linking) the map is made here whenever the atrium's live map
// can't be had: with no atrium paired, or while it can't be reached. It has "here" set and no "saved".
func (c *Core) Nexus() (string, error) {
	if !c.Paired() {
		return c.nexusHere()
	}
	s, err := c.asks(func(e *syncdev.Engine, ctx context.Context) ([]byte, error) { return e.NexusHere(ctx) })
	if c.linksOn() && (err != nil || nexusAway(s)) {
		return c.nexusHere()
	}
	return s, err
}

// NexusKept is the map kept on this device, to show at once while [Core.Nexus] asks the atrium, or "" when none is kept.
// It never waits for the atrium.
func (c *Core) NexusKept() string {
	c.mu.Lock()
	e := c.engine
	c.mu.Unlock()
	if e == nil {
		return ""
	}
	return string(e.NexusKept())
}

// nexusAway is whether the atrium's answer is the map kept here, or empty, because it couldn't be reached.
func nexusAway(s string) bool {
	var m struct {
		Away bool `json:"away"`
	}
	return json.Unmarshal([]byte(s), &m) == nil && m.Away
}

// AiFlags is the AI's switches on a notebook: {"locked":bool,"pinned":bool}. Locked keeps the AI out of it; pinned keeps
// it in its folder, so the AI never files it. It must not be called on the UI thread.
func (c *Core) AiFlags(id string) (string, error) {
	return c.asks(func(e *syncdev.Engine, ctx context.Context) ([]byte, error) { return e.AIFlags(ctx, id) })
}

// SetAiFlag flips one switch ("lock", "unlock", "pin" or "unpin") and answers as AiFlags.
func (c *Core) SetAiFlag(id, to string) (string, error) {
	return c.asks(func(e *syncdev.Engine, ctx context.Context) ([]byte, error) { return e.SetAIFlag(ctx, id, to) })
}

// DismissRelated tells the atrium the two notes are not related, so it never suggests them again.
func (c *Core) DismissRelated(id, other string) error {
	_, err := c.asks(func(e *syncdev.Engine, ctx context.Context) ([]byte, error) {
		return nil, e.DismissRelated(ctx, id, other)
	})
	return err
}

// History is the note's saved versions on the atrium, newest first, and whether new ones are kept:
// {"versions":[{"id","time"}],"enabled":bool}. It must not be called on the UI thread.
func (c *Core) History(id string) (string, error) {
	return c.asks(func(e *syncdev.Engine, ctx context.Context) ([]byte, error) { return e.History(ctx, id) })
}

// Version is the text of one saved version: {"text":"..."}.
func (c *Core) Version(id, vid string) (string, error) {
	return c.asks(func(e *syncdev.Engine, ctx context.Context) ([]byte, error) { return e.Version(ctx, id, vid) })
}

// SetHistory keeps older versions ("on"), stops ("off") or follows the atrium's default ("default"); answers as History.
func (c *Core) SetHistory(id, to string) (string, error) {
	return c.asks(func(e *syncdev.Engine, ctx context.Context) ([]byte, error) { return e.SetHistory(ctx, id, to) })
}

// Restore makes an old version the note's text again, on the atrium; the next sync brings it here, merged with anything
// not synced yet. Answers {"version":"..."}.
func (c *Core) Restore(id, vid string) (string, error) {
	return c.asks(func(e *syncdev.Engine, ctx context.Context) ([]byte, error) { return e.Restore(ctx, id, vid) })
}

// PDFPresetsJSON is the atrium's presets for adding a PDF: {"presets":[{"id","name","kind","folder","manual"}],
// "default":"id"}. An error (unpaired, offline, an older atrium) means none are known: add the PDF as before. The app
// writes the chosen ID into the notebook's note.json as "preset", and puts the notebook in the preset's folder ("" is
// the folder the person is in). It must not be called on the UI thread.
func (c *Core) PDFPresetsJSON() (string, error) {
	return c.asks(func(e *syncdev.Engine, ctx context.Context) ([]byte, error) { return e.PDFPresets(ctx) })
}

// PairOther runs the atrium's side of pairing a new device from this one, which needs "Can pair new devices" on for
// it: step is "" for how the pairing stands, or "open", "approve" or "cancel". It answers the atrium's pairing status:
// {"phase","words","expires","device_name","emoji":[{"char","name"}],"atrium_approved","device_approved","reason",
// "addr","turned_away"}. A device without the switch gets an error whose text starts "this device can't pair new
// devices"; the app then hides Pair new device. It must not be called on the UI thread.
func (c *Core) PairOther(step string) (string, error) {
	return c.asks(func(e *syncdev.Engine, ctx context.Context) ([]byte, error) { return e.PairOther(ctx, step) })
}
