package store

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"styli/core/internal/audire"
	"styli/core/internal/vault"
)

// Upsert records one group in the index. content is the note's text, or nil if
// the group has no note yet (or the file is missing). modified is when the
// note, or a note-less group's newest file, was last written. Moving a note keeps its row; only the paths change.
func (s *Store) Upsert(g vault.Group, content []byte, modified time.Time) error {
	return s.inTx(func(tx *sql.Tx) error { return upsert(tx, entry{g: g, content: content, modified: modified}) })
}

func (s *Store) inTx(do func(*sql.Tx) error) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := do(tx); err != nil {
		return err
	}
	return tx.Commit()
}

// entry is a group as the index holds it, read from the vault before the database is locked to write it.
type entry struct {
	g        vault.Group
	content  []byte
	extra    string // text that search finds the note by but is not its own: its recordings' transcripts
	modified time.Time
	stamp    string // see stampOf; "" for none, so the next Reindex reads the group again
}

func upsert(tx *sql.Tx, e entry) error {
	g, content, extra, modified := e.g, e.content, e.extra, e.modified
	if modified.IsZero() {
		modified = time.Now()
	}

	var notePath, noteVer any // nil stores NULL
	if g.Note != nil {
		notePath, noteVer = g.Note.Path, g.Note.Version
	}
	title := titleOf(g, content)
	itin := 0
	if isPath(content) {
		itin = 1
	}

	var n int64
	err := tx.QueryRow(`SELECT n FROM groups WHERE id = ?`, g.ID).Scan(&n)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		res, err := tx.Exec(`INSERT INTO groups (id, note_path, note_version, title, folder, itinerarium, created_at, modified_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, g.ID, notePath, noteVer, title, folderOf(g), itin, time.Now().Unix(), modified.Unix())
		if err != nil {
			return err
		}
		if n, err = res.LastInsertId(); err != nil {
			return err
		}
	case err != nil:
		return err
	default:
		if _, err := tx.Exec(`UPDATE groups SET note_path = ?, note_version = ?, title = ?, folder = ?, itinerarium = ?, modified_at = ?
			WHERE n = ?`, notePath, noteVer, title, folderOf(g), itin, modified.Unix(), n); err != nil {
			return err
		}
	}

	if _, err := tx.Exec(`DELETE FROM files WHERE group_n = ?`, n); err != nil {
		return err
	}
	for _, f := range g.Files {
		if _, err := tx.Exec(`INSERT INTO files (group_n, path, version) VALUES (?, ?, ?)`, n, f.Path, f.Version); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`DELETE FROM tags WHERE group_n = ?`, n); err != nil {
		return err
	}
	for _, t := range parseTags(content) {
		if _, err := tx.Exec(`INSERT INTO tags (group_n, tag) VALUES (?, ?)`, n, t); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`DELETE FROM notes_fts WHERE rowid = ?`, n); err != nil {
		return err
	}
	if content != nil || extra != "" {
		folder := folderOf(g)
		body := string(content)
		if extra != "" {
			body += "\n\n" + extra
		}
		if _, err := tx.Exec(`INSERT INTO notes_fts (rowid, title, body, folder) VALUES (?, ?, ?, ?)`,
			n, title, body, folder); err != nil {
			return err
		}
	}
	if e.stamp == "" {
		_, err = tx.Exec(`DELETE FROM stamps WHERE group_n = ?`, n)
	} else {
		_, err = tx.Exec(`INSERT OR REPLACE INTO stamps (group_n, stamp) VALUES (?, ?)`, n, e.stamp)
	}
	return err
}

// Remove drops a group from the index (the vault is not touched).
func (s *Store) Remove(id string) error {
	return s.inTx(func(tx *sql.Tx) error {
		var n int64
		err := tx.QueryRow(`SELECT n FROM groups WHERE id = ?`, id).Scan(&n)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if _, err := tx.Exec(`DELETE FROM notes_fts WHERE rowid = ?`, n); err != nil {
			return err
		}
		_, err = tx.Exec(`DELETE FROM groups WHERE n = ?`, n) // files, tags and stamps cascade
		return err
	})
}

// indexRules numbers what goes into the index for a note (its title, tags, text). Raise it when that changes, so every
// note is read again.
const indexRules = "1"

// Reindex writes this many notes, or this much text, in one transaction: enough that the commits don't dominate, little
// enough that a save made meanwhile is not kept waiting.
const reindexNotes, reindexBytes = 200, 16 << 20

// Reindex makes the index match the vault: it reads every note that is not as it was when last indexed (by its stamp, so
// outside edits are picked up) and drops groups the vault no longer has.
func (s *Store) Reindex(v *vault.Vault) error {
	groups, err := v.List()
	if err != nil {
		return err
	}
	type row struct{ path, stamp string }
	have := map[string]row{}
	rows, err := s.db.Query(`SELECT g.id, IFNULL(g.note_path, ''), IFNULL(s.stamp, '') FROM groups g LEFT JOIN stamps s ON s.group_n = g.n`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var r row
		if err := rows.Scan(&id, &r.path, &r.stamp); err != nil {
			return err
		}
		have[id] = r
	}
	if err := rows.Err(); err != nil {
		return err
	}
	rows.Close()

	var todo []vault.Group
	keep := make(map[string]bool, len(groups))
	for _, g := range groups {
		keep[g.ID] = true
		if stamp, _ := stampOf(v, g); have[g.ID].stamp != stamp {
			todo = append(todo, g)
		}
	}
	for id := range have {
		if !keep[id] {
			if err := s.Remove(id); err != nil {
				return err
			}
		}
	}
	// Two notes may have swapped names or files while Styli was closed: let go of the old ones first, as a path is unique.
	if err := s.inTx(func(tx *sql.Tx) error {
		for _, g := range todo {
			if old, ok := have[g.ID]; ok && (g.Note == nil || g.Note.Path != old.path) {
				if _, err := tx.Exec(`UPDATE groups SET note_path = NULL WHERE id = ?`, g.ID); err != nil {
					return err
				}
			}
			for _, table := range []string{"files", "stamps"} {
				if _, err := tx.Exec(`DELETE FROM `+table+` WHERE group_n = (SELECT n FROM groups WHERE id = ?)`, g.ID); err != nil {
					return err
				}
			}
		}
		return nil
	}); err != nil {
		return err
	}
	var batch []entry
	size := 0
	for i, g := range todo {
		e, err := read(v, g)
		if err != nil {
			return err
		}
		batch, size = append(batch, e), size+len(e.content)+len(e.extra)
		if len(batch) < reindexNotes && size < reindexBytes && i < len(todo)-1 {
			continue
		}
		if err := s.inTx(func(tx *sql.Tx) error {
			for _, e := range batch {
				if err := upsert(tx, e); err != nil {
					return err
				}
			}
			return nil
		}); err != nil {
			return err
		}
		batch, size = batch[:0], 0
	}
	return nil
}

// Refresh re-reads one group from the vault and updates its index entry.
func (s *Store) Refresh(v *vault.Vault, id string) error {
	g, err := v.Get(id)
	if err != nil {
		return err
	}
	e, err := read(v, g)
	if err != nil {
		return err
	}
	return s.inTx(func(tx *sql.Tx) error { return upsert(tx, e) })
}

// stampOf tells whether a group is as it was when it was indexed: its record (every path and version) and the size and
// time of its note's file. It also gives when the group was last edited: when its note was written, or without one (a
// notebook or a lone file) its newest file.
func stampOf(v *vault.Vault, g vault.Group) (string, time.Time) {
	var mod time.Time
	h := sha256.New()
	fmt.Fprintf(h, "%s\n%q\n", indexRules, g.Dir)
	file := func(f vault.File, stat bool) {
		size, at := int64(-1), int64(0)
		if stat {
			if fi, err := os.Stat(filepath.Join(v.Root(), filepath.FromSlash(f.Path))); err == nil {
				size, at = fi.Size(), fi.ModTime().UnixNano()
				if fi.ModTime().After(mod) {
					mod = fi.ModTime()
				}
			}
		}
		fmt.Fprintf(h, "%q %s %d %d\n", f.Path, f.Version, size, at)
	}
	if g.Note != nil {
		file(*g.Note, true)
	}
	for _, f := range g.Files {
		file(f, g.Note == nil)
	}
	return hex.EncodeToString(h.Sum(nil)[:16]), mod
}

func read(v *vault.Vault, g vault.Group) (entry, error) {
	stamp, mod := stampOf(v, g) // before the note is read: a write in between is seen by the next Reindex
	var content []byte
	if g.Dir != "" {
		b, _, err := v.NotebookNote(g.ID)
		switch {
		case err == nil:
			content = b
		case errors.Is(err, vault.ErrNoNote), errors.Is(err, fs.ErrNotExist), errors.Is(err, vault.ErrTooLarge):
		default:
			return entry{}, err
		}
	}
	if g.Note != nil {
		b, ver, err := v.ReadNote(g.ID)
		switch {
		case err == nil:
			content = b
			g.Note.Version = ver // the real file, not the record
		case errors.Is(err, fs.ErrNotExist), errors.Is(err, vault.ErrTooLarge): // missing or too large: index it without text
			mod = time.Time{}
		default:
			return entry{}, err
		}
	}
	return entry{g, content, transcripts(v, g), mod, stamp}, nil
}

// transcripts is the words of a note's recordings (Audire), for search: every transcript on this device, in order.
// One that can't be read is left out; it is found again once it can.
func transcripts(v *vault.Vault, g vault.Group) string {
	var b strings.Builder
	for i, f := range g.Files {
		if !audire.IsTranscript(f.Path) {
			continue
		}
		fh, _, err := v.OpenFile(g.ID, i)
		if err != nil {
			continue
		}
		raw, err := io.ReadAll(io.LimitReader(fh, audire.MaxTranscript+1))
		fh.Close()
		if err != nil {
			continue
		}
		if cues, err := audire.ParseVTT(raw); err == nil {
			b.WriteString(audire.PlainText(cues))
		}
	}
	return b.String()
}

// folderOf is the folder a group lives in ("" for the vault root): its note's,
// or its first file's when it has no note yet.
func folderOf(g vault.Group) string {
	p := ""
	switch {
	case g.Dir != "":
		p = g.Dir
	case g.Note != nil:
		p = g.Note.Path
	case len(g.Files) > 0:
		p = g.Files[0].Path
	}
	if d := path.Dir(p); d != "." {
		return d
	}
	return ""
}

// titleOf is the note's first "# " heading, else its file name without .md,
// else (no note yet) the first source file's name without its extension.
func titleOf(g vault.Group, content []byte) string {
	for line := range strings.SplitSeq(string(content), "\n") {
		if g.Dir != "" {
			break // a notebook's name is its folder's, whatever was read from its pages
		}
		if t, ok := strings.CutPrefix(line, "# "); ok && strings.TrimSpace(t) != "" {
			return strings.TrimSpace(t)
		}
	}
	p := ""
	switch {
	case g.Dir != "":
		p = g.Dir
	case g.Note != nil:
		p = g.Note.Path
	case len(g.Files) > 0:
		p = g.Files[0].Path
	}
	base := path.Base(p)
	return strings.TrimSuffix(base, path.Ext(base))
}

// pathMarker is the note's first line when the note is a path (paths.Marker;
// the groups column keeps its old name, itinerarium).
const pathMarker = "<!-- styli:path -->"

// isPath reports whether the note's first non-blank line, trimmed, is exactly
// the path marker.
func isPath(content []byte) bool {
	for line := range strings.SplitSeq(string(content), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			return line == pathMarker
		}
	}
	return false
}

var tagsRe = regexp.MustCompile(`(?s)<!--\s*styli:tags\b(.*?)-->`)

// parseTags reads every <!-- styli:tags a, b --> comment: lowercased,
// trimmed, de-duplicated and sorted.
func parseTags(content []byte) []string {
	seen := map[string]bool{}
	var out []string
	for _, m := range tagsRe.FindAllSubmatch(content, -1) {
		for _, t := range strings.Split(string(m[1]), ",") {
			t = strings.ToLower(strings.TrimLeft(strings.TrimSpace(t), "#"))
			if t != "" && !seen[t] {
				seen[t] = true
				out = append(out, t)
			}
		}
	}
	sort.Strings(out)
	return out
}
