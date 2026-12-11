package itinerarium

import (
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"strings"

	"styli/core/internal/vault"
)

// What a piece card shows, and what an overview was made from.

var (
	headingLine = regexp.MustCompile(`^ {0,3}(#{1,6})(?:[ \t]+(.*?))?(?:[ \t]+#+)?[ \t]*$`)
	fenceLine   = regexp.MustCompile("^ {0,3}(```+|~~~+)")
)

// Heading is one heading of a typed note.
type Heading struct {
	Level int    `json:"level"`
	Text  string `json:"text"`
}

// Headings lists the note's headings in order, leaving out lines inside code
// blocks, which only look like headings.
func Headings(markdown string) []Heading {
	var out []Heading
	forHeadings(markdown, func(_ int, h Heading) bool {
		out = append(out, h)
		return true
	})
	return out
}

// Section is the part of the note under the first heading whose text is
// heading (spaces at the ends and letter case aside): that heading line and
// everything up to the next heading of the same or a higher level. ok is
// false when the note has no such heading.
func Section(markdown, heading string) (string, bool) {
	want := strings.ToLower(strings.TrimSpace(heading))
	lines := strings.Split(strings.ReplaceAll(markdown, "\r\n", "\n"), "\n")
	start, level := -1, 0
	end := len(lines)
	forHeadings(markdown, func(i int, h Heading) bool {
		if start < 0 {
			if strings.ToLower(h.Text) == want {
				start, level = i, h.Level
			}
			return true
		}
		if h.Level <= level {
			end = i
			return false
		}
		return true
	})
	if start < 0 {
		return "", false
	}
	return strings.TrimRight(strings.Join(lines[start:end], "\n"), "\n") + "\n", true
}

// forHeadings calls f with each heading and its line number until f says stop.
func forHeadings(markdown string, f func(line int, h Heading) bool) {
	fence := ""
	for i, line := range strings.Split(strings.ReplaceAll(markdown, "\r\n", "\n"), "\n") {
		if m := fenceLine.FindStringSubmatch(line); m != nil {
			switch {
			case fence == "":
				fence = m[1][:1]
			case strings.HasPrefix(m[1], fence):
				fence = ""
			}
			continue
		}
		if fence != "" {
			continue
		}
		if m := headingLine.FindStringSubmatch(line); m != nil {
			if !f(i, Heading{Level: len(m[1]), Text: strings.TrimSpace(m[2])}) {
				return
			}
		}
	}
}

// NoteText is the Markdown of a note: a typed note's own text, or what the
// reader made of a handwritten one (empty until it has read it).
func NoteText(v *vault.Vault, id string) ([]byte, error) {
	g, err := v.Get(id)
	if err != nil {
		return nil, err
	}
	if g.Dir != "" {
		b, _, err := v.NotebookNote(id)
		return b, err
	}
	b, _, err := v.ReadNote(id)
	return b, err
}

// SourceTag names the text of the notes ids, in order, as an overview was
// written from it: when any of them changes, so does the tag. ok is false
// when a note cannot be read here (not on this device, or gone).
func SourceTag(v *vault.Vault, ids []string) (string, bool) {
	h := sha256.New()
	for _, id := range ids {
		b, err := NoteText(v, id)
		if err != nil {
			return "", false
		}
		h.Write([]byte(id))
		h.Write([]byte{0})
		h.Write(b)
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))[:16], true
}
