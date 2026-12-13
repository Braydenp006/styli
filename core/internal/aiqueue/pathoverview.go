package aiqueue

import (
	"context"
	"errors"
	"regexp"
	"strconv"
	"strings"

	"styli/core/internal/paths"
	"styli/core/internal/reader"
)

// A path's overview (DESIGN.md, Nexus paths): a few lines that sum up every
// stop, written by the person's own chat reader only when they tap "Write an
// overview". It is of a whole path, so a locked note or a notebook not read
// yet is left out (and named) rather than stopping the rest.

const (
	MaxPathNotes     = 60    // stops an overview is written from
	overviewBudget   = 24000 // bytes of note text the reader is shown, shared out
	minNoteText      = 600   // no note gets less than this, however long the path
	maxOverviewReply = 3000  // bytes of the overview kept
)

var (
	// ErrNoReader: no chat reader is set, so there is nobody to ask.
	ErrNoReader = errors.New("aiqueue: no reader set for overviews")
	// ErrNoText: one of the notes has no text yet (a notebook the reader has not read).
	ErrNoText = errors.New("aiqueue: a note has no text yet")
	// ErrNothingToRead: every note was left out (locked, or a notebook not read yet).
	ErrNothingToRead = errors.New("aiqueue: none of these notes can go to the reader")
)

type pathNote struct{ id, title, body string }

// pathNotes reads the notes ids for the reader, in order. A locked note, a
// note this vault does not have and one with no text yet are left out and
// listed in skip.
func (q *Queue) pathNotes(ids []string) (notes []pathNote, skip []string, err error) {
	if len(ids) == 0 || len(ids) > MaxPathNotes {
		return nil, nil, errors.New("aiqueue: a path's overview is of 1 to " + strconv.Itoa(MaxPathNotes) + " notes")
	}
	seen := make(map[string]bool, len(ids))
	for _, id := range ids {
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		if locked, err := q.Locked(id); err != nil {
			return nil, nil, err
		} else if locked {
			skip = append(skip, id)
			continue
		}
		g, err := q.v.Get(id)
		if err != nil {
			skip = append(skip, id)
			continue
		}
		title, body, ok := q.noteText(g)
		if !ok || strings.TrimSpace(body) == "" {
			skip = append(skip, id)
			continue
		}
		notes = append(notes, pathNote{id: id, title: title, body: body})
	}
	if len(notes) == 0 {
		return nil, skip, ErrNothingToRead
	}
	return notes, skip, nil
}

// share is how many bytes of each note fit in budget, evenly, but never less than minNoteText.
func share(budget, n int) int {
	if n <= 0 {
		return budget
	}
	return max(budget/n, minNoteText)
}

func noteIDs(notes []pathNote) []string {
	ids := make([]string, len(notes))
	for i, n := range notes {
		ids[i] = n.id
	}
	return ids
}

// PathOverview asks the chat reader (the filing reader, else the conversion
// reader, as for checking links) for the overview of a path whose stops are
// ids, in order. It answers the text, one sentence a line; the SourceTag of
// the notes it was written from; and the stops it left out.
func (q *Queue) PathOverview(ctx context.Context, ids []string) (text, made string, skip []string, err error) {
	cfg := checker(q.set.Hub().AI)
	if cfg.Server == "" {
		return "", "", nil, ErrNoReader
	}
	notes, skip, err := q.pathNotes(ids)
	if err != nil {
		return "", "", skip, err
	}
	each := share(overviewBudget, len(notes))
	var b strings.Builder
	for i, n := range notes {
		b.WriteString(strconv.Itoa(i+1) + ". Title: " + n.title + "\n" + clip(n.body, each) + "\n\n")
	}
	made, ok := paths.SourceTag(q.v, noteIDs(notes))
	if !ok {
		return "", "", skip, ErrNoText
	}
	answer, err := q.client.Ask(ctx, reader.Config{Server: cfg.Server, Model: cfg.Model, APIKey: cfg.APIKey}, promptFor("overview"), b.String())
	if err != nil {
		return "", "", skip, err
	}
	text = overviewText(answer)
	if text == "" {
		return "", "", skip, errors.New("aiqueue: the reader wrote nothing")
	}
	return text, made, skip, nil
}

// mdLink is a Markdown link, [words](target).
var mdLink = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)

// overviewText makes the reader's answer safe to keep in a path's file: plain
// lines, none of which reads as a list item, link, stop or marker, cut to a
// length that fits.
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
