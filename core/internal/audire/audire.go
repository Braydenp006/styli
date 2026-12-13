// Package audire holds Audire's plain-file rules (docs/audire-and-nexus-paths-plan.md, Part 4): what a recording's
// files are called, the WebVTT transcript, timestamp links, the hidden speakers line and the filled-out section of a
// note. It reads and writes bytes only; the vault, the web server and the apps do the storing.
package audire

import (
	"path"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Folder is the top-level folder new recordings are made in, on every device.
const Folder = "Audire"

const (
	AudioExt      = ".opus"
	TranscriptExt = ".vtt"
)

// NoteName is the name (without .md) a new recording's note gets, by the minute like a quick note: "Dec 13 14.02".
func NoteName(t time.Time) string { return t.Format("Jan 2 15.04") }

// Recording is one recording of a note: its audio file and the transcript beside it, as file names in the note's
// folder. Transcript is "" until one is written.
type Recording struct {
	Audio      string `json:"audio"`
	Transcript string `json:"transcript,omitempty"`
}

// Base is the recording's name without its extension ("Dec 13 14.02 2").
func (r Recording) Base() string { return strings.TrimSuffix(r.Audio, path.Ext(r.Audio)) }

// IsAudio reports whether a file name is a recording's audio.
func IsAudio(name string) bool { return strings.EqualFold(path.Ext(name), AudioExt) }

// IsTranscript reports whether a file name is a transcript.
func IsTranscript(name string) bool { return strings.EqualFold(path.Ext(name), TranscriptExt) }

// TranscriptName is the transcript's file name for an audio file name.
func TranscriptName(audio string) string {
	return strings.TrimSuffix(audio, path.Ext(audio)) + TranscriptExt
}

// Recordings lists the recordings among a note's attached files (paths or names; only the last part counts), in the
// order they were made: "N" before "N 2" before "N 3". A transcript with no audio (the audio removed to save space)
// still counts, with Audio named as it was.
func Recordings(files []string) []Recording {
	audio, vtt := map[string]bool{}, map[string]bool{}
	for _, f := range files {
		name := path.Base(f)
		switch {
		case IsAudio(name):
			audio[strings.TrimSuffix(name, path.Ext(name))] = true
		case IsTranscript(name):
			vtt[strings.TrimSuffix(name, path.Ext(name))] = true
		}
	}
	bases := map[string]bool{}
	for b := range audio {
		bases[b] = true
	}
	for b := range vtt {
		bases[b] = true
	}
	var out []Recording
	for b := range bases {
		r := Recording{Audio: b + AudioExt}
		if vtt[b] {
			r.Transcript = b + TranscriptExt
		}
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool {
		bi, ni := splitNumber(out[i].Base())
		bj, nj := splitNumber(out[j].Base())
		if bi != bj {
			return bi < bj
		}
		return ni < nj
	})
	return out
}

// splitNumber splits "Dec 13 14.02 2" into "Dec 13 14.02" and 2; a name with no number counts as 1.
func splitNumber(base string) (string, int) {
	if i := strings.LastIndexByte(base, ' '); i > 0 {
		if n, err := strconv.Atoi(base[i+1:]); err == nil && n >= 2 {
			return base[:i], n
		}
	}
	return base, 1
}

// NextAudioName is the audio file name for a new recording into a note named noteBase (its file name without .md),
// given the names already in its folder: "noteBase.opus" first, then "noteBase 2.opus", "noteBase 3.opus"…, skipping any
// taken by an audio file or a transcript.
func NextAudioName(noteBase string, taken []string) string {
	used := map[string]bool{}
	for _, t := range taken {
		used[strings.ToLower(path.Base(t))] = true
	}
	for n := 1; ; n++ {
		base := noteBase
		if n > 1 {
			base += " " + strconv.Itoa(n)
		}
		if !used[strings.ToLower(base+AudioExt)] && !used[strings.ToLower(base+TranscriptExt)] {
			return base + AudioExt
		}
	}
}
