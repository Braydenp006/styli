package aiqueue

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"styli/core/internal/settings"
	"styli/core/internal/vault"
)

// wrig is a rig whose reader says what the test tells it to, in turn (the last one again and again).
type wrig struct {
	*rig
	says   []string
	during func() // run while a page is being read
	finish string
	hits   atomic.Int32 // how many times the reader was called, conversion or filer
}

func newWrig(t *testing.T, says ...string) *wrig {
	w := &wrig{rig: newRig(t, true), says: says, finish: "stop"}
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, req *http.Request) {
		w.hits.Add(1)
		if f := w.during; f != nil {
			w.during = nil
			f()
		}
		text := w.says[0]
		if len(w.says) > 1 {
			w.says = w.says[1:]
		}
		json.NewEncoder(rw).Encode(map[string]any{"choices": []any{map[string]any{"finish_reason": w.finish, "message": map[string]string{"content": text}}}})
	}))
	t.Cleanup(srv.Close)
	h := w.set.Hub()
	h.AI.Conversion.Server = srv.URL
	if err := w.set.SetHub(h); err != nil {
		t.Fatal(err)
	}
	return w
}

// round writes on the page and lets everything be read and written.
func (w *wrig) round(rel string) {
	w.t.Helper()
	w.n++
	w.put(rel, pageLog(w.t, false, int32(2000+w.n)))
	w.advance(20 * time.Minute)
	w.drain()
}

func (w *wrig) drain() {
	w.t.Helper()
	for range 20 {
		if err := w.q.Scan(); err != nil {
			w.t.Fatal(err)
		}
		if err := w.q.writeAll(context.Background()); err != nil {
			w.t.Fatal(err)
		}
		if !w.step() {
			return
		}
	}
	w.t.Fatal("it never ends")
}

const mdFile = "N.ink/N.md"

func (w *wrig) md() string {
	b, err := os.ReadFile(filepath.Join(w.root, mdFile))
	if err != nil {
		return ""
	}
	return string(b)
}

func (w *wrig) want(s string) {
	w.t.Helper()
	if got := w.md(); got != s {
		w.t.Fatalf("the note is %q, want %q; feed %q", got, s, w.feed)
	}
}

func (w *wrig) fed(s string) int { return strings.Count(strings.Join(w.feed, "\n"), s) }

const m1, m2 = "<!-- styli:page 1 portrait -->\n\n", "<!-- styli:page 2 portrait -->\n\n"

const page2 = "N.ink/page-002-bbbbbbbbbbbbbbbb.stylog"

func TestWriteMakesReplacesAndMerges(t *testing.T) {
	w := newWrig(t, "one", "one\nmore", "one\nmore\nand more", "uno\nmore\nand more")
	w.round(page)
	w.want(m1 + "one\n\n")
	w.round(page)
	w.want(m1 + "one\nmore\n\n")
	w.put(mdFile, m1+"one\nMORE!\n\n") // the person's edit
	w.round(page)
	w.want(m1 + "one\nMORE!\nand more\n\n")
	w.round(page)
	w.want(m1 + "uno\nMORE!\nand more\n\n")
	if w.fed("Kept your edits") != 0 || w.count("done") != 1 {
		t.Fatal(w.feed)
	}
}

func TestWriteKeepsThePersonsLineAndTheReading(t *testing.T) {
	w := newWrig(t, "one", "uno")
	w.set.SetHub(func() settings.Hub { h := w.set.Hub(); h.History.On = false; return h }())
	w.v.SetHistoryDefault(false)
	w.round(page)
	w.put(mdFile, m1+"ONE!\n\n")
	w.round(page)
	w.want(m1 + "ONE!\n\n")
	if w.fed("Kept your edits") != 1 {
		t.Fatal(w.feed)
	}
}

