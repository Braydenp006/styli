package mobile

import (
	"encoding/json"
	"errors"

	"styli/core/internal/notecards"
	"styli/core/internal/vault"
)

// A note's cards (DESIGN.md, Nexus paths): sticky notes and to-do lists that belong to the note, shown wherever the
// note is. The reading and changing is the web server's own code (notecards).

// CardsJSON gives the note id's cards: {"cards":[{"id","kind","text","items":[{"done","text"}]}],"version","readonly",
// "open"}, open being the to-do items not ticked. It must not be called on the UI thread.
func (c *Core) CardsJSON(id string) (string, error) {
	if err := c.settle(); err != nil {
		return "", err
	}
	l, err := notecards.Load(c.v, id)
	if err != nil {
		return "", cardsPlain(err)
	}
	b, err := json.Marshal(l)
	return string(b), err
}

// PutCard puts one card into the note id, given as {"id","kind","text","items"}: with no id it is a new card, put at
// index at (or at the end when at is below 0); with the id of a card there, it replaces that card where it is. It
// gives the cards as CardsJSON does. A notebook open in the app is refused: its cards are changed with EditCardsText
// while it is open. It must not be called on the UI thread.
func (c *Core) PutCard(id, cardJSON string, at int) (string, error) {
	var card notecards.Card
	if err := json.Unmarshal([]byte(cardJSON), &card); err != nil {
		return "", errors.New("the card could not be read")
	}
	return c.changeCards(id, &card, at, "")
}

// RemoveCard takes the card cardID away from the note id and gives the cards as CardsJSON does. It must not be called
// on the UI thread.
func (c *Core) RemoveCard(id, cardID string) (string, error) {
	return c.changeCards(id, nil, -1, cardID)
}

func (c *Core) changeCards(id string, card *notecards.Card, at int, remove string) (string, error) {
	if err := c.settle(); err != nil {
		return "", err
	}
	l, err := notecards.Change(c.v, id, card, at, remove)
	if err != nil {
		return "", cardsPlain(err)
	}
	c.Rescan()
	b, err := json.Marshal(l)
	return string(b), err
}

// EditCardsText is for a notebook the app has open, whose folder only the app may write: given the text of its cards
// file (notecards.NotebookFile, "" when there is none), it gives the text with one card put ({"id","kind","text",
// "items"}, at as for PutCard) or, when cardJSON is "", the card remove taken away. The app writes the answer to the
// file itself ("" means the file can go). A card with no id is given one.
func EditCardsText(text, cardJSON string, at int, remove string) (string, error) {
	cards, lead := notecards.Parse(text)
	var card *notecards.Card
	if cardJSON != "" {
		card = new(notecards.Card)
		if err := json.Unmarshal([]byte(cardJSON), card); err != nil {
			return "", errors.New("the card could not be read")
		}
		if card.ID == "" {
			card.ID = notecards.NewID()
		}
	}
	cards, err := notecards.Edit(cards, card, at, remove)
	if err != nil {
		return "", cardsPlain(err)
	}
	out := notecards.Write(cards, lead)
	if out != "" {
		out += "\n"
	}
	return out, nil
}

// CardsTextJSON reads the text of a cards file as CardsJSON gives cards, for a notebook the app has open:
// {"cards":[...],"open"}.
func CardsTextJSON(text string) (string, error) {
	cards, _ := notecards.Parse(text)
	if cards == nil {
		cards = []notecards.Card{}
	}
	b, err := json.Marshal(map[string]any{"cards": cards, "open": notecards.Open(cards)})
	return string(b), err
}

// CardsFileName is the file a notebook keeps its cards in, in its folder.
func CardsFileName() string { return notecards.NotebookFile }

// cardsPlain puts the refusals into words for the person.
func cardsPlain(err error) error {
	switch {
	case errors.Is(err, notecards.ErrContested):
		return errors.New("this note was changed on two devices; settle it in the editor first")
	case errors.Is(err, notecards.ErrInvalid):
		return errors.New("this card can't be saved")
	case errors.Is(err, vault.ErrInUse):
		return errors.New("this notebook is open; change its cards there")
	case errors.Is(err, vault.ErrConflict):
		return errors.New("this note changed meanwhile; try again")
	case errors.Is(err, vault.ErrNotFound): // a path or Nexus card can name a note only the atrium holds
		return errors.New("this note isn't on this device, so its sticky notes and to-dos can't be shown here")
	}
	return plain(err)
}
