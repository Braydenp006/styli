package vault

import (
	"errors"
	"path"
)

// Keeper is the app, which writes in the notebooks' folders too. The vault asks
// it for a folder before changing anything there, and the two never change one
// at the same time. Every call comes with the vault locked: it must answer at
// once and not call back into the vault.
type Keeper interface {
	// Free says whether Hold would say yes.
	Free(dir string) bool
	// Hold gives the folder to the vault, if the app is not using it.
	Hold(dir string) bool
	// Release gives folders back. What was in from may have changed, moved to
	// to, or gone; either may be "", for a folder there is nothing to say of.
	Release(from, to string)
}

// ErrInUse means the app has the notebook open, or is still saving it.
var ErrInUse = errors.New("vault: the notebook is open on this device")

// take asks the app for a notebook's folder and the one it will move to. Any
// part of it taken already, by a caller, stays the caller's.
func (v *Vault) take(from, to string) (release func(), err error) {
	if v.keeper == nil {
		return func() {}, nil
	}
	var got [2]string
	release = func() {
		for _, d := range got {
			delete(v.held, d)
		}
		if got != [2]string{} {
			v.keeper.Release(got[0], got[1])
		}
	}
	for i, d := range []string{from, to} {
		if d == "" || v.held[d] {
			continue
		}
		if !v.keeper.Hold(d) {
			release()
			return nil, ErrInUse
		}
		v.held[d], got[i] = true, d
	}
	return release, nil
}

// InUse reports whether the app has the notebook's folder, so that work which
// would only be refused is not begun. It can change at any moment.
func (v *Vault) InUse(g Group) bool {
	if v.keeper == nil || g.Dir == "" {
		return false
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	return !v.keeper.Free(g.Dir)
}

// Wake makes whoever waits on Changed look again: the app let a notebook go.
func (v *Vault) Wake() {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.signal()
}

// takeFor takes the folders an interrupted commit changes.
func (v *Vault) takeFor(p pendingApply) (func(), error) {
	return v.take(p.DirFrom, p.Group.Dir)
}

// takeRestore takes the folder a trashed notebook goes back to.
func (v *Vault) takeRestore(rec trashRecord, folder string) (func(), error) {
	dir := rec.Dir
	if dir != "" && folder != "" {
		dir = path.Join(folder, path.Base(dir))
	}
	return v.take("", dir)
}

// finishRefused finishes what a crash interrupted and the app would not let
// Open finish.
func (v *Vault) finishRefused() error {
	if !v.refused {
		return nil
	}
	v.refused = false // set again by whatever is refused again
	if err := v.resumeApplies(); err != nil {
		return err
	}
	return v.openRestores()
}

// unscanned returns ErrConflict if a file in the notebook's folder is not what
// the record says: a person wrote there since the last scan.
func (v *Vault) unscanned(g Group) error {
	if g.Dir == "" {
		return nil
	}
	disk, err := v.filesOnDisk(&g)
	if err != nil {
		return err
	}
	if v.stranger(&g) {
		return ErrConflict
	}
	has := g.byName()
	for name := range disk {
		p, err := v.absOf(&g, g.Dir+"/"+name)
		if err != nil {
			return err
		}
		if h, err := v.hashes.hash(p); err != nil {
			return err
		} else if h != has[name].Version {
			return ErrConflict
		}
	}
	return nil
}
