package mobile

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"styli/core/internal/aiqueue"
	"styli/core/internal/audire"
	"styli/core/internal/localai"
	"styli/core/internal/reader"
	"styli/core/internal/settings"
	"styli/core/internal/syncdev"
	"styli/core/internal/vault"
)

// Audire: recordings in notes (DESIGN.md, Audire). The app records and transcribes on this device; the core keeps the
// audio and the transcript beside the note, and fills out the notes on the atrium's reader or a reader set up for this
// device. The files are the web server's own (internal/audire).

const audireFillTimeout = 20 * time.Minute

// AudireJSON lists every recording on this device, newest first, with the Audire settings and the folders inside the
// Audire folder: {"recordings":[{"note","title","path","audio","audio_file","transcript_file","length_ms","made","state"}],
// "settings":{"tap_only","here","reader":{"server","model"} or null},"folders":["Audire/Meetings"]}. state is "transcribing", "filling", "transcribed"
// or "filled". It must not be called on the UI thread.
func (c *Core) AudireJSON() (string, error) {
	if err := c.settle(); err != nil {
		return "", err
	}
	recs, err := audire.ListAll(c.v, c.isFilling)
	if err != nil {
		return "", plain(err)
	}
	b, err := json.Marshal(map[string]any{"recordings": recs, "settings": c.audireSettings(), "folders": audire.Folders(c.v.Root())})
	return string(b), err
}

// MakeAudireFolder makes a folder named name inside parent ("" or "Audire" is the Audire folder itself; "Audire/Work"
// one of its folders), Audire's New folder, and answers its path. It stays on this device until a recording is moved
// into it.
func (c *Core) MakeAudireFolder(parent, name string) (string, error) {
	p, err := audire.MakeFolder(c.v.Root(), parent, name)
	if errors.Is(err, audire.ErrBadFolder) {
		return "", errors.New("that name can't be used: leave out slashes, colons, < > \" | ? * and a dot at the start or end")
	}
	if errors.Is(err, audire.ErrFolderExists) {
		return "", fmt.Errorf("%q already exists. Try another name", strings.TrimSpace(name))
	}
	return p, err
}

// MoveNote moves note id, with its attached files (a recording's audio and transcript), into folder, a path in the
// notes folder ("Audire/Meetings"; "" is the top). It answers the note's new path. It must not be called on the UI thread.
func (c *Core) MoveNote(id, folder string) (string, error) {
	if err := c.settle(); err != nil {
		return "", err
	}
	switch err := c.v.Move(id, folder); {
	case errors.Is(err, vault.ErrExists):
		return "", errors.New("a note with that name is already in that folder")
	case errors.Is(err, vault.ErrBadPath), errors.Is(err, vault.ErrNotPortable):
		return "", errors.New("it can't be moved there")
	case err != nil:
		return "", plain(err)
	}
	c.Rescan()
	g, err := c.v.Get(id)
	if err != nil || g.Note == nil {
		return "", err
	}
	return g.Note.Path, nil
}

func (c *Core) audireSettings() map[string]any {
	d := c.set.Device()
	out := map[string]any{"tap_only": c.set.Hub().AI.AudireTapOnly, "here": d.AudireHere, "reader": nil}
	if d.AudireReader != nil {
		out["reader"] = map[string]string{"server": d.AudireReader.Server, "model": d.AudireReader.Model}
	}
	return out
}

// AudireSettingsJSON is the Audire settings alone: {"tap_only","here","reader"}.
func (c *Core) AudireSettingsJSON() (string, error) {
	b, err := json.Marshal(c.audireSettings())
	return string(b), err
}

// SetAudireTapOnly is Settings, Audire, "Fill out notes": "Only when I tap" (true) or "When the transcript is done".
// It is an atrium setting, so it is changed on the atrium (SetAtriumSettings); an error says it wasn't. A device not
// paired yet has no atrium, and keeps it itself.
func (c *Core) SetAudireTapOnly(tapOnly bool) error {
	c.mu.Lock()
	paired := c.engine != nil
	c.mu.Unlock()
	if !paired {
		h := c.set.Hub()
		h.AI.AudireTapOnly = tapOnly
		return c.set.SetHub(h)
	}
	b, _ := json.Marshal(map[string]any{"ai": map[string]bool{"audire_tap_only": tapOnly}})
	out, err := c.SetAtriumSettings(string(b))
	if err == nil && out == `{"need_password":true}` {
		err = errors.New("the atrium asks for its password before its settings change: change this in Settings, Atrium")
	}
	return err
}

// SetAudireReader is Settings, AI, Audire, "Fill out notes on": this device's reader (here, with server and model) or
// the atrium's reader (here false). An empty server forgets this device's reader.
func (c *Core) SetAudireReader(here bool, server, model string) error {
	d := c.set.Device()
	d.AudireHere = here
	d.AudireReader = nil
	if server != "" {
		d.AudireReader = &settings.Reader{Server: server, Model: model}
	}
	return c.set.SetDevice(d)
}

