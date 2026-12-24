package aiqueue

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"styli/core/internal/settings"
)

// ---- the rig, for the linker ----

// marked is the embedding of a note whose text carries mark: the embeddings server can tell the notes apart.
type marked struct {
	mark string
	vec  []float32
}

// emb is a fake linking reader: an embeddings endpoint that answers vec, or the marked vector of the note whose text
// carries the mark, and a chat endpoint that answers says in turn (the last again and again), or fails while down is
// set. hits counts embeddings, asks chats.
type emb struct {
	*httptest.Server
	vec    []float32
	vecs   []marked
	says   []string
	down   atomic.Bool
	hits   atomic.Int32
	asks   atomic.Int32
	prompt atomic.Value // the last chat's prompt, as a string
	text   atomic.Value // and the text it was asked about
}

func newEmb(t *testing.T, vec []float32) *emb {
	e := &emb{vec: vec, says: []string{"NO"}}
	e.Server = httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, req *http.Request) {
		switch req.URL.Path {
		case "/embeddings":
			e.hits.Add(1)
			vec := e.vec
			var body struct{ Input string }
			if err := json.NewDecoder(req.Body).Decode(&body); err == nil {
				for _, m := range e.vecs {
					if strings.Contains(body.Input, m.mark) {
						vec = m.vec
						break
					}
				}
			}
			json.NewEncoder(rw).Encode(map[string]any{"data": []any{map[string]any{"embedding": vec}}})
		case "/chat/completions":
			e.asks.Add(1)
			var body struct {
				Messages []struct {
					Content []struct {
						Text string `json:"text"`
					} `json:"content"`
				} `json:"messages"`
			}
			json.NewDecoder(req.Body).Decode(&body)
			if len(body.Messages) > 0 && len(body.Messages[0].Content) >= 2 { // one message: the prompt and the text
				e.prompt.Store(body.Messages[0].Content[0].Text)
				e.text.Store(body.Messages[0].Content[1].Text)
			}
			if e.down.Load() {
				http.Error(rw, "down", http.StatusInternalServerError)
				return
			}
			says := e.says[0]
			if len(e.says) > 1 {
				e.says = e.says[1:]
			}
			json.NewEncoder(rw).Encode(map[string]any{"choices": []any{map[string]any{"finish_reason": "stop", "message": map[string]string{"content": says}}}})
		default:
			http.NotFound(rw, req)
		}
	}))
	t.Cleanup(e.Close)
	return e
}

// linker turns the linker on, with e as its linking reader and as the filing reader that checks the pairs.
func (w *wrig) linker(e *emb) {
	w.t.Helper()
	h := w.set.Hub()
	h.AI.LinkerOn = true
	h.AI.Linking = settings.Reader{Server: e.URL, Model: "embed"}
	h.AI.Filing = settings.Reader{Server: e.URL, Model: "chat"}
	if err := w.set.SetHub(h); err != nil {
		w.t.Fatal(err)
	}
}

// link is one pass of the linker.
func (w *wrig) link() {
	w.t.Helper()
	if err := w.q.link(context.Background()); err != nil {
		w.t.Fatal(err)
	}
}

// vec is the note's stored vector, or the test ends.
func (w *wrig) vec(id string) []float32 {
	w.t.Helper()
	v, ok, err := w.q.loadVector(id)
	if err != nil || !ok {
		w.t.Fatalf("no vector for %s: %v %v", id, ok, err)
	}
	return v
}

// asked is what the linking reader was last asked about, or "".
func (e *emb) asked() (prompt, text string) {
	if s, ok := e.prompt.Load().(string); ok {
		prompt = s
	}
	if s, ok := e.text.Load().(string); ok {
		text = s
	}
	return
}

// waiting is how many pairs are left to be asked about, or the test ends.
func (w *wrig) waiting() int {
	w.t.Helper()
	n, err := w.q.LinkProgress()
	if err != nil {
		w.t.Fatal(err)
	}
	return n
}

// ---- the linker ----

