package aiqueue

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"styli/core/internal/reader"
)

// Searching by meaning (design: "search by meaning in the AI queue"). The words searched for are embedded by the
// linking reader, the same one the linker uses, and every note whose stored vector is closest to theirs is ranked.
// Nothing is stored, no reader is asked about anything: it is the linker's vectors, read backwards.

// ErrNoMeaning is the search by meaning with no linking reader set: there is no model to embed the words with.
var ErrNoMeaning = errors.New("aiqueue: no linking reader set for searching by meaning")

// MeaningHit is one note found by meaning, for the API: how close its vector is to the words searched for.
type MeaningHit struct {
	ID    string
	Score float32
}

// SearchMeaning is the notes closest by meaning to words, best first, at most limit of them. Only notes still in the
// vault and not locked are found, so nothing the person took charge of shows, as in Related.
func (q *Queue) SearchMeaning(ctx context.Context, words string, limit int) ([]MeaningHit, error) {
	words = strings.TrimSpace(words)
	if words == "" {
		return nil, nil
	}
	cfg := q.ai().Linking
	if cfg.Server == "" {
		return nil, ErrNoMeaning
	}
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	vec, err := q.client.Embed(ctx, reader.Config{Server: cfg.Server, Model: cfg.Model, APIKey: cfg.APIKey}, words)
	if err != nil {
		return nil, fmt.Errorf("embedding with %s: %w", cfg.Model, err)
	}
	vec = unit(vec)
	rows, err := q.db.Query(`SELECT note_id, vec FROM vectors WHERE model=? AND length(vec)>0`, cfg.Model)
	if err != nil {
		return nil, err
	}
	scored := map[string]float32{}
	for rows.Next() {
		var id string
		var b []byte
		if err := rows.Scan(&id, &b); err != nil {
			rows.Close()
			return nil, err
		}
		if score := dot(vec, decodeVec(b)); score > 0 {
			scored[id] = score
		}
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if len(scored) == 0 {
		return nil, nil
	}
	groups, err := q.v.List()
	if err != nil {
		return nil, err
	}
	here := map[string]bool{}
	for _, g := range groups {
		here[g.ID] = true
	}
	var out []MeaningHit
	for id, score := range scored {
		if !here[id] {
			continue
		}
		locked, err := q.Locked(id)
		if err != nil {
			return nil, err
		}
		if locked {
			continue
		}
		out = append(out, MeaningHit{ID: id, Score: score})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Score != out[j].Score {
			return out[i].Score > out[j].Score
		}
		return out[i].ID < out[j].ID
	})
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}
