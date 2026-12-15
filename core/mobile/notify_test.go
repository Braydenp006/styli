package mobile

import (
	"encoding/json"
	"testing"
	"time"

	"styli/core/internal/activity"
	"styli/core/internal/syncsrv"
	"styli/core/internal/vault"
)

type groupsOut struct {
	Groups []struct {
		Kind, Text string
		Count      int
	}
	Offline bool
}

func newEvents(t *testing.T, c *Core) groupsOut {
	t.Helper()
	s, err := c.NewEventsJSON()
	var out groupsOut
	if err != nil || json.Unmarshal([]byte(s), &out) != nil {
		t.Fatalf("%q %v", s, err)
	}
	return out
}

// The first look shows nothing old; later looks give what is new, one group per kind, once; an atrium that can't be
// reached gives nothing and says offline.
func TestNewEventsFromTheAtrium(t *testing.T) {
	feed := activity.Open(t.TempDir())
	atriumMore = func(d *syncsrv.Deps, _ *vault.Vault) { d.Activity = feed }
	t.Cleanup(func() { atriumMore = nil })
	a, c, _ := pairedTablet(t, nil)

	feed.Add("conflict", "old")
	if g := newEvents(t, c); len(g.Groups) != 0 || g.Offline {
		t.Fatalf("first look: %+v", g)
	}
	time.Sleep(2 * time.Millisecond)
	feed.Add("conflict", "A.md was changed on two devices")
	feed.Add("ai", "Read Maths")
	feed.Add("conflict", "B.md was changed on two devices")
	g := newEvents(t, c)
	if len(g.Groups) != 2 || g.Groups[0].Kind != "conflict" || g.Groups[0].Count != 2 || g.Groups[0].Text != "B.md was changed on two devices" || g.Groups[1].Kind != "ai" {
		t.Fatalf("groups: %+v", g)
	}
	if g := newEvents(t, c); len(g.Groups) != 0 {
		t.Fatalf("given twice: %+v", g)
	}

	a.stop()
	if g := newEvents(t, c); !g.Offline || len(g.Groups) != 0 {
		t.Fatalf("offline: %+v", g)
	}
}
