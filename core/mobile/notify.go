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
