package vault

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"time"
)

// Trash keeps deleted groups recoverable inside the vault:
//
//	<root>/.ids/trash/<id>/record.json   the group's record, plus when and from where
//	<root>/.ids/trash/<id>/files/<name>  the group's files, moved (not copied)
//
// It is hidden from Rescan, and the vault's path rules refuse anything under
// .ids, so normal calls can never reach it. Purge is the only code that
// permanently deletes anything.
const trashDir = "trash"

// TrashedGroup is one entry in the trash.
type TrashedGroup struct {
	Group      Group  // as it was when deleted; Group.Rev is its last rev while live
	Folder     string // the folder the group lived in
	DeletedAt  time.Time
	DeletedRev uint64 // the delete's own number (see rev.go)
	LocalOnly  bool   // removed from this device only (sync's safe clearing); still on the atrium
}

type trashRecord struct {
	Group
	Folder     string    `json:"folder"`
	DeletedAt  time.Time `json:"deleted_at"`
	DeletedRev uint64    `json:"deleted_rev,omitempty"`
	LocalOnly  bool      `json:"local_only,omitempty"`
	// Restoring is set, to the restore's folder ("" for where it was), before
	// a restore moves any file, so one a crash interrupted is finished on open
	// rather than its moved files being scanned in as a new note.
	Restoring *string `json:"restoring,omitempty"`
	// RestoringAs is set with it for a restore to other names (RestoreAs): the path of each file, or a notebook's folder.
	RestoringAs []string `json:"restoring_as,omitempty"`
}

// targets is where a restore into folder ("" for where it was) puts each file, or a notebook's folder.
func (r *trashRecord) targets(folder string) []string {
	if len(r.RestoringAs) > 0 {
		return r.RestoringAs
	}
	was := []string{r.Dir}
	if r.Dir == "" {
		was = nil
		for _, f := range r.Group.all() {
			was = append(was, f.Path)
		}
	}
	if folder != "" {
		for i, p := range was {
			was[i] = path.Join(folder, path.Base(p))
		}
	}
	return was
}

func (v *Vault) trashPath(id string) string {
	return filepath.Join(v.root, idsDir, trashDir, id)
}

