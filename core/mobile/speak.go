package mobile

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"path"
	"regexp"
	"strings"
	"time"

	"styli/core/internal/aiqueue"
	"styli/core/internal/audire"
	"styli/core/internal/localai"
	"styli/core/internal/paths"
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
	type kind struct {
		Name    string `json:"name"`
		Example string `json:"example"`
		Own     bool   `json:"own"`
	}
	kinds := []kind{}
	ts, err := aiqueue.SpeakTemplates(c.v, nil)
	if err != nil {
		ts = speak.Templates()
	}
	for _, t := range ts {
		now, own := time.Now(), t.Spoken == ""
		example := strings.ReplaceAll(t.Text, "{{date}}", now.Format(time.DateOnly))
		if !own { // as it comes out, with its dates and totals
			example = speak.Finish(example, t.Spoken, now)
		}
		kinds = append(kinds, kind{t.Name, example, own})
	}
	b, _ := json.Marshal(kinds)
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
	words := ""
	var was, marked []byte // the note before, and as marked for the reader
	for attempt := 0; ; attempt++ {
		note, ver, err := c.v.ReadNote(id)
		if err != nil {
			return audirePlain(err)
		}
		sec, had := audire.FindSection(note)
		if had && sec.Edited() && !replace {
			return audirePlain(aiqueue.ErrEdited)
		}
		var next []byte
		if had && (audio == "" || sec.Spoken && audio == sec.Of) {
			next = audire.Retemplate(note, kind)
		} else {
			if words, err = aiqueue.SpokenWords(c.v, id, audio); err != nil {
				return audirePlain(err)
			}
			if words == "" {
				return errors.New("no words were heard in that recording; it is kept in its note")
			}
			if had { // a meeting's filled-out notes, or another recording's: they stay, and this goes under them
				next = audire.AppendText(note, speak.Finish("", words, time.Now()))
			} else {
				said := ""
				if kind != speak.Meeting { // too long to show as it was said: the transcript has it
					said = speak.Finish("", words, time.Now())
				}
				next = audire.PutSpoken(note, "", kind, audio, "", said)
			}
		}
		if _, err = c.v.WriteNote(id, next, ver); err == nil {
			if had && words != "" { // put under what is there: not a section of its own, so not written up
				return nil
			}
			was, marked = note, next
			break
		}
		if !errors.Is(err, vault.ErrConflict) || attempt == 2 {
			return audirePlain(err)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), audireFillTimeout)
	defer cancel()
	before, _, err := c.v.ReadNote(id)
	if err != nil {
		return audirePlain(err)
	}
	if err := c.fillOut(ctx, id, replace); err != nil {
		if audio == "" { // it was there already, so it goes back, unless it changed meanwhile
			if note, ver, rerr := c.v.ReadNote(id); rerr == nil && bytes.Equal(note, marked) {
				if _, werr := c.v.WriteNote(id, was, ver); werr != nil {
					c.logf("audire: putting back %s: %v", id, werr)
				}
			}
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
	return c.nameSpoken(id)
}

// timeName is the name a recording's note is made with (audire.NewNote).
var timeName = regexp.MustCompile(`^[A-Z][a-z]{2} \d{1,2} \d{2}\.\d{2}( \d+)?$`)

// nameSpoken names a note still called after its time by the title of its write-up, with the day after it when another
// note has that name. A note the person named keeps its name.
func (c *Core) nameSpoken(id string) error {
	note, _, err := c.v.ReadNote(id)
	if err != nil {
		return audirePlain(err)
	}
	sec, _ := audire.FindSection(note)
	if !sec.Spoken { // a meeting's has no title
		return nil
	}
	g, err := c.v.Get(id)
	if err != nil || g.Note == nil {
		return audirePlain(err)
	}
	was := strings.TrimSuffix(path.Base(g.Note.Path), path.Ext(g.Note.Path))
	first, _, _ := strings.Cut(strings.TrimSpace(sec.Body), "\n")
	title, ok := strings.CutPrefix(first, "# ")
	if !ok || !timeName.MatchString(was) || strings.Trim(title, " ?") == "" {
		return nil
	}
	title = paths.FileName(strings.NewReplacer("*", "", "`", "", "&lt;", "").Replace(title))
	day, _, _ := strings.Cut(was, ".")
	for _, name := range []string{title, title + " " + day[:strings.LastIndexByte(day, ' ')], title + " " + was} {
		if _, err = c.v.RenameNote(id, name); !errors.Is(err, vault.ErrExists) {
			break
		}
	}
	if errors.Is(err, vault.ErrExists) || errors.Is(err, vault.ErrBadPath) {
		return nil // it keeps its time for a name
	}
	return audirePlain(err)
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