func TestLinkerOffByDefault(t *testing.T) {
	w := newWrig(t, "text")
	e := newEmb(t, []float32{1, 2})
	h := w.set.Hub() // a linking reader, but the linker left off
	h.AI.Linking = settings.Reader{Server: e.URL, Model: "embed"}
	if err := w.set.SetHub(h); err != nil {
		t.Fatal(err)
	}
	w.put("Inbox/Note.md", "how to make bread\n")
	w.advance(24 * time.Hour)
	w.link()
	if e.hits.Load() != 0 {
		t.Fatal("the linker ran while off")
	}
	if v, ok, _ := w.q.loadVector(w.groupID("Inbox/Note.md")); ok || v != nil {
		t.Fatal("a vector was kept while the linker was off")
	}
}

func TestLinkerEmbedsAfterTheIdleTimeAndNotAgain(t *testing.T) {
	w := newWrig(t, "text")
	e := newEmb(t, []float32{3, 4})
	w.linker(e)
	w.put("Inbox/Note.md", "how to make bread\n")
	id := w.groupID("Inbox/Note.md")
	w.link() // the first look starts the clock
	if e.hits.Load() != 0 {
		t.Fatal("embedded before the idle time")
	}
	w.advance(21 * time.Minute)
	w.link()
	if e.hits.Load() != 1 {
		t.Fatalf("embedded %d times", e.hits.Load())
	}
	v := w.vec(id)
	if v[0] < 0.59 || v[0] > 0.61 || v[1] < 0.79 || v[1] > 0.81 {
		t.Fatalf("the vector is not normalised: %v", v)
	}
	if d := dot(v, v); math.Abs(float64(d)-1) > 1e-5 {
		t.Fatalf("dot of a unit vector with itself is %v", d)
	}
	w.link()
	w.advance(time.Hour)
	w.link()
	if e.hits.Load() != 1 {
		t.Fatalf("embedded %d times for one text", e.hits.Load())
	}
}

func TestLinkerEmbedsAgainWhenTheNoteChanged(t *testing.T) {
	w := newWrig(t, "text")
	e := newEmb(t, []float32{1})
	w.linker(e)
	w.put("Inbox/Note.md", "first\n")
	w.link()
	w.advance(21 * time.Minute)
	w.link() // embedded
	w.put("Inbox/Note.md", "second\n")
	w.link() // the clock starts again
	if e.hits.Load() != 1 {
		t.Fatalf("embedded %d times", e.hits.Load())
	}
	w.advance(21 * time.Minute)
	w.link()
	if e.hits.Load() != 2 {
		t.Fatalf("embedded %d times", e.hits.Load())
	}
}

func TestLinkerEmbedsAgainWhenTheModelChanged(t *testing.T) {
	w := newWrig(t, "text")
	e := newEmb(t, []float32{1})
	w.linker(e)
	w.put("Inbox/Note.md", "one text\n")
	id := w.groupID("Inbox/Note.md")
	w.link()
	w.advance(21 * time.Minute)
	w.link() // embedded
	w.vec(id)
	h := w.set.Hub()
	h.AI.Linking.Model = "other"
	if err := w.set.SetHub(h); err != nil {
		t.Fatal(err)
	}
	w.link() // the text has been unchanged for long: embedded again at once
	if e.hits.Load() != 2 {
		t.Fatalf("embedded %d times", e.hits.Load())
	}
	w.vec(id)
	w.link()
	if e.hits.Load() != 2 {
		t.Fatal("embedded again for the same model")
	}
	if v := unit([]float32{1, 2, 3}); math.Abs(float64(dot(v, v))-1) > 1e-5 {
		t.Fatalf("dot of a unit vector with itself is %v", dot(v, v))
	}
}

