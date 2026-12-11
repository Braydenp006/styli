package itinerarium

import (
	"errors"
	"fmt"
	"path"
	"regexp"
	"strings"

	"styli/core/internal/vault"
)

// Folder is where new paths are made.
const Folder = "Itineraria"

var badName = regexp.MustCompile(`[\x00-\x1f\x7f\\/:<>"|?*]+`)

// winDevice is a name Windows keeps for a device (CON, NUL, COM1...), which a file can't have there with any extension.
var winDevice = regexp.MustCompile(`(?i)^(con|prn|aux|nul|com[0-9¹²³]|lpt[0-9¹²³])$`)

// FileName is the file name (without .md) a path called title gets: the web's noteFileName, so a path made on any
// device is named alike. No characters a path can't hold, no leading dot, at most 120 characters, "Untitled" if empty.
func FileName(title string) string {
	name := strings.Join(strings.Fields(badName.ReplaceAllString(title, " ")), " ")
	name = strings.TrimLeft(name, ". ")
	if r := []rune(name); len(r) > 120 {
		name = strings.TrimSpace(string(r[:120]))
	}
	name = strings.TrimRight(name, ". ") // Windows drops a trailing dot or space
	if name == "" {
		name = "Untitled"
	}
	if stem, _, _ := strings.Cut(name, "."); winDevice.MatchString(strings.TrimSpace(stem)) {
		name = strings.TrimSpace(stem) + "-1" + strings.TrimPrefix(name, stem)
	}
	return name
}

// Link is the link written in the path file pathFile for target, both slash paths from the vault root.
func Link(pathFile, target string) string {
	dir := path.Dir(pathFile)
	if dir == "." {
		dir = ""
	}
	return relTo(dir, target)
}

// Step is one entry of a new path: the note's title, its main path from the vault root, its ID and a comment.
type Step struct {
	Title, Target, ID, Comment string
}

// Create makes a new path in Folder called title, with these steps, and returns its group. A taken name is refused
// with vault.ErrExists, unless unique, when " (2)", " (3)"… is added until one is free.
func Create(v *vault.Vault, title, description string, steps []Step, unique bool) (vault.Group, error) {
	title = strings.TrimSpace(title)
	name := FileName(title)
	if title == "" {
		title = name
	}
	p := Path{Title: title, Description: strings.TrimSpace(description)}
	for _, s := range steps {
		p.Entries = append(p.Entries, Entry{Title: strings.NewReplacer("[", "", "]", "").Replace(s.Title), ID: s.ID, Comment: s.Comment})
	}
	for n := 1; ; n++ {
		file := path.Join(Folder, name+".md")
		if n > 1 {
			file = path.Join(Folder, fmt.Sprintf("%s (%d).md", name, n))
		}
		for i, s := range steps {
			p.Entries[i].Path = Link(file, s.Target)
		}
		if err := p.Check(); err != nil {
			return vault.Group{}, BadEntry{err}
		}
		g, err := v.CreateNote(file, []byte(p.String()))
		if errors.Is(err, vault.ErrExists) && unique && n < 100 {
			continue
		}
		return g, err
	}
}
