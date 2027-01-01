package handover

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"styli/core/internal/atomicfile"
)

// A machine the atrium moves to copies nothing until the person there says
// so: whoever controls the old atrium could otherwise replace this machine's
// notes and device list with their own. The question and the answer are files
// in the handover folder, outside the vault, so nothing synced can write them,
// and `styli take-over` can answer for a machine with no window.
const (
	askFile    = "ask.json"    // what is being asked now
	answerFile = "answer.json" // the person's answer to one Ask
)

// ErrNotAllowed means the person at this machine has not agreed to the move.
var ErrNotAllowed = errors.New("handover: waiting for someone to confirm on this computer that it becomes the atrium")

// Ask is the move this machine is asked to agree to, as the atrium tells it.
// The names are the atrium's own words, cleaned for showing.
type Ask struct {
	Atrium string    `json:"atrium"` // the old atrium's key ID
	From   string    `json:"from"`   // what the old atrium calls itself
	By     string    `json:"by"`     // the browser the move was started from, "" for the atrium's own window
	Since  time.Time `json:"since"`
}

type answer struct {
	Ask
	Yes bool `json:"yes"`
}

// ReadAsk is the question waiting in the handover folder dir, or nil.
func ReadAsk(dir string) *Ask {
	var a Ask
	if b, err := os.ReadFile(filepath.Join(dir, askFile)); err != nil || json.Unmarshal(b, &a) != nil {
		return nil
	}
	if yes, no := answered(dir, a); yes || no {
		return nil
	}
	return &a
}

// Answer records the person's answer to a, and nothing else: another move is asked about again.
func Answer(dir string, a Ask, yes bool) error {
	return save(filepath.Join(dir, answerFile), answer{a, yes})
}

func answered(dir string, a Ask) (yes, no bool) {
	var got answer
	b, err := os.ReadFile(filepath.Join(dir, answerFile))
	if err != nil || json.Unmarshal(b, &got) != nil || got.Atrium != a.Atrium || !got.Since.Equal(a.Since) {
		return false, false
	}
	return got.Yes, !got.Yes
}

func save(p string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	_, err = atomicfile.Write(p, bytes.NewReader(b), true)
	return err
}

// Asked tells the copier about a move to this machine that the atrium with
// key ID atrium announced. It reports whether the person agreed to it.
func (c *Copier) Asked(atrium string, i Info) bool {
	a := Ask{Atrium: atrium, From: shown(i.From), By: shown(i.By), Since: i.Since}
	c.mu.Lock()
	first := c.ask == nil || *c.ask != a
	c.ask = &a
	c.mu.Unlock()
	if first {
		if err := save(filepath.Join(c.Dir, askFile), a); err != nil {
			c.logf("handover: %v", err)
		}
	}
	return c.allowed()
}

// NotAsked says the atrium is not moving here (any more).
func (c *Copier) NotAsked() {
	c.mu.Lock()
	had := c.ask != nil
	c.ask = nil
	c.mu.Unlock()
	if had {
		os.Remove(filepath.Join(c.Dir, askFile))
		os.Remove(filepath.Join(c.Dir, answerFile))
	}
}

// Question is the move waiting for an answer, or nil; declined says the person
// said no to the one the atrium still announces.
func (c *Copier) Question() (a *Ask, declined bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.ask == nil {
		return nil, false
	}
	yes, no := answered(c.Dir, *c.ask)
	if yes || no {
		return nil, no
	}
	q := *c.ask
	return &q, false
}

func (c *Copier) allowed() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.ask == nil {
		return false
	}
	yes, _ := answered(c.Dir, *c.ask)
	return yes
}

// Declined tells the old atrium that the person here said no, so it takes changes again.
func (c *Copier) Declined(ctx context.Context) error {
	res, err := c.Do(ctx, http.MethodPost, DeclinePath, nil, 0)
	if err != nil {
		return err
	}
	return res.Body.Close()
}

// shown is a name from the atrium made safe to show: one short line.
func shown(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) { // Cf: marks that reorder or hide text
			return -1
		}
		return r
	}, s)
	if r := []rune(s); len(r) > 60 {
		s = string(r[:60]) + "…"
	}
	return strings.TrimSpace(s)
}
