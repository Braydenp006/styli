package aiqueue

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"path"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"styli/core/internal/audire"
	"styli/core/internal/reader"
	"styli/core/internal/settings"
	"styli/core/internal/vault"
)

// The AI filer (design: "the AI files Inbox notes and new handwritten notes"). Once no page is waiting, the loop asks
// the reader for a folder for a few notes at a time, checks the answer, and moves the note with Put, which refuses what
// the person took charge of and logs the move. A note is filed out of the Inbox, or a new notebook away from the top
// level, and never anything else. It runs only while AI.FilerOn is set and a reader is, and never fails the loop then.
//
// Quick notes (design: "Quick notes", phase 7) are the exception: a note in the top-level Quick notes folder is filed
// whenever a reader is set, with the filer on or off, unless the person turned "File quick notes" off (AI.QuickNotesStay).
// They follow the Inbox's rules: the idle wait, asked once per text, never pinned or locked notes, every move logged.

// QuickNotesFolder is the top-level folder quick notes are made in, on every device.
const QuickNotesFolder = "Quick notes"

// maxFilerAsk is how many notes the filer asks the reader about per pass of the loop, so a vault of many Inbox notes
// does not hog the reader.
const maxFilerAsk = 3

// filerNote is one note the filer may ask the reader about.
type filerNote struct {
	id    string
	title string
	text  string
	hash  string // sha256 of the text, as kept in filed
	once  bool   // a new notebook at the top level: asked once, then never again
}

// file is one pass of the filer. It does nothing, and is never an error, while the filer is off or no reader is set.
func (q *Queue) file(ctx context.Context) error {
	ai := q.ai()
	if !ai.FilerOn && ai.QuickNotesStay || ctx.Err() != nil {
		return nil
	}
	cfg := ai.Filing
	if cfg.Server == "" {
		cfg = ai.Conversion
	}
	if cfg.Server == "" {
		return nil
	}
	groups, err := q.v.List()
	if err != nil {
		return err
	}
	if ai.FilerOn {
		if err := q.filerBaseline(groups); err != nil {
			return err
		}
	}
	folders := filingFolders(groups)
	now, idle := q.now().Unix(), int64(ai.Idle()/time.Second)
	var asked int
	for _, g := range groups {
		if asked == maxFilerAsk {
			return nil
		}
		fn, ok, err := q.filerNote(g, ai.FilerOn, !ai.QuickNotesStay)
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		due := fn.once // a new notebook needs no idle wait: the reading waited for the notebook to be left alone
		if !due {
			if due, err = q.filerDue(fn, now, idle); err != nil {
				return err
			}
		}
		if !due {
			continue
		}
		if err := q.fileNote(ctx, cfg, fn, folders); err != nil {
			return err
		}
		asked++
	}
	return nil
}

// transcribed says whether every recording in a note of the Audire folder has its transcript, and there is one.
func transcribed(g vault.Group) bool {
	recs := audire.List(g)
	for _, r := range recs {
		if r.Transcript == "" {
			return false
		}
	}
	return len(recs) > 0
}

// filerNote is the note to file, or ok false when the group is not a candidate: with the filer on, a note in the Inbox,
// or a new notebook at the top level whose Markdown is written; with quick filing on, a note or notebook in Quick notes; with the filer on, a note in the Audire folder once
// its recordings are transcribed.
// A note in another folder was put there by the person, and a note that is pinned or locked is never filed.
func (q *Queue) filerNote(g vault.Group, filerOn, quickOn bool) (filerNote, bool, error) {
	if g.Dir == "" && g.Note == nil {
		return filerNote{}, false, nil
	}
	folder := folderOf(g)
	quick := quickOn && folder == QuickNotesFolder
	recorded := filerOn && folder == audire.Folder
	if !quick && !recorded && (!filerOn || folder != "Inbox" && (g.Dir == "" || folder != ".")) {
		return filerNote{}, false, nil
	}
	if recorded && !transcribed(g) {
		return filerNote{}, false, nil // still being recorded or transcribed: it stays put until it reads as a whole
	}
	pinned, err := q.Pinned(g.ID)
	if err != nil {
		return filerNote{}, false, err
	}
	locked, err := q.Locked(g.ID)
	if err != nil {
		return filerNote{}, false, err
	}
	if pinned || locked {
		return filerNote{}, false, nil
	}
	fn := filerNote{id: g.ID, once: g.Dir != "" && folder == "."}
	title, text, ok := q.noteText(g)
	if !ok {
		return filerNote{}, false, nil
	}
	fn.title, fn.text = title, text
	if fn.once { // asked once only, so a notebook that was looked at is not a candidate again
		var has int
		if err := q.db.QueryRow(`SELECT count(*) FROM filed WHERE note_id=?`, g.ID).Scan(&has); err != nil {
			return filerNote{}, false, err
		}
		if has > 0 {
			return filerNote{}, false, nil
		}
	}
	sum := sha256.Sum256([]byte(fn.text))
	fn.hash = hex.EncodeToString(sum[:])
	return fn, true, nil
}

// noteText is a note's title and text, or ok false when there is none to work on: a notebook's Markdown is its text, a
// note's whatever it holds. A notebook whose Markdown cannot be read, or is empty, has none; nor does a group that is
// neither. The filer and the linker share it.
func (q *Queue) noteText(g vault.Group) (title, text string, ok bool) {
	if g.Dir == "" && g.Note == nil {
		return "", "", false
	}
	var b []byte
	var err error
	if g.Dir != "" {
		if b, _, err = q.v.NotebookNote(g.ID); err != nil || len(b) == 0 {
			return "", "", false
		}
	} else {
		if b, _, err = q.v.ReadNote(g.ID); err != nil {
			return "", "", false
		}
	}
	return filingTitle(g), string(b), true
}

