//go:build !linux && !windows && !darwin

package systemlock

import (
	"context"
	"errors"
)

// Supported says this system can tell when the computer locks: not built for this system.
const Supported = false

// Watch is not built for this system yet.
func Watch(ctx context.Context, onLock func()) error {
	return errors.New("locking with the computer is not available on this system yet")
}
