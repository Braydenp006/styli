package aiqueue

import (
	"fmt"
	"testing"
	"time"
)

func nb(i int) string { return fmt.Sprintf("Old%d.ink/page-001-aaaaaaaaaaaaaaaa.stylog", i) }

// heldAnd is three held notebooks, of two pages each, and one written in since the reader was set.
func heldAnd(t *testing.T, says ...string) (*wrig, string) {
	w := newWrig(t, says...)
	for i := range 3 {
		w.put(nb(i), pageLog(t, false, int32(i)))
		w.put(fmt.Sprintf("Old%d.ink/page-002-aaaaaaaaaaaaaaaa.stylog", i), pageLog(t, false, int32(i+50)))
	}
	w.q.Close()
	w.open()
	w.put(page, pageLog(t, false, 7))
	id := ""
	gs, _ := w.v.List()
	for _, g := range gs {
		if g.Dir == "N.ink" {
			id = g.ID
		}
	}
	if id == "" || w.count("held") != 6 || w.count("pending") != 1 {
		t.Fatal("setup", w.count("held"), w.count("pending"))
	}
	return w, id
}

func (w *wrig) all() Progress {
	w.t.Helper()
	p, err := w.q.AllProgress()
	if err != nil {
		w.t.Fatal(err)
	}
	return p
}

func TestStopAllPutsThingsBack(t *testing.T) {
	w, id := heldAnd(t, "text")
	if n, _ := w.q.ConvertAll(); n != 7 {
		t.Fatal(n)
	}
	// One page of two of a held notebook is read, then the next is being read when it is stopped.
	w.sql(`UPDATE pages SET seen_at=seen_at+1 WHERE note_id='` + id + `'`) // so the held ones come first
	w.step()
	w.during = func() {
		if err := w.q.StopAll(); err != nil {
			t.Error(err)
		}
	}
	w.step()
	if w.count("done") != 1 || w.count("running") != 0 {
		t.Fatal("done", w.count("done"), "running", w.count("running"))
	}
	if p := w.all(); p.Total != 0 || p.Converting || p.Held != 3 {
		t.Fatalf("%+v", p)
	}
	gs, _ := w.v.List()
	for _, g := range gs {
		p, _ := w.q.NoteProgress(g.ID)
		if g.ID == id && (!p.Waiting || p.Converting) || g.ID != id && (p.Total != 0 || p.Waiting || p.Converting) {
			t.Fatalf("%s: %+v", g.Dir, p)
		}
	}
	w.advance(19 * time.Minute)
	w.drain()
	if w.count("done") != 1 || w.count("held") != 5 || w.md() != "" {
		t.Fatal("it went on", w.count("done"), w.count("held"))
	}
	// What was written in is read when it is left alone, and the rest stays as it was.
	w.advance(time.Minute)
	w.drain()
	w.want(m1 + "text\n\n")
	w.advance(24 * time.Hour)
	w.drain()
	if w.count("held") != 5 || w.count("done") != 2 {
		t.Fatal("held", w.count("held"), "done", w.count("done"))
	}
	// And it can be started again, and then finishes.
	if n, _ := w.q.ConvertAll(); n != 5 {
		t.Fatal(n)
	}
	w.drain()
	if p := w.all(); p.Total != 5 || p.Done != 5 || p.Held != 0 || p.Converting {
		t.Fatalf("%+v", p)
	}
}

// A note someone asked for by itself goes on, whichever was asked for first.
func TestStopAllLeavesConvertNow(t *testing.T) {
	for _, first := range []bool{true, false} {
		w, id := heldAnd(t, "text")
		if first {
			w.q.ConvertNow(id)
		}
		w.q.ConvertAll()
		if !first {
			w.q.ConvertNow(id)
		}
		w.sql(`UPDATE pages SET seen_at=seen_at-1 WHERE note_id='` + id + `'`) // it is the one being read
		w.during = func() { w.q.StopAll() }
		w.step()
		w.drain()
		w.want(m1 + "text\n\n")
		if w.count("held") != 6 {
			t.Fatal(first, w.count("held"))
		}
	}
}

// A held notebook written in while "convert all" is on is not held again when it is stopped.
func TestStopAllKeepsWhatWasWrittenInMeanwhile(t *testing.T) {
	w, _ := heldAnd(t, "text")
	w.q.ConvertAll()
	w.put(nb(0), pageLog(t, false, 999))
	if err := w.q.StopAll(); err != nil {
		t.Fatal(err)
	}
	w.advance(20 * time.Minute)
	w.drain()
	if w.count("held") != 4 || w.count("done") != 3 { // both pages of it, and the one of N.ink
		t.Fatal("held", w.count("held"), "done", w.count("done"))
	}
}

func TestStopAllWithNothingOn(t *testing.T) {
	w, _ := heldAnd(t, "text")
	if err := w.q.StopAll(); err != nil || w.count("held") != 6 || w.count("pending") != 1 {
		t.Fatal(err, w.count("held"), w.count("pending"))
	}
}

// A note whose pages are read is not over until it is written, unless a conflict holds the writing up.
func TestProgressWaitsForTheText(t *testing.T) {
	w := newWrig(t, "one", "two")
	w.put(page, pageLog(t, false, 1))
	id := w.noteID()
	w.advance(20 * time.Minute)
	w.step()
	if p, _ := w.q.NoteProgress(id); !p.Converting || p.Done != 1 || p.Total != 1 {
		t.Fatalf("%+v", p)
	}
	w.drain()
	if p, _ := w.q.NoteProgress(id); p.Converting || p.Total != 0 {
		t.Fatalf("%+v", p)
	}
	w.v.SetConflict(id, true)
	w.round(page)
	if p, _ := w.q.NoteProgress(id); p.Converting {
		t.Fatalf("it never ends: %+v", p)
	}
}

// A reader that does not answer is told of once, and the note says so, until it answers again.
func TestReaderThatDoesNotAnswer(t *testing.T) {
	w := newWrig(t, "one")
	h := w.set.Hub()
	server := h.AI.Conversion.Server
	h.AI.Conversion.Server = "http://127.0.0.1:1/v1"
	w.set.SetHub(h)
	w.put(page, pageLog(t, false, 1))
	w.put(page2, pageLog(t, false, 2))
	id := w.noteID()
	w.q.ConvertNow(id)
	w.drain()
	if p, _ := w.q.NoteProgress(id); !p.Retrying || p.Converting || w.fed("no good answer") != 1 {
		t.Fatalf("%+v %q", p, w.feed)
	}
	w.q.ConvertAll()
	h.AI.Conversion.Server = server
	w.set.SetHub(h)
	w.advance(time.Minute)
	w.drain()
	if p, _ := w.q.NoteProgress(id); p.Retrying {
		t.Fatalf("%+v", p)
	}
	w.want(m1 + "one\n\n" + m2 + "one\n\n")
}
