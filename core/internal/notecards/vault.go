package notecards

import (
	"crypto/rand"
	"errors"
	"io"
	"strings"

	"styli/core/internal/vault"
)

// Reading and changing a note's cards in a vault, shared by the web server and
// the apps so they never drift apart. A change is one card put or taken away:
// the note is read again and written against the version read, so text typed
// in the note meanwhile, or another card changed, is never lost.

// ErrContested: the note is marked as a conflict; its text holds both sides
// of a clash, which the editor settles first.
var ErrContested = errors.New("this note was changed on two devices. Settle it in the editor first")

// Loaded is a note's cards as the screens get them.
type Loaded struct {
	Cards    []Card `json:"cards"`
	Version  string `json:"version"`  // the note's (a typed note) or the cards file's (a notebook) version
	ReadOnly bool   `json:"readonly"` // marked as a conflict
	Open     int    `json:"open"`     // to-do items not ticked
}

// where is a note's cards file: its text, its version, and whether it is a notebook.
type where struct {
	g        vault.Group
	body     string // a typed note's own text, without the block
	block    string
	ver      string
	notebook bool
}

func locate(v *vault.Vault, id string) (where, error) {
	g, err := v.Get(id)
	if err != nil {
		return where{}, err
	}
	w := where{g: g, notebook: g.Dir != ""}
	if !w.notebook {
		text, ver, err := v.ReadNote(id)
		if err != nil {
			return where{}, err
		}
		w.body, w.block = Split(string(text))
		w.ver = ver
		return w, nil
	}
	for i, f := range g.Files {
		if g.Name(f) != NotebookFile {
			continue
		}
		r, _, err := v.OpenFile(id, i)
		if err != nil {
			return where{}, err
		}
		b, err := io.ReadAll(io.LimitReader(r, vault.MaxNoteSize+1))
		r.Close()
		if err != nil {
			return where{}, err
		}
		if int64(len(b)) > vault.MaxNoteSize {
			return where{}, vault.ErrTooLarge
		}
		w.block, w.ver = string(b), f.Version
	}
	return w, nil
}

func (w where) loaded() Loaded {
	cards, _ := Parse(w.block)
	if cards == nil {
		cards = []Card{}
	}
	return Loaded{Cards: cards, Version: w.ver, ReadOnly: w.g.Conflict, Open: Open(cards)}
}

// Load reads the note id's cards.
func Load(v *vault.Vault, id string) (Loaded, error) {
	w, err := locate(v, id)
	if err != nil {
		return Loaded{}, err
	}
	return w.loaded(), nil
}

// NewID is a fresh card ID: eight letters and digits, so two devices adding
// cards at once never pick the same one.
func NewID() string {
	const abc = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	b := make([]byte, 8)
	rand.Read(b)
	for i := range b {
		b[i] = abc[int(b[i])%len(abc)]
	}
	return string(b)
}

// Change puts card (one with no ID is given a new one; a new one is added at the end, or at index at when
// 0 <= at; one with the ID of a card already there replaces it where it is),
// or, when card is nil, takes away the card named remove. Taking away a card
// that is not there changes nothing. It refuses a note marked as a conflict
// (ErrContested) and a card that would not read back (ErrInvalid).
func Change(v *vault.Vault, id string, card *Card, at int, remove string) (Loaded, error) {
	if card != nil {
		c := tidy(*card)
		if c.ID == "" {
			c.ID = NewID()
		}
		card = &c
		if err := Check([]Card{c}); err != nil {
			return Loaded{}, err
		}
	}
	for try := 0; ; try++ {
		w, err := locate(v, id)
		if err != nil {
			return Loaded{}, err
		}
		if w.g.Conflict {
			return Loaded{}, ErrContested
		}
		cards, lead := Parse(w.block)
		cards, err = Edit(cards, card, at, remove)
		if err != nil {
			return Loaded{}, err
		}
		block := Write(cards, lead)
		if block == strings.TrimRight(w.block, " \t\r\n") {
			return w.loaded(), nil
		}
		var ver string
		if w.notebook {
			content := ""
			if block != "" {
				content = block + "\n"
			}
			ver, err = v.PutNotebookFile(id, NotebookFile, []byte(content), w.ver)
		} else {
			ver, err = v.WriteNote(id, []byte(Join(w.body, block)), w.ver)
		}
		if errors.Is(err, vault.ErrConflict) && try < 3 {
			continue // changed meanwhile: read it again and put the card into that
		}
		if err != nil {
			return Loaded{}, err
		}
		w.block, w.ver = block, ver
		return w.loaded(), nil
	}
}

// Edit is Change on cards already read: card put (tidied; at as for Change) or,
// when card is nil, the card remove taken away. It refuses cards that would not
// read back (ErrInvalid).
func Edit(cards []Card, card *Card, at int, remove string) ([]Card, error) {
	if card != nil {
		c := tidy(*card)
		card = &c
	}
	cards = apply(cards, card, at, remove)
	if err := Check(cards); err != nil {
		return nil, err
	}
	return cards, nil
}

func apply(cards []Card, card *Card, at int, remove string) []Card {
	if card == nil {
		out := cards[:0:0]
		for _, c := range cards {
			if c.ID != remove {
				out = append(out, c)
			}
		}
		return out
	}
	for i, c := range cards {
		if c.ID == card.ID {
			cards[i] = *card
			return cards
		}
	}
	if at < 0 || at > len(cards) {
		at = len(cards)
	}
	return append(cards[:at:at], append([]Card{*card}, cards[at:]...)...)
}

// tidy trims a card as the screens send it: blank lines and spaces around
// lines go, as do to-do items left empty.
func tidy(c Card) Card {
	var lines []string
	for _, l := range strings.Split(strings.ReplaceAll(c.Text, "\r", ""), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			lines = append(lines, l)
		}
	}
	c.Text = strings.Join(lines, "\n")
	items := make([]Item, 0, len(c.Items))
	for _, it := range c.Items {
		if it.Text = strings.TrimSpace(it.Text); it.Text != "" {
			items = append(items, it)
		}
	}
	c.Items = items
	return c
}
