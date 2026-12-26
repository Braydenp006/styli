package aiqueue

import (
	"bytes"
	"context"
	"errors"
	"time"

	"styli/core/internal/audire"
	"styli/core/internal/reader"
	"styli/core/internal/settings"
	"styli/core/internal/speak"
	"styli/core/internal/vault"
)

// Audire's filled-out notes (docs/audire-and-nexus-paths-plan.md, Part 4): the reader writes the person's notes
// filled out from a recording's transcript, into a section of the note under a marker, so their own lines are never
// touched. The atrium's queue runs it with the conversion reader; a device that fills out on its own runs FillOut with
// the reader set for it.

var (
	// ErrEdited: the filled-out section was edited by hand since it was written; FillOut was not told to replace it.
	ErrEdited = errors.New("aiqueue: the filled-out notes were edited by hand")
)

// FillOut has the reader cfg fill out note id from the transcripts of all its recordings, and writes the section
// into the note. A section the person edited is replaced only with force, and then kept in the note's history first.
// It answers the made tag the section was written from. It does not check the note's AI lock: the caller does, and gives
// the notes kept from the AI (nil on a device, where the locks aren't known), so none of them is used as a template.
func FillOut(ctx context.Context, v *vault.Vault, client reader.Client, cfg reader.Config, id string, force bool, kept map[string]bool) (string, error) {
	if cfg.Server == "" {
		return "", ErrNoReader
	}
	return FillOutWith(ctx, v, func(ctx context.Context, system, user string) (string, error) {
		return client.Ask(ctx, cfg, system, user)
	}, id, force, kept)
}

// FillOutWith is FillOut using any completion function (such as an on-device localai runner).
func FillOutWith(ctx context.Context, v *vault.Vault, askFn func(ctx context.Context, system, user string) (string, error), id string, force bool, kept map[string]bool) (string, error) {
	if askFn == nil {
		return "", ErrNoReader
	}
	g, err := v.Get(id)
	if err != nil {
		return "", err
	}
	if g.Dir != "" {
		return "", audire.ErrNotebook
	}
	recs := audire.List(g)
	var srcs []audire.Source
	var raws [][]byte
	note, _, err := v.ReadNote(id)
	if err != nil {
		return "", err
	}
	for _, r := range recs {
		if r.Transcript == "" {
			continue
		}
		raw, cues, err := audire.ReadTranscript(v, id, r.Audio)
		if err != nil {
			return "", err
		}
		raws = append(raws, raw)
		srcs = append(srcs, audire.Source{Audio: r.Audio, Cues: cues, Names: audire.ReadNames(note, r.Audio)})
	}
	if len(srcs) == 0 {
		if len(recs) == 0 {
			return "", audire.ErrNoRecording
		}
		return "", audire.ErrNoTranscript
	}
	sec, ok := audire.FindSection(note)
	if ok && sec.Edited() && !force {
		return "", ErrEdited
	}
	made := audire.MadeTag(note, raws...)
	best := sec.Best
	// A spoken note is written in its template. A first write-up of one recording, with nothing typed beside it, is in
	// whichever template fits what was said, Meeting among them.
	if ok && sec.Spoken || !ok && len(srcs) == 1 && len(audire.UserNotes(note)) == 0 {
		of := sec.Of
		if !ok {
			of = srcs[0].Audio
		}
		words, err := SpokenWords(v, id, of)
		if err != nil {
			return "", err
		}
		ts, err := SpeakTemplates(v, kept)
		if err != nil {
			return "", err
		}
		t, picked, err := pickSpoken(ctx, askFn, ts, words, sec.As)
		if err != nil {
			return "", err
		}
		if picked {
			best = t.Name
		}
		if !t.IsMeeting() {
			body, used, err := WriteSpoken(ctx, askFn, t, words, time.Now())
			if err != nil {
				return "", err
			}
			return made, writeSection(v, id, force, func(note []byte) []byte { return audire.PutSpoken(note, made, used, of, best, body) })
		}
	}
	var answers []string
	for _, ask := range audire.Asks(note, srcs, 0) {
		a, err := askFn(ctx, promptFor("audire"), ask)
		if err != nil {
			return "", err
		}
		answers = append(answers, a)
	}
	body := audire.Clean(answers, srcs)

	return made, writeSection(v, id, force, func(note []byte) []byte { return audire.PutSection(note, made, best, body) })
}

// writeSection writes the section over the note as it is now: the person may have typed meanwhile, and only the section
// is ours. One they edited is replaced only with force, and then kept in the note's history first.
func writeSection(v *vault.Vault, id string, force bool, put func(note []byte) []byte) error {
	for attempt := 0; attempt < 3; attempt++ {
		cur, ver, err := v.ReadNote(id)
		if err != nil {
			return err
		}
		old, had := audire.FindSection(cur)
		if had && old.Edited() && !force {
			return ErrEdited
		}
		next := put(cur)
		if bytes.Equal(next, cur) {
			return nil
		}
		if had && old.Edited() {
			_, err = v.WriteNoteKeepingOld(id, next, ver)
		} else {
			_, err = v.WriteNote(id, next, ver)
		}
		if !errors.Is(err, vault.ErrConflict) {
			return err
		}
	}
	return vault.ErrConflict
}

// ErrLockedNote: the note is locked, and locked notes are never sent to a reader.
var ErrLockedNote = errors.New("aiqueue: a locked note cannot go to the reader")

// FillOut fills out note id with the atrium's conversion reader: the AI already used for handwriting. A note kept from
// the AI is refused with ErrLockedNote.
func (q *Queue) FillOut(ctx context.Context, id string, force bool) (string, error) {
	if locked, err := q.Locked(id); err != nil {
		return "", err
	} else if locked {
		return "", ErrLockedNote
	}
	kept, err := q.lockedNotes()
	if err != nil {
		return "", err
	}
	r := audireReader(q.ai())
	return FillOut(ctx, q.v, q.client, reader.Config{Server: r.Server, Model: r.Model, APIKey: r.APIKey}, id, force, kept)
}

// AddSpoken writes words spoken into note id with the atrium's conversion reader (see the package's AddSpoken). A note
// kept from the AI is refused with ErrLockedNote.
func (q *Queue) AddSpoken(ctx context.Context, id, words string, place speak.Place) (speak.Addition, error) {
	kept, err := q.lockedNotes()
	if err != nil {
		return speak.Addition{}, err
	}
	if kept[id] {
		return speak.Addition{}, ErrLockedNote
	}
	ts, err := SpeakTemplates(q.v, kept)
	if err != nil {
		return speak.Addition{}, err
	}
	r := audireReader(q.ai())
	if r.Server == "" {
		return speak.Addition{}, ErrNoReader
	}
	return AddSpoken(ctx, func(ctx context.Context, system, user string) (string, error) {
		return q.client.Ask(ctx, reader.Config{Server: r.Server, Model: r.Model, APIKey: r.APIKey}, system, user)
	}, ts, words, place, time.Now())
}

// audireReader is the reader Audire fills out with: the conversion reader.
func audireReader(ai settings.AI) settings.Reader { return ai.Conversion }
