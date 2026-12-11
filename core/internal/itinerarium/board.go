package itinerarium

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// The board: cards placed around a path's stops (sticky notes, to-do lists,
// groups of notes). They are kept in the path's own file, after the entries,
// under a marker line, one list item per card:
//
//	<!-- styli:board -->
//
//	- sticky <!-- styli:card=k3f9 on=ID3 at=40,-180 -->
//	  Ask about NADH in Thursday's class.
//
//	- todo <!-- styli:card=x81c on=ID3 at=0,260 -->
//	  - [x] Read chapter 9
//	  - [ ] Redraw the Krebs cycle
//
//	- group <!-- styli:card=p2aa on=ID4 at=-10,230 -->
//	  Where the heat goes
//	  - [Heat engines](../Physics/Heat%20engines.md) <!-- styli:id=ID7 -->
//
//	- piece <!-- styli:card=q7 on=ID3 at=0,200 -->
//	  - [Photosynthesis](Photosynthesis.md) <!-- styli:id=ID2 part=heading:Light%20reactions -->
//
//	- overview <!-- styli:card=v1 on=ID3 at=0,-200 made=9f3c0a1b2c3d4e5f -->
//	  Cells turn sugar into ATP in three stages.
//	  - [Cell respiration](Cell%20respiration.md) <!-- styli:id=ID3 -->
//
// A piece shows part of a note, drawn from the note each time the board opens
// (the section under a heading, or a page or a box on a page of a handwritten
// note), so only where it is is saved, never a copy. An overview's text was
// written by the person's reader from the notes it lists; "made" says which
// versions of them (SourceTag), so the screens can say when one changed.
//
// Each card is its own lines with a blank line between cards, so two devices
// moving or editing different cards merge cleanly in the ordinary Markdown
// merge, as reorders do. "on" ties a card to the stop whose note has that ID,
// and "at" is then where the card sits from that stop, so a card follows its
// stop when the path is reordered; without "on", "at" is a place on the board.
// Every body line is kept: plain lines are the card's text, "- [ ]" and
// "- [x]" lines its to-do items, and "- [Title](link)" lines its notes, so a
// card of a kind this version does not know is still read and written whole.

const boardMarker = "<!-- styli:board -->"

// Kinds of card the screens offer. Any other kind is kept as written.
const (
	Sticky   = "sticky"
	Todo     = "todo"
	Group    = "group"
	Piece    = "piece"
	Overview = "overview"
)

// MaxPlace bounds a card's coordinates either way, in board pixels.
const MaxPlace = 1000000

var (
	cardLine = regexp.MustCompile(`^-\s+([a-z][a-z0-9-]*)\s+<!--\s*styli:card=([A-Za-z0-9_-]+)((?:\s+[a-z]+=[^\s>]*)*)\s*-->\s*$`)
	itemLine = regexp.MustCompile(`^-\s+\[( |x|X)\]\s+(.*\S)\s*$`)
	noteLine = regexp.MustCompile(`^-\s+\[(.*?)\]\((.*?)\)(?:\s*<!--\s*styli:id=([^\s>]+?)((?:\s+[a-z]+=[^\s>]*)*)\s*-->)?\s*$`)
	cardID   = regexp.MustCompile(`^[A-Za-z0-9_-]{1,40}$`)
	cardKind = regexp.MustCompile(`^[a-z][a-z0-9-]{0,19}$`)
	tieID    = regexp.MustCompile(`^[A-Za-z0-9_.-]*$`)
	madeTag  = regexp.MustCompile(`^[A-Za-z0-9]{0,64}$`)
	areaText = regexp.MustCompile(`^[0-9.]+,[0-9.]+,[0-9.]+,[0-9.]+$`)
	attrText = regexp.MustCompile(`^[a-z]+=[^\s>]*$`)
)

// Card is one thing placed on the board.
type Card struct {
	ID    string  // unique within the path
	Kind  string  // Sticky, Todo, Group, or a kind kept as written
	On    string  // ID of the stop's note it is tied to; "" when loose
	X, Y  int     // from the stop when tied, else on the board
	Text  string  // plain lines joined with "\n"; a group's first line is its name
	Items []Item  // to-do items
	Notes []Entry // notes it links to (Comment unused)
	Made  string  // an overview's SourceTag when it was written
	Extra string  // header settings this version does not know, kept as written
}

// Item is one line of a to-do list.
type Item struct {
	Done bool   `json:"done"`
	Text string `json:"text"`
}

// parseCardHead reads a card's first line; ok is false when it is not one.
func parseCardHead(line string) (c Card, ok bool) {
	m := cardLine.FindStringSubmatch(strings.TrimSpace(line))
	if m == nil {
		return Card{}, false
	}
	c = Card{Kind: m[1], ID: m[2]}
	for _, attr := range strings.Fields(m[3]) {
		k, v, _ := strings.Cut(attr, "=")
		switch k {
		case "on":
			c.On = v
		case "at":
			xs, ys, _ := strings.Cut(v, ",")
			x, errx := strconv.Atoi(xs)
			y, erry := strconv.Atoi(ys)
			if errx == nil && erry == nil {
				c.X, c.Y = x, y
			}
		case "made":
			c.Made = v
		default:
			c.Extra = strings.TrimSpace(c.Extra + " " + attr)
		}
	}
	return c, true
}

