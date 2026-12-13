package paths

import (
	"path"
	"strings"
)

// Lookup supplies the note queries the resolver needs. Keeping them as
// callbacks lets the caller decide what counts as a live note.
type Lookup struct {
	PathOf func(id string) (path string, ok bool) // note's current main file, slash path from the vault root; ok false when gone or in the trash
	IDOf   func(path string) (id string, ok bool) // note at a vault-root path; ok false when none
}

// Status is what Resolve did with one entry.
type Status int

const (
	Found   Status = iota // the entry points at a live note
	Missing               // no live note found; the entry is left exactly as it was
)

// Resolve repairs p.Entries in place and returns one Status per entry.
// dir is the folder of the path file, as a slash path from the vault root
// ("" for the root).
func (p *Path) Resolve(dir string, l Lookup) []Status {
	statuses := make([]Status, len(p.Entries))
	for i := range p.Entries {
		statuses[i] = resolveEntry(&p.Entries[i], dir, l)
	}
	return statuses
}

// resolveEntry finds e's note by ID, else by its link (adding the ID), and
// rewrites a stale link. A note it cannot find is left exactly as it was.
func resolveEntry(e *Entry, dir string, l Lookup) Status {
	if e.ID != "" {
		target, ok := l.PathOf(e.ID)
		if !ok {
			return Missing
		}
		e.Path = relTo(dir, target)
		return Found
	}
	id, ok := l.IDOf(path.Join(dir, e.Path))
	if !ok {
		return Missing
	}
	e.ID = id
	return Found
}

// relTo makes target, a slash path from the vault root, relative to dir.
func relTo(dir, target string) string {
	from := slashParts(dir)
	to := slashParts(target)

	common := 0
	for common < len(from) && common < len(to) && from[common] == to[common] {
		common++
	}

	parts := make([]string, 0, len(from)-common+len(to)-common)
	for i := common; i < len(from); i++ {
		parts = append(parts, "..")
	}
	parts = append(parts, to[common:]...)

	if len(parts) == 0 {
		return "."
	}
	return path.Join(parts...)
}

func slashParts(p string) []string {
	var parts []string
	for _, part := range strings.Split(p, "/") {
		if part == "" || part == "." {
			continue
		}
		parts = append(parts, part)
	}
	return parts
}