func (v *Vault) readTrash(id string) (trashRecord, error) {
	if !idRe.MatchString(id) {
		return trashRecord{}, ErrNotFound
	}
	b, err := v.fsReadFile(filepath.Join(v.trashPath(id), "record.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return trashRecord{}, ErrNotFound
	}
	if err != nil {
		return trashRecord{}, err
	}
	var r trashRecord
	if err := json.Unmarshal(b, &r); err != nil {
		return trashRecord{}, err
	}
	r.Group.ID = id
	return r, nil
}

// Trash moves a whole group into the trash. It works on a group whose files
// are already gone (a "missing" note the user chose to remove): it moves what
// exists and remembers everything. If it is interrupted, calling it again
// finishes the job, and Restore works at every step.
//
// The delete takes the next number, like any change, so the change feed
// lists it and devices delete their copies too (see rev.go).
func (v *Vault) Trash(id string) error {
	_, err := v.TrashIf(id, 0)
	return err
}

// TrashIf trashes the group only if its Rev is still base (0: whatever it
// is). Otherwise it returns the current group and ErrConflict: a device
// deleting a version that has since changed here.
func (v *Vault) TrashIf(id string, base uint64) (Group, error) {
	v.warmID(id)
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.refused { // or the rest of an interrupted commit would land after the trashing
		if err := v.finishPending(id); err != nil {
			return Group{}, err
		}
	}
	g, err := v.load(id)
	if err != nil {
		return Group{}, err
	}
	if base != 0 && g.Rev != base {
		return g, ErrConflict
	}
	release, err := v.take(g.Dir, "")
	if err != nil {
		return g, err
	}
	defer release()
	if base != 0 { // an edit not scanned yet is not the version the caller deletes
		if err := v.editedHere(g); err != nil {
			return g, err
		}
	}
	return Group{}, v.trash(g, false)
}

// Verify returns group id after checking that every one of its files on disk
// still has the content its record says. An edit not scanned yet (or a file
// gone missing) is ErrConflict: the record can't be trusted for this group yet.
func (v *Vault) Verify(id string) (Group, error) {
	v.warmID(id)
	v.mu.Lock()
	defer v.mu.Unlock()
	g, err := v.load(id)
	if err != nil {
		return Group{}, err
	}
	return g, v.verify(g)
}

func (v *Vault) verify(g Group) error {
	if g.Dir != "" {
		if err := v.verifyNotebook(g); err != nil {
			return err
		}
	}
	for _, f := range g.all() {
		src, err := v.absOf(&g, f.Path)
		if err != nil {
			return err
		}
		h, err := v.hashes.hash(src)
		if errors.Is(err, fs.ErrNotExist) || (err == nil && h != f.Version) {
			return ErrConflict
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// TrashIfVerified is TrashIf that also refuses (ErrConflict) when a file on
// disk differs from the record, all under one lock: what goes to the trash is
// exactly the version the caller checked. The entry is marked LocalOnly: sync
// cleared it from this device only, and the note stays on the atrium.
func (v *Vault) TrashIfVerified(id string, base uint64) error {
	return v.trashVerified(id, base, true)
}

// TrashEverywhereIfVerified is the same check for a delete everywhere: the
// trash never records one text while holding another.
func (v *Vault) TrashEverywhereIfVerified(id string, base uint64) error {
	return v.trashVerified(id, base, false)
}

func (v *Vault) trashVerified(id string, base uint64, localOnly bool) error {
	v.warmID(id)
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.refused { // or the rest of an interrupted commit would land after the trashing
		if err := v.finishPending(id); err != nil {
			return err
		}
	}
	g, err := v.load(id)
	if err != nil {
		return err
	}
	if g.Rev != base {
		return ErrConflict
	}
	release, err := v.take(g.Dir, "")
	if err != nil {
		return err
	}
	defer release()
	if err := v.verify(g); err != nil {
		return err
	}
	return v.trash(g, localOnly)
}

func (v *Vault) trash(g Group, localOnly bool) error {
	release, err := v.take(g.Dir, "")
	if err != nil {
		return err
	}
	defer release()
	id := g.ID
	files := g.all()
	tdir := v.trashPath(id)
	fdir := filepath.Join(tdir, "files")

	type mv struct{ src, dst string }
	var mvs []mv
	names := map[string]bool{}
	for _, f := range files {
		if g.Dir != "" {
			break // its whole folder moves at once, below
		}
		base := path.Base(f.Path)
		if names[base] { // two files would land on one trash name
			return ErrExists
		}
		names[base] = true
		src, err := v.abs(f.Path)
		if err != nil {
			return err
		}
		if _, err := os.Lstat(src); errors.Is(err, fs.ErrNotExist) {
			continue // already gone, or moved by an earlier interrupted Trash
		} else if err != nil {
			return err
		}
		mvs = append(mvs, mv{src, filepath.Join(fdir, base)})
	}
	if err := v.fsMkdirAll(fdir, 0o700); err != nil { // inside .ids, which is private anyway
		return err
	}
	rev, err := v.nextRev()
	if err != nil {
		return err
	}
	b, err := json.Marshal(trashRecord{Group: g, Folder: g.folder(), DeletedAt: time.Now().UTC(), DeletedRev: rev, LocalOnly: localOnly})
	if err != nil {
		return err
	}
	// Record first, files second, live record last: at every step the note is
	// either still live or restorable from the trash.
	if _, err := v.writeAtomic(filepath.Join(tdir, "record.json"), bytes.NewReader(b), true); err != nil {
		return err
	}
	if g.Dir != "" {
		if err := v.trashNotebook(g, fdir); err != nil {
			if v.fsRemove(fdir) == nil { // only if empty, as below
				v.fsRemove(filepath.Join(tdir, "record.json"))
				v.fsRemove(tdir)
			}
			return err
		}
	}
	for i, m := range mvs {
		if err := v.fsRename(m.src, m.dst); err != nil {
			for _, d := range mvs[:i] {
				v.fsRename(d.dst, d.src)
			}
			// Tidy the half-made entry, but only if it is empty: never RemoveAll
			// here, an earlier interrupted attempt may have left files in it.
			if v.fsRemove(fdir) == nil {
				v.fsRemove(filepath.Join(tdir, "record.json"))
				v.fsRemove(tdir)
			}
			return err
		}
	}
	return v.dropLive(id, rev)
}

// ListTrash returns the trash, ordered by ID. An entry that cannot be read is
// left alone and reported in the error; the rest are still returned.
func (v *Vault) ListTrash() ([]TrashedGroup, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	ids, err := v.trashIDs()
	if err != nil {
		return nil, err
	}
	var out []TrashedGroup
	var errs []error
	for _, id := range ids {
		r, err := v.readTrash(id)
		if errors.Is(err, ErrNotFound) {
			continue
		}
		if err != nil {
			errs = append(errs, err)
			continue
		}
		out = append(out, TrashedGroup{r.Group, r.Folder, r.DeletedAt, r.DeletedRev, r.LocalOnly})
	}
	return out, errors.Join(errs...)
}

func (v *Vault) trashIDs() ([]string, error) {
	ents, err := v.fsReadDir(filepath.Join(v.root, idsDir, trashDir))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, e := range ents {
		if e.IsDir() && idRe.MatchString(e.Name()) {
			ids = append(ids, e.Name())
		}
	}
	return ids, nil
}

func (v *Vault) writeTrashRecord(id string, r trashRecord) error {
	b, err := json.Marshal(r)
	if err != nil {
		return err
	}
	_, err = v.writeAtomic(filepath.Join(v.trashPath(id), "record.json"), bytes.NewReader(b), true)
	return err
}

// openRestores finishes restores a crash interrupted. One that can't be
// finished stays in the trash, and its paths stay out of Rescan
// (restoringPaths); restoring it again from the trash finishes it.
func (v *Vault) openRestores() error {
	ids, err := v.trashIDs()
	if err != nil {
		return err
	}
	for _, id := range ids {
		r, err := v.readTrash(id)
		if err != nil || r.Restoring == nil {
			continue
		}
		if g, err := v.load(id); err == nil {
			if g.Dir != "" {
				v.unmark(g)
			}
			v.dropTrash(id) // the live record was saved; only the entry was left
			continue
		}
		if errors.Is(v.restore(id, ""), ErrInUse) {
			v.refused = true
		}
	}
	return nil
}

// openTrashes settles deletes a crash interrupted: the note then has both a live record and a trash entry. With its
// files in the trash the delete is finished; with some still in place the others go back and the entry is dropped. A
// name that has a file on both sides is left as it is, as either may be the one the user wants.
func (v *Vault) openTrashes() error {
	ids, err := v.trashIDs()
	if err != nil {
		return err
	}
	for _, id := range ids {
		r, err := v.readTrash(id)
		if err != nil || r.Restoring != nil {
			continue
		}
		g, err := v.load(id)
		if err != nil {
			continue
		}
		if err := v.settleTrash(g, r); errors.Is(err, ErrInUse) {
			v.refused = true
		} else if err != nil {
			return err
		}
	}
	return nil
}

func (v *Vault) settleTrash(g Group, r trashRecord) error {
	release, err := v.take(g.Dir, "")
	if err != nil {
		return err
	}
	defer release()
	paths := []string{g.Dir}
	if g.Dir == "" {
		paths = nil
		for _, f := range g.all() {
			paths = append(paths, f.Path)
		}
	}
	type mv struct{ src, dst string }
	var back []mv
	inPlace := false
	for _, p := range paths {
		dst, err := v.abs(p)
		if err != nil {
			return nil // not a path to touch
		}
		src := filepath.Join(v.trashPath(g.ID), "files", path.Base(p))
		_, serr := os.Lstat(src)
		_, derr := os.Lstat(dst)
		for _, err := range []error{serr, derr} {
			if err != nil && !errors.Is(err, fs.ErrNotExist) {
				return err
			}
		}
		inPlace = inPlace || derr == nil
		if serr != nil {
			continue
		}
		if derr == nil || noTwin(dst, "") != nil {
			return nil
		}
		back = append(back, mv{src, dst})
	}
	if len(back) > 0 && !inPlace {
		// A new number first: a device may have read past the old one, and would never hear of the delete.
		if r.DeletedRev, err = v.nextRev(); err != nil {
			return err
		}
		if err := v.writeTrashRecord(g.ID, r); err != nil {
			return err
		}
		return v.dropLive(g.ID, r.DeletedRev)
	}
	for _, m := range back {
		if err := v.mkdirs(filepath.Dir(m.dst)); err != nil {
			return err
		}
		if err := v.fsRename(m.src, m.dst); err != nil {
			return err
		}
	}
	delete(v.dels, g.ID)
	v.dropTrash(g.ID)
	return nil
}

// dropLive removes the live record of a group that is in the trash: the last step of a delete, numbered rev.
func (v *Vault) dropLive(id string, rev uint64) error {
	if err := v.fsRemove(filepath.Join(v.root, idsDir, id)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	delete(v.missing, id)
	delete(v.revs, id)
	delete(v.shapes, id)
	v.dels[id] = rev
	v.noteChange(id, rev)
	v.signal()
	return nil
}

// restoringPaths returns where interrupted restores put their files.
func (v *Vault) restoringPaths(out map[string]bool) {
	ids, _ := v.trashIDs()
	for _, id := range ids {
		r, err := v.readTrash(id)
		if err != nil || r.Restoring == nil {
			continue
		}
		for _, p := range r.targets(*r.Restoring) {
			out[p] = true
		}
	}
}

// Restore moves a trashed group back, keeping its ID. folder is where to put
// it; "" means where each file was. If any destination name is taken, nothing
// moves.
func (v *Vault) Restore(id, folder string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.restore(id, folder)
}

// RestoreAs is Restore to the places the same group has in want, which another copy of it moved or renamed meanwhile.
// ErrBadGroup, and nothing moves, if want has no place for each of its files.
func (v *Vault) RestoreAs(id string, want Group) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.restoreAs(id, want)
}

func (v *Vault) restoreAs(id string, want Group) error {
	rec, err := v.readTrash(id)
	if err != nil {
		return err
	}
	as := []string{want.Dir}
	if rec.Dir != "" { // only its folder matters here: its files may differ, for a merge to settle
		if !isInk(path.Base(want.Dir)) {
			return ErrBadGroup
		}
	} else {
		if err := v.checkShape(rec.Group, want); err != nil {
			return err
		}
		as = nil
		if rec.Note != nil {
			as = append(as, want.Note.Path)
		}
		for i := range rec.Files {
			as = append(as, want.Files[i].Path)
		}
	}
	if slices.Equal(as, rec.targets("")) {
		as = nil
	}
	return v.restore(id, "", as...)
}

// TrashedDir is where a trashed notebook's folder is, inside the vault's. It is
// for looking at: only the vault changes anything there.
func (v *Vault) TrashedDir(g Group) string {
	return path.Join(idsDir, trashDir, g.ID, "files", path.Base(g.Dir))
}

// Trashed returns the trash entry of group id, or ErrNotFound.
func (v *Vault) Trashed(id string) (TrashedGroup, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	r, err := v.readTrash(id)
	if err != nil {
		return TrashedGroup{}, err
	}
	return TrashedGroup{r.Group, r.Folder, r.DeletedAt, r.DeletedRev, r.LocalOnly}, nil
}

// TrashedText returns up to max bytes from the start of a trashed note's
// Markdown, for a cover preview. It only reads. A group with no note file (or
// one already missing) gives ErrNotFound.
func (v *Vault) TrashedText(id string, max int) ([]byte, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	r, err := v.readTrash(id)
	if err != nil {
		return nil, err
	}
	if r.Group.Note == nil {
		return nil, ErrNotFound
	}
	f, err := v.fsOpen(filepath.Join(v.trashPath(id), "files", path.Base(r.Group.Note.Path)))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	buf := make([]byte, max)
	n, err := io.ReadFull(f, buf)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return nil, err
	}
	return buf[:n], nil
}

func (v *Vault) restore(id, folder string, as ...string) error {
	rec, err := v.readTrash(id)
	if err != nil {
		return err
	}
	resuming := rec.Restoring != nil
	if resuming {
		folder = *rec.Restoring // some files may be there already
	} else {
		rec.RestoringAs = as
	}
	to := rec.targets(folder)
	at := ""
	if rec.Dir != "" {
		at = to[0]
	}
	release, err := v.take("", at)
	if err != nil {
		return err
	}
	defer release()
	if rec.Dir != "" {
		g, err := v.restoreNotebook(rec, folder)
		if err != nil {
			return err
		}
		if err := v.save(&g); err != nil {
			return err
		}
		v.unmark(g)
		delete(v.dels, id)
		v.dropTrash(id)
		return nil
	}
	g := rec.Group
	fdir := filepath.Join(v.trashPath(id), "files")

	type mv struct {
		f        *File
		to       string
		src, dst string
	}
	var mvs []mv
	taken := map[string]bool{}
	for i, f := range g.all() {
		base := path.Base(f.Path)
		to := to[i]
		dst, err := v.abs(to)
		if err != nil {
			return err
		}
		if to != f.Path && v.strays(to) {
			return ErrBadPath
		}
		if taken[to] {
			return ErrExists
		}
		taken[to] = true
		src := filepath.Join(fdir, base)
		_, serr := os.Lstat(src)
		if serr != nil && !errors.Is(serr, fs.ErrNotExist) {
			return serr
		}
		_, derr := os.Lstat(dst)
		if derr != nil && !errors.Is(derr, fs.ErrNotExist) {
			return derr
		}
		switch {
		case serr == nil && derr == nil:
			return ErrExists
		case serr == nil:
			if err := v.portableAbs(dst); err != nil {
				return err
			}
			if err := noTwin(dst, ""); err != nil {
				return err
			}
			mvs = append(mvs, mv{f, to, src, dst})
		case derr == nil:
			// Gone from the trash and a file is at its name: moved there by
			// the interrupted restore, or another note's file (never claim it).
			if h, err := hashFile(dst); err != nil || !resuming || h != f.Version {
				return errors.Join(ErrExists, err)
			}
		}
		// Neither: it was already missing when it was trashed.
	}
	if !resuming {
		nr := rec
		nr.Restoring = &folder
		if err := v.writeTrashRecord(id, nr); err != nil {
			return err
		}
	}
	for i, m := range mvs {
		err := v.mkdirs(filepath.Dir(m.dst))
		if err == nil {
			err = v.fsRename(m.src, m.dst)
		}
		if err != nil {
			for _, d := range mvs[:i] {
				v.fsRename(d.dst, d.src)
			}
			if !resuming { // all back in the trash: not a restore to finish on open
				rec.RestoringAs = nil
				v.writeTrashRecord(id, rec)
			}
			return err
		}
	}
	for i, f := range g.all() {
		f.Path = to[i]
	}
	if err := v.save(&g); err != nil {
		return err
	}
	delete(v.dels, id) // the record's new rev tells devices it is back
	v.dropTrash(id)
	return nil
}

// dropTrash removes the entry of a group that is live again, record first so
// it stops being listed.
func (v *Vault) dropTrash(id string) {
	v.fsRemove(filepath.Join(v.trashPath(id), "record.json"))
	v.fsRemove(filepath.Join(v.trashPath(id), "files"))
	v.fsRemove(v.trashPath(id))
}

// Purge permanently deletes trash entries deleted before the given time. It
// returns the IDs it removed and how many entries the trash held in total.
// With dryRun it deletes nothing and returns the IDs it would remove. It
// deletes only inside .ids/trash/<id>/ (and that note's history), skips any
// entry whose note is also live (an interrupted Trash), and removes files
// before the record so an interruption just means the next Purge finishes.
func (v *Vault) Purge(before time.Time, dryRun bool) (purged []string, total int, err error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	ids, err := v.trashIDs()
	if err != nil {
		return nil, 0, err
	}
	var errs []error
	for _, id := range ids {
		r, err := v.readTrash(id)
		if errors.Is(err, ErrNotFound) {
			continue
		}
		if err != nil {
			errs = append(errs, err)
			continue
		}
		total++
		if !r.DeletedAt.Before(before) {
			continue
		}
		if _, err := os.Lstat(filepath.Join(v.root, idsDir, id)); err == nil {
			continue
		}
		if dryRun {
			purged = append(purged, id)
			continue
		}
		if err := v.removeTrashEntry(id, r); err != nil {
			errs = append(errs, err)
			continue
		}
		purged = append(purged, id)
	}
	return purged, total, errors.Join(errs...)
}

// DeleteForever permanently deletes one trash entry (the user's "delete
// forever"), with the same narrow rules as Purge: it deletes only inside
// .ids/trash/<id>/ and that note's history, and refuses an entry whose note is
// also live (an interrupted Trash), which should be restored instead.
func (v *Vault) DeleteForever(id string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	r, err := v.readTrash(id)
	if err != nil {
		return err
	}
	if _, err := os.Lstat(filepath.Join(v.root, idsDir, id)); err == nil {
		return ErrExists
	}
	return v.removeTrashEntry(id, r)
}

// removeTrashEntry deletes a trash entry's files and history, then its record
// last, so an interruption just leaves an entry the next delete finishes. The
// caller has read r with readTrash.
//
// The entry is also the delete's marker in the change feed, so first the
// vault notes that the feed forgets deletes up to its number: a device that
// has not read that far must do a full check (see Forgotten).
func (v *Vault) removeTrashEntry(id string, r trashRecord) error {
	if r.DeletedRev > v.forgotten {
		if err := writeSeq(filepath.Join(v.root, idsDir, syncDir, forgottenFile), r.DeletedRev); err != nil {
			return err
		}
		v.forgotten = r.DeletedRev
	}
	delete(v.dels, id)
	tdir := v.trashPath(id)
	if err := v.fsRemoveAll(filepath.Join(tdir, "files")); err != nil {
		return err
	}
	if err := v.fsRemoveAll(v.historyPath(id)); err != nil {
		return err
	}
	if err := v.fsRemove(filepath.Join(tdir, "record.json")); err != nil {
		return err
	}
	v.fsRemove(tdir)
	return nil
}