// NewRecordingNote makes a note for a new recording in the Audire folder, named for now ("Dec 13 14.02"), and returns
// its id. It must not be called on the UI thread.
func (c *Core) NewRecordingNote() (string, error) {
	if err := c.settle(); err != nil {
		return "", err
	}
	g, err := audire.NewNote(c.v, time.Now(), nil)
	if err != nil {
		return "", audirePlain(err)
	}
	c.Rescan()
	return g.ID, nil
}

// AddRecordingFile copies the finished recording at file (Ogg Opus, written by the app outside the notes folder)
// into note id, and returns the recording's name, which the other calls take. The app removes its own copy once this
// returns. It must not be called on the UI thread.
func (c *Core) AddRecordingFile(id, file string) (string, error) {
	f, err := os.Open(file)
	if err != nil {
		return "", err
	}
	defer f.Close()
	head := make([]byte, 64)
	n, _ := io.ReadFull(f, head)
	if !audire.IsOpus(head[:n]) {
		return "", errors.New("that recording isn't an Ogg Opus file")
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return "", err
	}
	if err := c.settle(); err != nil {
		return "", err
	}
	name, err := audire.AddAudio(c.v, id, f)
	if err != nil {
		return "", audirePlain(err)
	}
	c.Rescan()
	return name, nil
}

// PutTranscript saves the transcript (WebVTT, speakers as <v You>, <v Speaker 1>...) of recording audio in note id;
// transcribing again replaces it. Unless the person fills out only when they tap, or the note was filled out already, the
// notes are then filled out in the background, and AudireJSON says "filling" meanwhile. It returns whether that started.
// It must not be called on the UI thread.
func (c *Core) PutTranscript(id, audio, vtt string) (bool, error) {
	if err := c.settle(); err != nil {
		return false, err
	}
	if err := audire.PutTranscript(c.v, id, audio, []byte(vtt)); err != nil {
		return false, audirePlain(err)
	}
	c.Rescan()
	if c.set.Hub().AI.AudireTapOnly {
		return false, nil
	}
	if note, _, err := c.v.ReadNote(id); err != nil {
		return false, nil
	} else if _, filled := audire.FindSection(note); filled {
		return false, nil
	}
	return c.fillInBackground(id), nil
}

// RecordingsJSON is what a note's Audire views show: {"recordings":[{...as AudireJSON..., "cues":[{"start_ms","end_ms",
// "speaker","text"}],"names":{"you" or "1".. : name}}],"section":{"edited","changed"} or null,"filling"}. It must not be
// called on the UI thread.
func (c *Core) RecordingsJSON(id string) (string, error) {
	if err := c.settle(); err != nil {
		return "", err
	}
	st, err := audire.State(c.v, id, c.isFilling(id))
	if err != nil {
		return "", audirePlain(err)
	}
	b, err := json.Marshal(st)
	return string(b), err
}

// SetSpeakers names the speakers of recording audio in note id: namesJSON is {"you" or "1".."99": name}, and an empty
// name puts back You or Speaker N. It must not be called on the UI thread.
func (c *Core) SetSpeakers(id, audio, namesJSON string) error {
	var names audire.Names
	if err := json.Unmarshal([]byte(namesJSON), &names); err != nil {
		return errors.New("those names could not be read")
	}
	if err := c.settle(); err != nil {
		return err
	}
	if err := audire.SetNoteNames(c.v, id, audio, names); err != nil {
		return audirePlain(err)
	}
	c.Rescan()
	return nil
}

// RenameNote gives typed note id a new name in its folder (Audire's Rename); its attached files keep theirs. It answers
// the note's new path. It must not be called on the UI thread.
func (c *Core) RenameNote(id, name string) (string, error) {
	if err := c.settle(); err != nil {
		return "", err
	}
	p, err := c.v.RenameNote(id, name)
	switch {
	case errors.Is(err, vault.ErrExists):
		return "", errors.New("a note with that name is already in this folder")
	case errors.Is(err, vault.ErrBadPath), errors.Is(err, vault.ErrNotPortable):
		return "", errors.New("that name can't be used: leave out slashes, colons, < > \" | ? * and a dot at the start or end")
	case err != nil:
		return "", audirePlain(err)
	}
	c.Rescan()
	return p, nil
}