func TestLinkerLeavesLockedNotesAndDropsTheirVectors(t *testing.T) {
	w := newWrig(t, "text")
	e := newEmb(t, []float32{1})
	w.linker(e)
	w.put("Inbox/Note.md", "hello\n")
	id := w.groupID("Inbox/Note.md")
	w.link()
	w.advance(21 * time.Minute)
	w.link() // embedded
	w.vec(id)
	w.q.SetLocked(id, true)
	w.link()
	if _, ok, _ := w.q.loadVector(id); ok {
		t.Fatal("a locked note kept its vector")
	}
	w.q.SetLocked(id, false)
	w.link() // the clock starts again for the unlocked note
	if e.hits.Load() != 1 {
		t.Fatalf("a locked note was embedded: %d calls", e.hits.Load())
	}
	w.advance(21 * time.Minute)
	w.link()
	if e.hits.Load() != 2 {
		t.Fatalf("the unlocked note was not embedded again: %d calls", e.hits.Load())
	}
	w.v.Trash(id) // a note gone from the vault loses its vector
	w.link()
	if _, ok, _ := w.q.loadVector(id); ok {
		t.Fatal("a gone note kept its vector")
	}
}

func TestLinkerEmbedsAtMostThreePerPass(t *testing.T) {
	w := newWrig(t, "text")
	e := newEmb(t, []float32{1})
	w.linker(e)
	for i := range 5 {
		w.put(fmt.Sprintf("Inbox/N%d.md", i), "text\n")
	}
	w.link() // the clocks start
	w.advance(21 * time.Minute)
	w.link()
	if e.hits.Load() != 3 {
		t.Fatalf("embedded %d in one pass", e.hits.Load())
	}
	w.link()
	if e.hits.Load() != 5 {
		t.Fatalf("embedded %d in all", e.hits.Load())
	}
	w.link()
	if e.hits.Load() != 5 {
		t.Fatal("embedded again")
	}
}

// ---- the linker's pairs, L2 ----

func TestLinkAnswer(t *testing.T) {
	if yes, why := linkAnswer("YES: both about bread"); !yes || why != "both about bread" {
		t.Fatalf("a plain yes: %v %q", yes, why)
	}
	for _, s := range []string{"NO", "", "yes: maybe", "YES:", "YES: ", "YES: one\nNO", "NO: certainly not"} {
		if yes, why := linkAnswer(s); yes || why != "" {
			t.Fatalf("%q counted as yes", s)
		}
	}
	if yes, why := linkAnswer(" YES: both about bread "); !yes || why != "both about bread" {
		t.Fatalf("a yes with room around it: %v %q", yes, why)
	}
	why := strings.Repeat("é", 200)
	if yes, why := linkAnswer("YES: " + why); !yes || len(why) != 120 {
		t.Fatalf("the reason was not cut to 120 bytes: %d", len(why))
	}
}

func TestLinkerMakesCandidatesOfClosePairsOnly(t *testing.T) {
	w := newWrig(t, "text")
	e := newEmb(t, []float32{0, 1, 0}) // the shape of a far note
	e.vecs = []marked{
		{mark: "close", vec: []float32{1, 0, 0}},
		{mark: "far two", vec: []float32{0, 0, 1}},
	}
	w.linker(e)
	for i := range 4 {
		w.put(fmt.Sprintf("Inbox/Close%d.md", i), fmt.Sprintf("close %d\n", i))
	}
	w.put("Inbox/Far.md", "far one\n")
	w.put("Inbox/FarToo.md", "far two\n")
	e.down.Store(true) // the asking is not this test's subject, and its error leaves the candidates
	w.link()           // the clocks start
	w.advance(21 * time.Minute)
	for range 3 { // two passes embed the six, the third only tries to ask; the error, when there is one, is fine
		w.q.link(context.Background())
	}
	if e.hits.Load() != 6 {
		t.Fatalf("embedded %d of six notes", e.hits.Load())
	}
	if n := w.waiting(); n != 6 { // the four close ones, every pair of them, and not one pair more
		t.Fatalf("%d candidates", n)
	}
	far, farToo := w.groupID("Inbox/Far.md"), w.groupID("Inbox/FarToo.md")
	var n int
	if err := w.q.db.QueryRow(`SELECT count(*) FROM link_candidates WHERE a IN (?,?) OR b IN (?,?)`, far, farToo, far, farToo).Scan(&n); err != nil || n != 0 {
		t.Fatalf("a pair under the threshold became a candidate: %d %v", n, err)
	}
}

