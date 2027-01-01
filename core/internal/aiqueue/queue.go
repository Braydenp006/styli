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
	"embed"
	"errors"
	"fmt"
	"io"
	"path"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"styli/core/internal/ink"
	"styli/core/internal/ink/inkpb"
	"styli/core/internal/inkdraw"
	"styli/core/internal/pdftext"
	"styli/core/internal/reader"
	"styli/core/internal/settings"
	"styli/core/internal/store"
	"styli/core/internal/vault"
)

//go:embed prompts/*.txt
var promptFiles embed.FS

// Profiles are the kinds of notebook the reader can be told about, the first being the default. "none" reads nothing.
var Profiles = []string{"page", "slides", "textbook", "none"}

// promptFor is the prompt of a profile; a name that is not one (or empty) gets the default.
func promptFor(profile string) string {
	b, err := promptFiles.ReadFile("prompts/" + profile + ".txt")
	if err != nil {
		b, _ = promptFiles.ReadFile("prompts/page.txt")
	}
	return string(b)
}

const (
	maxPageLog  = 64 << 20 // as the web UI: a log over this is not read
	maxPicture  = 20 << 20
	maxPDF      = 256 << 20
	maxAttempts = 4
)

// backoff is how long a page waits after each failure; the one after the last wait is final.
var backoff = [maxAttempts - 1]time.Duration{time.Minute, 5 * time.Minute, 30 * time.Minute}

// Queue is the list and its loop.
type Queue struct {
	pdfMu  sync.Mutex // the last PDF opened, for pdfText
	pdfKey string
	pdfDoc *pdftext.Doc
	pdfErr error

	db     *sql.DB
	v      *vault.Vault
	set    *settings.Store
	client reader.Client
	log    func(kind, text string)
	now    func() time.Time
	poll   time.Duration
	wake   chan struct{}
	wrote  func(noteID string)
	aiFn   func() settings.AI
	silent bool   // the reader gives no answer, and the feed was told so
	told   string // the last trouble put in the feed, so that it is there once and not every minute

	suggestedAt time.Time           // when suggestPaths last ran; only the Run loop touches it
	nightlyDay  string              // the day the nightly "find related notes now" last ran, "" for none; only the Run loop touches it
	hashes      map[string]textHash // see textHash; only the Run loop touches it

	scanning sync.Mutex
	scanned  string // what the last full Scan saw (see scanKey); under scanning

	paused   atomic.Bool        // see Pause
	stepMu   sync.Mutex         // held by the Run loop while it works; see Snapshot
	stopStep context.CancelFunc // stops the Run loop's round under way (under mu)

	forceUntil  atomic.Int64 // see LinkNow
	linkTrouble atomic.Value // string: why the last linking pass failed, "" when it went through

	mu        sync.Mutex
	nowID     string              // the note being read, "" for none
	now1      string              // and its page
	cancel    context.CancelFunc  // stops reading it
	topicWant map[string][]string // topics the Nexus asked to have named, by topicKey
	pdfTold   map[string]bool     // notebooks whose PDF text the feed has said is left out
}

// Options are for tests; the zero value is the real thing.
type Options struct {
	Client reader.Client
	Now    func() time.Time
	Poll   time.Duration // how often to look again when nothing wakes the loop (default a minute)
	// Wrote, if set, is told of a note the queue wrote, so that it is indexed.
	Wrote func(noteID string)
	// AI, if set, is the AI settings the queue goes by in place of the atrium's: a phone's on-device queue gives only
	// its own reader, so the queue does nothing else (docs/LOCAL-AI.md).
	AI func() settings.AI
}

