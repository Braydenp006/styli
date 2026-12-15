package aiqueue

import (
	"bytes"
	"context"
	"errors"

	"styli/core/internal/audire"
	"styli/core/internal/reader"
	"styli/core/internal/settings"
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
// It answers the made tag the section was written from. It does not check the note's AI lock: the caller does.
func FillOut(ctx context.Context, v *vault.Vault, client reader.Client, cfg reader.Config, id string, force bool) (string, error) {
	if cfg.Server == "" {
		return "", ErrNoReader
	}
	return FillOutWith(ctx, v, func(ctx context.Context, system, user string) (string, error) {
		return client.Ask(ctx, cfg, system, user)
	}, id, force)
}

// FillOutWith is FillOut using any completion function (such as an on-device localai runner).
func FillOutWith(ctx context.Context, v *vault.Vault, askFn func(ctx context.Context, system, user string) (string, error), id string, force bool) (string, error) {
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
	if s, ok := audire.FindSection(note); ok && s.Edited() && !force {
		return "", ErrEdited
	}
	made := audire.MadeTag(note, raws...)
	var answers []string
	for _, ask := range audire.Asks(note, srcs, 0) {
		a, err := askFn(ctx, promptFor("audire"), ask)
		if err != nil {
			return "", err
		}
		answers = append(answers, a)
	}
	body := audire.Clean(answers, srcs)

	// Written over the note as it is now: the person may have typed meanwhile, and only the section is ours.
	for attempt := 0; attempt < 3; attempt++ {
		cur, ver, err := v.ReadNote(id)
		if err != nil {
			return "", err
		}
		old, had := audire.FindSection(cur)
		if had && old.Edited() && !force {
			return "", ErrEdited
		}
		next := audire.PutSection(cur, made, body)
		if bytes.Equal(next, cur) {
			return made, nil
		}
		if had && old.Edited() {
			_, err = v.WriteNoteKeepingOld(id, next, ver)
		} else {
			_, err = v.WriteNote(id, next, ver)
		}
		if !errors.Is(err, vault.ErrConflict) {
			return made, err
		}
	}
	return "", vault.ErrConflict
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
	r := audireReader(q.set.Hub().AI)
	return FillOut(ctx, q.v, q.client, reader.Config{Server: r.Server, Model: r.Model, APIKey: r.APIKey}, id, force)
}

// audireReader is the reader Audire fills out with: the conversion reader.
func audireReader(ai settings.AI) settings.Reader { return ai.Conversion }
