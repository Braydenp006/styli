package mobile

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"styli/core/internal/aiqueue"
	"styli/core/internal/audire"
	"styli/core/internal/localai"
	"styli/core/internal/reader"
	"styli/core/internal/speak"
	"styli/core/internal/syncdev"
	"styli/core/internal/vault"
)

// Spoken notes (Speak a note): the app records and transcribes as for any recording, then has the words written up in a
// template, as a note of their own (WriteSpoken) or as an addition to the note that is open (AddSpoken).

// SpeakTemplatesJSON is what a recording can be written up as, the person's own templates first: [{"name",
// "own"}] with "example", the Markdown of a note written in it. It must not be called on the UI thread.
func (c *Core) SpeakTemplatesJSON() string {
	b, _ := json.Marshal(aiqueue.Kinds(c.v))
	return string(b)
}

// PutWords saves the transcript of recording audio in note id like PutTranscriptCues, but fills nothing out: WriteSpoken
// or AddSpoken comes next. rawPath is as there, "" when only one person speaks. It must not be called on the UI thread.
func (c *Core) PutWords(id, audio, cuesJSON, rawPath string) error {
	cues, err := readCues(cuesJSON, "")
	if err != nil {
		return err
	}
	if err := c.settle(); err != nil {
		return err
	}
	if rawPath != "" {
		cues = c.labelSpeakers(cues, rawPath)
	}
	if err := audire.PutTranscript(c.v, id, audio, audire.FormatVTT(cues)); err != nil {
		return audirePlain(err)
	}
	c.Rescan()
	return nil
}

// WriteSpoken writes note id up from what was said in its recording audio, in the template called kind ("" lets the
// reader pick), and names a note still called after its time by its title. The words go in as they were said first, so
// they are there whatever happens to the reader; the error then says why they weren't written up. With audio "" a note
// that holds recordings is written up, or written again, from what they say: a meeting too, and if it can't be, the note
// stays as it was. replace says the person agreed to lose their changes (their version is kept in the note's history). It
// must not be called on the UI thread.
func (c *Core) WriteSpoken(id, audio, kind string, replace bool) error {
	if !c.startFilling(id) {
		return errors.New("this note is being written up already")
	}
	defer c.doneFilling(id)
	c.bg.Add(1) // Close waits for it
	defer c.bg.Done()
	defer c.Rescan()
	if err := c.settle(); err != nil {
		return err
	}
	undo := func() error { return nil }
	if audio == "" {
		var err error
		if undo, err = aiqueue.MarkKind(c.v, id, kind, replace); err != nil {
			return audirePlain(err)
		}
	} else if done, err := c.putSaid(id, audio, kind, replace); err != nil || done {
		return audirePlain(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), audireFillTimeout)
	defer cancel()
	before, _, err := c.v.ReadNote(id)
	if err != nil {
		return audirePlain(err)
	}
	if err := c.fillOut(ctx, id, replace); err != nil {
		if uerr := undo(); uerr != nil {
			c.logf("audire: putting back %s: %v", id, uerr)
		}
		return audirePlain(err)
	}
	note, ver, err := c.v.ReadNote(id)
	if err != nil {
		return audirePlain(err)
	}
	sec, ok := audire.FindSection(note)
	if ok && !sec.Spoken && kind != "" && kind != speak.Meeting { // an atrium from before spoken notes filled it out as a meeting: the words go back
		if _, err := c.v.WriteNoteKeepingOld(id, before, ver); err != nil {
			return audirePlain(err)
		}
		return errors.New("update Styli on the atrium to have spoken notes written up")
	}
	return audirePlain(aiqueue.NameSpoken(c.v, id))
}

// putSaid puts what was said in recording audio in note id as it was said, to be written up as kind. done says there is
// nothing to write up: it went under a write-up that was there already.
func (c *Core) putSaid(id, audio, kind string, replace bool) (done bool, err error) {
	for attempt := 0; ; attempt++ {
		note, ver, err := c.v.ReadNote(id)
		if err != nil {
			return false, err
		}
		sec, had := audire.FindSection(note)
		var next []byte
		if had && sec.Spoken && audio == sec.Of {
			if sec.Edited() && !replace {
				return false, aiqueue.ErrEdited
			}
			next = audire.Retemplate(note, kind)
		} else {
			words, err := aiqueue.SpokenWords(c.v, id, audio)
			if err != nil {
				return false, err
			}
			if words == "" {
				return false, errors.New("no words were heard in that recording; it is kept in its note")
			}
			said := speak.Finish("", words, time.Now())
			if had { // a meeting's filled-out notes, or another recording's: they stay, and this goes under them
				next, done = audire.AppendText(note, said), true
			} else {
				if kind == speak.Meeting { // too long to show as it was said: the transcript has it
					said = ""
				}
				next = audire.PutSpoken(note, "", kind, audio, "", said)
			}
		}
		if _, err = c.v.WriteNote(id, next, ver); err == nil || !errors.Is(err, vault.ErrConflict) || attempt == 2 {
			return done, err
		}
	}
}

