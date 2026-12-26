package audire

import (
	"os"
	"path"
	"path/filepath"
	"sort"

	"styli/core/internal/vault"
)

// Listed is one recording as the Audire screens list it.
type Listed struct {
	Note       string `json:"note"`
	Title      string `json:"title"`
	Path       string `json:"path"`
	Audio      string `json:"audio"`
	AudioFile  int    `json:"audio_file"`      // its position among the note's files; -1 if the audio was removed
	Transcript int    `json:"transcript_file"` // -1 until transcribed
	LengthMS   int64  `json:"length_ms"`       // 0 if the audio is not on this device
	Made       int64  `json:"made"`            // when the audio was written, unix milliseconds
	State      string `json:"state"`           // "transcribing", "filling", "transcribed" or "filled"
}

// Listing lists a note's recordings. filling says whether the note is being filled out now.
func Listing(v *vault.Vault, g vault.Group, filling bool) []Listed {
	recs := List(g)
	if len(recs) == 0 || g.Note == nil {
		return nil
	}
	filled := false
	if b, _, err := v.ReadNote(g.ID); err == nil {
		sec, ok := FindSection(b)
		filled = ok && !sec.Waiting()
	}
	title := path.Base(g.Note.Path)
	title = title[:len(title)-len(path.Ext(title))]
	var out []Listed
	for _, r := range recs {
		d := Listed{Note: g.ID, Title: title, Path: g.Note.Path, Audio: r.Audio, AudioFile: fileIndex(g, r.Audio), Transcript: -1}
		if r.Transcript != "" {
			d.Transcript = fileIndex(g, r.Transcript)
		}
		switch {
		case r.Transcript == "":
			d.State = "transcribing"
		case filling:
			d.State = "filling"
		case filled:
			d.State = "filled"
		default:
			d.State = "transcribed"
		}
		if d.AudioFile >= 0 {
			d.LengthMS = AudioLength(v, g, r.Audio).Milliseconds()
			if fi, err := os.Stat(filepath.Join(v.Root(), filepath.FromSlash(g.Files[d.AudioFile].Path))); err == nil {
				d.Made = fi.ModTime().UnixMilli()
			}
		}
		out = append(out, d)
	}
	return out
}

// ListAll lists every recording in the vault, newest first. filling says whether a note is being filled out now.
func ListAll(v *vault.Vault, filling func(id string) bool) ([]Listed, error) {
	gs, err := v.List()
	if err != nil {
		return nil, err
	}
	out := []Listed{}
	for _, g := range gs {
		out = append(out, Listing(v, g, filling != nil && filling(g.ID))...)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Made > out[j].Made })
	return out, nil
}

// NoteRecording is one of a note's recordings with its transcript and its speakers' names.
type NoteRecording struct {
	Listed
	Cues  []Cue `json:"cues"`
	Names Names `json:"names"`
}

// SectionState is where a note's filled-out section stands: edited by hand, or written from notes or transcripts
// that have changed since.
type SectionState struct {
	Edited  bool   `json:"edited"`
	Changed bool   `json:"changed"`
	Written string `json:"written"` // changes each time the section is written, so the apps know to show the new text
	Spoken  bool   `json:"spoken"`  // a spoken note's write-up: As is its template
	As      string `json:"as"`
	Best    string `json:"best"`  // the template the reader picked, "" when it never did: the one to recommend
	Plain   bool   `json:"plain"` // spoken, and still the words as they were said: no reader has written them up
}

// NoteState is what a note's Audire views show: its recordings and its filled-out section (nil if none).
type NoteState struct {
	Recordings []NoteRecording `json:"recordings"`
	Section    *SectionState   `json:"section"`
	Filling    bool            `json:"filling"`
}

// State reads a note's recordings, transcripts and filled-out section.
func State(v *vault.Vault, id string, filling bool) (NoteState, error) {
	g, err := v.Get(id)
	if err != nil {
		return NoteState{}, err
	}
	note, _, err := v.ReadNote(id)
	if err != nil {
		return NoteState{}, err
	}
	out := NoteState{Recordings: []NoteRecording{}, Filling: filling}
	var raws [][]byte
	for _, d := range Listing(v, g, filling) {
		nr := NoteRecording{Listed: d, Cues: []Cue{}, Names: ReadNames(note, d.Audio)}
		if d.Transcript >= 0 {
			if raw, cues, err := ReadTranscript(v, id, d.Audio); err == nil {
				nr.Cues, raws = cues, append(raws, raw)
			}
		}
		out.Recordings = append(out.Recordings, nr)
	}
	if sec, ok := FindSection(note); ok {
		out.Section = &SectionState{Edited: sec.Edited(), Changed: !sec.Spoken && sec.Made != MadeTag(note, raws...), Written: sec.Made + " " + sec.Sum,
			Spoken: sec.Spoken, As: sec.As, Best: sec.Best, Plain: sec.Waiting()}
	}
	return out, nil
}
