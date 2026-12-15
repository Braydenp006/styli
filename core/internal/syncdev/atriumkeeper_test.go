package syncdev

import (
	"strings"
	"testing"
)

// atriumApp stands in for the app on a tablet that is the atrium: it has some notebooks open.
type atriumApp struct{ open map[string]bool }

func (a *atriumApp) Free(dir string) bool   { return !a.open[dir] }
func (a *atriumApp) Hold(dir string) bool   { return !a.open[dir] }
func (a *atriumApp) Release(string, string) {}

// A device writes in a notebook that is open on the atrium (docs/ANDROID-ATRIUM.md): the atrium refuses that one
// notebook with in_use, the device keeps its strokes and syncs everything else in the same pass, and the strokes go up
// once the notebook is closed, even across a restart of the device in between.
func TestPushIntoNotebookOpenOnTheAtrium(t *testing.T) {
	withNotebooks(t)
	ap := &atriumApp{open: map[string]bool{}}
	w := &world{t: t, a: newAtriumWith(t, 0, ap)}
	w.d1 = w.a.deviceWith(t, nil)
	w.d2 = w.a.deviceWith(t, nil)
	realNotebook(w)
	plan(w)
	w.syncAll()
	w.syncAll()

	ap.open[inDir] = true
	stroke := strokeAt("device", 4000)
	w.on(w.d1.v).add(page1, stroke)
	appendTo(t, w.d1.v, w.id, "line two\n")
	before := w.on(w.a.v).read(page1)

	s := w.d1.sync(t) // must not end the pass with an error
	if len(s.Waiting) != 1 || !strings.Contains(s.Waiting[0].Reason, "in_use") {
		t.Fatalf("waiting: %+v", s.Waiting)
	}
	if got := w.on(w.a.v).read(page1); got != before {
		t.Fatal("the notebook open on the atrium was changed")
	}
	if got := text(t, w.a.v, w.id); got != "line one\nline two\n" {
		t.Fatalf("the rest of the pass did not sync: %q", got)
	}

	w.d1.build() // the device restarts while it waits; its strokes stay
	ap.open = map[string]bool{}
	if s := w.d1.sync(t); len(s.Waiting) != 0 {
		t.Fatalf("still waiting: %+v", s.Waiting)
	}
	if !strings.Contains(w.on(w.a.v).read(page1), stroke) {
		t.Fatal("the strokes did not reach the atrium once the notebook closed")
	}
}