func TestLinkerKeepsTheReadersAnswers(t *testing.T) {
	w := newWrig(t, "text")
	e := newEmb(t, []float32{1})
	e.says = []string{"YES: both are about making bread", "NO", "what is this"}
	w.linker(e)
	for i := range 3 {
		w.put(fmt.Sprintf("Inbox/N%d.md", i), fmt.Sprintf("note %d\n", i))
	}
	w.link()
	w.advance(21 * time.Minute)
	w.link() // all three are embedded, and their three pairs asked about
	if e.asks.Load() != 3 || w.waiting() != 0 {
		t.Fatalf("asked %d times, %d left", e.asks.Load(), w.waiting())
	}
	prompt, text := e.asked()
	if !strings.Contains(prompt, "belong together") {
		t.Fatalf("the wrong prompt: %q", prompt)
	}
	if !strings.Contains(text, "Note 1:") || !strings.Contains(text, "Note 2:") || !strings.Contains(text, ".md") {
		t.Fatalf("the wrong text: %q", text)
	}
	var yes, no int
	var reason string
	w.q.db.QueryRow(`SELECT count(*) FROM links WHERE state='confirmed'`).Scan(&yes)
	w.q.db.QueryRow(`SELECT count(*) FROM links WHERE state='rejected' AND reason=''`).Scan(&no)
	w.q.db.QueryRow(`SELECT reason FROM links WHERE state='confirmed'`).Scan(&reason)
	if yes != 1 || no != 2 || reason != "both are about making bread" {
		t.Fatalf("yes %d, no %d, reason %q", yes, no, reason)
	}
}

func TestLinkerDoesNotAskAgainAboutAnUnchangedRejectedPair(t *testing.T) {
	w := newWrig(t, "text")
	e := newEmb(t, []float32{1})
	w.linker(e)
	w.put("Inbox/A.md", "about bread\n")
	w.put("Inbox/B.md", "about bread too\n")
	w.link()
	w.advance(21 * time.Minute)
	w.link() // both embedded, the pair asked about and rejected
	if e.asks.Load() != 1 {
		t.Fatalf("asked %d times", e.asks.Load())
	}
	w.link()
	w.advance(time.Hour)
	w.link()
	if e.asks.Load() != 1 {
		t.Fatalf("asked again about the same texts: %d", e.asks.Load())
	}
	if n := w.waiting(); n != 0 {
		t.Fatalf("%d candidates", n)
	}
}

func TestLinkerAsksAgainWhenANoteChanged(t *testing.T) {
	w := newWrig(t, "text")
	e := newEmb(t, []float32{1})
	e.says = []string{"NO", "YES: both about bread"}
	w.linker(e)
	w.put("Inbox/A.md", "about bread\n")
	w.put("Inbox/B.md", "about bread too\n")
	w.link()
	w.advance(21 * time.Minute)
	w.link() // asked about, and rejected
	if e.asks.Load() != 1 {
		t.Fatalf("asked %d times", e.asks.Load())
	}
	w.put("Inbox/B.md", "about bread, written on\n")
	w.link() // the clock starts again
	w.advance(21 * time.Minute)
	w.link() // B is embedded again, so the pair is asked about again
	if e.asks.Load() != 2 {
		t.Fatalf("asked %d times", e.asks.Load())
	}
	rel, err := w.q.Related(w.groupID("Inbox/A.md"))
	if err != nil || len(rel) != 1 || rel[0].ID != w.groupID("Inbox/B.md") || rel[0].Reason != "both about bread" {
		t.Fatalf("the second answer was not kept: %v %v", rel, err)
	}
}

