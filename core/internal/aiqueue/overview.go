package aiqueue

import (
	"context"
	"errors"
	"regexp"
	"strconv"
	"strings"

	"styli/core/internal/itinerarium"
	"styli/core/internal/reader"
)

// An overview card on an Itinerarium board: a few sentences that sum up one or
// more notes, written by the person's own chat reader when they ask for one.

const (
	MaxOverviewNotes = 12   // notes one overview is written from
	maxOverviewText  = 4000 // bytes of each note the reader is shown
	maxOverviewReply = 1200 // bytes of the answer kept
)

var (
	// ErrNoReader: no chat reader is set, so there is nobody to ask.
	ErrNoReader = errors.New("aiqueue: no reader set for overviews")
	// ErrLockedNote: one of the notes is locked, and locked notes are never sent to a reader.
	ErrLockedNote = errors.New("aiqueue: a locked note cannot go to the reader")
	// ErrNoText: one of the notes has no text yet (a notebook the reader has not read).
	ErrNoText = errors.New("aiqueue: a note has no text yet")
)

// Overview asks the chat reader (the filing reader, else the conversion
// reader, as for checking links) for an overview of the notes ids, in order.
// It answers the text, one sentence a line, and the notes' SourceTag, which
// the card keeps so the screens can say when a note changed since.
func (q *Queue) Overview(ctx context.Context, ids []string) (text, made string, err error) {
	if len(ids) == 0 || len(ids) > MaxOverviewNotes {
		return "", "", errors.New("aiqueue: an overview is of 1 to " + strconv.Itoa(MaxOverviewNotes) + " notes")
	}
	cfg := checker(q.set.Hub().AI)
	if cfg.Server == "" {
		return "", "", ErrNoReader
	}
	var b strings.Builder
	for i, id := range ids {
		if locked, err := q.Locked(id); err != nil {
			return "", "", err
		} else if locked {
			return "", "", ErrLockedNote
		}
		g, err := q.v.Get(id)
		if err != nil {
			return "", "", err
		}
		title, body, ok := q.noteText(g)
		if !ok || strings.TrimSpace(body) == "" {
			return "", "", ErrNoText
		}
		b.WriteString(strconv.Itoa(i+1) + ". Title: " + title + "\n" + clip(body, maxOverviewText) + "\n\n")
	}
	made, ok := itinerarium.SourceTag(q.v, ids)
	if !ok {
		return "", "", ErrNoText
	}
	answer, err := q.client.Ask(ctx, reader.Config{Server: cfg.Server, Model: cfg.Model, APIKey: cfg.APIKey}, promptFor("overview"), b.String())
	if err != nil {
		return "", "", err
	}
	return overviewText(answer), made, nil
}

// overviewText makes the reader's answer safe to keep as a card's text: plain
// lines, none of which reads as a list item, link, card or marker, cut to a
// length that fits on a card.
// mdLink is a Markdown link, [words](target).
var mdLink = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)

func overviewText(answer string) string {
	var lines []string
	for _, line := range strings.Split(answer, "\n") {
		// A comment line, like a styli marker, is dropped before
		// cleanLine, which would keep its words.
		if strings.HasPrefix(strings.TrimSpace(line), "<!--") {
			continue
		}
		line = mdLink.ReplaceAllString(line, "$1") // a link keeps its words
		line = strings.NewReplacer("**", "", "__", "", "`", "").Replace(line)
		line = cleanLine(line)
		line = strings.TrimLeft(line, "-*+#> ")
		if line == "" {
			continue
		}
		lines = append(lines, line)
	}
	out := strings.Join(lines, "\n")
	if len(out) > maxOverviewReply {
		out = clip(out, maxOverviewReply)
	}
	return strings.TrimSpace(out)
}
