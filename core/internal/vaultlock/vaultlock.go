// Package vaultlock keeps two copies of Styli from opening one vault at once
// (the desktop app and styli serve, say), which would mean two writers. It
// holds an operating-system lock on .ids/lock: the system drops it when the
// process ends, however it ends, so a crash never leaves the vault locked.
//
// The lock covers one machine only: a vault on a network share can still be
// opened from two machines, which setup warns against.
package vaultlock

import (
	"errors"
	"os"
	"path/filepath"
)

// ErrHeld means another copy of Styli has the vault open.
var ErrHeld = errors.New("another copy of Styli has this vault open (the desktop app or styli serve); close it first")

// Lock is a held lock. Release it when the vault is closed.
type Lock struct{ f *os.File }

// Acquire locks the vault at root, or returns ErrHeld at once if it is
// already locked. A disk that cannot lock files at all is not an error:
// warn (if not nil) is told, and an empty Lock is returned.
func Acquire(root string, warn func(string, ...any)) (*Lock, error) {
	dir := filepath.Join(root, ".ids")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	f, err := lockFile(filepath.Join(dir, "lock"))
	if errors.Is(err, errNoLocks) {
		if warn != nil {
			warn("this disk cannot lock files, so nothing stops a second copy of Styli opening %s: run only one", root)
		}
		return &Lock{}, nil
	}
	if err != nil {
		return nil, err
	}
	return &Lock{f: f}, nil
}

// Release drops the lock. The file stays; it holds nothing.
func (l *Lock) Release() error {
	if l == nil || l.f == nil {
		return nil
	}
	err := l.f.Close() // closing the file drops its lock
	l.f = nil
	return err
}