func TestLinkerNeverAsksAboutADismissedPair(t *testing.T) {
	w := newWrig(t, "text")
	e := newEmb(t, []float32{1})
	e.says = []string{"YES: alike"} // never said: the pair is dismissed before it is asked about
	w.linker(e)
	w.put("Inbox/A.md", "one\n")
	w.put("Inbox/B.md", "two\n")
	a, b := w.groupID("Inbox/A.md"), w.groupID("Inbox/B.md")
	if err := w.q.Dismiss(a, b); err != nil {
		t.Fatal(err)
	}
	w.link()
	w.advance(21 * time.Minute)
	w.link() // both embedded; the pair is no candidate
	w.link()
	w.advance(time.Hour)
	w.link()
	if e.asks.Load() != 0 {
		t.Fatalf("asked about a dismissed pair: %d", e.asks.Load())
	}
	if n := w.waiting(); n != 0 {
		t.Fatalf("%d candidates", n)
	}
	if rel, _ := w.q.Related(a); len(rel) != 0 {
		t.Fatalf("a dismissed pair is related: %v", rel)
	}
	w.put("Inbox/B.md", "two, written on\n") // a changed note does not bring a dismissed pair back
	w.link()
	w.advance(21 * time.Minute)
	w.link()
	if e.asks.Load() != 0 || w.waiting() != 0 {
		t.Fatalf("a dismissed pair came back: %d asks, %d candidates", e.asks.Load(), w.waiting())
	}
}

func TestLinkerAsksAtMostFivePerPass(t *testing.T) {
	w := newWrig(t, "text")
	e := newEmb(t, []float32{1})
	w.linker(e)
	for i := range 6 {
		w.put(fmt.Sprintf("Inbox/N%d.md", i), fmt.Sprintf("note %d\n", i))
	}
	w.link() // the clocks start
	w.advance(21 * time.Minute)
	w.link() // three embedded, their three pairs asked about
	if e.asks.Load() != 3 {
		t.Fatalf("asked %d times", e.asks.Load())
	}
	w.link() // the rest embedded: twelve candidates, five asked about
	if e.asks.Load() != 8 || w.waiting() != 7 {
		t.Fatalf("asked %d times, %d left", e.asks.Load(), w.waiting())
	}
	w.link()
	if e.asks.Load() != 13 || w.waiting() != 2 {
		t.Fatalf("asked %d times, %d left", e.asks.Load(), w.waiting())
	}
	w.link()
	if e.asks.Load() != 15 || w.waiting() != 0 {
		t.Fatalf("asked %d times, %d left", e.asks.Load(), w.waiting())
	}
}

func TestLinkerKeepsTheCandidateOnAReaderError(t *testing.T) {
	w := newWrig(t, "text")
	e := newEmb(t, []float32{1})
	e.down.Store(true)
	e.says = []string{"YES: alike"} // said once the reader is up again
	w.linker(e)
	w.put("Inbox/A.md", "one\n")
	w.put("Inbox/B.md", "two\n")
	w.link()
	w.advance(21 * time.Minute)
	if err := w.q.link(context.Background()); err == nil {
		t.Fatal("the down reader gave no error")
	}
	if e.asks.Load() != 1 || w.waiting() != 1 {
		t.Fatalf("asked %d times, %d left", e.asks.Load(), w.waiting())
	}
	e.down.Store(false)
	w.link() // the pair is asked about after all
	if e.asks.Load() != 2 || w.waiting() != 0 {
		t.Fatalf("asked %d times, %d left", e.asks.Load(), w.waiting())
	}
	rel, err := w.q.Related(w.groupID("Inbox/A.md"))
	if err != nil || len(rel) != 1 || rel[0].Reason != "alike" {
		t.Fatalf("the pair was not linked: %v %v", rel, err)
	}
}

