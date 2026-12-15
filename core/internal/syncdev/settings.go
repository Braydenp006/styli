package syncdev

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
)

// The atrium's settings, read and changed from this device (syncsrv, atriumsettings.go). Nothing is kept here or queued:
// when the atrium can't be reached the change is not made, so an old change never lands over a newer one later.

// Why the atrium did not take a change of its settings.
var (
	// ErrConfirmPassword: the atrium asks for its password first (ConfirmAtriumPassword), then the change can be sent again.
	ErrConfirmPassword = errors.New("enter the atrium's password to change its settings")
	ErrBadPassword     = errors.New("that password isn't right")
	ErrPasswordLocked  = errors.New("too many wrong passwords from this device; wait a minute, then try again")
	ErrWebOnly         = errors.New("this setting can only be changed on the atrium's web page")
)

// AtriumSettings is the atrium's settings as JSON: {"hub","reader_keys","ask_password","confirmed"}. The readers' API
// keys are never in it, only whether each is set.
func (e *Engine) AtriumSettings(ctx context.Context) ([]byte, error) {
	return e.settingsCall(ctx, http.MethodGet, "/sync/v1/settings", nil)
}

// SetAtriumSettings changes the fields in patch (a part of the hub's JSON, such as {"ai":{"filer_on":true}}) and answers
// as AtriumSettings.
func (e *Engine) SetAtriumSettings(ctx context.Context, patch []byte) ([]byte, error) {
	return e.settingsCall(ctx, http.MethodPut, "/sync/v1/settings", patch)
}

// SetAtriumReaderKey sets (or, with "", forgets) the API key of one task's reader ("conversion", "filing" or "linking").
func (e *Engine) SetAtriumReaderKey(ctx context.Context, task, key string) ([]byte, error) {
	b, _ := json.Marshal(map[string]string{"task": task, "key": key})
	return e.settingsCall(ctx, http.MethodPut, "/sync/v1/settings/reader-key", b)
}

// ConfirmAtriumPassword gives the atrium its password, so this device may change settings for a while (syncsrv.ConfirmFor).
func (e *Engine) ConfirmAtriumPassword(ctx context.Context, password string) ([]byte, error) {
	b, _ := json.Marshal(map[string]string{"password": password})
	return e.settingsCall(ctx, http.MethodPost, "/sync/v1/settings/confirm", b)
}

func (e *Engine) settingsCall(ctx context.Context, method, path string, body []byte) ([]byte, error) {
	var r io.Reader
	if body != nil {
		r = bytes.NewReader(body)
	}
	res, err := e.client().do(ctx, method, path, r, int64(len(body)))
	var ae *apiError
	switch {
	case errors.As(err, &ae) && ae.Code == "confirm_password":
		return nil, ErrConfirmPassword
	case errors.As(err, &ae) && ae.Code == "bad_password":
		return nil, ErrBadPassword
	case errors.As(err, &ae) && ae.Code == "locked":
		return nil, ErrPasswordLocked
	case errors.As(err, &ae) && ae.Code == "web_only":
		return nil, ErrWebOnly
	case errors.As(err, &ae) && ae.Code == "invalid":
		return nil, errors.New(ae.Msg) // the atrium's own words for what was wrong
	case errors.As(err, &ae) && (ae.Status == http.StatusNotFound || ae.Status == http.StatusMethodNotAllowed):
		return nil, ErrOldAtrium
	case errors.As(err, &ae):
		return nil, err
	case err != nil:
		return nil, errors.Join(ErrUnreachable, err)
	}
	defer res.Body.Close()
	return io.ReadAll(io.LimitReader(res.Body, 256<<10))
}

// AtriumCall makes one settings-style call to the atrium at addrs in turn with tc, with no vault or engine, so a
// device's background check can run it with the app closed. body nil sends none.
func AtriumCall(ctx context.Context, tc *tls.Config, addrs []string, method, path string, body []byte) ([]byte, error) {
	if len(addrs) == 0 {
		return nil, ErrUnreachable
	}
	c := newClient(tc, addrs[0])
	c.given = addrs
	return (&Engine{c: c}).settingsCall(ctx, method, path, body)
}

// AtriumActivity is the atrium's activity feed after since ("" for the newest events), newest first:
// {"events":[{"time","kind","text"}]} (docs/NOTIFICATIONS.md).
func AtriumActivity(ctx context.Context, tc *tls.Config, addrs []string, since string) ([]byte, error) {
	return AtriumCall(ctx, tc, addrs, http.MethodGet, "/sync/v1/activity?since="+url.QueryEscape(since), nil)
}
