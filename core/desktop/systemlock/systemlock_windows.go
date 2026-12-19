package systemlock

import (
	"context"
	"errors"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Supported says this system can tell when the computer locks.
const Supported = true

var (
	wtsapi32                = windows.NewLazySystemDLL("wtsapi32.dll")
	procWTSQuerySessionInfo = wtsapi32.NewProc("WTSQuerySessionInformationW")
	procWTSFreeMemory       = wtsapi32.NewProc("WTSFreeMemory")
)

const (
	wtsCurrentSession = 0xFFFFFFFF
	wtsSessionInfoEx  = 25 // WTS_INFO_CLASS
	wtsSessionLock    = 0  // WTSINFOEX_LEVEL1.SessionFlags
	wtsSessionUnlock  = 1
)

// Watch calls onLock each time this session locks, until ctx ends.
func Watch(ctx context.Context, onLock func()) error {
	return watchPolled(ctx, pollEvery, sessionLocked, onLock)
}

// sessionLocked asks Windows whether this session is locked. Unlike the input
// desktop, it is not fooled by a UAC prompt. WTSINFOEXW is a DWORD Level, then
// the WTSINFOEX_LEVEL_W union, which holds 64-bit counters and so starts at
// byte 8: SessionId at 8, SessionState at 12, then SessionFlags at byte 16.
func sessionLocked() (bool, error) {
	var buf *byte
	var n uint32
	r, _, err := procWTSQuerySessionInfo.Call(0, wtsCurrentSession, wtsSessionInfoEx, uintptr(unsafe.Pointer(&buf)), uintptr(unsafe.Pointer(&n)))
	if r == 0 {
		return false, err
	}
	defer procWTSFreeMemory.Call(uintptr(unsafe.Pointer(buf)))
	if n < 20 {
		return false, errors.New("systemlock: short session information")
	}
	switch flags := *(*int32)(unsafe.Add(unsafe.Pointer(buf), 16)); flags {
	case wtsSessionLock:
		return true, nil
	case wtsSessionUnlock:
		return false, nil
	default:
		return false, errors.New("systemlock: session lock state unknown")
	}
}