// filerDue is whether the note is to be asked about now: its text unchanged for the idle time, and not the very text
// the reader was asked about already. The first look starts the clock.
func (q *Queue) filerDue(fn filerNote, now, idle int64) (bool, error) {
	var seen int64
	var hash, tried string
	err := q.db.QueryRow(`SELECT seen_at, hash, tried FROM filed WHERE note_id=?`, fn.id).Scan(&seen, &hash, &tried)
	if errors.Is(err, sql.ErrNoRows) {
		_, err = q.db.Exec(`INSERT INTO filed (note_id, seen_at, hash) VALUES (?,?,?)`, fn.id, now, fn.hash)
		return false, err
	}
	if err != nil {
		return false, err
	}
	if hash != fn.hash { // written on since: the clock starts again
		_, err = q.db.Exec(`INSERT INTO filed (note_id, seen_at, hash) VALUES (?,?,?) ON CONFLICT (note_id) DO UPDATE SET seen_at=excluded.seen_at, hash=excluded.hash`, fn.id, now, fn.hash)
		return false, err
	}
	return tried != fn.hash && seen+idle <= now, nil
}

// fileNote asks the reader for a folder for the note, checks the answer, and moves the note with Put. The text is asked
// about is recorded however the answer comes out, so the reader is not asked about the same text again; an answer that
// is no folder leaves the note where it is.
func (q *Queue) fileNote(ctx context.Context, cfg settings.Reader, fn filerNote, folders []string) error {
	list := "(none)"
	if len(folders) > 0 {
		list = strings.Join(folders, "\n")
	}
	text := fn.title + "\n\n" + clip(fn.text, 1500) + "\n\nFolders:\n" + list
	answer, err := q.client.Ask(ctx, reader.Config{Server: cfg.Server, Model: cfg.Model, APIKey: cfg.APIKey}, promptFor("filer"), text)
	if err != nil {
		return err
	}
	if _, err := q.db.Exec(`INSERT INTO filed (note_id, tried) VALUES (?,?) ON CONFLICT (note_id) DO UPDATE SET tried=excluded.tried`, fn.id, fn.hash); err != nil {
		return err
	}
	folder := filingFolder(answer, folders)
	if folder == "" {
		q.log("ai", "Left “"+fn.title+"” where it is: the reader gave no folder")
		return nil
	}
	if !slices.Contains(folders, folder) {
		return q.askFolder(fn.id, fn.title, folder)
	}
	if err := q.Put(fn.id, folder); errors.Is(err, ErrKept) {
		return nil // pinned or locked since it was chosen: dropped silently, as Put refused it
	} else if err != nil {
		return err
	}
	return nil
}

// filingFolders is what the filer offers the reader: every folder a note lives in, except the Inbox and Quick notes
// (notes are filed out of them, never into them) and the app's own, which start with a dot.
func filingFolders(groups []vault.Group) []string {
	seen := map[string]bool{}
	var out []string
	for _, g := range groups {
		f := folderOf(g)
		if f == "Inbox" || f == QuickNotesFolder || f == audire.Folder || strings.HasPrefix(f, ".") || seen[f] {
			continue
		}
		seen[f] = true
		out = append(out, f)
	}
	sort.Strings(out)
	return out
}

// filingFolder is the folder the reader chose, or "" for none: one line that is either a folder from the list, or NEW
// with one new name of one path segment, which the person is asked about first (askFolder). Anything else means leave the
// note where it is.
func filingFolder(answer string, folders []string) string {
	line := strings.TrimSpace(answer)
	if strings.ContainsAny(line, "\r\n") { // one line, as the prompt asks, or nothing
		return ""
	}
	for _, f := range folders {
		if line == f {
			return f
		}
	}
	name, ok := strings.CutPrefix(line, "NEW: ")
	if !ok {
		return ""
	}
	name = strings.TrimSpace(name)
	switch {
	case name == "" || strings.EqualFold(name, "Inbox") || strings.EqualFold(name, QuickNotesFolder) || strings.EqualFold(name, audire.Folder) || len(name) > 60,
		strings.ContainsAny(name, `/\`) || strings.Contains(name, ".."),
		strings.HasPrefix(name, "."), !vault.PortablePath(name): // a name Windows can't use would stop sync to it
		return ""
	}
	for _, r := range name {
		if unicode.IsControl(r) {
			return ""
		}
	}
	return name
}

// filingTitle is what the filer calls the note, in the feed: as Put's own log does.
func filingTitle(g vault.Group) string {
	return path.Base(noteTitle(g))
}

// clip is s cut to at most n bytes, on a rune boundary.
func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}

// filerBaseline runs once, the first time the filer is on: every notebook already at the top level with its Markdown is
// recorded as looked at, so turning the filer on never moves what was there. Only notebooks made after that, and notes
// put in the Inbox, are filed.
func (q *Queue) filerBaseline(groups []vault.Group) error {
	var done int
	if err := q.db.QueryRow(`SELECT count(*) FROM meta WHERE k='filer_baseline'`).Scan(&done); err != nil {
		return err
	}
	if done > 0 {
		return nil
	}
	for _, g := range groups {
		if g.Dir == "" || folderOf(g) != "." {
			continue
		}
		if _, err := q.db.Exec(`INSERT OR IGNORE INTO filed (note_id) VALUES (?)`, g.ID); err != nil {
			return err
		}
	}
	_, err := q.db.Exec(`INSERT INTO meta (k, v) VALUES ('filer_baseline', '1')`)
	return err
}
