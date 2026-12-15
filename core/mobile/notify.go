package mobile

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"styli/core/internal/devicekey"
	"styli/core/internal/notify"
	"styli/core/internal/settings"
	"styli/core/internal/syncdev"
	"styli/core/internal/syncsrv"
)

// Notifications on this device (docs/NOTIFICATIONS.md, local mode): the app calls NewEventsJSON when it syncs or on its
// background check, and shows a notification for each group it gives whose kind the person left switched on.

// NewEventsJSON gives what happened on the atrium since the last look, as NewEvents does, for the app while it runs.
func (c *Core) NewEventsJSON() (string, error) { return NewEvents(c.v.Root(), c.configDir) }

// NewEvents gives what happened on the atrium since the last look, one group per kind, oldest kind first:
// {"groups":[{"kind","count","text","time"}],"offline"}, text and time being the newest event's of that kind. It needs
// only this device's settings folder and its key, not the vault, so the background check runs it with the app closed.
// The first look on a device gives nothing and only notes where the feed stands, so old events never pop up. When the
// atrium can't be reached it gives no groups and "offline":true, not an error; an unpaired device gets no groups. It
// must not be called on the UI thread.
func NewEvents(vaultDir, configDir string) (string, error) {
	groups, offline, err := notify.Check(context.Background(), vaultDir, configDir)
	if err != nil {
		return "", err
	}
	if groups == nil {
		groups = []notify.Group{}
	}
	out, err := json.Marshal(map[string]any{"groups": groups, "offline": offline})
	return string(out), err
}

// atriumCall makes one call to this device's atrium with its key, needing no vault. linked is false on an unpaired
// device; an atrium that can't be reached gives offline, not an error.
func atriumCall(vaultDir, configDir, method, path string, body []byte) (b []byte, linked, offline bool, err error) {
	set, err := settings.Open(vaultDir, configDir)
	if err != nil {
		return nil, false, false, err
	}
	link := set.Device().Atrium
	if link == nil {
		return nil, false, false, nil
	}
	key, err := devicekey.Load(configDir)
	if err != nil {
		return nil, true, false, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	b, err = syncdev.AtriumCall(ctx, syncsrv.ClientTLS(key, link.ID), append([]string{link.Addr}, link.Addrs...), method, path, body)
	if errors.Is(err, syncdev.ErrUnreachable) {
		return nil, true, true, nil
	}
	return b, true, false, err
}

// RegisterPush registers (or clears, when token is empty) this device's push token with the paired atrium for opt-in
// cloud notifications (docs/NOTIFICATIONS.md). Returns JSON {"ok":bool,"relay":bool,"offline":bool}.
func RegisterPush(vaultDir, configDir, platform, token string) (string, error) {
	body, _ := json.Marshal(map[string]string{"platform": platform, "token": token})
	b, _, offline, err := atriumCall(vaultDir, configDir, http.MethodPost, "/sync/v1/push", body)
	if err != nil {
		return "", err
	}
	var got struct {
		OK    bool `json:"ok"`
		Relay bool `json:"relay"`
	}
	_ = json.Unmarshal(b, &got) // nil b (unpaired, offline) leaves both false
	out, err := json.Marshal(map[string]any{"ok": got.OK, "relay": got.Relay, "offline": offline})
	return string(out), err
}

// PushStatus asks the paired atrium whether cloud push is available and whether this device is registered.
// Returns JSON {"relay":bool,"registered":bool,"offline":bool}.
func PushStatus(vaultDir, configDir string) (string, error) {
	b, _, offline, err := atriumCall(vaultDir, configDir, http.MethodGet, "/sync/v1/push", nil)
	if err != nil {
		return "", err
	}
	var got struct {
		Relay      bool `json:"relay"`
		Registered bool `json:"registered"`
	}
	_ = json.Unmarshal(b, &got)
	out, err := json.Marshal(map[string]any{"relay": got.Relay, "registered": got.Registered, "offline": offline})
	return string(out), err
}
