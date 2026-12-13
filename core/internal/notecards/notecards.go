// Package notecards reads and writes a note's cards: sticky notes and to-do
// lists that belong to the note itself, so they show wherever the note does
// (the note, the Nexus, a path's stop, the Tabularium).
//
// A typed note keeps them at the end of its own Markdown, after a marker line.
// A notebook keeps them in a file of their own in its folder, NotebookFile, in
// the same format, since its Markdown is written by the reader page by page:
//
//	Your note's text, as you wrote it.
//
//	<!-- styli:cards -->
//	- sticky <!-- styli:card=K3F9 -->
//	  Ask Dana about the TCP timeout
//
//	- todo <!-- styli:card=Q81B -->
//	  Before Friday
//	  - [ ] Read chapter 4
//	  - [x] Email the TA
//
// Each card is its own lines with a blank line between cards, so two devices
// changing different cards merge cleanly in the ordinary text merge. Every
// body line is kept: "- [ ]" and "- [x]" lines are a card's to-do items and
// any other line is its text, so a card of a kind this version does not know
// is still read and written whole. In another Markdown app the block reads as
// a short list at the bottom of the note, with real tick boxes.
package notecards

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// Marker is the line the cards start after.
const Marker = "<!-- styli:cards -->"

// NotebookFile is where a notebook keeps its cards, in its folder.
const NotebookFile = "styli-cards.md"

// Kinds of card the screens offer. Any other kind is kept as written.
const (
	Sticky = "sticky"
	Todo   = "todo"
)

var (
	cardLine  = regexp.MustCompile(`^-\s+([a-z][a-z0-9-]*)\s+<!--\s*styli:card=([A-Za-z0-9_-]+)((?:\s+[a-z]+=[^\s>]*)*)\s*-->\s*$`)
	itemLine  = regexp.MustCompile(`^-\s+\[( |x|X)\]\s+(.*\S)\s*$`)
	cardID    = regexp.MustCompile(`^[A-Za-z0-9_-]{1,40}$`)
	cardKind  = regexp.MustCompile(`^[a-z][a-z0-9-]{0,19}$`)
	attrText  = regexp.MustCompile(`^[a-z]+=[^\s>]*$`)
	fenceLine = regexp.MustCompile("^ {0,3}(```+|~~~+)")
)

// Card is one sticky note or to-do list.
type Card struct {
	ID    string `json:"id"`              // unique within the note
	Kind  string `json:"kind"`            // Sticky, Todo, or a kind kept as written
	Text  string `json:"text"`            // plain lines joined with "\n"; a to-do list's title
	Items []Item `json:"items"`           // to-do items
	Extra string `json:"extra,omitempty"` // header settings this version does not know; send them back as they came
}

// Item is one line of a to-do list.
type Item struct {
	Done bool   `json:"done"`
	Text string `json:"text"`
}

// Split separates a note's Markdown into its own text and its cards block (the
// marker line and everything after it, trimmed). block is "" when the note
// has none. A marker inside a code block is only text.
func Split(md string) (body, block string) {
	lines := strings.Split(md, "\n")
	fence := ""
	for i, line := range lines {
		if m := fenceLine.FindStringSubmatch(line); m != nil {
			switch {
			case fence == "":
				fence = m[1][:1]
			case strings.HasPrefix(m[1], fence):
				fence = ""
			}
			continue
		}
		if fence == "" && strings.TrimSpace(line) == Marker {
			return strings.Join(lines[:i], "\n"), strings.TrimRight(strings.Join(lines[i:], "\n"), " \t\r\n")
		}
	}
	return md, ""
}

// Join puts a note's text and its cards block back together: the text as it
// was, then a blank line and the block. An empty block leaves the text as it
// is.
func Join(body, block string) string {
	if strings.TrimSpace(block) == "" {
		return body
	}
	body = strings.TrimRight(body, " \t\r\n")
	if body == "" {
		return block + "\n"
	}
	return body + "\n\n" + block + "\n"
}

