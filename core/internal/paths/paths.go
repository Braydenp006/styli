// Package paths reads and writes a Markdown note that records a path through
// other notes: a title, a description, and numbered links with optional
// identifiers and commentary. The Nexus draws a path on the map.
package paths

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// Marker is a path's first line.
const Marker = "<!-- styli:path -->"

// cardsMarker starts the note's sticky notes and to-dos (see the notecards
// package). A path keeps that block as written, after everything else.
const cardsMarker = "<!-- styli:cards -->"

var entryLine = regexp.MustCompile(`^\s*\d+\.\s+\[(.*?)\]\((.*?)\)(?:\s*<!--\s*styli:([^>]*?)\s*-->)?\s*$`)

func parseEntryComment(raw string) (id string, from []string) {
	for _, tok := range strings.Fields(raw) {
		switch {
		case strings.HasPrefix(tok, "id="):
			id = strings.TrimPrefix(tok, "id=")
		case strings.HasPrefix(tok, "from="):
			for _, f := range strings.Split(strings.TrimPrefix(tok, "from="), ",") {
				if f != "" {
					from = append(from, f)
				}
			}
		}
	}
	return id, from
}

// Entry is one step of the path.
type Entry struct {
	Title   string   // link text
	Path    string   // the file the link names, with %20 and the like undone (see link.go)
	ID      string   // from <!-- styli:id=ID -->; "" when the comment is absent
	From    []string // optional parent stop IDs from from=ID1,ID2 (branches / rejoins); empty means previous stop
	Comment string   // commentary lines joined with "\n", unindented; "" when none
}

// Path is a whole path file.
type Path struct {
	Title       string
	Description string // text between the title and the first entry, trimmed
	Entries     []Entry
	Overview    Overview // a summing up of the path after the last stop; see overview.go
	Cards       string   // the note's cards block, from its marker to the end, kept as written; "" when none
}

// IsPath reports whether the note text's first non-blank line is the marker.
func IsPath(src string) bool {
	for _, line := range strings.Split(src, "\n") {
		if t := strings.TrimSpace(line); t != "" {
			return t == Marker
		}
	}
	return false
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
	if first < 0 || strings.TrimSpace(lines[first]) != Marker {
		return Path{}, false
	}

	var desc []string
	titled, onOverview, seen := false, false, false
	for i, line := range lines[first+1:] {
		trimmed := strings.TrimSpace(line)
		if trimmed == cardsMarker {
			p.Cards = strings.TrimRight(strings.Join(lines[first+1+i:], "\n"), " \t\r\n")
			break
		}
		if trimmed == "" {
			continue
		}
		// The overview's marker: the lines after it are its text. A second
		// marker (two overviews met in a merge) adds to the first, so no line
		// is lost.
		if o, ok := parseOverviewHead(trimmed); ok {
			if !seen {
				text := p.Overview.Text
				p.Overview = o
				p.Overview.Text = text
				seen = true
			}
			onOverview = true
			continue
		}
		// An entry under the overview (a stop added on another device) is
		// still a stop, never text.
		if onOverview && entryLine.MatchString(line) {
			onOverview = false
		}
		if onOverview {
			if p.Overview.Text == "" {
				p.Overview.Text = trimmed
			} else {
				p.Overview.Text += "\n" + trimmed
			}
			continue
		}
		if !titled && (trimmed == "#" || strings.HasPrefix(trimmed, "# ")) {
			p.Title = strings.TrimSpace(strings.TrimPrefix(trimmed, "#"))
			titled = true
			continue
		}
		if m := entryLine.FindStringSubmatch(line); m != nil {
			id, from := parseEntryComment(m[3])
			p.Entries = append(p.Entries, Entry{Title: m[1], Path: readLink(m[2]), ID: id, From: from})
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
	b.WriteString(Marker)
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
		var meta []string
		if e.ID != "" {
			meta = append(meta, "id="+e.ID)
		}
		if len(e.From) > 0 {
			meta = append(meta, "from="+strings.Join(e.From, ","))
		}
		if len(meta) > 0 {
			fmt.Fprintf(&b, " <!-- styli:%s -->", strings.Join(meta, " "))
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
	if strings.TrimSpace(p.Overview.Text) != "" {
		b.WriteString("\n")
		p.Overview.write(&b)
	}
	if p.Cards != "" {
		b.WriteString("\n")
		b.WriteString(p.Cards)
		b.WriteString("\n")
	}
	return b.String()
}

// ErrInvalid is returned by Check for a Path whose text would not read back
// as the same Path.
var ErrInvalid = errors.New("path: entry cannot be written")

// readsAsMarkup reports whether a plain line would read back as something
// else: an entry or a marker.
func readsAsMarkup(line string) bool {
	t := strings.TrimSpace(line)
	return t == Marker || t == cardsMarker || overviewLine.MatchString(t) || entryLine.MatchString(line)
}

// Check reports whether p.String() would parse back to p: no line breaks in
// the title, link or ID, no "]" in a link's text, an ID with no spaces or
// "-->", and no description or commentary line that would read as an entry or
// a marker.
func (p Path) Check() error {
	if strings.ContainsAny(p.Title, "\r\n") {
		return fmt.Errorf("%w: title has a line break", ErrInvalid)
	}
	for _, line := range strings.Split(p.Description, "\n") {
		if readsAsMarkup(line) {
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
		for _, f := range e.From {
			if f == "" || strings.ContainsAny(f, " \t\r\n,") || strings.Contains(f, "-->") {
				return fmt.Errorf("%w: entry %d: from", ErrInvalid, i+1)
			}
		}
		for _, line := range strings.Split(e.Comment, "\n") {
			if readsAsMarkup(line) {
				return fmt.Errorf("%w: entry %d: comment line reads as an entry", ErrInvalid, i+1)
			}
		}
	}
	if p.Cards != "" && strings.TrimSpace(strings.SplitN(p.Cards, "\n", 2)[0]) != cardsMarker {
		return fmt.Errorf("%w: cards", ErrInvalid)
	}
	return p.Overview.check()
}
