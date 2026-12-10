//go:build unix

package vaultlock

import (
	"errors"
	"os"
	"syscall"
)

var errNoLocks = errors.New("file locks not supported")

// lockFile opens path and takes flock's exclusive lock without waiting. flock
// belongs to the open file, so a second open in this same process conflicts
// too, and the lock goes when the file is closed or the process dies.
func lockFile(path string) (*os.File, error) {
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, err
	}
	for {
		err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if !errors.Is(err, syscall.EINTR) {
			break
		}
	}
	switch {
	case err == nil:
		return f, nil
	case errors.Is(err, syscall.EWOULDBLOCK):
		err = ErrHeld
	case errors.Is(err, syscall.ENOSYS), errors.Is(err, syscall.EOPNOTSUPP), errors.Is(err, syscall.ENOLCK):
		err = errNoLocks
	}
	f.Close()
	return nil, err
}