func TestRelatedIsBestFirstAndHidesGoneAndLockedNotes(t *testing.T) {
	w := newWrig(t, "text")
	e := newEmb(t, []float32{1, 0})
	e.vecs = []marked{
		{mark: "aa", vec: []float32{1, 0}},
		{mark: "bb", vec: []float32{1, 0}},
		{mark: "cc", vec: []float32{0.8, 0.6}},
		{mark: "dd", vec: []float32{0.9, 0.435889894354067}}, // a unit vector too
	}
	e.says = []string{"YES: alike"}
	w.linker(e)
	for _, n := range []string{"A", "B", "C", "D"} {
		w.put("Inbox/"+n+".md", strings.ToLower(n)+strings.ToLower(n)+"\n")
	}
	a, b, c, d := w.groupID("Inbox/A.md"), w.groupID("Inbox/B.md"), w.groupID("Inbox/C.md"), w.groupID("Inbox/D.md")
	w.link() // the clocks start
	w.advance(21 * time.Minute)
	w.link() // three embedded, their three pairs linked
	w.link() // the last one embedded, its three pairs linked
	if e.asks.Load() != 6 || w.waiting() != 0 {
		t.Fatalf("asked %d times, %d left", e.asks.Load(), w.waiting())
	}
	rel, err := w.q.Related(a)
	if err != nil || len(rel) != 3 {
		t.Fatalf("want three related, got %v %v", rel, err)
	}
	want := []struct {
		id string
		s  float32
	}{{b, 1}, {d, 0.9}, {c, 0.8}}
	for i, wnt := range want {
		if rel[i].ID != wnt.id || math.Abs(float64(rel[i].Score-wnt.s)) > 1e-3 || rel[i].Reason != "alike" {
			t.Fatalf("related %d is %+v, want %s at %v", i, rel[i], wnt.id, wnt.s)
		}
	}
	w.q.SetLocked(d, true) // a locked note vanishes from Related
	rel, err = w.q.Related(a)
	if err != nil || len(rel) != 2 || rel[0].ID != b || rel[1].ID != c {
		t.Fatalf("a locked note is still related: %v %v", rel, err)
	}
	w.q.SetLocked(d, false)
	if rel, err = w.q.Related(a); err != nil || len(rel) != 3 {
		t.Fatalf("the unlocked note did not come back: %v %v", rel, err)
	}
	w.v.Trash(d) // a deleted note vanishes too
	rel, err = w.q.Related(a)
	if err != nil || len(rel) != 2 || rel[0].ID != b || rel[1].ID != c {
		t.Fatalf("a deleted note is still related: %v %v", rel, err)
	}
}

// "Find related notes now": every note is embedded in one pass with no idle wait, every pair is asked about with no cap,
// and the request ends by itself once nothing waits. It is refused while the linker is off.
func TestLinkNowDoesEverythingAtOnce(t *testing.T) {
	w := newWrig(t, "text")
	e := newEmb(t, []float32{1})
	e.says = []string{"YES: same topic"}
	if err := w.q.LinkNow(); err == nil {
		t.Fatal("asked while off")
	}
	w.linker(e)
	for i := range 8 {
		w.put(fmt.Sprintf("Inbox/N%d.md", i), "text\n")
	}
	if err := w.q.LinkNow(); err != nil || !w.q.Forced() {
		t.Fatal(err)
	}
	w.link() // no idle wait: the first look is enough
	if e.hits.Load() != 8 {
		t.Fatalf("embedded %d", e.hits.Load())
	}
	if e.asks.Load() != 28 { // 8 notes alike: 28 pairs, none left for later
		t.Fatalf("asked %d", e.asks.Load())
	}
	if w.q.Forced() || w.q.LinkWaiting() != 0 {
		t.Fatal("still on", w.q.Forced(), w.q.LinkWaiting())
	}
	if es, _ := w.q.Edges(); len(es) != 28 {
		t.Fatal(len(es))
	}
}

