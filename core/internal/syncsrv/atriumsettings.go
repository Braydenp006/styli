package syncsrv

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"styli/core/internal/activity"
	"styli/core/internal/browsers"
	"styli/core/internal/settings"
)

// The atrium's settings from a paired device (DESIGN.md, "Atrium settings from any device"): a device reads them and
// changes them as the atrium's web page does, so a change made on the phone is the atrium's own. A device can change
// what the web page's Atrium sections hold, except what decides who reaches the atrium: sign-in attempts and the switch
// below are the web page's alone (the password, browsers, devices and pairing are not settings here at all).
//
// With DevicesNeedPassword on (and a password set), a change needs the atrium's password first: the device sends it to
// .../confirm, and is then trusted for ConfirmFor, as a browser is. Wrong tries count towards the same lock-out as the
// web page's sign-in, kept per device.
//
//	GET  /sync/v1/settings             {"hub","reader_keys","ask_password","confirmed"}
//	PUT  /sync/v1/settings             a part of the hub's JSON: only the fields sent change; answers as GET
//	PUT  /sync/v1/settings/reader-key  {"task","key"}: sets or (with "") forgets a reader's API key; answers as GET
//	POST /sync/v1/settings/confirm     {"password"}: answers as GET

// ConfirmFor is how long a device stays trusted to change settings after giving the password.
const ConfirmFor = 10 * time.Minute

// Password is the atrium's password, as far as devices go (browsers.List).
type Password interface {
	HasPassword() bool
	CheckPassword(id, password string) error
}

// confirms remembers when each device last gave the password.
type confirms struct {
	mu sync.Mutex
	at map[string]time.Time
}

func (c *confirms) ok(id string, now time.Time) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	t, has := c.at[id]
	return has && now.Sub(t) < ConfirmFor && !now.Before(t)
}

func (c *confirms) set(id string, now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.at == nil {
		c.at = map[string]time.Time{}
	}
	c.at[id] = now
}

// settingsNow is the clock for confirmations; tests move it.
var settingsNow = time.Now

// webOnly are the hub's JSON fields a device may never change.
var webOnly = []string{"signin_per_address", "devices_need_password"}

