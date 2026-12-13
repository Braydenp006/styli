package notecards

import (
	"reflect"
	"strings"
)

// Merge puts together a notebook's cards file changed on two devices, card by
// card: mine is this device's, theirs the atrium's, and base the text both had
// last, or nil when it is not known. A card changed on one side takes that
// change; one taken away on one side and left alone on the other goes; one
// taken away on one side and changed on the other stays, changed. A card
// changed differently on both sides is kept twice: the atrium's as it is, and
// this device's beside it under a new name, marked "clash=1" so the screens can
// say it was changed on two devices. So no word of either side is ever lost.
// clash reports whether that happened. Without a base, every card of either
// side is kept, and two different cards with one name are both kept as above.
func Merge(mine, base, theirs []byte) (merged []byte, clash bool) {
	mc, ml := parseUnique(mine)
	tc, tl := parseUnique(theirs)
	var bc []Card
	bl := ""
	known := base != nil
	if known {
		bc, bl = parseUnique(base)
	}
	baseByID := byID(bc)
	mineByID := byID(mc)
	theirsByID := byID(tc)

	var out []Card
	taken := map[string]bool{}
	add := func(c Card) {
		out = append(out, c)
		taken[c.ID] = true
	}
	// clashCopy is mine kept beside theirs under a free name.
	clashCopy := func(c Card) Card {
		id := c.ID + "-2"
		for n := 3; taken[id] || mineByID[id] != nil || theirsByID[id] != nil; n++ {
			id = c.ID + "-" + itoa(n)
		}
		c.ID = id
		if !strings.Contains(" "+c.Extra+" ", " clash=1 ") {
			c.Extra = strings.TrimSpace(c.Extra + " clash=1")
		}
		return c
	}
	// decide is what becomes of the card named id: the cards to keep, in order.
	decide := func(id string) []Card {
		b, m, t := baseByID[id], mineByID[id], theirsByID[id]
		switch {
		case m != nil && t != nil:
			switch {
			case same(m, t), known && b != nil && same(b, m):
				return []Card{*t}
			case known && b != nil && same(b, t):
				return []Card{*m}
			}
			clash = true
			return []Card{*t, clashCopy(*m)}
		case m != nil: // not on the atrium
			if known && b != nil && same(b, m) {
				return nil // taken away there, left alone here
			}
			return []Card{*m} // made here, or changed here and taken away there
		case t != nil:
			if known && b != nil && same(b, t) {
				return nil
			}
			return []Card{*t}
		}
		return nil
	}

	// The atrium's order, with this device's own new cards after the card
	// they followed here.
	done := map[string]bool{}
	after := map[string][]string{} // a card of theirs -> mine that follow it and are not on the atrium
	var first []string
	prev := ""
	for _, c := range mc {
		if theirsByID[c.ID] == nil {
			if prev == "" {
				first = append(first, c.ID)
			} else {
				after[prev] = append(after[prev], c.ID)
			}
			continue
		}
		prev = c.ID
	}
	place := func(id string) {
		if done[id] {
			return
		}
		done[id] = true
		for _, c := range decide(id) {
			add(c)
		}
	}
	for _, id := range first {
		place(id)
	}
	for _, c := range tc {
		place(c.ID)
		for _, id := range after[c.ID] {
			place(id)
		}
	}

	lead := tl
	switch {
	case ml == tl, known && bl == ml:
	case known && bl == tl:
		lead = ml
	default:
		lead = tl + "\n" + ml
	}
	block := Write(out, lead)
	if block == "" {
		return []byte{}, clash
	}
	return []byte(block + "\n"), clash
}

// parseUnique is Parse with every card's name made unique: a name written
// twice by hand gets "-dup2", "-dup3"... on its later cards, the same way on
// every side, so no card is lost by sharing a name.
func parseUnique(text []byte) ([]Card, string) {
	cards, lead := Parse(string(text))
	seen := map[string]int{}
	for i := range cards {
		id := cards[i].ID
		seen[id]++
		if n := seen[id]; n > 1 {
			cards[i].ID = id + "-dup" + itoa(n)
		}
	}
	return cards, lead
}

func byID(cards []Card) map[string]*Card {
	m := make(map[string]*Card, len(cards))
	for i := range cards {
		m[cards[i].ID] = &cards[i]
	}
	return m
}

func same(a, b *Card) bool {
	return a.Kind == b.Kind && a.Text == b.Text && a.Extra == b.Extra && reflect.DeepEqual(nilEmpty(a.Items), nilEmpty(b.Items))
}

func nilEmpty(it []Item) []Item {
	if len(it) == 0 {
		return nil
	}
	return it
}

func itoa(n int) string {
	var b [20]byte
	i := len(b)
	for n > 0 || i == len(b) {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}