// readers sets the linking reader and the two that may check the pairs; an empty URL leaves that one unset.
func (w *wrig) readers(linking, filing, conversion string) {
	w.t.Helper()
	h := w.set.Hub()
	h.AI.LinkerOn = true
	h.AI.Linking = settings.Reader{Server: linking, Model: "embed"}
	h.AI.Filing, h.AI.Conversion = settings.Reader{}, settings.Reader{}
	if filing != "" {
		h.AI.Filing = settings.Reader{Server: filing, Model: "filer"}
	}
	if conversion != "" {
		h.AI.Conversion = settings.Reader{Server: conversion, Model: "vision"}
	}
	if err := w.set.SetHub(h); err != nil {
		w.t.Fatal(err)
	}
}

// Two alike notes, embedded and paired: the pair waits to be checked.
func (w *wrig) twoAlike() {
	w.t.Helper()
	w.put("Inbox/A.md", "one\n")
	w.put("Inbox/B.md", "two\n")
	w.link()
	w.advance(21 * time.Minute)
}

// An embedding model cannot chat: the pairs are checked by the filing reader, never the linking one.
func TestLinkerChecksPairsWithTheFilingReader(t *testing.T) {
	w := newWrig(t, "text")
	embed := newEmb(t, []float32{1})
	filer := newEmb(t, []float32{1})
	conv := newEmb(t, []float32{1})
	filer.says = []string{"YES: alike"}
	w.readers(embed.URL, filer.URL, conv.URL)
	w.twoAlike()
	w.link()
	if embed.asks.Load() != 0 || conv.asks.Load() != 0 || filer.asks.Load() != 1 || w.waiting() != 0 {
		t.Fatalf("asks: linking %d, conversion %d, filing %d; %d left", embed.asks.Load(), conv.asks.Load(), filer.asks.Load(), w.waiting())
	}
	if w.q.LinkTrouble() != "" {
		t.Fatalf("trouble after a good pass: %q", w.q.LinkTrouble())
	}
}

func TestLinkerChecksPairsWithTheConversionReaderWhenNoFiler(t *testing.T) {
	w := newWrig(t, "text")
	embed := newEmb(t, []float32{1})
	conv := newEmb(t, []float32{1})
	conv.says = []string{"YES: alike"}
	w.readers(embed.URL, "", conv.URL)
	w.twoAlike()
	w.link()
	if embed.asks.Load() != 0 || conv.asks.Load() != 1 || w.waiting() != 0 {
		t.Fatalf("asks: linking %d, conversion %d; %d left", embed.asks.Load(), conv.asks.Load(), w.waiting())
	}
}

// With no reader to check them the pairs wait, the linking model is never asked, and Settings is told why.
func TestLinkerKeepsPairsAndSaysWhyWithNoChecker(t *testing.T) {
	w := newWrig(t, "text")
	embed := newEmb(t, []float32{1})
	w.readers(embed.URL, "", "")
	w.twoAlike()
	if err := w.q.link(context.Background()); !errors.Is(err, errNoChecker) {
		t.Fatalf("want errNoChecker, got %v", err)
	}
	if embed.asks.Load() != 0 || w.waiting() != 1 {
		t.Fatalf("linking asked %d times, %d left", embed.asks.Load(), w.waiting())
	}
	if p, err := w.q.AllProgress(); err != nil || !strings.Contains(p.LinkTrouble, "no reader to check the pairs") {
		t.Fatalf("progress trouble %q, %v", p.LinkTrouble, err)
	}
	conv := newEmb(t, []float32{1})
	w.readers(embed.URL, "", conv.URL) // the person sets one: the next pass goes through and the trouble clears
	w.link()
	if w.waiting() != 0 || w.q.LinkTrouble() != "" {
		t.Fatalf("%d left, trouble %q", w.waiting(), w.q.LinkTrouble())
	}
}

// loadVector is a note's stored vector; ok false when there is none, or it was made
// by another model, so it is missing.
func (q *Queue) loadVector(id string) ([]float32, bool, error) {
	var model string
	var b []byte
	err := q.db.QueryRow(`SELECT model, vec FROM vectors WHERE note_id=?`, id).Scan(&model, &b)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if len(b) == 0 || model != q.ai().Linking.Model {
		return nil, false, nil
	}
	return decodeVec(b), true, nil
}
