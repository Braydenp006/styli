// Package activity is the atrium's event feed: a short plain-English line for
// things that happened (a device paired, the maid ran, a note went into
// conflict). It lives in an append-only file in the config folder, one JSON
// object per line, and never holds note text. It is only a record: nothing
// reads it to decide anything.
package activity

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"
	"unicode/utf8"
)

// The kinds, used by the screen to filter.
const (
	Maid     = "maid"
	Device   = "device"
	Browser  = "browser"
	Conflict = "conflict"
	Failed   = "failed"
	// AIAddress: a paired device changed where the AI reads notes.
	AIAddress = "aiaddress"
)

const (
	keep    = 1000 // events kept after a trim
	trimAt  = 2000 // the file is cut back to keep once it holds this many
	maxText = 300  // longest text stored, in bytes
)

// Event is one line of the feed.
type Event struct {
	Time time.Time `json:"time"`
	Kind string    `json:"kind"`
	Text string    `json:"text"`
}

// Log is the feed. A nil *Log accepts events and drops them, so callers need
// no checks. Safe for concurrent use.
type Log struct {
	path string
	now  func() time.Time

	mu sync.Mutex
	n  int // lines in the file, counted on first use

	// The events as last read, kept while the file's size and time are unchanged: the screen asks every few seconds.
	seen    []Event
	seenAt  time.Time
	seenLen int64

	// OnAdd, if set, is called after an event is recorded (outside mu).
	OnAdd func(Event)
}

// Open returns the feed stored at dir/activity.jsonl. The file is made on the
// first event.
func Open(dir string) *Log {
	return &Log{path: filepath.Join(dir, "activity.jsonl"), now: time.Now, n: -1}
}

// Add records an event. A failure to write is not worth failing the thing that
// happened, so it is dropped.
func (l *Log) Add(kind, text string) {
	if l == nil {
		return
	}
	if len(text) > maxText { // cut on a character boundary, never inside one
		n := maxText
		for n > 0 && !utf8.RuneStart(text[n]) {
			n--
		}
		text = text[:n]
	}
	ev := Event{Time: l.now().UTC(), Kind: kind, Text: text}
	b, err := json.Marshal(ev)
	if err != nil {
		return
	}
	l.mu.Lock()
	if l.n < 0 {
		l.n = len(l.read())
	}
	f, err := os.OpenFile(l.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		l.mu.Unlock()
		return
	}
	_, err = f.Write(append(b, '\n'))
	f.Close()
	if err != nil {
		l.mu.Unlock()
		return
	}
	if l.n++; l.n >= trimAt {
		l.trim()
	}
	onAdd := l.OnAdd
	l.mu.Unlock()
	if onAdd != nil {
		onAdd(ev)
	}
}

// Recent returns up to limit events, newest first.
func (l *Log) Recent(limit int) []Event {
	if l == nil {
		return []Event{}
	}
	l.mu.Lock()
	all := l.cached()
	l.mu.Unlock()
	out := make([]Event, 0, min(limit, len(all)))
	for i := len(all) - 1; i >= 0 && len(out) < limit; i-- {
		out = append(out, all[i])
	}
	return out
}

// cached is read, skipped when the file has not changed since the last call. It must hold l.mu.
func (l *Log) cached() []Event {
	fi, err := os.Stat(l.path)
	if err != nil {
		l.seen = nil
		return nil
	}
	if l.seen != nil && fi.Size() == l.seenLen && fi.ModTime().Equal(l.seenAt) {
		return l.seen
	}
	l.seen, l.seenLen, l.seenAt = l.read(), fi.Size(), fi.ModTime()
	if l.seen == nil {
		l.seen = []Event{}
	}
	return l.seen
}

// read returns every readable event, oldest first. A damaged line is skipped.
func (l *Log) read() []Event {
	f, err := os.Open(l.path)
	if err != nil {
		return nil
	}
	defer f.Close()
	var all []Event
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64<<10), 1<<20)
	for sc.Scan() {
		var e Event
		if json.Unmarshal(sc.Bytes(), &e) == nil && e.Kind != "" {
			all = append(all, e)
		}
	}
	return all
}

// trim rewrites the file with only the newest events, through a temporary file
// so a crash leaves the old one whole. It must hold l.mu.
func (l *Log) trim() {
	all := l.read()
	if len(all) > keep {
		all = all[len(all)-keep:]
	}
	tmp := l.path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return
	}
	w := bufio.NewWriter(f)
	for _, e := range all {
		b, _ := json.Marshal(e)
		w.Write(append(b, '\n'))
	}
	err = w.Flush()
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil || os.Rename(tmp, l.path) != nil {
		os.Remove(tmp)
		return
	}
	l.n = len(all)
}