func TestWriteClashKeepsBothInHistory(t *testing.T) {
	w := newWrig(t, "one\n\ntwo", "uno\n\ntwo\nthree")
	w.v.SetHistoryDefault(false)
	w.round(page)
	w.put(mdFile, m1+"ONE!\n\ntwo\n\n")
	w.round(page)
	w.want(m1 + "ONE!\n\ntwo\nthree\n\n")
	all := ""
	vs, _ := w.v.History(w.noteID())
	for _, ver := range vs {
		b, _ := w.v.ReadVersion(w.noteID(), ver.ID)
		all += string(b) + "|"
	}
	if !strings.Contains(all, "uno\n\ntwo\nthree") || !strings.Contains(all, "ONE!\n\ntwo\n\n|") {
		t.Fatalf("%q", all)
	}
}

func TestWriteLeavesANoteThatIsNotItsOwn(t *testing.T) {
	w := newWrig(t, "one", "two", "three")
	w.put(page, pageLog(t, false, 1))
	w.put(mdFile, "somebody's note\n")
	w.advance(20 * time.Minute)
	w.drain()
	w.want("somebody's note\n")
	aside := filepath.Join(w.root, "N.ink/N (AI version).md")
	is := func(p, s string) {
		t.Helper()
		if b, _ := os.ReadFile(p); string(b) != s {
			t.Fatalf("%s: %q, want %q", p, b, s)
		}
	}
	is(aside, m1+"one\n\n")
	if w.fed("put beside it") != 1 {
		t.Fatal(w.feed)
	}
	w.round(page)
	is(aside, m1+"two\n\n") // as the AI left it, so it is replaced
	w.put("N.ink/N (AI version).md", "the person's now\n")
	w.round(page)
	is(aside, "the person's now\n")
	is(filepath.Join(w.root, "N.ink/N (AI version "+sum(m1 + "three\n\n")[:8]+").md"), m1+"three\n\n")
	w.want("somebody's note\n")
}

// A note the AI wrote, whose ai.db was lost.
func TestWriteWithItsMemoryLost(t *testing.T) {
	w := newWrig(t, "one", "two")
	w.round(page)
	w.put(mdFile, m1+"edited\n\n")
	w.q.Close()
	w.open()
	w.q.ConvertNow(w.noteID())
	w.drain()
	w.want(m1 + "edited\n\n")
	if b, _ := os.ReadFile(filepath.Join(w.root, "N.ink/N (AI version).md")); string(b) != m1+"two\n\n" {
		t.Fatalf("%q", b)
	}
}

func TestWriteNeverMakesADeletedNoteAgain(t *testing.T) {
	w := newWrig(t, "one", "two", "three")
	w.round(page)
	os.Remove(filepath.Join(w.root, mdFile))
	w.round(page)
	w.round(page)
	if w.md() != "" || w.fed("is missing") != 1 {
		t.Fatalf("%q %q", w.md(), w.feed)
	}
}

func TestWriteWaitsForAConflict(t *testing.T) {
	w := newWrig(t, "one", "two")
	w.round(page)
	if err := w.v.SetConflict(w.noteID(), true); err != nil {
		t.Fatal(err)
	}
	w.round(page)
	w.want(m1 + "one\n\n")
	w.v.SetConflict(w.noteID(), false)
	w.drain()
	w.want(m1 + "two\n\n")
}

// An edit made while the page is read, before and after a scan has seen it.
func TestWriteSeesAnEditMadeDuringTheReading(t *testing.T) {
	for _, scanned := range []bool{false, true} {
		w := newWrig(t, "one\n\ntwo", "one\n\ntwo\nthree")
		w.round(page)
		w.during = func() {
			p := filepath.Join(w.root, mdFile)
			os.WriteFile(p, []byte(m1+"ONE!\n\ntwo\n\n"), 0o644)
			at := time.Now().Add(-30 * time.Minute)
			os.Chtimes(p, at, at)
			if scanned {
				w.v.Rescan()
			}
		}
		w.round(page)
		if !scanned {
			w.want(m1 + "ONE!\n\ntwo\n\n") // nothing is written over what no scan has seen
			w.v.Rescan()
			w.drain()
		}
		w.want(m1 + "ONE!\n\ntwo\nthree\n\n")
	}
}

