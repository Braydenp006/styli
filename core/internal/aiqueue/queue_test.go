package aiqueue

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"google.golang.org/protobuf/encoding/protodelim"

	"styli/core/internal/ink/inkpb"
	"styli/core/internal/settings"
	"styli/core/internal/vault"
)

// pageLog is a page log with one stroke at x (or none if blank), so different x give different versions.
func pageLog(t *testing.T, blank bool, x int32) string { return pageLogW(t, blank, x, 21000, 29700) }

// pageLogW is pageLog on a sheet of the given size in page units.
func pageLogW(t *testing.T, blank bool, x, w, h int32) string {
	t.Helper()
	var b bytes.Buffer
	rec := func(body any) {
		var r *inkpb.Record
		switch m := body.(type) {
		case *inkpb.Header:
			r = &inkpb.Record{Body: &inkpb.Record_Header{Header: m}}
		case *inkpb.Event:
			r = &inkpb.Record{Body: &inkpb.Record_Event{Event: m}}
		}
		if _, err := protodelim.MarshalTo(&b, r); err != nil {
			t.Fatal(err)
		}
	}
	rec(&inkpb.Header{Version: 1})
	rec(&inkpb.Event{Device: "t", Seq: 1, Kind: &inkpb.Event_PageSet{PageSet: &inkpb.PageSet{Width: uint32(w), Height: uint32(h)}}})
	if !blank {
		rec(&inkpb.Event{Device: "t", Seq: 2, Id: []byte("s"), Kind: &inkpb.Event_StrokeAdded{StrokeAdded: &inkpb.StrokeAdded{
			Color: 0xFF000000, Width: 100, X0: x, Y0: 5000, Dx: []int32{3000}, Dy: []int32{0}}}})
	}
	return b.String()
}

type rig struct {
	t     *testing.T
	root  string
	v     *vault.Vault
	set   *settings.Store
	q     *Queue
	now   time.Time
	calls atomic.Int32
	code  atomic.Int32 // the fake reader's status; 0 means 200
	feed  []string
}

func (r *rig) clock() time.Time { return r.now }

func newRig(t *testing.T, withReader bool) *rig {
	t.Helper()
	r := &rig{t: t, root: t.TempDir(), now: time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)}
	var err error
	if r.v, err = vault.Open(r.root); err != nil {
		t.Fatal(err)
	}
	r.v.SetNotebooks(true)
	if r.set, err = settings.Open(r.root, t.TempDir()); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		n := r.calls.Add(1)
		if c := int(r.code.Load()); c != 0 {
			http.Error(w, "down", c)
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"finish_reason": "stop",
			"message": map[string]string{"content": fmt.Sprintf("# reading %d", n)}}}})
	}))
	t.Cleanup(srv.Close)
	if withReader {
		h := settings.DefaultHub()
		h.AI.Conversion = settings.Reader{Server: srv.URL + "/v1", Model: "m"}
		if err := r.set.SetHub(h); err != nil {
			t.Fatal(err)
		}
	}
	r.open()
	return r
}

func (r *rig) open() {
	q, err := Open(r.t.TempDir(), r.v, r.set, func(kind, text string) { r.feed = append(r.feed, kind+": "+text) }, Options{Now: r.clock, Poll: 10 * time.Millisecond})
	if err != nil {
		r.t.Fatal(err)
	}
	r.t.Cleanup(func() { q.Close() })
	r.q = q
}

// put writes a file long enough ago to have settled, and lets the vault see it.
func (r *rig) put(rel, content string) {
	r.t.Helper()
	p := filepath.Join(r.root, filepath.FromSlash(rel))
	os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		r.t.Fatal(err)
	}
	at := time.Now().Add(-time.Hour)
	os.Chtimes(p, at, at)
	if _, _, err := r.v.Rescan(); err != nil {
		r.t.Fatal(err)
	}
	if err := r.q.Scan(); err != nil {
		r.t.Fatal(err)
	}
}

func (r *rig) step() bool { return r.q.step(context.Background()) }

func (r *rig) advance(d time.Duration) { r.now = r.now.Add(d) }

func (r *rig) count(state string) (n int) {
	r.q.db.QueryRow(`SELECT count(*) FROM pages WHERE state=?`, state).Scan(&n)
	return
}

func (r *rig) noteID() string {
	gs, _ := r.v.List()
	if len(gs) != 1 {
		r.t.Fatalf("want one note, got %d", len(gs))
	}
	return gs[0].ID
}

const page = "N.ink/page-001-aaaaaaaaaaaaaaaa.stylog"