// FillOut is "Fill out my notes": the reader writes the filled-out section from the person's notes and the transcripts,
// and returns when it is in the note. replace says the person agreed to replace a section they edited (their version is
// kept in the note's history); without it such a note is refused. It must not be called on the UI thread.
func (c *Core) FillOut(id string, replace bool) error {
	if !c.startFilling(id) {
		return errors.New("these notes are being filled out already")
	}
	defer c.doneFilling(id)
	ctx, cancel := context.WithTimeout(context.Background(), audireFillTimeout)
	defer cancel()
	err := c.fillOut(ctx, id, replace)
	c.Rescan()
	return audirePlain(err)
}

// fillOut fills out on this device's reader, or on the atrium's: it syncs first so the atrium has the transcripts, and
// again after so the section comes here.
func (c *Core) fillOut(ctx context.Context, id string, force bool) error {
	if err := c.settle(); err != nil {
		return err
	}
	// On-device AI override (Settings -> On-device AI -> Audire note fill-out, e.g. Qwen2.5 3B).
	if localAIShown && c.localStore().Task(localai.TaskFillOut).Enabled {
		if g, err := c.v.Get(id); err != nil {
			return err
		} else if g.Dir != "" {
			return audire.ErrNotebook
		}
		_, err := aiqueue.FillOutWith(ctx, c.v, func(_ context.Context, system, user string) (string, error) {
			return c.RunLocalFillOut(system, user)
		}, id, force)
		return err
	}
	if d := c.set.Device(); d.AudireHere {
		if d.AudireReader == nil || d.AudireReader.Server == "" {
			return aiqueue.ErrNoReader
		}
		if g, err := c.v.Get(id); err != nil {
			return err
		} else if g.Dir != "" {
			return audire.ErrNotebook // a notebook's lock lives on the atrium: it goes to the atrium's reader
		}
		cfg := reader.Config{Server: d.AudireReader.Server, Model: d.AudireReader.Model}
		_, err := aiqueue.FillOut(ctx, c.v, reader.Client{}, cfg, id, force)
		return err
	}
	if err := c.SyncNow(); err != nil {
		return errors.Join(syncdev.ErrUnreachable, err)
	}
	if _, err := c.asks(func(e *syncdev.Engine, _ context.Context) ([]byte, error) { return e.AudireFill(ctx, id, force) }); err != nil {
		return err
	}
	if err := c.SyncNow(); err != nil { // the next round brings it anyway
		c.logf("audire: fetching the filled-out notes: %v", err)
	}
	return nil
}

func (c *Core) fillInBackground(id string) bool {
	if !c.startFilling(id) {
		return false
	}
	c.bg.Add(1)
	go func() {
		defer c.bg.Done()
		defer c.doneFilling(id)
		ctx, cancel := context.WithTimeout(context.Background(), audireFillTimeout)
		defer cancel()
		if err := c.fillOut(ctx, id, false); err != nil {
			c.logf("audire: filling out %s: %v", id, err)
		}
		c.Rescan()
	}()
	return true
}

func (c *Core) startFilling(id string) bool {
	_, busy := c.filling.LoadOrStore(id, true)
	return !busy
}

func (c *Core) doneFilling(id string) { c.filling.Delete(id) }

func (c *Core) isFilling(id string) bool {
	_, ok := c.filling.Load(id)
	return ok
}

// audirePlain puts Audire's refusals into words for the person.
func audirePlain(err error) error {
	if err == nil {
		return nil
	}
	refusal := syncdev.AudireRefusal(err)
	switch {
	case errors.Is(err, aiqueue.ErrNoReader), errors.Is(err, syncdev.ErrNoReader):
		return errors.New("set up a reader in Settings, AI to fill out notes")
	case errors.Is(err, aiqueue.ErrEdited), refusal == "edited":
		return errors.New("you've edited the filled-out notes; filling out again replaces them, and your version is kept in history")
	case errors.Is(err, aiqueue.ErrLockedNote), refusal == "locked":
		return errors.New("this note is kept from the AI")
	case errors.Is(err, audire.ErrNoTranscript), refusal == "no_transcript":
		return errors.New("this recording hasn't been transcribed yet")
	case errors.Is(err, audire.ErrNoRecording), refusal == "no_recording":
		return errors.New("this note has no such recording")
	case errors.Is(err, audire.ErrNotebook), refusal == "notebook":
		return errors.New("recordings go in typed notes for now")
	case errors.Is(err, audire.ErrNotVTT):
		return errors.New("that transcript isn't a WebVTT file")
	case errors.Is(err, syncdev.ErrOldAtrium):
		return errors.New("update Styli on the atrium to fill out notes from here")
	case errors.Is(err, syncdev.ErrUnreachable):
		return errors.New("the atrium couldn't be reached; try again when it's on")
	case errors.Is(err, context.DeadlineExceeded):
		return errors.New("the reader took too long; try again")
	case errors.Is(err, vault.ErrNotFound), errors.Is(err, vault.ErrNoNote):
		return errors.New("that note wasn't found")
	}
	return plain(err)
}
