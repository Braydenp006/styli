// Package itinerarium reads and writes a Markdown note that records a path
// through other notes: a title, a description, and numbered links with
// optional identifiers and commentary.
package itinerarium

import (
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
	for i, e := range p.Entries {
		fmt.Fprintf(&b, "%d. [%s](%s)", i+1, e.Title, e.Path)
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