func TestWaitsForIdleThenConverts(t *testing.T) {
	r := newRig(t, true)
	r.put(page, pageLog(t, false, 2000))
	if r.step() {
		t.Fatal("converted before the idle time")
	}
	r.advance(19 * time.Minute)
	if r.step() {
		t.Fatal("converted at 19 minutes")
	}
	r.advance(time.Minute)
	if !r.step() {
		t.Fatal("did not convert at 20 minutes")
	}
	out, ok := r.q.Result(r.noteID(), "page-001-aaaaaaaaaaaaaaaa.stylog")
	if !ok || out.Markdown != "# reading 1" || out.Truncated {
		t.Fatalf("%+v %v", out, ok)
	}
	if len(r.feed) != 1 || !strings.Contains(r.feed[0], "Converted page 1 of N") {
		t.Fatalf("feed %q", r.feed)
	}
	r.q.Scan()
	r.advance(time.Hour)
	if r.step() || r.calls.Load() != 1 {
		t.Fatal("an unchanged page converted again")
	}
}

func TestChangedPageWaitsAgain(t *testing.T) {
	r := newRig(t, true)
	r.put(page, pageLog(t, false, 2000))
	r.advance(20 * time.Minute)
	r.step()
	r.advance(time.Minute)
	r.put(page, pageLog(t, false, 4000))
	if r.step() {
		t.Fatal("a page changed a moment ago was read")
	}
	if out, _ := r.q.Result(r.noteID(), "page-001-aaaaaaaaaaaaaaaa.stylog"); out.Markdown != "# reading 1" {
		t.Fatal("the previous output was dropped while waiting")
	}
	r.advance(20 * time.Minute)
	if !r.step() {
		t.Fatal("changed page never converted")
	}
	if out, _ := r.q.Result(r.noteID(), "page-001-aaaaaaaaaaaaaaaa.stylog"); out.Markdown != "# reading 2" {
		t.Fatalf("%+v", out)
	}
}

func TestConvertNowSkipsTheWait(t *testing.T) {
	r := newRig(t, true)
	r.put(page, pageLog(t, false, 2000))
	if n, err := r.q.ConvertNow(r.noteID()); n != 1 || err != nil {
		t.Fatal(n, err)
	}
	if !r.step() {
		t.Fatal("convert now did nothing")
	}
}

func TestFailuresBackOffThenStop(t *testing.T) {
	r := newRig(t, true)
	r.code.Store(500)
	r.put(page, pageLog(t, false, 2000))
	r.advance(20 * time.Minute)
	if !r.step() || r.count("pending") != 1 {
		t.Fatal("first failure should leave it waiting")
	}
	if r.step() {
		t.Fatal("retried at once")
	}
	r.advance(time.Minute)
	if !r.step() {
		t.Fatal("no retry after a minute")
	}
	r.advance(4 * time.Minute)
	if r.step() {
		t.Fatal("retried before 5 minutes")
	}
	r.advance(time.Minute)
	if !r.step() || r.count("failed") != 1 {
		t.Fatal("third failure should be final")
	}
	if last := r.feed[len(r.feed)-1]; !strings.HasPrefix(last, "ai: Could not convert page 1 of N") {
		t.Fatalf("feed %q", r.feed)
	}
	r.advance(24 * time.Hour)
	if r.step() {
		t.Fatal("a failed page retried by itself")
	}
	r.code.Store(0)
	r.q.ConvertNow(r.noteID())
	if !r.step() || r.count("done") != 1 {
		t.Fatal("convert now should retry a failed page")
	}
}

func TestPageBeingReadWhenStoppedStartsAgain(t *testing.T) {
	r := newRig(t, true)
	r.put(page, pageLog(t, false, 2000))
	r.advance(20 * time.Minute)
	if _, ok := r.q.claim(20 * time.Minute); !ok || r.count("running") != 1 {
		t.Fatal("claim")
	}
	dir := r.q.db
	_ = dir
	// Reopen the same file: Open does the reset.
	var path string
	r.q.db.QueryRow(`SELECT file FROM pragma_database_list WHERE name='main'`).Scan(&path)
	r.q.Close()
	q, err := Open(filepath.Dir(path), r.v, r.set, nil, Options{Now: r.clock})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { q.Close() })
	r.q = q
	if r.count("pending") != 1 || r.count("running") != 0 {
		t.Fatal("the page was not put back")
	}
}

func TestNothingRunsWithoutAReader(t *testing.T) {
	r := newRig(t, false)
	r.put(page, pageLog(t, false, 2000))
	r.advance(24 * time.Hour)
	if r.step() || r.calls.Load() != 0 {
		t.Fatal("converted with no reader set")
	}
}

func TestBlankPageIsNotSent(t *testing.T) {
	r := newRig(t, true)
	r.put(page, pageLog(t, true, 0))
	r.advance(20 * time.Minute)
	if !r.step() || r.calls.Load() != 0 || r.count("done") != 1 {
		t.Fatal("a blank page should be done without calling the reader")
	}
}

