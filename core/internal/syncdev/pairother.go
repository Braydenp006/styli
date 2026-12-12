package syncdev

import (
	"context"
	"errors"
	"net/http"
)

// ErrNotAdmin is the atrium's answer to a device without "Can pair new devices".
var ErrNotAdmin = errors.New("this device can't pair new devices: turn on Can pair new devices for it in the atrium's device list")

// PairOther runs the atrium's side of pairing a new device from this one, if it has "Can pair new devices" (see
// syncsrv/adminpair.go): what is "" for how the pairing stands, or "open", "approve" or "cancel". It answers the
// atrium's pairing status as JSON, words and emoji included, as the atrium's Devices card shows it.
func (e *Engine) PairOther(ctx context.Context, what string) ([]byte, error) {
	method, p := http.MethodPost, "/sync/v1/pairing/"+what
	switch what {
	case "":
		method, p = http.MethodGet, "/sync/v1/pairing"
	case "open", "approve", "cancel":
	default:
		return nil, errors.New("syncdev: unknown pairing step " + what)
	}
	b, err := e.askPath(ctx, method, p, 1<<14)
	var ae *apiError
	if errors.As(err, &ae) && ae.Code == "not_admin" {
		return nil, ErrNotAdmin
	}
	return b, err
}
