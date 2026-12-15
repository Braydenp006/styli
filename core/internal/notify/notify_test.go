package notify

import (
	"testing"
	"time"

	"styli/core/internal/activity"
)

func TestGroupEventsAndFormat(t *testing.T) {
	t1 := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	t2 := t1.Add(time.Minute)
	t3 := t1.Add(2 * time.Minute)
	// Newest-first feed, as returned by /sync/v1/activity.
	feed := []activity.Event{
		{Kind: "conflict", Text: "Second conflict", Time: t3},
		{Kind: "ai", Text: "Read page 1", Time: t2},
		{Kind: "conflict", Text: "First conflict", Time: t1},
	}
	groups := GroupEvents(feed)
	if len(groups) != 2 {
		t.Fatalf("got %d groups, want 2: %+v", len(groups), groups)
	}
	if groups[0].Kind != "conflict" || groups[0].Count != 2 || groups[0].Text != "Second conflict" {
		t.Fatalf("group 0: %+v", groups[0])
	}
	if groups[1].Kind != "ai" || groups[1].Count != 1 || groups[1].Text != "Read page 1" {
		t.Fatalf("group 1: %+v", groups[1])
	}

	title, body, ok := Format(groups[0])
	if !ok || title != "Conflict" || body != "2 notes need settling. The newest: Second conflict" {
		t.Fatalf("format conflict: ok=%v title=%q body=%q", ok, title, body)
	}
	title, body, ok = Format(groups[1])
	if !ok || title != "AI reading" || body != "Read page 1" {
		t.Fatalf("format ai: ok=%v title=%q body=%q", ok, title, body)
	}
}

func TestKindDefaults(t *testing.T) {
	wantOn := map[string]bool{"conflict": true, "failed": true, "rollback": true}
	for _, k := range Kinds {
		if k.On != wantOn[k.ID] {
			t.Errorf("kind %s: On=%v, want %v", k.ID, k.On, wantOn[k.ID])
		}
	}
}
