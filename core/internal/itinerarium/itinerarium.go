// Package itinerarium reads and writes a Markdown note that records a path
// through other notes: a title, a description, and numbered links with
// optional identifiers and commentary.
package itinerarium

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

const marker = "<!-- styli:itinerarium -->"

var entryLine = regexp.MustCompile(`^\s*\d+\.\s+\[(.*?)\]\((.*?)\)(?:\s*<!--\s*styli:id=(\S+?)\s*-->)?\s*$`)

// Entry is one step of the path.
type Entry struct {
	Title   string // link text
	Path    string // link target, as written
	ID      string // from <!-- styli:id=ID -->; "" when the comment is absent
	Comment string // commentary lines joined with "\n", unindented; "" when none
}

// Path is a whole itinerarium file.
type Path struct {
	Title       string
	Description string // text between the title and the first entry, trimmed
	Entries     []Entry
}

// Parse reads the file text. ok is false when the marker line is absent.
func Parse(src string) (p Path, ok bool) {
	lines := strings.Split(src, "\n")

	first := -1
	for i, line := range lines {
		if strings.TrimSpace(line) != "" {
			first = i
			break
		}
	}
	if first < 0 || strings.TrimSpace(lines[first]) != marker {
		return Path{}, false
	}

	var desc []string
	titled := false
	for _, line := range lines[first+1:] {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if !titled && (trimmed == "#" || strings.HasPrefix(trimmed, "# ")) {
			p.Title = strings.TrimSpace(strings.TrimPrefix(trimmed, "#"))
			titled = true
			continue
		}
		if m := entryLine.FindStringSubmatch(line); m != nil {
			p.Entries = append(p.Entries, Entry{Title: m[1], Path: m[2], ID: m[3]})
			continue
		}
		if len(p.Entries) == 0 {
			desc = append(desc, trimmed)
			continue
		}
		last := &p.Entries[len(p.Entries)-1]
		if last.Comment == "" {
			last.Comment = trimmed
		} else {
			last.Comment += "\n" + trimmed
		}
	}
	p.Description = strings.TrimSpace(strings.Join(desc, "\n"))
	return p, true
}

// String writes the file text.
func (p Path) String() string {
	var b strings.Builder
	b.WriteString(marker)
	b.WriteString("\n# ")
	b.WriteString(p.Title)
	b.WriteString("\n\n")
	if p.Description != "" {
		b.WriteString(p.Description)
		b.WriteString("\n\n")
	}
	for _, e := range p.Entries {
		// Every entry is "1.": renderers still count 1, 2, 3, and moving an
		// entry changes only its own lines, so reorders merge cleanly.
		fmt.Fprintf(&b, "1. [%s](%s)", e.Title, e.Path)
		if e.ID != "" {
			fmt.Fprintf(&b, " <!-- styli:id=%s -->", e.ID)
		}
		b.WriteString("\n")
		for _, line := range strings.Split(e.Comment, "\n") {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			b.WriteString("   ")
			b.WriteString(line)
			b.WriteString("\n")
		}
	}
	return b.String()
}

// ErrInvalid is returned by Check for a Path whose text would not read back
// as the same Path.
var ErrInvalid = errors.New("itinerarium: entry cannot be written")

// Check reports whether p.String() would parse back to p: no line breaks in
// the title, link or ID, no "]" in a link's text or ")" in its target, an ID
// with no spaces or "-->", and no description or commentary line that would
// read as an entry.
func (p Path) Check() error {
	if strings.ContainsAny(p.Title, "\r\n") {
		return fmt.Errorf("%w: title has a line break", ErrInvalid)
	}
	for _, line := range strings.Split(p.Description, "\n") {
		if entryLine.MatchString(line) {
			return fmt.Errorf("%w: a description line reads as an entry", ErrInvalid)
		}
	}
	for i, e := range p.Entries {
		switch {
		case e.Path == "" || strings.ContainsAny(e.Path, "\r\n)"):
			return fmt.Errorf("%w: entry %d: link", ErrInvalid, i+1)
		case strings.ContainsAny(e.Title, "\r\n]"):
			return fmt.Errorf("%w: entry %d: title", ErrInvalid, i+1)
		case strings.ContainsAny(e.ID, " \t\r\n") || strings.Contains(e.ID, "-->"):
			return fmt.Errorf("%w: entry %d: ID", ErrInvalid, i+1)
		}
		for _, line := range strings.Split(e.Comment, "\n") {
			if entryLine.MatchString(line) || strings.TrimSpace(line) == marker {
				return fmt.Errorf("%w: entry %d: comment line reads as an entry", ErrInvalid, i+1)
			}
		}
	}
	return nil
}
