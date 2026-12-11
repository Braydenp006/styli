package aiqueue

import (
	"context"
	"encoding/json"
	"errors"
	"math/rand/v2"
	"strconv"
	"strings"

	"styli/core/internal/itinerarium"
	"styli/core/internal/reader"
)

// A path's ending and its quizzes (DESIGN.md, Itinerarium): a wrap-up of every
// stop, and a short multiple-choice quiz on the stops up to where the person
// is, both written by the person's own chat reader only when they ask. Unlike
// an overview, which is of notes the person picked, these are of a whole path,
// so a locked note or a notebook not read yet is left out (and named) rather
// than stopping the rest.

const (
	MaxPathNotes   = 60    // stops an ending or a quiz is written from
	endingBudget   = 24000 // bytes of note text the reader is shown for an ending, shared out
	quizBudget     = 16000 // the same for a quiz; the stop the person is at gets half
	minNoteText    = 600   // no note gets less than this, however long the path
	maxEndingReply = 3000  // bytes of the ending kept
	QuizQuestions  = 5     // questions asked for and kept
	minQuiz        = 3     // fewer good questions than this and the quiz is not given
)

var (
	// ErrNothingToRead: every note was left out (locked, or a notebook not read yet).
	ErrNothingToRead = errors.New("aiqueue: none of these notes can go to the reader")
	// ErrBadQuiz: the reader's answer did not hold enough questions that could be used.
	ErrBadQuiz = errors.New("aiqueue: the reader's quiz could not be used")
)

// QuizQuestion is one question as the screens show it. Answer is the index of
// the right choice; Note is the ID of the stop it comes from ("" if the reader
// did not say).
type QuizQuestion struct {
	Question string   `json:"question"`
	Choices  []string `json:"choices"`
	Answer   int      `json:"answer"`
	Why      string   `json:"why"`
	Note     string   `json:"note,omitempty"`
}

type pathNote struct{ id, title, body string }

