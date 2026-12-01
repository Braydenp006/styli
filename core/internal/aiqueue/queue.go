// Package aiqueue is the atrium's list of handwritten pages waiting to be read by the AI, and the loop that reads them.
//
// It keeps one row per page in ai.db (its own file: the search index can be rebuilt, this cannot, because it holds the
// AI's previous output, which is the base for the later three-way merge). A page whose stored version changes goes back to
// waiting. A notebook is read when none of its pages has changed for the idle time, or when someone asks for "convert now".
// Only the AI devices have this file, and it is not synced.
package aiqueue

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"path"
	"sort"
	"strings"
	"time"

	"styli/core/internal/ink"
	"styli/core/internal/inkdraw"
	"styli/core/internal/reader"
	"styli/core/internal/settings"
	"styli/core/internal/store"
	"styli/core/internal/vault"
)

//go:embed prompt.txt
var prompt string

const (
	maxPageLog  = 64 << 20 // as the web UI: a log over this is not read
	maxPicture  = 20 << 20
	maxAttempts = 3
)

// backoff is how long a page waits after its first and second failure; the third is final.
var backoff = [maxAttempts - 1]time.Duration{time.Minute, 5 * time.Minute}

// Queue is the list and its loop.
type Queue struct {
	db     *sql.DB
	v      *vault.Vault
	set    *settings.Store
	client reader.Client
	log    func(kind, text string)
	now    func() time.Time
	poll   time.Duration
	wake   chan struct{}
}

// Options are for tests; the zero value is the real thing.
type Options struct {
	Client reader.Client
	Now    func() time.Time
	Poll   time.Duration // how often to look again when nothing wakes the loop (default a minute)
}

