//go:build windows

package vaultlock

import (
	"errors"
	"os"
	"syscall"
)

var errNoLocks = errors.New("file locks not supported")

const errSharingViolation syscall.Errno = 32 // ERROR_SHARING_VIOLATION

// lockFile opens path with no sharing at all: while it is open, no other open
// of it succeeds, in this process or another. Windows closes it when the
// process dies.
func lockFile(path string) (*os.File, error) {
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	h, err := syscall.CreateFile(p, syscall.GENERIC_READ|syscall.GENERIC_WRITE, 0, nil, syscall.OPEN_ALWAYS, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	if errors.Is(err, errSharingViolation) {
		return nil, ErrHeld
	}
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(h), path), nil
}