func (s *server) settingsRoutes(mux *http.ServeMux) {
	ready := func(w http.ResponseWriter) bool {
		if s.Settings == nil {
			fail(w, http.StatusConflict, "no_settings", "this atrium's settings can't be changed from a device")
			return false
		}
		return true
	}
	mux.HandleFunc("GET /sync/v1/settings", func(w http.ResponseWriter, r *http.Request) {
		if ready(w) {
			s.settingsAnswer(w, DeviceID(r.Context()))
		}
	})
	mux.HandleFunc("PUT /sync/v1/settings", func(w http.ResponseWriter, r *http.Request) {
		id := DeviceID(r.Context())
		if !ready(w) || !s.settingsAllowed(w, id) {
			return
		}
		var patch map[string]json.RawMessage
		raw, err := readBody(w, r, 64<<10)
		if err == nil {
			err = json.Unmarshal(raw, &patch)
		}
		if err != nil || patch == nil {
			fail(w, http.StatusBadRequest, "bad_request", "send the settings to change as a JSON object")
			return
		}
		for _, k := range webOnly {
			if _, has := patch[k]; has {
				fail(w, http.StatusForbidden, "web_only", "this setting can only be changed on the atrium's web page")
				return
			}
		}
		cur := s.Settings.Hub()
		next := cur
		// Decoded over the current settings, so only the fields sent change; a field the atrium doesn't know is refused.
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&next); err != nil {
			fail(w, http.StatusBadRequest, "bad_request", "unknown or malformed setting")
			return
		}
		next.SignInPerAddress, next.DevicesNeedPassword = cur.SignInPerAddress, cur.DevicesNeedPassword // belt and braces
		moved, err := s.Settings.SetHubBy(next, id)
		if err != nil {
			s.settingsErr(w, err)
			return
		}
		for _, c := range moved { // said on every screen: new notes go to that address from now on
			if c.To.Server != "" && s.Observe != nil {
				s.Observe(activity.AIAddress, c.Text(s.deviceName(id))+" If that wasn't you, revoke that device under Settings, Devices.")
			}
		}
		if err := s.Settings.ApplyTo(s.Vault); err != nil {
			s.failErr(w, err)
			return
		}
		keys := make([]string, 0, len(patch))
		for k := range patch {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		s.Logf("sync: device %s changed the atrium's settings: %s", id, strings.Join(keys, ", "))
		s.settingsAnswer(w, id)
	})
	mux.HandleFunc("PUT /sync/v1/settings/reader-key", func(w http.ResponseWriter, r *http.Request) {
		id := DeviceID(r.Context())
		if !ready(w) || !s.settingsAllowed(w, id) {
			return
		}
		var req struct {
			Task string `json:"task"`
			Key  string `json:"key"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&req); err != nil {
			fail(w, http.StatusBadRequest, "bad_request", "send {\"task\",\"key\"}")
			return
		}
		if err := s.Settings.SetReaderKey(req.Task, req.Key); err != nil {
			s.settingsErr(w, err)
			return
		}
		s.Logf("sync: device %s changed the API key of the %s reader", id, req.Task) // never the key itself
		s.settingsAnswer(w, id)
	})
	mux.HandleFunc("POST /sync/v1/settings/confirm", func(w http.ResponseWriter, r *http.Request) {
		id := DeviceID(r.Context())
		if !ready(w) {
			return
		}
		var req struct {
			Password string `json:"password"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&req); err != nil {
			fail(w, http.StatusBadRequest, "bad_request", "send {\"password\"}")
			return
		}
		if s.askPassword() {
			switch err := s.Password.CheckPassword("device:"+id, req.Password); {
			case errors.Is(err, browsers.ErrLocked):
				s.Logf("sync: device %s is locked out of the atrium's password for a while", id)
				fail(w, http.StatusTooManyRequests, "locked", "too many wrong passwords from this device; wait, then try again")
				return
			case err != nil:
				s.Logf("sync: device %s gave a wrong atrium password", id)
				fail(w, http.StatusForbidden, "bad_password", "that password isn't right")
				return
			}
			s.confirmed.set(id, settingsNow())
		}
		s.settingsAnswer(w, id)
	})
}

// askPassword says whether a device must give the atrium's password before changing settings.
func (s *server) askPassword() bool {
	return s.Settings.Hub().DevicesNeedPassword && s.Password != nil && s.Password.HasPassword()
}

// settingsAllowed refuses a change from a device that still has to give the password.
func (s *server) settingsAllowed(w http.ResponseWriter, id string) bool {
	if s.askPassword() && !s.confirmed.ok(id, settingsNow()) {
		fail(w, http.StatusForbidden, "confirm_password", "enter the atrium's password to change its settings")
		return false
	}
	return true
}

func (s *server) settingsAnswer(w http.ResponseWriter, id string) {
	h := s.Settings.Hub()
	h.AI.Conversion.APIKey, h.AI.Filing.APIKey, h.AI.Linking.APIKey = "", "", "" // never sent (they are json:"-" too)
	ask := s.askPassword()
	writeJSON(w, http.StatusOK, map[string]any{
		"hub":          h,
		"reader_keys":  s.Settings.ReaderKeysSet(),
		"ask_password": ask,
		"confirmed":    !ask || s.confirmed.ok(id, settingsNow()),
	})
}

func (s *server) settingsErr(w http.ResponseWriter, err error) {
	if errors.Is(err, settings.ErrInvalid) {
		fail(w, http.StatusBadRequest, "invalid", strings.TrimPrefix(err.Error(), settings.ErrInvalid.Error()+": "))
		return
	}
	s.failErr(w, err)
}

// readBody reads a request's body, at most limit bytes.
func readBody(w http.ResponseWriter, r *http.Request, limit int64) ([]byte, error) {
	var b bytes.Buffer
	_, err := b.ReadFrom(http.MaxBytesReader(w, r.Body, limit))
	return b.Bytes(), err
}
