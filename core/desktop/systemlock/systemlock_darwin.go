package systemlock

/*
#cgo LDFLAGS: -framework CoreGraphics -framework CoreFoundation
#include <CoreGraphics/CoreGraphics.h>

// screenLocked: 1 locked, 0 not, -1 no session to ask. The key is there only
// while the screen is locked.
static int screenLocked(void) {
	CFDictionaryRef d = CGSessionCopyCurrentDictionary();
	if (d == NULL) return -1;
	CFBooleanRef v = (CFBooleanRef)CFDictionaryGetValue(d, CFSTR("CGSSessionScreenIsLocked"));
	int locked = v != NULL && CFBooleanGetValue(v);
	CFRelease(d);
	return locked;
}
*/
import "C"

import (
	"context"
	"errors"
)

// Supported says this system can tell when the computer locks.
const Supported = true

// Watch calls onLock each time the screen locks, until ctx ends.
func Watch(ctx context.Context, onLock func()) error {
	return watchPolled(ctx, pollEvery, func() (bool, error) {
		switch C.screenLocked() {
		case 1:
			return true, nil
		case 0:
			return false, nil
		}
		return false, errors.New("systemlock: no window server session to ask")
	}, onLock)
}
