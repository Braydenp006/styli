package web

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"sync"
	"time"

	"styli/core/internal/settings"
	"styli/core/internal/syncdev"
)

// The Atrium sections of a device's settings page (the desktop app) read and change the atrium's own settings over sync
// (syncsrv, atriumsettings.go), not this device's copy. The page sends the whole form, so only the fields the person
// changed since the page last read them are sent on: a setting another device changed meanwhile is left as it is.
// When the atrium can't be reached, the page shows the copy kept here and saves nothing.

// seenHub is the atrium's settings as this device's page last read them.
type seenHub struct {
	mu  sync.Mutex
	hub *settings.Hub
}

func (s *seenHub) get() *settings.Hub { s.mu.Lock(); defer s.mu.Unlock(); return s.hub }
func (s *seenHub) set(h settings.Hub) { s.mu.Lock(); defer s.mu.Unlock(); s.hub = &h }

// atriumCall runs one settings call to the atrium. It keeps the answer's settings here as the copy and as what the page
// saw, and gives them with whether the atrium asks for its password and whether this device has given it.
func (s *server) atriumCall(do func(ctx context.Context) ([]byte, error)) (map[string]any, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	b, err := do(ctx)
	if err != nil {
		return nil, err
	}
	var out struct {
		Hub         settings.Hub    `json:"hub"`
		ReaderKeys  map[string]bool `json:"reader_keys"`
		AskPassword bool            `json:"ask_password"`
	}
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, err
	}
	s.seen.set(out.Hub)
	if err := s.Settings.SetHub(out.Hub); err != nil {
		s.Logf("web: keeping a copy of the atrium's settings: %v", err) // only a copy; the atrium has them
	}
	return map[string]any{"hub": out.Hub, "reader_keys": out.ReaderKeys, "atrium_asks_password": out.AskPassword}, nil
}

// atriumErr answers for a settings call the atrium did not take.
func (s *server) atriumErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, syncdev.ErrConfirmPassword):
		fail(w, http.StatusForbidden, "confirm_password", "Enter the atrium's password to change its settings.")
	case errors.Is(err, syncdev.ErrBadPassword):
		fail(w, http.StatusForbidden, "bad_password", "That password isn't right.")
	case errors.Is(err, syncdev.ErrPasswordLocked):
		fail(w, http.StatusTooManyRequests, "locked", "Too many wrong passwords from this device. Wait a minute, then try again.")
	case errors.Is(err, syncdev.ErrWebOnly):
		fail(w, http.StatusForbidden, "web_only", "That setting can only be changed on the atrium's own web page.")
	case errors.Is(err, syncdev.ErrUnreachable):
		fail(w, http.StatusServiceUnavailable, "atrium_offline", "Can't reach your atrium, so its settings didn't change. Try again once it's connected.")
	case errors.Is(err, syncdev.ErrOldAtrium):
		fail(w, http.StatusConflict, "old_atrium", "Your atrium needs updating before its settings can be changed from here.")
	default:
		fail(w, http.StatusBadRequest, "invalid", err.Error())
	}
}

// deviceSettingsJSON is settingsJSON on a device: the atrium's settings, or this device's copy with "atrium_offline".
func (s *server) deviceSettingsJSON() map[string]any {
	out := s.settingsJSON()
	got, err := s.atriumCall(func(ctx context.Context) ([]byte, error) {
		ctx, cancel := context.WithTimeout(ctx, 5*time.Second) // the page waits for this
		defer cancel()
		return s.Sync.AtriumSettings(ctx)
	})
	if err != nil {
		out["atrium_offline"] = true
		if !errors.Is(err, syncdev.ErrUnreachable) {
			s.Logf("web: reading the atrium's settings: %v", err)
		}
		return out
	}
	for k, v := range got {
		out[k] = v
	}
	out["hub"] = s.Settings.Hub() // the copy just kept, as settingsJSON gives it
	return out
}

// putAtriumHub is putHub on a device.
func (s *server) putAtriumHub(w http.ResponseWriter, r *http.Request) {
	base := s.seen.get()
	if base == nil { // the page never read the atrium's settings: they are what it changed
		if _, err := s.atriumCall(s.Sync.AtriumSettings); err != nil {
			s.atriumErr(w, err)
			return
		}
		base = s.seen.get()
	}
	next := *base
	if err := readJSON(w, r, &next); err != nil {
		s.failErr(w, err)
		return
	}
	patch, err := hubPatch(*base, next)
	if err != nil {
		s.failErr(w, err)
		return
	}
	if len(patch) > 0 {
		b, _ := json.Marshal(patch)
		if _, err := s.atriumCall(func(ctx context.Context) ([]byte, error) { return s.Sync.SetAtriumSettings(ctx, b) }); err != nil {
			s.atriumErr(w, err)
			return
		}
		if err := s.Settings.ApplyTo(s.Vault); err != nil {
			s.failErr(w, err)
			return
		}
	}
	writeJSON(w, http.StatusOK, s.deviceSettingsJSON())
}

// putAtriumReaderKey is putReaderKey on a device.
func (s *server) putAtriumReaderKey(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Task string `json:"task"`
		Key  string `json:"key"`
	}
	if err := readJSON(w, r, &req); err != nil {
		s.failErr(w, err)
		return
	}
	if _, err := s.atriumCall(func(ctx context.Context) ([]byte, error) { return s.Sync.SetAtriumReaderKey(ctx, req.Task, req.Key) }); err != nil {
		s.atriumErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, s.deviceSettingsJSON())
}

// confirmAtrium is /api/confirm on a device: the password goes to the atrium, which trusts this device for a while.
func (s *server) confirmAtrium(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Password string `json:"password"`
	}
	if err := readJSON(w, r, &req); err != nil {
		s.failErr(w, err)
		return
	}
	if _, err := s.atriumCall(func(ctx context.Context) ([]byte, error) { return s.Sync.ConfirmAtriumPassword(ctx, req.Password) }); err != nil {
		s.atriumErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"confirmed": true, "for_minutes": 10})
}

// hubPatch is the JSON fields of next that differ from base, nested as in the hub, so {"ai":{"filer_on":true}}.
func hubPatch(base, next settings.Hub) (map[string]any, error) {
	var a, b map[string]any
	for _, x := range []struct {
		h  settings.Hub
		to *map[string]any
	}{{base, &a}, {next, &b}} {
		raw, err := json.Marshal(x.h)
		if err != nil {
			return nil, err
		}
		if err := json.Unmarshal(raw, x.to); err != nil {
			return nil, err
		}
	}
	return diff(a, b), nil
}

func diff(a, b map[string]any) map[string]any {
	out := map[string]any{}
	for k, nv := range b {
		ov, had := a[k]
		om, oIsMap := ov.(map[string]any)
		nm, nIsMap := nv.(map[string]any)
		switch {
		case had && oIsMap && nIsMap:
			if d := diff(om, nm); len(d) > 0 {
				out[k] = d
			}
		case !had || !reflect.DeepEqual(ov, nv):
			out[k] = nv
		}
	}
	// A field left out of next (omitempty) went back to its zero value.
	for k, ov := range a {
		if _, has := b[k]; !has {
			out[k] = reflect.Zero(reflect.TypeOf(ov)).Interface()
		}
	}
	return out
}