func TestGoneTrashedAndPDFPagesAreLeftOut(t *testing.T) {
	r := newRig(t, true)
	r.put(page, pageLog(t, false, 2000))
	r.put("N.ink/page-002-bbbbbbbbbbbbbbbb.stylog", pageLog(t, false, 3000))
	if n := r.count("pending"); n != 2 {
		t.Fatalf("%d pages", n)
	}
	// The app deletes a page by moving its log to .deleted; a page that is only missing stays in the group.
	os.MkdirAll(filepath.Join(r.root, "N.ink/.deleted"), 0o755)
	os.Rename(filepath.Join(r.root, "N.ink/page-002-bbbbbbbbbbbbbbbb.stylog"), filepath.Join(r.root, "N.ink/.deleted/page-002-bbbbbbbbbbbbbbbb.stylog"))
	r.v.Rescan()
	r.q.Scan()
	if n := r.count("pending"); n != 1 {
		t.Fatalf("a deleted page is still waiting: %d", n)
	}
	if err := r.v.Trash(r.noteID()); err != nil {
		t.Fatal(err)
	}
	r.q.Scan()
	if n := r.count("pending"); n != 0 {
		t.Fatalf("a trashed note is still waiting: %d", n)
	}

	p := newRig(t, true)
	p.put("P.ink/page-001-cccccccccccccccc.stylog", pageLog(t, false, 2000))
	p.put("P.ink/source.pdf", "%PDF-1.4 sample")
	if n := p.count("pending"); n != 0 {
		t.Fatalf("a PDF notebook was queued: %d", n)
	}
}

func TestRunConvertsAndStops(t *testing.T) {
	r := newRig(t, true)
	r.put(page, pageLog(t, false, 2000))
	r.advance(20 * time.Minute)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { r.q.Run(ctx); close(done) }()
	deadline := time.Now().Add(5 * time.Second)
	for r.count("done") == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not stop")
	}
	if r.count("done") != 1 {
		t.Fatal("Run never converted the page")
	}
}

// TestRealReader runs a typed sample page through the whole queue and a real reader. It is skipped unless you point it at
// one that runs on your machine: STYLI_READER_SERVER=http://localhost:11434/v1 STYLI_READER_MODEL=qwen3-vl:8b-instruct
// (Ollama needs OLLAMA_CONTEXT_LENGTH=8192 or more). Only sample text is sent, never a real note.
func TestRealReader(t *testing.T) {
	server, model := os.Getenv("STYLI_READER_SERVER"), os.Getenv("STYLI_READER_MODEL")
	if server == "" || model == "" {
		t.Skip("set STYLI_READER_SERVER and STYLI_READER_MODEL to run against a real reader")
	}
	r := newRig(t, false)
	h := settings.DefaultHub()
	h.AI.Conversion = settings.Reader{Server: server, Model: model}
	if err := r.set.SetHub(h); err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	for i, body := range []any{
		&inkpb.Header{Version: 1},
		&inkpb.Event{Device: "t", Seq: 1, Kind: &inkpb.Event_PageSet{PageSet: &inkpb.PageSet{Width: 21000, Height: 29700}}},
		&inkpb.Event{Device: "t", Seq: 2, Id: []byte("t1"), Kind: &inkpb.Event_TextBoxSet{TextBoxSet: &inkpb.TextBoxSet{X: 2000, Y: 2000, Width: 15000, FontSize: 900, Text: "Shopping list\nBuy milk and eggs\nCall the dentist"}}},
	} {
		var rec *inkpb.Record
		if hd, ok := body.(*inkpb.Header); ok {
			rec = &inkpb.Record{Body: &inkpb.Record_Header{Header: hd}}
		} else {
			rec = &inkpb.Record{Body: &inkpb.Record_Event{Event: body.(*inkpb.Event)}}
		}
		if _, err := protodelim.MarshalTo(&b, rec); err != nil {
			t.Fatal(i, err)
		}
	}
	r.put(page, b.String())
	r.q.ConvertNow(r.noteID())
	if !r.step() || r.count("done") != 1 {
		t.Fatalf("not converted: %q", r.feed)
	}
	out, _ := r.q.Result(r.noteID(), "page-001-aaaaaaaaaaaaaaaa.stylog")
	t.Logf("reader said:\n%s", out.Markdown)
	if !strings.Contains(strings.ToLower(out.Markdown), "milk") {
		t.Error("the reader did not read the page")
	}
}

func TestNotebookWaitsForItsNewestPage(t *testing.T) {
	r := newRig(t, true)
	r.put(page, pageLog(t, false, 2000))
	r.advance(15 * time.Minute)
	r.put("N.ink/page-002-bbbbbbbbbbbbbbbb.stylog", pageLog(t, false, 3000)) // still writing
	r.advance(10 * time.Minute)                                              // page 1 is 25 minutes old, page 2 is 10
	if r.step() {
		t.Fatal("a page was read while another page of its notebook was in use")
	}
	r.advance(10 * time.Minute)
	if !r.step() || !r.step() || r.step() || r.count("done") != 2 {
		t.Fatal("both pages should be read once the whole notebook is idle")
	}
	// Edit page 2 only: page 1 keeps its result and is not sent again.
	r.advance(time.Minute)
	r.put("N.ink/page-002-bbbbbbbbbbbbbbbb.stylog", pageLog(t, false, 4000))
	r.advance(20 * time.Minute)
	before := r.calls.Load()
	if !r.step() || r.step() || r.calls.Load() != before+1 {
		t.Fatal("only the changed page should be read again")
	}
}
