package syncdev

import (
	"context"
	"strings"
	"testing"
	"time"

	"styli/core/internal/syncsrv"
)

// A device over its upload limit keeps its note, is told to try again, and
// sends it on a later pass once there is room. Nothing is lost on either side.
func TestDeviceOverUploadLimitTriesAgainLater(t *testing.T) {
	a := newAtrium(t)
	d := a.device(t)
	d.sync(t)
	old := syncsrv.DeviceStaged
	syncsrv.DeviceStaged = 10
	t.Cleanup(func() { syncsrv.DeviceStaged = old })

	body := strings.Repeat("written offline ", 10)
	g := must(d.v.CreateNote("offline.md", []byte(body)))
	if err := d.e.Sync(context.Background()); err == nil {
		t.Fatal("want the pass to stop at the limit")
	}
	if got := text(t, d.v, g.ID); got != body {
		t.Fatalf("the device's note changed: %q", got)
	}
	if gs, _ := a.v.List(); len(gs) != 0 {
		t.Fatalf("the atrium has %d notes", len(gs))
	}

	syncsrv.DeviceStaged = old
	d.sync(t)
	if got := text(t, a.v, g.ID); got != body {
		t.Fatalf("atrium has %q", got)
	}
}

// The same for a recovery copy of a note the atrium has emptied from its
// trash: past the limit the device keeps it and sends it later.
func TestRecoveryCopyOverTheLimitWaits(t *testing.T) {
	a := newAtrium(t)
	d1, d2 := a.deviceWith(t, nil), a.deviceWith(t, nil)
	g := must(d1.v.CreateNote("n.md", []byte("one")))
	d1.sync(t)
	d2.sync(t)
	// d2 goes offline and edits; d1 deletes and the atrium empties its trash.
	write(t, d2.v, g.ID, "one, edited offline")
	if err := d1.v.Trash(g.ID); err != nil {
		t.Fatal(err)
	}
	d1.sync(t)
	if _, _, err := a.v.Purge(time.Now().Add(time.Hour), false); err != nil {
		t.Fatal(err)
	}
	old := syncsrv.UnknownCandidates
	syncsrv.UnknownCandidates = 0
	t.Cleanup(func() { syncsrv.UnknownCandidates = old })
	if err := d2.e.Sync(context.Background()); err == nil {
		t.Fatal("want the pass to stop at the limit")
	}
	if got := text(t, d2.v, g.ID); got != "one, edited offline" {
		t.Fatalf("d2 lost its edit: %q", got)
	}
	syncsrv.UnknownCandidates = old
	d2.sync(t)
	cs := must(a.v.ListCandidates())
	if len(cs) != 1 || cs[0].Group.ID != g.ID {
		t.Fatalf("candidates %+v", cs)
	}
}

// An answer larger than a device takes is refused instead of read into memory.
func TestAnswersAreLimited(t *testing.T) {
	var out map[string]string
	if err := decode(strings.NewReader(`{"a":"b"}`), 64, &out); err != nil || out["a"] != "b" {
		t.Fatalf("a small answer: %v %v", err, out)
	}
	err := decode(strings.NewReader(`{"a":"`+strings.Repeat("x", 100)+`"}`), 64, &out)
	if err == nil || !strings.Contains(err.Error(), "over") {
		t.Fatalf("an answer over the limit: %v", err)
	}
	if err := decode(strings.NewReader("no"), 64, &out); err == nil || strings.Contains(err.Error(), "over") {
		t.Fatalf("an answer that isn't JSON: %v", err)
	}
}