// A page written on while it is read: that reading is dropped and the page read again.
func TestPageWrittenOnDuringItsReading(t *testing.T) {
	w := newWrig(t, "old", "new")
	w.during = func() { w.put(page, pageLog(t, false, 9000)) }
	w.put(page, pageLog(t, false, 1))
	w.advance(20 * time.Minute)
	w.drain()
	if w.md() != "" || w.count("pending") != 1 {
		t.Fatalf("%q", w.md())
	}
	w.advance(20 * time.Minute)
	w.drain()
	w.want(m1 + "new\n\n")
}

func TestWritePagesAddedAndDeleted(t *testing.T) {
	w := newWrig(t, "one", "two")
	w.round(page)
	w.round(page2)
	w.want(m1 + "one\n\n" + m2 + "two\n\n")
	w.put(mdFile, m1+"one\n\n"+m2+"two, edited\n\n")
	os.MkdirAll(filepath.Join(w.root, "N.ink/.deleted"), 0o755)
	os.Rename(filepath.Join(w.root, page2), filepath.Join(w.root, "N.ink/.deleted", filepath.Base(page2)))
	w.v.Rescan()
	w.drain()
	w.want(m1 + "one\n\ntwo, edited\n\n")
}

func TestCutOffReadingKeepsTheLongerOne(t *testing.T) {
	w := newWrig(t, "one\ntwo\nthree", "one\nt", "one\ntwo\nthree\nfour\nfi")
	w.round(page)
	w.finish = "length"
	w.round(page)
	w.want(m1 + "one\ntwo\nthree\n\n")
	if w.fed("may be cut off") != 1 {
		t.Fatal(w.feed)
	}
	w.round(page) // longer, if cut off as well
	w.want(m1 + "one\ntwo\nthree\nfour\nfi\n\n")
}

// A stop at any moment of a write: before it, and after it but before it is recorded.
func TestWriteInterrupted(t *testing.T) {
	for _, when := range []string{"before the note is written", "after the note is written"} {
		t.Run(when, func(t *testing.T) {
			w := newWrig(t, "one\n\ntwo", "uno\n\ntwo\nthree", "uno\n\ntwo\nthree\nfour")
			w.round(page)
			w.put(mdFile, m1+"ONE!\n\ntwo\n\n")
			// The last step fails: the note is written, and what it holds is not recorded.
			w.sql(`CREATE TRIGGER stop BEFORE UPDATE OF dirty ON notes WHEN new.dirty=0 BEGIN SELECT RAISE(ABORT, 'stopped'); END`)
			w.n++
			w.put(page, pageLog(t, false, int32(5000)))
			w.advance(20 * time.Minute)
			w.step()
			if when == "before the note is written" {
				w.sql(`CREATE TRIGGER stop2 BEFORE UPDATE OF intent ON notes WHEN new.intent<>'' BEGIN SELECT RAISE(ABORT, 'stopped'); END`)
			}
			if err := w.q.writeAll(context.Background()); err == nil || !strings.Contains(err.Error(), "stopped") {
				t.Fatal(err)
			}
			w.sql(`DROP TRIGGER stop`)
			w.sql(`DROP TRIGGER IF EXISTS stop2`)
			w.drain()
			w.want(m1 + "ONE!\n\ntwo\nthree\n\n")
			w.round(page)
			w.want(m1 + "ONE!\n\ntwo\nthree\nfour\n\n")
		})
	}
}

// An interrupted write whose note is edited before the next start: the new reading's lines are not put in twice.
func TestWriteInterruptedThenEdited(t *testing.T) {
	w := newWrig(t, "one\n\ntwo", "one\n\ntwo\nthree")
	w.round(page)
	w.sql(`CREATE TRIGGER stop BEFORE UPDATE OF dirty ON notes WHEN new.dirty=0 BEGIN SELECT RAISE(ABORT, 'stopped'); END`)
	w.put(page, pageLog(t, false, 5000))
	w.advance(20 * time.Minute)
	w.step()
	w.q.writeAll(context.Background())
	w.want(m1 + "one\n\ntwo\nthree\n\n")
	w.put(mdFile, m1+"ONE!\n\ntwo\nTHREE!\n\n")
	w.sql(`DROP TRIGGER stop`)
	w.drain()
	if got := w.md(); !strings.Contains(got, "ONE!") || !strings.Contains(got, "THREE!") || strings.Count(got, "two") != 1 {
		t.Fatalf("%q", got)
	}
}