// Open opens ai.db in dir. log gets short lines for the activity feed (never a page's text); it may be nil.
func Open(dir string, v *vault.Vault, set *settings.Store, log func(kind, text string), o Options) (*Queue, error) {
	db, _, err := store.OpenDB(dir, "ai.db")
	if err != nil {
		return nil, err
	}
	// One migration so far; shortcut: no migration list until the table has to change.
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS pages (
		note_id      TEXT NOT NULL,
		name         TEXT NOT NULL,
		version      TEXT NOT NULL,           -- the page's version as last seen
		seen_at      INTEGER NOT NULL,        -- unix seconds the atrium first saw that version
		state        TEXT NOT NULL,           -- pending, running, done or failed
		done_version TEXT NOT NULL DEFAULT '',-- the version result was made from
		result       TEXT NOT NULL DEFAULT '',
		truncated    INTEGER NOT NULL DEFAULT 0,
		landscape    INTEGER NOT NULL DEFAULT 0,
		attempts     INTEGER NOT NULL DEFAULT 0,
		next_try     INTEGER NOT NULL DEFAULT 0,
		error        TEXT NOT NULL DEFAULT '',
		force        INTEGER NOT NULL DEFAULT 0,
		PRIMARY KEY (note_id, name))`); err != nil {
		db.Close()
		return nil, err
	}
	// An ai.db from before the column existed gets it (shortcut: one guarded ALTER instead of a migration list).
	var has int
	db.QueryRow(`SELECT count(*) FROM pragma_table_info('pages') WHERE name='landscape'`).Scan(&has)
	if has == 0 {
		if _, err := db.Exec(`ALTER TABLE pages ADD COLUMN landscape INTEGER NOT NULL DEFAULT 0`); err != nil {
			db.Close()
			return nil, err
		}
	}
	// A page that was being read when the program stopped starts again.
	if _, err := db.Exec(`UPDATE pages SET state='pending' WHERE state='running'`); err != nil {
		db.Close()
		return nil, err
	}
	q := &Queue{db: db, v: v, set: set, client: o.Client, log: o.log(log), now: o.Now, poll: o.Poll, wake: make(chan struct{}, 1)}
	if q.now == nil {
		q.now = time.Now
	}
	if q.poll <= 0 {
		q.poll = time.Minute
	}
	return q, nil
}

func (o Options) log(f func(kind, text string)) func(kind, text string) {
	if f == nil {
		return func(string, string) {}
	}
	return f
}

// Close closes ai.db.
func (q *Queue) Close() error { return q.db.Close() }

// Output is what the AI made of a page.
type Output struct {
	Markdown  string
	Version   string // the page version it was made from
	Truncated bool   // the reader hit its limit, so the page may be cut off
}

// Result is the AI's latest output for a page, if it has made one.
func (q *Queue) Result(noteID, name string) (Output, bool) {
	var o Output
	var trunc int
	err := q.db.QueryRow(`SELECT result, done_version, truncated FROM pages WHERE note_id=? AND name=? AND done_version<>''`, noteID, name).Scan(&o.Markdown, &o.Version, &trunc)
	o.Truncated = trunc != 0
	return o, err == nil
}

// ConvertNow lets the waiting and failed pages of a note go now, without the idle wait, and returns how many.
func (q *Queue) ConvertNow(noteID string) (int, error) {
	res, err := q.db.Exec(`UPDATE pages SET force=1, state='pending', attempts=0, next_try=0, error='' WHERE note_id=? AND state IN ('pending','failed')`, noteID)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	if n > 0 {
		select {
		case q.wake <- struct{}{}:
		default:
		}
	}
	return int(n), nil
}

// pageFiles are the files of a notebook that are pages. A notebook made from a PDF is skipped until PDF profiles say how
// to read it, since the PDF page itself is not drawn behind the ink (see the design's known shortcuts).
func pageFiles(g vault.Group) []vault.File {
	if g.Dir == "" {
		return nil
	}
	var out []vault.File
	for _, f := range g.Files {
		n := g.Name(f)
		if n == "source.pdf" || strings.HasPrefix(n, "source-") && strings.HasSuffix(n, ".pdf") {
			return nil
		}
		if vault.Deletable(n) && n != vault.Cover && !strings.HasPrefix(n, vault.ConflictPrefix) {
			out = append(out, f)
		}
	}
	return out
}

// Scan brings the table in line with the vault: new pages and changed pages wait, pages that are gone are forgotten.
func (q *Queue) Scan() error {
	groups, err := q.v.List()
	if err != nil {
		return err
	}
	now := q.now().Unix()
	tx, err := q.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	have := map[[2]string]bool{}
	for _, g := range groups {
		for _, f := range pageFiles(g) {
			name := g.Name(f)
			have[[2]string{g.ID, name}] = true
			// Insert a new page; a changed one waits again with a fresh idle clock; an unchanged one is left alone.
			if _, err := tx.Exec(`INSERT INTO pages (note_id, name, version, seen_at, state) VALUES (?,?,?,?, 'pending')
				ON CONFLICT (note_id, name) DO UPDATE SET version=excluded.version, seen_at=excluded.seen_at, state='pending', attempts=0, next_try=0, error='', force=0
				WHERE pages.version <> excluded.version`, g.ID, name, f.Version, now); err != nil {
				return err
			}
		}
	}
	rows, err := tx.Query(`SELECT note_id, name FROM pages`)
	if err != nil {
		return err
	}
	var gone [][2]string
	for rows.Next() {
		var k [2]string
		if err := rows.Scan(&k[0], &k[1]); err != nil {
			rows.Close()
			return err
		}
		if !have[k] {
			gone = append(gone, k)
		}
	}
	rows.Close()
	for _, k := range gone {
		if _, err := tx.Exec(`DELETE FROM pages WHERE note_id=? AND name=?`, k[0], k[1]); err != nil {
			return err
		}
	}
	return tx.Commit()
}

type job struct{ noteID, name, version string }

// claim takes the next page that is due, oldest first (pages someone asked for go first), and marks it running.
func (q *Queue) claim(idle time.Duration) (job, bool) {
	now := q.now().Unix()
	var j job
	err := q.db.QueryRow(`UPDATE pages SET state='running' WHERE (note_id, name) = (
			SELECT p.note_id, p.name FROM pages p
			WHERE p.state='pending' AND p.next_try<=?
			AND (p.force=1 OR (SELECT max(seen_at) FROM pages WHERE note_id=p.note_id)+?<=?)
			ORDER BY p.force DESC, p.seen_at, p.name LIMIT 1)
		RETURNING note_id, name, version`, now, int64(idle/time.Second), now).Scan(&j.noteID, &j.name, &j.version)
	return j, err == nil
}

// Run reads pages as they fall due, until ctx ends. It scans first, then again whenever the vault changes.
func (q *Queue) Run(ctx context.Context) {
	for ctx.Err() == nil {
		changed := q.v.Changed() // before scanning, so a change during it is not missed
		if err := q.Scan(); err != nil {
			q.log("ai", "AI queue could not look at the vault: "+err.Error())
		}
		for q.step(ctx) {
		}
		select {
		case <-ctx.Done():
		case <-changed:
		case <-q.wake:
		case <-time.After(q.poll):
		}
	}
}

// step reads one due page and says whether there was one.
func (q *Queue) step(ctx context.Context) bool {
	ai := q.set.Hub().AI
	if ai.Conversion.Server == "" || ctx.Err() != nil {
		return false
	}
	j, ok := q.claim(ai.Idle())
	if !ok {
		return false
	}
	title, n := q.describe(j)
	md, trunc, wide, err := q.convert(ctx, ai.Conversion, j)
	switch {
	case ctx.Err() != nil: // stopping is not the page's fault
		q.db.Exec(`UPDATE pages SET state='pending' WHERE note_id=? AND name=? AND state='running'`, j.noteID, j.name)
		return false
	case err != nil:
		q.fail(j, title, n, err)
	default:
		q.db.Exec(`UPDATE pages SET state='done', done_version=?, result=?, truncated=?, landscape=?, attempts=0, error='', force=0 WHERE note_id=? AND name=?`,
			j.version, md, b2i(trunc), b2i(wide), j.noteID, j.name)
		q.log("ai", fmt.Sprintf("Converted page %d of %s", n, title))
		if trunc {
			q.log("ai", fmt.Sprintf("Page %d of %s may be cut off: raise the reader's context length", n, title))
		}
	}
	return true
}

func (q *Queue) fail(j job, title string, n int, err error) {
	var attempts int
	q.db.QueryRow(`SELECT attempts FROM pages WHERE note_id=? AND name=?`, j.noteID, j.name).Scan(&attempts)
	attempts++
	if attempts >= maxAttempts {
		q.db.Exec(`UPDATE pages SET state='failed', attempts=?, error=?, force=0 WHERE note_id=? AND name=?`, attempts, err.Error(), j.noteID, j.name)
		q.log("ai", fmt.Sprintf("Could not convert page %d of %s: %v", n, title, err))
		return
	}
	next := q.now().Add(backoff[attempts-1]).Unix()
	q.db.Exec(`UPDATE pages SET state='pending', attempts=?, next_try=?, error=? WHERE note_id=? AND name=?`, attempts, next, err.Error(), j.noteID, j.name)
}

// describe is the notebook's name and the page's place among its pages, for the feed.
func (q *Queue) describe(j job) (string, int) {
	g, err := q.v.Get(j.noteID)
	if err != nil {
		return "a note", 0
	}
	var names []string
	for _, f := range pageFiles(g) {
		names = append(names, g.Name(f))
	}
	sort.Strings(names)
	return strings.TrimSuffix(path.Base(g.Dir), ".ink"), sort.SearchStrings(names, j.name) + 1
}

// convert draws the page and has the reader read it. A page with nothing on it is not sent anywhere.
func (q *Queue) convert(ctx context.Context, cfg settings.Reader, j job) (md string, truncated, landscape bool, err error) {
	g, err := q.v.Get(j.noteID)
	if err != nil {
		return "", false, false, err
	}
	index := -1
	for i, f := range g.Files {
		if g.Name(f) == j.name {
			index = i
		}
	}
	if index < 0 {
		return "", false, false, errors.New("the page is gone")
	}
	b, err := q.readFile(g.ID, index, maxPageLog)
	if err != nil {
		return "", false, false, err
	}
	pg, err := ink.ReadPage(b)
	if err != nil {
		return "", false, false, err
	}
	_, _, w, h := inkdraw.Frame(pg)
	landscape = w > h
	if len(pg.Layers) == 0 && len(pg.Highlights) == 0 {
		return "", false, landscape, nil
	}
	img, err := inkdraw.PNGOf(pg, inkdraw.Options{Picture: q.pictures(g)}, 0)
	if err != nil {
		return "", false, false, err
	}
	md, truncated, err = q.client.Read(ctx, reader.Config{Server: cfg.Server, Model: cfg.Model}, prompt, img)
	return md, truncated, landscape, err
}

func (q *Queue) readFile(id string, index int, max int64) ([]byte, error) {
	f, _, err := q.v.OpenFile(id, index)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, max+1))
	if err == nil && int64(len(b)) > max {
		err = vault.ErrTooLarge
	}
	return b, err
}

// pictures finds a picture of a page among the notebook's own files, as the web UI does.
// shortcut: a copy of the web UI's lookup (core/internal/web/notebook.go); share it when a third user needs it.
func (q *Queue) pictures(g vault.Group) func(string, []byte) (inkdraw.Image, bool) {
	return func(file string, sum []byte) (inkdraw.Image, bool) {
		for i, f := range g.Files {
			if g.Name(f) != path.Clean(file) || path.Dir(g.Name(f)) != "pictures" {
				continue
			}
			b, err := q.readFile(g.ID, i, maxPicture)
			if err != nil {
				return inkdraw.Image{}, false
			}
			if h := sha256.Sum256(b); len(sum) == sha256.Size && !bytes.Equal(h[:], sum) {
				return inkdraw.Image{}, false
			}
			return inkdraw.Image{Key: f.Version, Data: b}, true
		}
		return inkdraw.Image{}, false
	}
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}
