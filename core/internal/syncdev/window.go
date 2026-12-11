package syncdev

import (
	"context"
	"errors"
	"net/http"
)

// Why the atrium's window could not be locked from here.
var (
	ErrNoWindow   = errors.New("the atrium has no window to lock (it isn't run by the desktop app)")
	ErrNoPassword = errors.New("the atrium has no password, so its window can't be locked")
	ErrRemoteOff  = errors.New("locking from another device is switched off on the atrium")
)

// AtriumWindow is whether the atrium's desktop window can be locked from
// here, as JSON: {"available","remote","locked"}.
func (e *Engine) AtriumWindow(ctx context.Context) ([]byte, error) {
	return windowErr(e.askPath(ctx, http.MethodGet, "/sync/v1/window", 1<<10))
}

// LockAtriumWindow locks the atrium's desktop window, and answers as
// AtriumWindow. Only the password at the window unlocks it.
func (e *Engine) LockAtriumWindow(ctx context.Context) ([]byte, error) {
	return windowErr(e.askPath(ctx, http.MethodPost, "/sync/v1/window/lock", 1<<10))
}

func windowErr(b []byte, err error) ([]byte, error) {
	var ae *apiError
	if errors.As(err, &ae) {
		switch ae.Code {
		case "no_window":
			return nil, ErrNoWindow
		case "no_password":
			return nil, ErrNoPassword
		case "remote_off":
			return nil, ErrRemoteOff
		}
	}
	return b, err
}