// Open opens ai.db in dir. log gets short lines for the activity feed (never a page's text); it may be nil.
func Open(dir string, v *vault.Vault, set *settings.Store, log func(kind, text string), o Options) (*Queue, error) {
	db, _, err := store.OpenDB(dir, "ai.db")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1) // the loop and the app's requests take turns, so neither finds the file locked
	// One migration so far; shortcut: no migration list until the table has to change.
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS pages (
		note_id      TEXT NOT NULL,
		name         TEXT NOT NULL,
		version      TEXT NOT NULL,           -- the page's version as last seen
		seen_at      INTEGER NOT NULL,        -- unix seconds the atrium first saw that version
		state        TEXT NOT NULL,           -- held, pending, running, done or failed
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
	// An ai.db from before a column existed gets it (shortcut: guarded ALTERs instead of a migration list). live is 0 for
	// a page that is not in the vault now (trashed, deleted, or its notebook has a PDF): its output is kept in case it returns.
	// round is 1 for the pages a note's progress counts, batch for those "convert all" does, swept for those of them it
	// took that were held, and that go back to being held if it is stopped.
	for col, def := range map[string]int{"landscape": 0, "grid_row": 0, "grid_col": 0, "live": 1, "round": 0, "batch": 0, "swept": 0} {
		var has int
		err := db.QueryRow(`SELECT count(*) FROM pragma_table_info('pages') WHERE name=?`, col).Scan(&has)
		if err == nil && has == 0 {
			_, err = db.Exec(fmt.Sprintf(`ALTER TABLE pages ADD COLUMN %s INTEGER NOT NULL DEFAULT %d`, col, def))
		}
		if err != nil {
			db.Close()
			return nil, err
		}
	}
	// What was last written into each note (base: the parts, as JSON), which a merge with the person's edits needs. A page's
	// result is replaced as soon as it is read again, so that cannot be it. dirty is set when the note has to be written;
	// intent and after are a write about to be made (see write); aside is the version of the file put beside a note that
	// is not the AI's; told is what the feed was last told of the note.
	if _, err := db.Exec(`DROP TABLE IF EXISTS written; CREATE TABLE IF NOT EXISTS notes (
		note_id TEXT PRIMARY KEY,
		base    TEXT NOT NULL DEFAULT '',
		dirty   INTEGER NOT NULL DEFAULT 0,
		intent  TEXT NOT NULL DEFAULT '',
		after   TEXT NOT NULL DEFAULT '',
		aside   TEXT NOT NULL DEFAULT '',
		told    TEXT NOT NULL DEFAULT '')`); err != nil {
		db.Close()
		return nil, err
	}
	// locked is 1 for a note the person told the AI not to read or write (shortcut: guarded ALTER, as for pages above).
	var hasLocked int
	if err := db.QueryRow(`SELECT count(*) FROM pragma_table_info('notes') WHERE name='locked'`).Scan(&hasLocked); err == nil && hasLocked == 0 {
		_, err = db.Exec(`ALTER TABLE notes ADD COLUMN locked INTEGER NOT NULL DEFAULT 0`)
		if err != nil {
			db.Close()
			return nil, err
		}
	} else if err != nil {
		db.Close()
		return nil, err
	}
	if _, err := db.Exec(initFiling); err != nil {
		db.Close()
		return nil, err
	}
	if _, err := db.Exec(initLinking + ";" + initSuggesting + ";" + initFolderAsks); err != nil {
		db.Close()
		return nil, err
	}
	// A topic's icon came after its name (shortcut: guarded ALTER, as above); old rows get NULL, so they are named again.
	var hasIcon int
	err = db.QueryRow(`SELECT count(*) FROM pragma_table_info('topic_names') WHERE name='icon'`).Scan(&hasIcon)
	if err == nil && hasIcon == 0 {
		_, err = db.Exec(`ALTER TABLE topic_names ADD COLUMN icon TEXT`)
	}
	if err != nil {
		db.Close()
		return nil, err
	}
	// The filer keeps in filed when it first saw a note's text (seen_at, hash) and the text it last asked the reader
	// about (tried), so an unchanged note is not asked again (shortcut: guarded ALTERs, as for notes above).
	for col, def := range map[string]string{
		"seen_at": "INTEGER NOT NULL DEFAULT 0",
		"hash":    "TEXT NOT NULL DEFAULT ''",
		"tried":   "TEXT NOT NULL DEFAULT ''",
	} {
		var has int
		err := db.QueryRow(`SELECT count(*) FROM pragma_table_info('filed') WHERE name=?`, col).Scan(&has)
		if err == nil && has == 0 {
			_, err = db.Exec(fmt.Sprintf(`ALTER TABLE filed ADD COLUMN %s %s`, col, def))
		}
		if err != nil {
			db.Close()
			return nil, err
		}
	}
	var hasProfile int
	if err := db.QueryRow(`SELECT count(*) FROM pragma_table_info('notes') WHERE name='profile'`).Scan(&hasProfile); err == nil && hasProfile == 0 {
		_, err = db.Exec(`ALTER TABLE notes ADD COLUMN profile TEXT NOT NULL DEFAULT ''`) // '' is the default profile
		if err != nil {
			db.Close()
			return nil, err
		}
	} else if err != nil {
		db.Close()
		return nil, err
	}
	// A page that was being read when the program stopped may be what stopped it: a crafted PDF, picture or chart can
	// run the hub out of memory or stack, which nothing can catch. So it counts as a failed try, and the first time it
	// waits as long as a last try does; if it stops the program again, it is set aside as failed instead of crashing
	// the hub on every start. (A clean stop puts the page back first, so this is only a crash or a kill.)
	if _, err := db.Exec(`UPDATE pages SET
			state=CASE WHEN attempts >= ?1 - 1 THEN 'failed' ELSE 'pending' END,
			attempts=CASE WHEN attempts >= ?1 - 1 THEN ?1 ELSE ?1 - 1 END,
			next_try=?2, force=0, error='Styli stopped while reading this page'
			WHERE state='running'`, maxAttempts, o.now().Add(backoff[maxAttempts-2]).Unix()); err != nil {
		db.Close()
		return nil, err
	}
	q := &Queue{db: db, v: v, set: set, client: o.Client, log: o.log(log), now: o.Now, poll: o.Poll, wake: make(chan struct{}, 1), wrote: o.Wrote, aiFn: o.AI}
	if q.wrote == nil {
		q.wrote = func(string) {}
	}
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
func (q *Queue) Close() error {
	q.dropPDF()
	return q.db.Close()
}

// ai is the AI settings the queue goes by: Options.AI's, else the atrium's.
func (q *Queue) ai() settings.AI {
	if q.aiFn != nil {
		return q.aiFn()
	}
	return q.set.Hub().AI
}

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

// pageFiles are the files of a notebook that are pages.
func pageFiles(g vault.Group) []vault.File {
	if g.Dir == "" {
		return nil
	}
	var out []vault.File
	for _, f := range g.Files {
		n := g.Name(f)
		if vault.Deletable(n) && n != vault.Cover && !strings.HasPrefix(n, vault.ConflictPrefix) {
			out = append(out, f)
		}
	}
	return out
}

// Scan brings the table in line with the vault: new pages and changed pages wait. Pages that are not there are only set
// aside, with their output; they are forgotten when the note is in neither the vault nor its trash.
//
// While no reader is set, pages are held: they do not wait to be read. So are all pages of a vault whose queue is new. Held
// ones are read only once their notebook is written in, or someone asks (ConvertNow, ConvertAll).
func (q *Queue) Scan() error {
	q.scanning.Lock() // so an older look at the vault never overwrites a newer one
	defer q.scanning.Unlock()
	key := q.scanKey()
	if key == q.scanned { // nothing in the vault or the readers' settings changed since the last look
		tx, err := q.db.Begin()
		if err != nil {
			return err
		}
		defer tx.Rollback()
		if err := settle(tx); err != nil {
			return err
		}
		return tx.Commit()
	}
	if err := q.scan(); err != nil {
		return err
	}
	q.scanned = key
	return nil
}

// settle reads a notebook with a page to read whole, and then writes it.
func settle(tx *sql.Tx) error {
	for _, s := range []string{
		`UPDATE pages SET state='pending' WHERE state='held' AND live=1 AND note_id IN (SELECT note_id FROM pages WHERE state='pending' AND live=1)`,
		`UPDATE pages SET round=1 WHERE state='pending' AND live=1`,
		`INSERT INTO notes (note_id, dirty) SELECT DISTINCT note_id, 1 FROM pages WHERE state='pending' AND live=1 ON CONFLICT (note_id) DO UPDATE SET dirty=1`,
	} {
		if _, err := tx.Exec(s); err != nil {
			return err
		}
	}
	return nil
}

// scanKey changes whenever anything Scan reads may have: every change to the vault takes a new number, and the
// readers' settings say what waits and what is held.
func (q *Queue) scanKey() string {
	ai := q.ai()
	return fmt.Sprint(q.v.Epoch(), q.v.Seq(), ai.Conversion.Server != "", ai.Presets())
}

func (q *Queue) scan() error {
	groups, err := q.v.List()
	if err != nil {
		return err
	}
	trash, err := q.v.ListTrash()
	if err != nil {
		return err // not knowing what is in the trash, nothing is forgotten
	}
	known := map[string]bool{}
	for _, g := range groups {
		known[g.ID] = true
	}
	for _, t := range trash {
		known[t.Group.ID] = true
	}
	now := q.now().Unix()
	tx, err := q.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var scanned int // whether this queue has seen the vault before
	if err := tx.QueryRow(`PRAGMA user_version`).Scan(&scanned); err != nil {
		return err
	}
	if _, err := tx.Exec(`PRAGMA user_version = 1`); err != nil {
		return err
	}
	on := q.ai().Conversion.Server != ""
	state := "pending"
	if !on || scanned == 0 {
		state = "held"
	}
	if !on {
		if _, err := tx.Exec(`UPDATE pages SET state='held', force=0, round=0, batch=0, swept=0 WHERE state='pending'`); err != nil {
			return err
		}
	}
	// PDF notebooks were never read before they could be: the first scan that can read them holds their pages, so
	// nothing is read unasked (as with a new queue).
	var pdfSeen int
	if err := tx.QueryRow(`SELECT count(*) FROM meta WHERE k='pdf_baseline'`).Scan(&pdfSeen); err != nil {
		return err
	}
	have := map[[2]string]bool{}
	for _, g := range groups {
		state := state
		if pdfSeen == 0 && isPDF(g) {
			state = "held"
		}
		if isPDF(g) && q.manual(g) {
			state = "held" // its preset says: only when asked
		}
		for _, f := range pageFiles(g) {
			name := g.Name(f)
			have[[2]string{g.ID, name}] = true
			// Insert a new page; a changed one waits again with a fresh idle clock; an unchanged one is left alone.
			if _, err := tx.Exec(`INSERT INTO pages (note_id, name, version, seen_at, state) VALUES (?,?,?,?,?)
				ON CONFLICT (note_id, name) DO UPDATE SET version=excluded.version, seen_at=excluded.seen_at, state=excluded.state, attempts=0, next_try=0, error='', force=0, batch=0, swept=0
				WHERE pages.version <> excluded.version`, g.ID, name, f.Version, now, state); err != nil {
				return err
			}
		}
	}
	if pdfSeen == 0 {
		if _, err := tx.Exec(`INSERT INTO meta (k, v) VALUES ('pdf_baseline', '1')`); err != nil {
			return err
		}
	}
	rows, err := tx.Query(`SELECT note_id, name FROM pages UNION SELECT note_id, '' FROM notes`)
	if err != nil {
		return err
	}
	var keys [][2]string
	for rows.Next() {
		var k [2]string
		if err := rows.Scan(&k[0], &k[1]); err != nil {
			rows.Close()
			return err
		}
		keys = append(keys, k)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, k := range keys {
		if !known[k[0]] {
			for _, table := range []string{"pages", "notes"} {
				if _, err := tx.Exec(`DELETE FROM `+table+` WHERE note_id=?`, k[0]); err != nil {
					return err
				}
			}
			continue
		}
		res, err := tx.Exec(`UPDATE pages SET live=?1 WHERE note_id=?2 AND name=?3 AND live<>?1`, b2i(have[k]), k[0], k[1])
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n > 0 { // a page deleted, or brought back
			if err := markDirty(tx, k[0]); err != nil {
				return err
			}
		}
	}
	if err := settle(tx); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	return q.TrackMoves() // a note found where the AI did not put it was moved by a person: it is pinned
}

type job struct{ noteID, name, version string }

// claim takes the next page that is due, oldest first (pages someone asked for go first), and marks it running.
func (q *Queue) claim(idle time.Duration) (job, bool, error) {
	now := q.now().Unix()
	var j job
	err := q.db.QueryRow(`UPDATE pages SET state='running' WHERE (note_id, name) = (
			SELECT p.note_id, p.name FROM pages p
			WHERE p.state='pending' AND p.live=1 AND p.next_try<=?
			AND NOT EXISTS (SELECT 1 FROM notes n WHERE n.note_id=p.note_id AND n.locked=1)
			AND (p.force=1 OR (SELECT max(seen_at) FROM pages WHERE note_id=p.note_id AND live=1)+?<=?)
			ORDER BY p.force DESC, p.seen_at, p.name LIMIT 1)
		RETURNING note_id, name, version`, now, int64(idle/time.Second), now).Scan(&j.noteID, &j.name, &j.version)
	if errors.Is(err, sql.ErrNoRows) {
		return j, false, nil
	}
	return j, err == nil, err
}

// trouble puts something that is wrong with the queue itself in the feed, once.
func (q *Queue) trouble(err error) {
	if text := "AI queue: " + err.Error(); text != q.told {
		q.told = text
		q.log("ai", text)
	}
}

// Run reads pages as they fall due, until ctx ends. It scans first, then again whenever the vault changes.
func (q *Queue) Run(ctx context.Context) {
	defer q.dropPDF()
	for ctx.Err() == nil {
		changed := q.v.Changed() // before scanning, so a change during it is not missed
		if q.paused.Load() {
			select {
			case <-ctx.Done():
			case <-q.wake:
			case <-time.After(q.poll):
			}
			continue
		}
		q.stepMu.Lock()
		more, err := q.round(ctx)
		q.stepMu.Unlock()
		if more && !q.paused.Load() { // looked at anew between pages: a long run must see what was changed, trashed or asked for meanwhile
			continue
		}
		if err != nil && ctx.Err() == nil && !q.paused.Load() {
			q.trouble(err) // and it is tried again after the wait
		}
		q.dropPDF() // no page is waiting, so the last PDF need not be kept in memory
		select {
		case <-ctx.Done():
		case <-changed:
		case <-q.wake:
		case <-time.After(q.poll):
		}
	}
}

// round is one round of the Run loop: it says whether a page is still waiting.
func (q *Queue) round(parent context.Context) (more bool, err error) {
	ctx, cancel := q.stepCtx(parent)
	defer cancel()
	q.nightly()
	// A page whose outcome could not be saved is still marked as being read. Only this loop reads, so it is not.
	_, err = q.db.Exec(`UPDATE pages SET state='pending' WHERE state='running'`)
	if err == nil {
		err = q.Scan()
	}
	if err == nil {
		err = q.writeAll(ctx)
	}
	if err == nil {
		more, err = q.step(ctx)
	}
	if err == nil && !more { // the filer, once no page is waiting
		err = q.file(ctx)
	}
	if err == nil && !more { // then the linker, in the same lull
		err = q.link(ctx)
	}
	if err == nil && !more { // and the Nexus's topic names last: they are only labels
		err = q.nameTopics(ctx)
	}
	if err == nil && !more && q.now().Sub(q.suggestedAt) >= suggestEvery { // suggested paths, now and then: topics take a while to find
		q.suggestedAt = q.now()
		err = q.suggestPaths(ctx)
	}
	return more, err
}

// step reads one due page and says whether there was one. An error is the queue's own, not the page's.
func (q *Queue) step(ctx context.Context) (bool, error) {
	ai := q.ai()
	if ai.Conversion.Server == "" || ctx.Err() != nil {
		return false, nil
	}
	j, ok, err := q.claim(ai.Idle())
	if !ok || err != nil {
		return false, err
	}
	title, n := q.describe(j)
	jctx, stop := context.WithCancel(ctx)
	defer stop()
	q.mu.Lock()
	q.nowID, q.now1, q.cancel = j.noteID, j.name, stop
	q.mu.Unlock()
	rd, err := q.convert(jctx, ai.Conversion, j)
	md, trunc, wide := rd.md, rd.truncated, rd.wide
	q.mu.Lock()
	q.nowID, q.now1, q.cancel = "", "", nil
	q.mu.Unlock()
	md = tame(md)
	switch {
	case ctx.Err() != nil: // stopping is not the page's fault
		_, err := q.db.Exec(`UPDATE pages SET state='pending' WHERE note_id=? AND name=? AND state='running'`, j.noteID, j.name)
		return false, err
	case jctx.Err() != nil: // cancelled by the person: the note waits again from now
		return true, q.later(j.noteID)
	case err != nil:
		if err := q.fail(j, title, n, err); err != nil {
			return false, err
		}
	default:
		// A reading that was cut off does not replace a longer one: the merge would take the rest of the page out of the note.
		res, err := q.db.Exec(`UPDATE pages SET state='done', done_version=?1, attempts=0, error='', force=0, truncated=?3, landscape=?4, grid_row=?7, grid_col=?8,
			result=CASE WHEN ?3=1 AND length(result)>length(?2) THEN result ELSE ?2 END WHERE note_id=?5 AND name=?6 AND state='running' AND version=?1`,
			j.version, md, b2i(trunc), b2i(wide), j.noteID, j.name, rd.row, rd.col)
		if err != nil {
			return false, err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			break // written on while it was read: it waits again, and this reading is of no use
		}
		q.log("ai", fmt.Sprintf("Converted page %d of %s", n, title))
		if trunc {
			q.log("ai", fmt.Sprintf("Page %d of %s may be cut off: raise the reader's context length", n, title))
		}
	}
	if err == nil {
		q.told, q.silent = "", false
	}
	return true, nil
}

func (q *Queue) fail(j job, title string, n int, err error) error {
	var attempts int
	if err := q.db.QueryRow(`SELECT attempts FROM pages WHERE note_id=? AND name=? AND state='running' AND version=?`, j.noteID, j.name, j.version).Scan(&attempts); errors.Is(err, sql.ErrNoRows) {
		return nil // written on while it was read
	} else if err != nil {
		return err
	}
	attempts++
	if errors.Is(err, inkdraw.ErrTooSlow) {
		attempts = maxAttempts // drawing it again would take as long: it waits for the page to change
	}
	if attempts >= maxAttempts {
		if _, err := q.db.Exec(`UPDATE pages SET state='failed', attempts=?, error=?, force=0 WHERE note_id=? AND name=?`, attempts, err.Error(), j.noteID, j.name); err != nil {
			return err
		}
		q.log("ai", fmt.Sprintf("Could not convert page %d of %s: %v", n, title, err))
		return nil
	}
	next := q.now().Add(backoff[attempts-1]).Unix()
	_, dbErr := q.db.Exec(`UPDATE pages SET state='pending', attempts=?, next_try=?, error=? WHERE note_id=? AND name=?`, attempts, next, err.Error(), j.noteID, j.name)
	if dbErr == nil && !q.silent { // once, and not for every page
		q.silent = true
		q.log("ai", "The reader gave no good answer, so pages are waiting. They are tried again by themselves; if it goes on, look at the reader in Settings")
	}
	return dbErr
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
// reading is what convert made of a page: its Markdown, whether the reader cut it off, its shape, and where it sits in
// the notebook's grid (so the note follows the order the pages are seen in).
type reading struct {
	md              string
	truncated, wide bool
	row, col        int32
}

func (q *Queue) convert(ctx context.Context, cfg settings.Reader, j job) (rd reading, err error) {
	defer func() { // a page that breaks the drawing fails by itself; the atrium stays up
		if x := recover(); x != nil {
			rd, err = reading{}, fmt.Errorf("the page could not be read: %v", x)
		}
	}()
	g, err := q.v.Get(j.noteID)
	if err != nil {
		return reading{}, err
	}
	index := -1
	for i, f := range g.Files {
		if g.Name(f) == j.name {
			index = i
		}
	}
	if index < 0 {
		return reading{}, errors.New("the page is gone")
	}
	b, err := q.readFile(g.ID, index, maxPageLog)
	if err != nil {
		return reading{}, err
	}
	pg, err := ink.ReadPage(b)
	if err != nil {
		return reading{}, err
	}
	_, _, w, h := inkdraw.Frame(pg)
	rd = reading{wide: w > h, row: pg.Set.GetRow(), col: pg.Set.GetCol()}
	profile := q.EffectiveProfile(j.noteID, isPDF(g))
	plan := pdfReading{Read: len(pg.Layers) > 0 || len(pg.Highlights) > 0}
	switch {
	case profile == "none":
		return rd, nil
	case pg.Set.GetPdfPage() > 0:
		text, terr := q.pdfText(g, pg.Set.GetPdfSource(), int(pg.Set.GetPdfPage()))
		if terr != nil {
			return reading{}, terr
		}
		var quoted []string
		for _, o := range pg.Highlights {
			if hl, ok := o.Msg.(*inkpb.TextHighlightSet); ok {
				quoted = append(quoted, hl.GetText())
			}
		}
		plan = planPDFPage(profile, int(pg.Set.GetPdfPage()), text, quoted, len(pg.Layers) > 0)
	}
	if !plan.Read {
		rd.md = plan.Before
		return rd, nil
	}
	img, err := inkdraw.PNGOf(pg, inkdraw.Options{Picture: q.pictures(g)}, 0)
	if err != nil {
		return reading{}, err
	}
	prompt := promptFor(profile)
	if plan.Context != "" {
		prompt += "\n\n" + plan.Context
	}
	charts := pageCharts(pg)
	if cp := chartPrompt(charts); cp != "" {
		prompt += "\n\n" + cp
	}
	md, truncated, err := q.client.Read(ctx, reader.Config{Server: cfg.Server, Model: cfg.Model, APIKey: cfg.APIKey}, prompt, img)
	if err != nil {
		return reading{}, err
	}
	if len(charts) > 0 {
		md = placeCharts(md, charts)
	}
	rd.md, rd.truncated = strings.TrimSpace(plan.Before+"\n\n"+md), truncated
	return rd, nil
}

// isPDF is whether a notebook was made from a PDF.
func isPDF(g vault.Group) bool {
	for _, f := range g.Files {
		if n := g.Name(f); n == "source.pdf" || strings.HasPrefix(n, "source-") && strings.HasSuffix(n, ".pdf") {
			return true
		}
	}
	return false
}

// pdfText is the printed text of one page of one of a notebook's PDFs (source 0 is source.pdf, n is source-(n+1).pdf).
// A PDF that is missing, needs a password or cannot be read gives "", so the ink is still read; the feed says so once.
// The last PDF opened is kept, by its version, so reading a long PDF page by page parses it once.
func (q *Queue) pdfText(g vault.Group, source uint32, page int) (string, error) {
	want := "source.pdf"
	if source > 0 {
		want = fmt.Sprintf("source-%d.pdf", source+1)
	}
	for i, f := range g.Files {
		if g.Name(f) != want {
			continue
		}
		q.pdfMu.Lock()
		defer q.pdfMu.Unlock()
		key := g.ID + "/" + f.Version
		if f.Version == "" || q.pdfKey != key {
			q.closePDF()
			b, err := q.readFile(g.ID, i, maxPDF)
			if err != nil && !errors.Is(err, vault.ErrTooLarge) {
				return "", err // the vault could not be read: try again later
			}
			if err == nil {
				q.pdfDoc, err = pdftext.Open(b)
			}
			q.pdfKey, q.pdfErr = key, err
		}
		text, err := "", q.pdfErr
		if err == nil {
			text, err = q.pdfDoc.Page(page)
		}
		if err != nil {
			q.pdfTrouble(g, err)
		}
		return text, nil
	}
	return "", nil
}

// dropPDF lets go of the PDF pdfText keeps.
func (q *Queue) dropPDF() {
	q.pdfMu.Lock()
	q.closePDF()
	q.pdfMu.Unlock()
}

// closePDF is dropPDF with the lock held.
func (q *Queue) closePDF() {
	q.pdfDoc.Close()
	q.pdfKey, q.pdfDoc, q.pdfErr = "", nil, nil
}

func (q *Queue) pdfTrouble(g vault.Group, err error) {
	q.mu.Lock()
	told := q.pdfTold[g.ID]
	if q.pdfTold == nil {
		q.pdfTold = map[string]bool{}
	}
	q.pdfTold[g.ID] = true
	q.mu.Unlock()
	if told {
		return
	}
	why := "it could not be read"
	switch {
	case errors.Is(err, pdftext.ErrEncrypted):
		why = "it needs a password"
	case errors.Is(err, vault.ErrTooLarge):
		why = "it is too large"
	}
	title, _ := q.describe(job{noteID: g.ID})
	q.log("ai", fmt.Sprintf("The PDF text of %s is left out because %s: only your writing is read", title, why))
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

// now is Options.Now, or the clock.
func (o Options) now() time.Time {
	if o.Now != nil {
		return o.Now()
	}
	return time.Now()
}