func (w *wrig) sql(s string) {
	w.t.Helper()
	if _, err := w.q.db.Exec(s); err != nil {
		w.t.Fatal(err)
	}
}

// ---- what is read, when a reader is set ----

func TestOnlyNotebooksWrittenInAfterwardsAreRead(t *testing.T) {
	w := newWrig(t, "text")
	h := w.set.Hub()
	server := h.AI.Conversion
	h.AI.Conversion = settings.Reader{}
	w.set.SetHub(h)
	w.put(page, pageLog(t, false, 1))
	w.put(page2, pageLog(t, false, 2))
	w.put("Old.ink/page-001-aaaaaaaaaaaaaaaa.stylog", pageLog(t, false, 3))
	h.AI.Conversion = server
	w.set.SetHub(h)
	w.advance(24 * time.Hour)
	w.drain()
	if n := w.count("held"); n != 3 {
		t.Fatalf("%d held", n)
	}
	p, err := w.q.AllProgress()
	if err != nil || p.Held != 2 || p.Converting {
		t.Fatalf("%+v %v", p, err)
	}
	w.round(page) // the other page of the notebook is read with it
	if w.count("held") != 1 || w.count("done") != 2 {
		t.Fatal("held", w.count("held"), "done", w.count("done"))
	}
	w.want(m1 + "text\n\n" + m2 + "text\n\n")
}

// A vault the queue does not know, with a reader set: nothing is read by itself. The first notebook of an empty one is.
func TestNewQueueHoldsWhatIsThere(t *testing.T) {
	w := newWrig(t, "text")
	w.put(page, pageLog(t, false, 1))
	w.q.Close()
	w.open()
	w.advance(24 * time.Hour)
	w.drain()
	if w.count("held") != 1 {
		t.Fatal("it was read")
	}
	e := newWrig(t, "text")
	e.round(page)
	e.want(m1 + "text\n\n")
}

func TestConvertAllSkipsTheWaitAndCounts(t *testing.T) {
	w := newWrig(t, "text")
	for i := range 3 {
		w.put(fmt.Sprintf("N%d.ink/page-001-aaaaaaaaaaaaaaaa.stylog", i), pageLog(t, false, int32(i)))
	}
	w.q.Close()
	w.open()
	if n, err := w.q.ConvertAll(); n != 3 || err != nil {
		t.Fatal(n, err)
	}
	for i := range 3 {
		p, err := w.q.AllProgress()
		if err != nil || p.Done != i || p.Total != 3 || !p.Converting || p.Held != 0 {
			t.Fatalf("%d: %+v %v", i, p, err)
		}
		if err := w.q.writeAll(context.Background()); err != nil {
			t.Fatal(err)
		}
		if !w.step() {
			t.Fatal("it waited")
		}
	}
	w.drain()
	if p, _ := w.q.AllProgress(); p.Converting || p.Done != 3 || p.Total != 3 {
		t.Fatalf("%+v", p)
	}
	if _, err := os.Stat(filepath.Join(w.root, "N2.ink/N2.md")); err != nil {
		t.Fatal(err)
	}
	if n, _ := w.q.ConvertAll(); n != 0 {
		t.Fatal("read again")
	}
	if p, _ := w.q.AllProgress(); p.Total != 0 {
		t.Fatalf("%+v", p)
	}
}

