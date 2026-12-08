package syncdev

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

type historyJSON struct {
	Versions []struct{ ID string } `json:"versions"`
	Enabled  bool                  `json:"enabled"`
}

func historyOf(t *testing.T, e *Engine, id string) historyJSON {
	t.Helper()
	var h historyJSON
	must(0, json.Unmarshal(must(e.History(context.Background(), id)), &h))
	return h
}

// A device lists a notebook's versions on the atrium, reads one and restores it while it holds an edit it has not
// synced: the edit survives the next sync, the text the restore replaced stays in the history, and a restore over a
// text the atrium changed meanwhile changes nothing. It also turns "keep older versions" off and back, and that syncs.
func TestHistoryFromADevice(t *testing.T) {
	withNotebooks(t)
	w := newWorld(t)
	w.a.v.SetHistoryDefault(true)
	w.a.v.SetHistoryWindow(0) // every change its own version
	noted(w)                  // md: one..five
	settle(t, w.a, w.devices()...)
	a := w.on(w.d1.v)
	a.put(md, "ONE\ntwo\nthree\nfour\nfive\n")
	settle(t, w.a, w.devices()...)
	id := a.group("Maths/N.ink").ID
	ctx := context.Background()
	e := serveFlags(t, w.d1, nil) // the history calls need no AI

	h := historyOf(t, e, id)
	if !h.Enabled || len(h.Versions) < 2 {
		t.Fatalf("history: %+v", h)
	}
	oldest := h.Versions[len(h.Versions)-1].ID
	var v struct{ Text string }
	must(0, json.Unmarshal(must(e.Version(ctx, id, oldest)), &v))
	if v.Text != "one\ntwo\nthree\nfour\nfive\n" {
		t.Fatalf("oldest version: %q", v.Text)
	}
	if _, err := e.Version(ctx, id, "0000000000001"); !errors.Is(err, ErrNotThere) {
		t.Fatal("an unknown version:", err)
	}
	if _, err := e.Version(ctx, id, "../../x"); err == nil {
		t.Fatal("a bad version id was sent")
	}

	// Offline, the device adds a line; meanwhile it restores the oldest version on the atrium.
	a.put(md, "ONE\ntwo\nthree\nfour\nfive\nsix\n")
	if _, err := e.Restore(ctx, id, oldest); err != nil {
		t.Fatal("restore:", err)
	}
	settle(t, w.a, w.devices()...)
	got := a.read(md)
	if got != "one\ntwo\nthree\nfour\nfive\nsix\n" { // the restored line and the unsynced one, merged
		t.Fatalf("after the restore and a sync the device has %q", got)
	}
	if other := w.on(w.d2.v).read(md); other != got {
		t.Fatalf("the other device has %q, this one %q", other, got)
	}
	kept := false
	for _, ver := range historyOf(t, e, id).Versions {
		var x struct{ Text string }
		must(0, json.Unmarshal(must(e.Version(ctx, id, ver.ID)), &x))
		kept = kept || x.Text == "ONE\ntwo\nthree\nfour\nfive\n"
	}
	if !kept {
		t.Fatal("the text the restore replaced is not in the history")
	}

	// The other device changes the text; this one has not synced it, so its restore is refused and changes nothing.
	b := w.on(w.d2.v)
	b.put(md, got+"seven\n")
	w.d2.sync(t)
	before := everything(t, w.a.v)
	if _, err := e.Restore(ctx, id, oldest); !errors.Is(err, ErrChanged) {
		t.Fatal("a restore over a text changed meanwhile:", err)
	}
	if everything(t, w.a.v) != before {
		t.Fatal("a refused restore changed the atrium")
	}

	// Keep older versions: off, which syncs to the devices, then back to the atrium's default.
	if h := must(e.SetHistory(ctx, id, "off")); !strings.Contains(string(h), `"enabled":false`) {
		t.Fatal(string(h))
	}
	settle(t, w.a, w.devices()...)
	if g := a.group("Maths/N.ink"); g.History == nil || *g.History {
		t.Fatal("history off did not reach the device")
	}
	if h := must(e.SetHistory(ctx, id, "default")); !strings.Contains(string(h), `"enabled":true`) {
		t.Fatal(string(h))
	}
	if _, err := e.SetHistory(ctx, id, "maybe"); err == nil {
		t.Fatal("an unknown setting was sent")
	}

	if _, err := e.History(ctx, "aaaaaaaaaaaaaaaaaaaaaaaaaa"); !errors.Is(err, ErrNotThere) {
		t.Fatal(err)
	}
	must(0, w.a.devs.Revoke(w.d1.k.ID))
	before = everything(t, w.a.v)
	if _, err := e.Restore(ctx, id, oldest); err == nil || everything(t, w.a.v) != before {
		t.Fatal("a revoked device restored a version")
	}
}
