package aiqueue

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"slices"
	"strings"
	"unicode/utf8"

	"styli/core/internal/reader"
)

// Topic names for the Nexus. The web UI finds the topics (groups of linked notes) and asks for their names; a topic is
// known by its notes, so a topic that gains or loses a note is a new topic and is named again. Names are only labels:
// they are kept in ai.db, never written into notes, and a topic not named yet shows its commonest word meanwhile.

const (
	maxTopicAsk     = 3   // topics named per pass of the loop, so naming never holds up reading pages
	maxTopicNotes   = 12  // notes of a topic the reader is shown
	maxTopicText    = 300 // bytes of each note's text it is shown
	maxTopicWant    = 50  // topics waiting to be named; more are asked for again on the next look at the Nexus
	maxTopicNameLen = 40  // runes
)

// topicKey names a topic by its notes, in any order.
func topicKey(ids []string) string {
	s := slices.Clone(ids)
	slices.Sort(s)
	sum := sha256.Sum256([]byte(strings.Join(s, "\n")))
	return hex.EncodeToString(sum[:16])
}

// TopicNames is the name of each topic, in the order asked, "" for one not named yet, and the drawing of its icon
// (TopicIconPath; the default icon until it has one). Each topic not named yet waits to be named in a later pass, and
// so does one named before topics had icons (a topic of fewer than two notes is never named).
func (q *Queue) TopicNames(topics [][]string) ([]string, []string, error) {
	out, icons := make([]string, len(topics)), make([]string, len(topics))
	var want [][]string
	for i, ids := range topics {
		icons[i] = TopicIconPath(TopicIconDefault)
		if len(ids) < 2 {
			continue
		}
		k := topicKey(ids)
		var icon sql.NullString
		err := q.db.QueryRow(`SELECT name, icon FROM topic_names WHERE key=?`, k).Scan(&out[i], &icon)
		if errors.Is(err, sql.ErrNoRows) || err == nil && !icon.Valid {
			want = append(want, ids)
		} else if err != nil {
			return nil, nil, err
		}
		icons[i] = TopicIconPath(icon.String)
	}
	if len(want) > 0 {
		q.mu.Lock()
		if q.topicWant == nil {
			q.topicWant = map[string][]string{}
		}
		for _, ids := range want {
			if len(q.topicWant) >= maxTopicWant {
				break
			}
			q.topicWant[topicKey(ids)] = slices.Clone(ids)
		}
		q.mu.Unlock()
		q.poke()
	}
	return out, icons, nil
}

// nameTopics names a few of the topics waiting, with the same reader that checks links. Without one they keep waiting.
// A topic the reader gives no usable name for is stored with none, so it is not asked about again.
func (q *Queue) nameTopics(ctx context.Context) error {
	cfg := checker(q.set.Hub().AI)
	if cfg.Server == "" {
		return nil
	}
	q.mu.Lock()
	var keys []string
	for k := range q.topicWant {
		keys = append(keys, k)
	}
	q.mu.Unlock()
	slices.Sort(keys) // a steady order, for the tests
	if len(keys) > maxTopicAsk {
		keys = keys[:maxTopicAsk]
	}
	for _, k := range keys {
		if ctx.Err() != nil {
			return nil
		}
		q.mu.Lock()
		ids := q.topicWant[k]
		q.mu.Unlock()
		text := q.topicText(ids)
		name, icon := "", ""
		if text != "" {
			prompt := strings.Replace(promptFor("topic"), "{{ICONS}}", strings.Join(TopicIconNames(), ", "), 1)
			answer, err := q.client.Ask(ctx, reader.Config{Server: cfg.Server, Model: cfg.Model, APIKey: cfg.APIKey}, prompt, text)
			if err != nil {
				if ctx.Err() != nil {
					return nil
				}
				return err // it stays waiting and is asked again after the wait
			}
			name, _ = cleanTopicName(answer)
			if _, second, ok := strings.Cut(strings.TrimSpace(answer), "\n"); ok {
				icon = cleanTopicIcon(second)
			}
		}
		// icon is "" (not NULL) when the reader gave none, so the topic is not asked about again.
		if _, err := q.db.Exec(`INSERT INTO topic_names (key, name, icon) VALUES (?, ?, ?) ON CONFLICT (key) DO UPDATE SET name=excluded.name, icon=excluded.icon`, k, name, icon); err != nil {
			return err
		}
		q.mu.Lock()
		delete(q.topicWant, k)
		q.mu.Unlock()
	}
	return nil
}

// topicText is what the reader is shown of a topic: each note's title and the start of its text, locked notes left out.
func (q *Queue) topicText(ids []string) string {
	var b strings.Builder
	n := 0
	for _, id := range ids {
		if n == maxTopicNotes {
			break
		}
		if locked, err := q.Locked(id); err != nil || locked {
			continue
		}
		g, err := q.v.Get(id)
		if err != nil {
			continue
		}
		title, text, ok := q.noteText(g)
		if !ok {
			title, text = filingTitle(g), ""
		}
		b.WriteString("Title: " + title + "\n" + clip(text, maxTopicText) + "\n\n")
		n++
	}
	if n < 2 {
		return ""
	}
	return b.String()
}

// cleanTopicName keeps the first line of the reader's answer, without quotes, a label or a full stop; ok is false when
// nothing usable is left (empty, too long, or holding markup).
func cleanTopicName(s string) (string, bool) {
	s, _, _ = strings.Cut(strings.TrimSpace(s), "\n")
	s = strings.TrimSpace(s)
	for _, p := range []string{"Topic:", "topic:", "Name:", "name:"} {
		s = strings.TrimSpace(strings.TrimPrefix(s, p))
	}
	s = strings.Trim(s, "\"'“”‘’*_` ")
	s = strings.TrimRight(s, ".")
	s = strings.Join(strings.Fields(s), " ")
	if s == "" || utf8.RuneCountInString(s) > maxTopicNameLen || strings.ContainsAny(s, "<>[]{}|#") {
		return "", false
	}
	return s, true
}