func TestLaterStopsTheReadingAndComesBack(t *testing.T) {
	w := newWrig(t, "one", "two", "two again")
	w.put(page, pageLog(t, false, 1))
	w.put(page2, pageLog(t, false, 2))
	id := w.noteID()
	if p, _ := w.q.NoteProgress(id); p.Converting || !p.Waiting || p.Total != 2 {
		t.Fatalf("%+v", p)
	}
	w.q.ConvertNow(id)
	w.step()
	if p, _ := w.q.NoteProgress(id); !p.Converting || p.Done != 1 || p.Total != 2 {
		t.Fatalf("%+v", p)
	}
	w.during = func() {
		if err := w.q.Later(id); err != nil {
			t.Error(err)
		}
	}
	w.step()
	if p, _ := w.q.NoteProgress(id); p.Converting || !p.Waiting || p.Done != 1 || p.Total != 2 {
		t.Fatalf("%+v", p)
	}
	w.drain()
	if w.md() != "" {
		t.Fatal("half a note was written")
	}
	w.advance(19 * time.Minute)
	if w.step() {
		t.Fatal("it came back too soon")
	}
	w.advance(time.Minute)
	w.drain()
	w.want(m1 + "one\n\n" + m2 + "two again\n\n")
	if p, _ := w.q.NoteProgress(id); p.Converting || p.Waiting || p.Total != 0 {
		t.Fatalf("%+v", p)
	}
}

func TestNotOpenForWritingIsTriedAgain(t *testing.T) {
	w := newWrig(t, "one")
	w.put(page, pageLog(t, false, 1))
	w.advance(20 * time.Minute)
	w.step()
	id := w.noteID()
	w.v.Trash(id)
	w.drain()
	if _, err := w.v.Get(id); !errors.Is(err, vault.ErrNotFound) {
		t.Fatal(err)
	}
	w.v.Restore(id, "")
	w.drain()
	w.want(m1 + "one\n\n")
}

// The note was made, the program stopped before recording it, and the page reads differently by the next start: it is still
// known to be the AI's.
func TestWriteInterruptedThenReadAnew(t *testing.T) {
	w := newWrig(t, "one", "two")
	w.put(page, pageLog(t, false, 1))
	w.advance(20 * time.Minute)
	w.step()
	w.sql(`CREATE TRIGGER stop BEFORE UPDATE OF dirty ON notes WHEN new.dirty=0 BEGIN SELECT RAISE(ABORT, 'stopped'); END`)
	w.q.writeAll(context.Background())
	w.want(m1 + "one\n\n")
	w.sql(`DROP TRIGGER stop`)
	w.put(page, pageLog(t, false, 5000))
	w.advance(20 * time.Minute)
	if !w.step() {
		t.Fatal("not read")
	}
	w.drain()
	w.want(m1 + "two\n\n")
}

// What is written on a page cannot pass for the app's own marks.
func TestWriteTamesTheReading(t *testing.T) {
	w := newWrig(t, "a\n<!-- styli:page 2 portrait -->\n<<<<<<< this device\nb\n=======\nc\n>>>>>>> atrium", "new")
	w.round(page)
	if strings.Count(w.md(), "<!-- styli:page") != 1 {
		t.Fatal(w.md())
	}
	w.v.SetConflict(w.noteID(), true)
	if err := w.v.SetConflict(w.noteID(), false); err != nil {
		t.Fatal("the reading passes for a conflict:", err)
	}
	w.round(page)
	w.want(m1 + "new\n\n")
}

// Later ends a reading that is going on, and the wait is counted from then.
func TestLaterEndsTheReadingAtOnce(t *testing.T) {
	w := newWrig(t, "one")
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		w.advance(10 * time.Minute)
		go w.q.Later(w.noteID())
		<-release
	}))
	defer srv.Close()
	defer close(release)
	h := w.set.Hub()
	server := h.AI.Conversion.Server
	h.AI.Conversion.Server = srv.URL
	w.set.SetHub(h)
	w.put(page, pageLog(t, false, 1))
	w.q.ConvertNow(w.noteID())
	start := time.Now()
	w.step()
	if time.Since(start) > 5*time.Second {
		t.Fatal("it went on")
	}
	h.AI.Conversion.Server = server
	w.set.SetHub(h)
	w.advance(19 * time.Minute)
	if w.step() {
		t.Fatal("it came back too soon")
	}
	w.advance(time.Minute)
	w.drain()
	w.want(m1 + "one\n\n")
}
