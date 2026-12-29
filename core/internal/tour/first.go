package tour

import (
	"errors"
	"fmt"
	"path"
	"strings"

	"styli/core/internal/paths"
	"styli/core/internal/vault"
)

// First is what someone puts down at the first start: a subject, and up to three things about it. Unlike the sample,
// these become their own notes, kept in the vault.
type First struct {
	Subject string `json:"subject"`
	Know    string `json:"know"`
	Do      string `json:"do"`
	Wonder  string `json:"wonder"`
}

// FirstNote is one of the notes a First becomes. Path is from the vault root, set once it is made.
type FirstNote struct {
	Title string `json:"title"`
	Text  string `json:"text"`
	ID    string `json:"id,omitempty"`
	Path  string `json:"path,omitempty"`
}

// ErrBlank is a First with no subject, or nothing written about it.
var ErrBlank = errors.New("name it, and write something about it")

// Notes is the folder a First goes in and its notes, one for each thing that isn't blank; what needs doing is a list
// to tick off. The apps make them with their own library, MakeFirst makes them in a vault.
func (f First) Notes() (folder string, notes []FirstNote, err error) {
	var todo []string
	for line := range strings.Lines(f.Do) {
		if line = strings.TrimSpace(line); line != "" {
			todo = append(todo, "- [ ] "+line)
		}
	}
	for _, n := range []FirstNote{
		{Title: "What I know", Text: strings.TrimSpace(f.Know)}, {Title: "What to do", Text: strings.Join(todo, "\n")},
		{Title: "What I wonder", Text: strings.TrimSpace(f.Wonder)},
	} {
		if n.Text != "" {
			n.Text = "# " + n.Title + "\n\n" + n.Text + "\n"
			notes = append(notes, n)
		}
	}
	if strings.TrimSpace(f.Subject) == "" || len(notes) == 0 {
		return "", nil, ErrBlank
	}
	return paths.FileName(f.Subject), notes, nil
}

// MakeFirst makes the notes in v and answers the folder and the notes made, those before an error too. The folder is
// always a new one: a taken name gets " (2)".
func MakeFirst(v *vault.Vault, f First) (string, []FirstNote, error) {
	name, notes, err := f.Notes()
	if err != nil {
		return "", nil, err
	}
	groups, err := v.List()
	if err != nil {
		return "", nil, err
	}
	taken := map[string]bool{}
	for _, g := range groups {
		if p, ok := paths.MainPath(g); ok {
			top, _, _ := strings.Cut(p, "/")
			taken[strings.ToLower(top)] = true
		}
	}
	folder := name
	for n := 2; taken[strings.ToLower(folder)]; n++ {
		folder = fmt.Sprintf("%s (%d)", name, n)
	}
	for i, n := range notes {
		p := path.Join(folder, n.Title+".md")
		g, err := v.CreateNote(p, []byte(n.Text))
		if err != nil {
			return folder, notes[:i], fmt.Errorf("making %s: %w", n.Title, err)
		}
		notes[i].ID, notes[i].Path = g.ID, p
	}
	return folder, notes, nil
}

// Join keeps the notes at these paths from the vault root as a path called title, in the order given.
func Join(v *vault.Vault, title string, at []string) (vault.Group, error) {
	groups, err := v.List()
	if err != nil {
		return vault.Group{}, err
	}
	ids := map[string]string{}
	for _, g := range groups {
		if p, ok := paths.MainPath(g); ok {
			ids[p] = g.ID
		}
	}
	steps := make([]paths.Step, 0, len(at))
	for _, p := range at {
		if id, ok := ids[p]; ok { // one deleted since is left out
			steps = append(steps, paths.Step{Title: strings.TrimSuffix(path.Base(p), ".md"), Target: p, ID: id})
		}
	}
	return paths.Create(v, title, "", steps, true)
}
