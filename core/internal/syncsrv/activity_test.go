package syncsrv

import (
	"testing"
	"time"

	"styli/core/internal/activity"
)

func TestDevicesReadTheActivityFeedSinceATime(t *testing.T) {
	feed := activity.Open(t.TempDir())
	e := tlsSetupWith(t, func(d *Deps) { d.Activity = feed })
	feed.Add("conflict", "Plan.md was changed on two devices")
	time.Sleep(2 * time.Millisecond)
	mid := time.Now().UTC().Format(time.RFC3339Nano)
	time.Sleep(2 * time.Millisecond)
	feed.Add("ai", "Read 2 pages of Maths")

	_, c := e.device(t, true)
	s, _, out := send(t, c, "GET", e.url+"/sync/v1/activity", "")
	if evs, _ := out["events"].([]any); s != 200 || len(evs) != 2 || evs[0].(map[string]any)["kind"] != "ai" {
		t.Fatalf("%d %v", s, out) // newest first
	}
	s, _, out = send(t, c, "GET", e.url+"/sync/v1/activity?since="+mid, "")
	if evs, _ := out["events"].([]any); s != 200 || len(evs) != 1 || evs[0].(map[string]any)["text"] != "Read 2 pages of Maths" {
		t.Fatalf("since: %d %v", s, out)
	}

	_, stranger := e.device(t, false)
	if s, _, _ := send(t, stranger, "GET", e.url+"/sync/v1/activity", ""); s != 0 {
		t.Fatalf("a stranger was answered: %d", s)
	}
}

func TestNoFeedGivesNoEvents(t *testing.T) {
	e := tlsSetupWith(t, func(*Deps) {})
	_, c := e.device(t, true)
	if s, _, out := send(t, c, "GET", e.url+"/sync/v1/activity", ""); s != 200 || len(out["events"].([]any)) != 0 {
		t.Fatalf("%d %v", s, out)
	}
}
