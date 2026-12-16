package audire

import (
	"bytes"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Speakers' names are kept in the note, not the transcript (plan, Part 4, Who spoke): one hidden line per recording,
//
//	<!-- styli:speakers rec=Dec%2013%2014.02.opus 1=Dana 2=Sam%20Lee -->
//
// keyed by the number of "Speaker N" (or "you" for "You"), each value escaped like a query value. Renaming merges like
// any edit to the note, and the transcript file stays as it was written.

const speakersMark = "<!-- styli:speakers "

var speakersRe = regexp.MustCompile(`(?m)^<!-- styli:speakers ([^\n]*?) -->[ \t]*\r?\n?`)

// Names maps a speaker's key ("1", "2"… or "you") to the name the person gave it.
type Names map[string]string

// Key is the key of a speaker as the transcript marks it: "You" is "you", "Speaker 3" is "3" (and "Person 3", as
// transcripts said before 2026-12-15), anything else itself.
func Key(speaker string) string {
	if strings.EqualFold(speaker, "You") {
		return "you"
	}
	for _, p := range []string{"Speaker ", "Person "} {
		if n, ok := strings.CutPrefix(speaker, p); ok {
			if _, err := strconv.Atoi(n); err == nil {
				return n
			}
		}
	}
	return speaker
}

// Label is the name a speaker is shown with: the person's own name for it, else "Speaker N" for a numbered speaker,
// else as the transcript marks it.
func (n Names) Label(speaker string) string {
	k := Key(speaker)
	if name := n[k]; name != "" {
		return name
	}
	if _, err := strconv.Atoi(k); err == nil {
		return "Speaker " + k
	}
	return speaker
}

// ReadNames finds the names given to the speakers of the recording audio in a note.
func ReadNames(note []byte, audio string) Names {
	for _, m := range speakersRe.FindAllSubmatch(note, -1) {
		rec, names := parseSpeakers(string(m[1]))
		if rec == audio {
			return names
		}
	}
	return Names{}
}

func parseSpeakers(s string) (string, Names) {
	rec, names := "", Names{}
	for _, f := range strings.Fields(s) {
		k, v, ok := strings.Cut(f, "=")
		if !ok {
			continue
		}
		v, err := url.QueryUnescape(v)
		if err != nil {
			continue
		}
		if k == "rec" {
			rec = v
		} else if v = cleanName(v); v != "" {
			names[k] = v
		}
	}
	return rec, names
}

// cleanName keeps a name to one short line with nothing that could end the comment.
func cleanName(s string) string {
	s = strings.ReplaceAll(s, "--", "-")
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > 60 {
		s = string(r[:60])
	}
	return s
}

func speakersLine(audio string, names Names) string {
	keys := make([]string, 0, len(names))
	for k, v := range names {
		if cleanName(v) != "" && validKey(k) {
			keys = append(keys, k)
		}
	}
	if len(keys) == 0 {
		return ""
	}
	sort.Slice(keys, func(i, j int) bool {
		a, ea := strconv.Atoi(keys[i])
		b, eb := strconv.Atoi(keys[j])
		if ea == nil && eb == nil {
			return a < b
		}
		return keys[i] < keys[j]
	})
	var b strings.Builder
	b.WriteString(speakersMark + "rec=" + url.QueryEscape(audio))
	for _, k := range keys {
		b.WriteString(" " + k + "=" + url.QueryEscape(cleanName(names[k])))
	}
	b.WriteString(" -->\n")
	return b.String()
}

func validKey(k string) bool {
	if k == "you" {
		return true
	}
	n, err := strconv.Atoi(k)
	return err == nil && n >= 1 && n <= 99
}

// SetNames writes the names of the recording audio's speakers into a note: its line is replaced, or added after the
// filled-out section (before a cards block, if any). Names left empty drop the line.
func SetNames(note []byte, audio string, names Names) []byte {
	line := speakersLine(audio, names)
	for _, loc := range speakersRe.FindAllSubmatchIndex(note, -1) {
		rec, _ := parseSpeakers(string(note[loc[2]:loc[3]]))
		if rec == audio {
			out := append([]byte{}, note[:loc[0]]...)
			out = append(out, line...)
			return append(out, note[loc[1]:]...)
		}
	}
	if line == "" {
		return note
	}
	at := tailStart(note)
	out := append([]byte{}, bytes.TrimRight(note[:at], "\n")...)
	if len(out) > 0 {
		out = append(out, "\n\n"...)
	}
	out = append(out, line...)
	if rest := note[at:]; len(rest) > 0 {
		out = append(out, '\n')
		out = append(out, rest...)
	}
	return out
}
