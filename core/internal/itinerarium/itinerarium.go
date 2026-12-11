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
	Path    string // the file the link names, with %20 and the like undone (see link.go)
	ID      string // from <!-- styli:id=ID -->; "" when the comment is absent
	Comment string // commentary lines joined with "\n", unindented; "" when none

	// Only for a note on a piece card: which part of the note it shows (see
	// board.go). Part is "heading:Title" or "page:file name"; Area is a box on
	// that page as "x,y,w,h" fractions of the page, "" for the whole page.
	Part, Area string
}

// Path is a whole itinerarium file.
type Path struct {
	Title       string
	Description string // text between the title and the first entry, trimmed
	Entries     []Entry
	Ending      Ending // the wrap-up after the last stop; see ending.go
	Board       []Card // cards around the stops; see board.go
	BoardLead   string // lines between the board's marker and its first card, kept as written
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

	var desc, lead []string
	titled, onBoard, onEnding, ended := false, false, false, false
	for _, line := range lines[first+1:] {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		// Everything after the board's marker belongs to the board.
		if onBoard {
			if c, ok := parseCardHead(trimmed); ok {
				p.Board = append(p.Board, c)
			} else if len(p.Board) == 0 {
				lead = append(lead, trimmed)
			} else {
				p.Board[len(p.Board)-1].addBodyLine(trimmed)
			}
			continue
		}
		if trimmed == boardMarker {
			onBoard = true
			continue
		}
		// The ending's marker: the lines after it are its text, until the
		// board. A second marker (two endings met in a merge) adds to the
		// first, so no line is lost.
		if e, ok := parseEndingHead(trimmed); ok {
			if !ended {
				text := p.Ending.Text
				p.Ending = e
				p.Ending.Text = text
				ended = true
			}
			onEnding = true
			continue
		}
		// An entry under the ending (a stop added on another device) is
		// still a stop, never text.
		if onEnding && entryLine.MatchString(line) {
			onEnding = false
		}
		if onEnding {
			if p.Ending.Text == "" {
				p.Ending.Text = trimmed
			} else {
				p.Ending.Text += "\n" + trimmed
			}
			continue
		}
		if !titled && (trimmed == "#" || strings.HasPrefix(trimmed, "# ")) {
			p.Title = strings.TrimSpace(strings.TrimPrefix(trimmed, "#"))
			titled = true
			continue
		}
		if m := entryLine.FindStringSubmatch(line); m != nil {
			p.Entries = append(p.Entries, Entry{Title: m[1], Path: readLink(m[2]), ID: m[3]})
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
	p.BoardLead = strings.Join(lead, "\n")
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
		fmt.Fprintf(&b, "1. [%s](%s)", e.Title, writeLink(e.Path))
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
	if strings.TrimSpace(p.Ending.Text) != "" {
		b.WriteString("\n")
		p.Ending.write(&b)
	}
	if len(p.Board) > 0 || p.BoardLead != "" {
		b.WriteString("\n")
		b.WriteString(boardMarker)
		b.WriteString("\n")
		for _, line := range strings.Split(p.BoardLead, "\n") {
			if line = strings.TrimSpace(line); line != "" {
				b.WriteString("\n")
				b.WriteString(line)
				b.WriteString("\n")
			}
		}
		for _, c := range p.Board {
			b.WriteString("\n")
			c.write(&b)
		}
	}
	return b.String()
}

// ErrInvalid is returned by Check for a Path whose text would not read back
// as the same Path.
var ErrInvalid = errors.New("itinerarium: entry cannot be written")

// Check reports whether p.String() would parse back to p: no line breaks in
// the title, link or ID, no "]" in a link's text, an ID
// with no spaces or "-->", and no description or commentary line that would
// read as an entry.
func (p Path) Check() error {
	if strings.ContainsAny(p.Title, "\r\n") {
		return fmt.Errorf("%w: title has a line break", ErrInvalid)
	}
	for _, line := range strings.Split(p.Description, "\n") {
		if entryLine.MatchString(line) || strings.TrimSpace(line) == boardMarker || endingLine.MatchString(strings.TrimSpace(line)) {
			return fmt.Errorf("%w: a description line reads as an entry", ErrInvalid)
		}
	}
	for i, e := range p.Entries {
		switch {
		case e.Path == "" || strings.ContainsAny(e.Path, "\r\n"):
			return fmt.Errorf("%w: entry %d: link", ErrInvalid, i+1)
		case strings.ContainsAny(e.Title, "\r\n]"):
			return fmt.Errorf("%w: entry %d: title", ErrInvalid, i+1)
		case strings.ContainsAny(e.ID, " \t\r\n") || strings.Contains(e.ID, "-->"):
			return fmt.Errorf("%w: entry %d: ID", ErrInvalid, i+1)
		}
		for _, line := range strings.Split(e.Comment, "\n") {
			if t := strings.TrimSpace(line); entryLine.MatchString(line) || t == marker || t == boardMarker || endingLine.MatchString(t) {
				return fmt.Errorf("%w: entry %d: comment line reads as an entry", ErrInvalid, i+1)
			}
		}
	}
	if err := p.Ending.check(); err != nil {
		return err
	}
	for _, line := range strings.Split(p.BoardLead, "\n") {
		if t := strings.TrimSpace(line); t == marker || t == boardMarker || cardLine.MatchString(t) || endingLine.MatchString(t) {
			return fmt.Errorf("%w: a line above the board's cards reads as a card", ErrInvalid)
		}
	}
	seen := make(map[string]bool, len(p.Board))
	for _, c := range p.Board {
		if err := c.check(seen); err != nil {
			return err
		}
	}
	return nil
}
