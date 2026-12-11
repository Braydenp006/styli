package vault

import (
	"errors"
	"path/filepath"
)

// A note whose files were all removed outside the app (a file manager, another
// program) is missing: its record stays, and nothing is deleted anywhere until
// the person chooses (DESIGN.md, "Deleted outside the app"). These are the two
// choices. Both act only when every file of the note is gone, so they never
// touch a file that is still here.

// ErrNotMissing refuses ForgetMissing and TrashMissing: a file of the note is
// still on disk (or came back), so the normal delete or sync applies.
var ErrNotMissing = errors.New("vault: this note's files are still here")

// TrashMissing moves the record of note id, whose files are all gone, to the
// trash as a delete everywhere: the trash keeps the record, with no files.
// rev must be the record's current Rev (ErrConflict otherwise).
func (v *Vault) TrashMissing(id string, rev uint64) error {
	return v.missingDo(id, rev, func(g Group) error { return v.trash(g, false) })
}

// ForgetMissing removes the live record of note id, whose files are all gone,
// without trashing it and without counting as a delete: sync uses it to bring
// the atrium's copy back as a new download (syncdev's GetBack, which marks the
// note as wanted first). Its version history stays. rev as for TrashMissing.
func (v *Vault) ForgetMissing(id string, rev uint64) error {
	return v.missingDo(id, rev, func(g Group) error {
		if err := v.fsRemove(filepath.Join(v.root, idsDir, id)); err != nil {
			return err
		}
		delete(v.missing, id)
		delete(v.revs, id)
		delete(v.shapes, id)
		v.signal()
		return nil
	})
}

// AllMissing reports whether every file of note id is gone from disk: what
// TrashMissing and ForgetMissing need.
func (v *Vault) AllMissing(id string) (bool, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	g, err := v.load(id)
	if err != nil {
		return false, err
	}
	return allGone(v.missingIn([]Group{g}), g), nil
}

func allGone(m []MissingGroup, g Group) bool {
	return len(m) == 1 && len(m[0].Paths) == len(g.all())
}

func (v *Vault) missingDo(id string, rev uint64, do func(Group) error) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.refused { // or the rest of an interrupted commit would land after this
		if err := v.finishPending(id); err != nil {
			return err
		}
	}
	g, err := v.load(id)
	if err != nil {
		return err
	}
	if g.Rev != rev {
		return ErrConflict
	}
	release, err := v.take(g.Dir, "")
	if err != nil {
		return err
	}
	defer release()
	if !allGone(v.missingIn([]Group{g}), g) {
		return ErrNotMissing
	}
	return do(g)
}