// Parse reads a cards block, with or without its marker line (a notebook's
// file may have lost it in another app). lead is any lines before the first
// card, kept as written.
func Parse(block string) (cards []Card, lead string) {
	var leads []string
	for _, line := range strings.Split(block, "\n") {
		t := strings.TrimSpace(line)
		if t == "" || t == Marker {
			continue
		}
		if c, ok := parseHead(t); ok {
			cards = append(cards, c)
			continue
		}
		if len(cards) == 0 {
			leads = append(leads, t)
			continue
		}
		c := &cards[len(cards)-1]
		if m := itemLine.FindStringSubmatch(t); m != nil {
			c.Items = append(c.Items, Item{Done: m[1] != " ", Text: m[2]})
		} else if c.Text == "" {
			c.Text = t
		} else {
			c.Text += "\n" + t
		}
	}
	return cards, strings.Join(leads, "\n")
}

func parseHead(t string) (Card, bool) {
	m := cardLine.FindStringSubmatch(t)
	if m == nil {
		return Card{}, false
	}
	return Card{Kind: m[1], ID: m[2], Extra: strings.Join(strings.Fields(m[3]), " ")}, true
}

// Write is the cards block for cards, marker first; "" when there are no cards
// and no lead, so a note with none has no block at all.
func Write(cards []Card, lead string) string {
	if len(cards) == 0 && strings.TrimSpace(lead) == "" {
		return ""
	}
	var b strings.Builder
	b.WriteString(Marker)
	b.WriteString("\n")
	for _, line := range strings.Split(lead, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			b.WriteString(line)
			b.WriteString("\n")
		}
	}
	for i, c := range cards {
		if i > 0 {
			b.WriteString("\n")
		}
		fmt.Fprintf(&b, "- %s <!-- styli:card=%s", c.Kind, c.ID)
		if c.Extra != "" {
			b.WriteString(" " + c.Extra)
		}
		b.WriteString(" -->\n")
		for _, line := range strings.Split(c.Text, "\n") {
			if line = strings.TrimSpace(line); line != "" {
				b.WriteString("  ")
				b.WriteString(line)
				b.WriteString("\n")
			}
		}
		for _, it := range c.Items {
			mark := " "
			if it.Done {
				mark = "x"
			}
			fmt.Fprintf(&b, "  - [%s] %s\n", mark, strings.TrimSpace(it.Text))
		}
	}
	return strings.TrimRight(b.String(), "\n")
}

// ErrInvalid is Check's refusal of a card that would not read back as written.
var ErrInvalid = errors.New("this card can't be saved")

// Check reports whether Write(cards, "") would read back as cards.
func Check(cards []Card) error {
	seen := make(map[string]bool, len(cards))
	for _, c := range cards {
		switch {
		case !cardID.MatchString(c.ID):
			return fmt.Errorf("%w: its name", ErrInvalid)
		case seen[c.ID]:
			return fmt.Errorf("%w: two cards have the name %q", ErrInvalid, c.ID)
		case !cardKind.MatchString(c.Kind):
			return fmt.Errorf("%w: its kind", ErrInvalid)
		}
		seen[c.ID] = true
		for _, attr := range strings.Fields(c.Extra) {
			if !attrText.MatchString(attr) || strings.HasPrefix(attr, "card=") {
				return fmt.Errorf("%w: its settings", ErrInvalid)
			}
		}
		for _, line := range strings.Split(c.Text, "\n") {
			if t := strings.TrimSpace(line); t == Marker || cardLine.MatchString(t) || itemLine.MatchString(t) {
				return fmt.Errorf("%w: a line of its text reads as a to-do or a card", ErrInvalid)
			}
		}
		for _, it := range c.Items {
			t := strings.TrimSpace(it.Text)
			if t == "" || strings.ContainsAny(t, "\r\n") {
				return fmt.Errorf("%w: an empty or broken to-do item", ErrInvalid)
			}
		}
	}
	return nil
}

// Open counts the to-do items not ticked yet, for the count on a note's cover.
func Open(cards []Card) int {
	n := 0
	for _, c := range cards {
		for _, it := range c.Items {
			if !it.Done {
				n++
			}
		}
	}
	return n
}

// Text is every card's words, one per line, for search.
func Text(cards []Card) string {
	var b strings.Builder
	for _, c := range cards {
		if c.Text != "" {
			b.WriteString(c.Text)
			b.WriteString("\n")
		}
		for _, it := range c.Items {
			b.WriteString(it.Text)
			b.WriteString("\n")
		}
	}
	return b.String()
}
