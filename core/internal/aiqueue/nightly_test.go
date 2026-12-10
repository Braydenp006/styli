package aiqueue

import (
	"testing"
	"time"

	"styli/core/internal/settings"
)

// TestNightlyLinkingStartsOnceADayAtItsHour: the nightly pass fires in the hour the settings name, once a day, and not
// at all while it is off. The rig's clock starts 2026-12-01 09:00 UTC.
func TestNightlyLinkingStartsOnceADayAtItsHour(t *testing.T) {
	r := newRig(t, true)
	h := r.set.Hub()
	h.AI.LinkerOn = true
	h.AI.Linking = settings.Reader{Server: "http://127.0.0.1:9/v1", Model: "e"}
	h.AI.LinkNightly = true
	h.AI.LinkHour = 3
	if err := r.set.SetHub(h); err != nil {
		t.Fatal(err)
	}

	r.advance(17*time.Hour + 30*time.Minute) // 02:30, an hour before
	r.q.nightly()
	if r.q.Forced() {
		t.Fatal("the nightly pass started before its hour")
	}

	r.advance(40 * time.Minute) // 03:10, inside its hour
	r.q.nightly()
	if !r.q.Forced() {
		t.Fatal("the nightly pass did not start in its hour")
	}

	r.q.forceUntil.Store(0)
	r.advance(20 * time.Minute) // 03:30, the same night
	r.q.nightly()
	if r.q.Forced() {
		t.Fatal("the nightly pass started twice in a night")
	}

	r.advance(24 * time.Hour) // 03:30 the next night
	r.q.nightly()
	if !r.q.Forced() {
		t.Fatal("the nightly pass did not start on the next night")
	}

	r.q.forceUntil.Store(0)
	h.AI.LinkNightly = false
	if err := r.set.SetHub(h); err != nil {
		t.Fatal(err)
	}
	r.advance(24 * time.Hour)
	r.q.nightly()
	if r.q.Forced() {
		t.Fatal("the nightly pass started while it was off")
	}
}
