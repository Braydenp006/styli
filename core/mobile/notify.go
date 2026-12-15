package mobile

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"styli/core/internal/activity"
	"styli/core/internal/atomicfile"
	"styli/core/internal/devicekey"
	"styli/core/internal/settings"
	"styli/core/internal/syncdev"
	"styli/core/internal/syncsrv"
)

// Notifications on this device (docs/NOTIFICATIONS.md, local mode): the app calls NewEventsJSON when it syncs or on its
// background check, and shows a notification for each group it gives whose kind the person left switched on.

// notifySeenFile, in the config folder, holds the time of the newest event this device has been given.
const notifySeenFile = "notify-seen"

// NewEventsJSON gives what happened on the atrium since the last look, as NewEvents does, for the app while it runs.
func (c *Core) NewEventsJSON() (string, error) { return NewEvents(c.v.Root(), c.configDir) }

// NewEvents gives what happened on the atrium since the last look, one group per kind, oldest kind first:
// {"groups":[{"kind","count","text","time"}],"offline"}, text and time being the newest event's of that kind. It needs
// only this device's settings folder and its key, not the vault, so the background check runs it with the app closed.
// The first look on a device gives nothing and only notes where the feed stands, so old events never pop up. When the
// atrium can't be reached it gives no groups and "offline":true, not an error; an unpaired device gets no groups. It
// must not be called on the UI thread.
func NewEvents(vaultDir, configDir string) (string, error) {
	set, err := settings.Open(vaultDir, configDir)
	if err != nil {
		return "", err
	}
	link := set.Device().Atrium
	if link == nil {
		return `{"groups":[],"offline":false}`, nil
	}
	key, err := devicekey.Load(configDir)
	if err != nil {
		return "", err
	}
	seenPath := filepath.Join(configDir, notifySeenFile)
	seen := ""
	if b, err := os.ReadFile(seenPath); err == nil {
		seen = strings.TrimSpace(string(b))
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	b, err := syncdev.AtriumActivity(ctx, syncsrv.ClientTLS(key, link.ID), append([]string{link.Addr}, link.Addrs...), seen)
	if errors.Is(err, syncdev.ErrUnreachable) {
		return `{"groups":[],"offline":true}`, nil
	}
	if err != nil {
		return "", err
	}
	var got struct{ Events []activity.Event }
	if err := json.Unmarshal(b, &got); err != nil {
		return "", err
	}
	groups := groupEvents(got.Events)
	if seen == "" {
		groups = []eventGroup{}
	}
	mark := time.Now().UTC().Format(time.RFC3339Nano) // the first look, with nothing in the feed yet
	if len(got.Events) > 0 {
		mark = got.Events[0].Time.UTC().Format(time.RFC3339Nano)
	}
	if len(got.Events) > 0 || seen == "" { // advanced before the app shows them: a crash can lose one notification, never repeat it
		if _, err := atomicfile.Write(seenPath, strings.NewReader(mark), true); err != nil {
			return "", err
		}
	}
	out, err := json.Marshal(map[string]any{"groups": groups, "offline": false})
	return string(out), err
}

// RegisterPush registers (or clears, when token is empty) this device's push token with the paired atrium for opt-in
// cloud notifications (docs/NOTIFICATIONS.md). Returns JSON {"ok":bool,"relay":bool,"offline":bool}.
func RegisterPush(vaultDir, configDir, platform, token string) (string, error) {
	set, err := settings.Open(vaultDir, configDir)
	if err != nil {
		return "", err
	}
	link := set.Device().Atrium
	if link == nil {
		return `{"ok":false,"relay":false,"offline":false}`, nil
	}
	key, err := devicekey.Load(configDir)
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	b, err := syncdev.RegisterPush(ctx, syncsrv.ClientTLS(key, link.ID), append([]string{link.Addr}, link.Addrs...), platform, token)
	if errors.Is(err, syncdev.ErrUnreachable) {
		return `{"ok":false,"relay":false,"offline":true}`, nil
	}
	if err != nil {
		return "", err
	}
	var got struct {
		OK    bool `json:"ok"`
		Relay bool `json:"relay"`
	}
	_ = json.Unmarshal(b, &got)
	out, err := json.Marshal(map[string]any{"ok": got.OK, "relay": got.Relay, "offline": false})
	return string(out), err
}

// PushStatus asks the paired atrium whether cloud push is available and whether this device is registered.
// Returns JSON {"relay":bool,"registered":bool,"offline":bool}.
func PushStatus(vaultDir, configDir string) (string, error) {
	set, err := settings.Open(vaultDir, configDir)
	if err != nil {
		return "", err
	}
	link := set.Device().Atrium
	if link == nil {
		return `{"relay":false,"registered":false,"offline":false}`, nil
	}
	key, err := devicekey.Load(configDir)
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	b, err := syncdev.PushStatus(ctx, syncsrv.ClientTLS(key, link.ID), append([]string{link.Addr}, link.Addrs...))
	if errors.Is(err, syncdev.ErrUnreachable) {
		return `{"relay":false,"registered":false,"offline":true}`, nil
	}
	if err != nil {
		return "", err
	}
	var got struct {
		Relay      bool `json:"relay"`
		Registered bool `json:"registered"`
	}
	_ = json.Unmarshal(b, &got)
	out, err := json.Marshal(map[string]any{"relay": got.Relay, "registered": got.Registered, "offline": false})
	return string(out), err
}

type eventGroup struct {
	Kind  string    `json:"kind"`
	Count int       `json:"count"`
	Text  string    `json:"text"`
	Time  time.Time `json:"time"`
}

// groupEvents turns a newest-first feed into one group per kind, ordered by each kind's oldest event.
func groupEvents(events []activity.Event) []eventGroup {
	out := []eventGroup{}
	at := map[string]int{}
	for i := len(events) - 1; i >= 0; i-- { // oldest first
		ev := events[i]
		j, ok := at[ev.Kind]
		if !ok {
			at[ev.Kind], j = len(out), len(out)
			out = append(out, eventGroup{Kind: ev.Kind})
		}
		out[j].Count++
		out[j].Text, out[j].Time = ev.Text, ev.Time // the newest so far
	}
	return out
}