// addBodyLine files one line under the card it follows.
func (c *Card) addBodyLine(trimmed string) {
	if m := itemLine.FindStringSubmatch(trimmed); m != nil {
		c.Items = append(c.Items, Item{Done: m[1] != " ", Text: m[2]})
		return
	}
	if m := noteLine.FindStringSubmatch(trimmed); m != nil {
		n := Entry{Title: m[1], Path: readLink(m[2]), ID: m[3]}
		for _, attr := range strings.Fields(m[4]) {
			k, v, _ := strings.Cut(attr, "=")
			switch k {
			case "part":
				n.Part = readLink(v)
			case "area":
				n.Area = v
			}
		}
		c.Notes = append(c.Notes, n)
		return
	}
	if c.Text == "" {
		c.Text = trimmed
	} else {
		c.Text += "\n" + trimmed
	}
}

func (c Card) write(b *strings.Builder) {
	fmt.Fprintf(b, "- %s <!-- styli:card=%s", c.Kind, c.ID)
	if c.On != "" {
		fmt.Fprintf(b, " on=%s", c.On)
	}
	fmt.Fprintf(b, " at=%d,%d", c.X, c.Y)
	if c.Made != "" {
		fmt.Fprintf(b, " made=%s", c.Made)
	}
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
		fmt.Fprintf(b, "  - [%s] %s\n", mark, strings.TrimSpace(it.Text))
	}
	for _, n := range c.Notes {
		fmt.Fprintf(b, "  - [%s](%s)", n.Title, writeLink(n.Path))
		if n.ID != "" {
			fmt.Fprintf(b, " <!-- styli:id=%s", n.ID)
			if n.Part != "" {
				b.WriteString(" part=" + writeAttr(n.Part))
			}
			if n.Area != "" {
				b.WriteString(" area=" + n.Area)
			}
			b.WriteString(" -->")
		}
		b.WriteString("\n")
	}
}

// readsAsMarkup reports whether a plain line would read back as something
// else: a card, an item, a note link, an entry or a marker.
func readsAsMarkup(line string) bool {
	t := strings.TrimSpace(line)
	return t == marker || t == boardMarker || endingLine.MatchString(t) || cardLine.MatchString(t) || itemLine.MatchString(t) ||
		noteLine.MatchString(t) || entryLine.MatchString(line)
}

func (c Card) check(seen map[string]bool) error {
	switch {
	case !cardID.MatchString(c.ID):
		return fmt.Errorf("%w: card %q: name", ErrInvalid, c.ID)
	case seen[c.ID]:
		return fmt.Errorf("%w: card %q is on the board twice", ErrInvalid, c.ID)
	case !cardKind.MatchString(c.Kind):
		return fmt.Errorf("%w: card %q: kind", ErrInvalid, c.ID)
	case !tieID.MatchString(c.On):
		return fmt.Errorf("%w: card %q: stop", ErrInvalid, c.ID)
	case c.X < -MaxPlace || c.X > MaxPlace || c.Y < -MaxPlace || c.Y > MaxPlace:
		return fmt.Errorf("%w: card %q is too far out", ErrInvalid, c.ID)
	case !madeTag.MatchString(c.Made):
		return fmt.Errorf("%w: card %q: made", ErrInvalid, c.ID)
	}
	for _, attr := range strings.Fields(c.Extra) {
		if !attrText.MatchString(attr) || strings.HasPrefix(attr, "card=") {
			return fmt.Errorf("%w: card %q: settings", ErrInvalid, c.ID)
		}
	}
	seen[c.ID] = true
	for _, line := range strings.Split(c.Text, "\n") {
		if readsAsMarkup(line) {
			return fmt.Errorf("%w: card %q: a line of its text reads as a list item", ErrInvalid, c.ID)
		}
	}
	for _, it := range c.Items {
		t := strings.TrimSpace(it.Text)
		if t == "" || strings.ContainsAny(t, "\r\n") {
			return fmt.Errorf("%w: card %q: an empty or broken to-do item", ErrInvalid, c.ID)
		}
	}
	for _, n := range c.Notes {
		switch {
		case n.Path == "" || strings.ContainsAny(n.Path, "\r\n"):
			return fmt.Errorf("%w: card %q: link", ErrInvalid, c.ID)
		case strings.ContainsAny(n.Title, "\r\n]"):
			return fmt.Errorf("%w: card %q: note title", ErrInvalid, c.ID)
		case strings.ContainsAny(n.ID, " \t\r\n>") || strings.Contains(n.ID, "-->"):
			return fmt.Errorf("%w: card %q: note ID", ErrInvalid, c.ID)
		case (n.Part != "" || n.Area != "") && n.ID == "":
			return fmt.Errorf("%w: card %q: a part of a note needs the note's ID", ErrInvalid, c.ID)
		case strings.ContainsAny(n.Part, "\r\n"):
			return fmt.Errorf("%w: card %q: part", ErrInvalid, c.ID)
		case n.Area != "" && !goodArea(n.Area):
			return fmt.Errorf("%w: card %q: area", ErrInvalid, c.ID)
		}
	}
	return nil
}

// goodArea reports whether a is "x,y,w,h", four fractions of a page with the
// box inside it and not empty.
func goodArea(a string) bool {
	if !areaText.MatchString(a) {
		return false
	}
	var f [4]float64
	for i, s := range strings.Split(a, ",") {
		v, err := strconv.ParseFloat(s, 64)
		if err != nil || v < 0 || v > 1 {
			return false
		}
		f[i] = v
	}
	return f[2] > 0 && f[3] > 0 && f[0]+f[2] <= 1.0001 && f[1]+f[3] <= 1.0001
}