// pathNotes reads the notes ids for the reader, in order. A locked note, a
// note this vault does not have and one with no text yet are left out and
// listed in skip.
func (q *Queue) pathNotes(ids []string) (notes []pathNote, skip []string, err error) {
	if len(ids) == 0 || len(ids) > MaxPathNotes {
		return nil, nil, errors.New("aiqueue: a path's ending or quiz is of 1 to " + strconv.Itoa(MaxPathNotes) + " notes")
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

// Ending asks the chat reader (as for overviews) for the ending of a path whose
// stops are ids, in order. It answers the text, one sentence a line; the
// SourceTag of the notes it was written from; and the stops it left out.
func (q *Queue) Ending(ctx context.Context, ids []string) (text, made string, skip []string, err error) {
	cfg := checker(q.set.Hub().AI)
	if cfg.Server == "" {
		return "", "", nil, ErrNoReader
	}
	notes, skip, err := q.pathNotes(ids)
	if err != nil {
		return "", "", skip, err
	}
	each := share(endingBudget, len(notes))
	var b strings.Builder
	for i, n := range notes {
		b.WriteString(strconv.Itoa(i+1) + ". Title: " + n.title + "\n" + clip(n.body, each) + "\n\n")
	}
	made, ok := itinerarium.SourceTag(q.v, noteIDs(notes))
	if !ok {
		return "", "", skip, ErrNoText
	}
	answer, err := q.client.Ask(ctx, reader.Config{Server: cfg.Server, Model: cfg.Model}, promptFor("ending"), b.String())
	if err != nil {
		return "", "", skip, err
	}
	text = overviewText(answer)
	if len(text) > maxEndingReply {
		text = strings.TrimSpace(clip(text, maxEndingReply))
	}
	if text == "" {
		return "", "", skip, errors.New("aiqueue: the reader wrote nothing")
	}
	return text, made, skip, nil
}

// Quiz asks the chat reader for a quiz on the stops ids, in order; focus is
// the stop the person is at ("" for the whole path, at its ending), which gets
// about half the questions and half the text. It answers the questions, the
// choices of each in a new order, and the stops it left out.
func (q *Queue) Quiz(ctx context.Context, ids []string, focus string) (questions []QuizQuestion, skip []string, err error) {
	cfg := checker(q.set.Hub().AI)
	if cfg.Server == "" {
		return nil, nil, ErrNoReader
	}
	notes, skip, err := q.pathNotes(ids)
	if err != nil {
		return nil, skip, err
	}
	focused := -1
	for i, n := range notes {
		if n.id == focus {
			focused = i
		}
	}
	each, mine := share(quizBudget, len(notes)), 0
	if focused >= 0 && len(notes) > 1 {
		mine = quizBudget / 2
		each = share(quizBudget/2, len(notes)-1)
	}
	var b strings.Builder
	for i, n := range notes {
		size, mark := each, ""
		if i == focused {
			mark = " (the stop they are at)"
			if mine > 0 {
				size = mine
			}
		}
		b.WriteString(strconv.Itoa(i+1) + ". Title: " + n.title + mark + "\n" + clip(n.body, size) + "\n\n")
	}
	answer, err := q.client.Ask(ctx, reader.Config{Server: cfg.Server, Model: cfg.Model}, promptFor("quiz"), b.String())
	if err != nil {
		return nil, skip, err
	}
	questions = quizFrom(answer, noteIDs(notes), rand.Shuffle)
	if len(questions) < minQuiz {
		return nil, skip, ErrBadQuiz
	}
	return questions, skip, nil
}

const (
	maxQuestion = 400
	maxChoice   = 200
	maxWhy      = 400
)

// quizFrom reads the reader's answer: the JSON object in it, if any, and of
// its questions the ones that can be used (a question, four different
// choices, a right answer among them), at most QuizQuestions. Each question's
// choices are put in a new order with shuffle, since a reader tends to put the
// right one first. ids are the notes it was given, so "note": 2 names ids[1].
func quizFrom(answer string, ids []string, shuffle func(n int, swap func(i, j int))) []QuizQuestion {
	start, end := strings.Index(answer, "{"), strings.LastIndex(answer, "}")
	if start < 0 || end <= start {
		return nil
	}
	var raw struct {
		Questions []struct {
			Question string          `json:"question"`
			Choices  []string        `json:"choices"`
			Answer   json.RawMessage `json:"answer"`
			Why      string          `json:"why"`
			Note     json.RawMessage `json:"note"`
		} `json:"questions"`
	}
	if json.Unmarshal([]byte(answer[start:end+1]), &raw) != nil {
		return nil
	}
	var out []QuizQuestion
	for _, r := range raw.Questions {
		if len(out) == QuizQuestions {
			break
		}
		qq := QuizQuestion{Question: quizText(r.Question, maxQuestion), Why: quizText(r.Why, maxWhy), Answer: answerIndex(r.Answer)}
		if qq.Question == "" || len(r.Choices) != 4 || qq.Answer < 0 {
			continue
		}
		seen, ok := map[string]bool{}, true
		for _, c := range r.Choices {
			c = quizText(c, maxChoice)
			if c == "" || seen[strings.ToLower(c)] {
				ok = false
				break
			}
			seen[strings.ToLower(c)] = true
			qq.Choices = append(qq.Choices, c)
		}
		if !ok {
			continue
		}
		var n int
		if json.Unmarshal(r.Note, &n) == nil && n >= 1 && n <= len(ids) {
			qq.Note = ids[n-1]
		}
		right := qq.Choices[qq.Answer]
		shuffle(len(qq.Choices), func(i, j int) { qq.Choices[i], qq.Choices[j] = qq.Choices[j], qq.Choices[i] })
		for i, c := range qq.Choices {
			if c == right {
				qq.Answer = i
			}
		}
		out = append(out, qq)
	}
	return out
}

// answerIndex reads "A" to "D" (or "B) text", any case) as 0 to 3; -1 otherwise.
func answerIndex(raw json.RawMessage) int {
	var s string
	if json.Unmarshal(raw, &s) != nil {
		return -1
	}
	s = strings.ToUpper(strings.TrimSpace(s))
	if s == "" {
		return -1
	}
	if i := strings.IndexByte("ABCD", s[0]); i >= 0 && (len(s) == 1 || !isLetter(s[1])) {
		return i
	}
	return -1
}

func isLetter(c byte) bool { return c >= 'A' && c <= 'Z' }

// quizText is one line of plain words: no markup, no line breaks, cut to n bytes.
func quizText(s string, n int) string {
	s = mdLink.ReplaceAllString(s, "$1")
	s = strings.NewReplacer("**", "", "__", "", "`", "", "<!--", "", "-->", "").Replace(s)
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > n {
		s = strings.TrimSpace(clip(s, n))
	}
	return s
}
