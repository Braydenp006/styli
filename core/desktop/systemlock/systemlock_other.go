//go:build !linux

package systemlock

import (
	"context"
	"errors"
)

// Supported says this system can tell when the computer locks: not yet (phase 7).
const Supported = false

// Watch is not built for this system yet.
func Watch(ctx context.Context, onLock func()) error {
	return errors.New("locking with the computer is not available on this system yet")
}