// AddSpoken is what was said in recording audio of note id, written to go into the note at place (speak.Place as JSON,
// from the editor), as speak.Addition's JSON: the editor puts it in. When it can't be written up it is the words as they
// were said, and "why" says so. It must not be called on the UI thread.
func (c *Core) AddSpoken(id, placeJSON, audio string) (string, error) {
	var place speak.Place
	if err := json.Unmarshal([]byte(placeJSON), &place); err != nil {
		return "", errors.New("the place in the note could not be read")
	}
	c.bg.Add(1) // Close waits for it
	defer c.bg.Done()
	if err := c.settle(); err != nil {
		return "", err
	}
	words, err := aiqueue.SpokenWords(c.v, id, audio)
	if err != nil {
		return "", audirePlain(err)
	}
	if words == "" {
		return "", errors.New("no words were heard in that recording; it is kept in its note")
	}
	ts, err := aiqueue.SpeakTemplates(c.v, nil)
	if err != nil {
		return "", audirePlain(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), audireFillTimeout)
	defer cancel()
	ask, here, err := c.ownReader()
	var add speak.Addition
	switch {
	case err == nil && here:
		add, err = aiqueue.AddSpoken(ctx, ask, ts, words, place, time.Now())
	case err == nil && len(words) <= speak.MaxWords: // longer is never written up, so it needn't be sent
		add, err = c.atriumSpoken(ctx, id, words, place)
	}
	if add.Text == "" { // not written up: the words as they were said
		add, _ = aiqueue.AddSpoken(ctx, nil, ts, words, place, time.Now())
	}
	if err != nil {
		add.Why = audirePlain(err).Error()
	}
	b, err := json.Marshal(add)
	return string(b), err
}

// atriumSpoken has the atrium's reader do AddSpoken's writing.
func (c *Core) atriumSpoken(ctx context.Context, id, words string, place speak.Place) (add speak.Addition, err error) {
	b, err := c.asks(func(e *syncdev.Engine, _ context.Context) ([]byte, error) {
		return e.AudireSpeak(ctx, id, words, place)
	})
	if err == nil {
		err = json.Unmarshal([]byte(b), &add)
	}
	return add, err
}

// AppendSpoken puts text at the end of note id: an addition whose note is no longer open. It must not be called on the
// UI thread.
func (c *Core) AppendSpoken(id, text string) error {
	if err := c.settle(); err != nil {
		return err
	}
	for attempt := 0; ; attempt++ {
		note, ver, err := c.v.ReadNote(id)
		if err != nil {
			return audirePlain(err)
		}
		if _, err = c.v.WriteNote(id, audire.AppendText(note, text), ver); err == nil {
			c.Rescan()
			return nil
		}
		if !errors.Is(err, vault.ErrConflict) || attempt == 2 {
			return audirePlain(err)
		}
	}
}

// AddTableRows is the Markdown table block with rowsJSON's rows (["| ... |"]) after its last, and Styli's total under it
// worked out again; the editor calls it as it puts them in.
func AddTableRows(block, rowsJSON string) string {
	var rows []string
	if json.Unmarshal([]byte(rowsJSON), &rows) != nil {
		return block
	}
	return speak.AddRows(block, rows)
}

// ownReader is the reader this device fills out with, or here false when it is the atrium's.
func (c *Core) ownReader() (ask func(ctx context.Context, system, user string) (string, error), here bool, err error) {
	// On-device AI override (Settings -> On-device AI -> Audire note fill-out, e.g. Qwen2.5 3B).
	if localAIShown && c.localStore().Task(localai.TaskFillOut).Enabled {
		return func(_ context.Context, system, user string) (string, error) { return c.RunLocalFillOut(system, user) }, true, nil
	}
	d := c.set.Device()
	if !d.AudireHere {
		return nil, false, nil
	}
	if d.AudireReader == nil || d.AudireReader.Server == "" {
		return nil, true, aiqueue.ErrNoReader
	}
	cfg := reader.Config{Server: d.AudireReader.Server, Model: d.AudireReader.Model}
	return func(ctx context.Context, system, user string) (string, error) {
		return reader.Client{}.Ask(ctx, cfg, system, user)
	}, true, nil
}
