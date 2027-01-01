package syncdev

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"styli/core/internal/aiqueue"
	"styli/core/internal/devicekey"
	"styli/core/internal/syncsrv"
)

// fakeNexus stands in for the atrium's AI queue: confirmed links, a saved layout, and topic names.
type fakeNexus struct {
	edges  []aiqueue.Edge
	layout map[string][3]float64
	saves  int
}

func (f *fakeNexus) Edges() ([]aiqueue.Edge, error)           { return f.edges, nil }
func (f *fakeNexus) Layout() (map[string][3]float64, error)   { return f.layout, nil }
func (f *fakeNexus) SaveLayout(p map[string][3]float64) error { f.layout = p; f.saves++; return nil }
func (f *fakeNexus) TopicNames(ts [][]string) ([]string, []string, error) {
	out, icons := make([]string, len(ts)), make([]string, len(ts))
	for i, ids := range ts {
		icons[i] = aiqueue.TopicIconPath("flask")
		if len(ids) >= 2 {
			out[i] = "Sample topic"
		}
	}
	return out, icons, nil
}

type nexusJSON struct {
	Nodes []struct {
		ID, Title, Folder, Kind string
		X, Y                    float64
		Topic                   int
	}
	Edges []struct {
		A, B   int
		Score  float64
		Reason string
	}
	Topics []struct {
		Name string
		Tone float64
	}
}

// A device asks the atrium for the Nexus map: titles, folders, links and topics come back with every note placed, the
// atrium saves the spots it worked out once and then keeps them, the notes themselves never change, a link to a note
// that is gone is left out, and a revoked device or an atrium with no AI gets nowhere.
func TestNexusIsAskedOfTheAtrium(t *testing.T) {
	withNotebooks(t)
	w := newWorld(t)
	a := must(w.d1.v.CreateNote("Ideas/a.md", []byte("sample a")))
	b := must(w.d1.v.CreateNote("Ideas/b.md", []byte("sample b")))
	c := must(w.d1.v.CreateNote("Other/c.md", []byte("sample c")))
	settle(t, w.a, w.devices()...)
	before := everything(t, w.a.v, w.d1.v)
	serve := func(n syncsrv.Nexus) *Engine {
		key := must(devicekey.Load(t.TempDir()))
		ln := must(net.Listen("tcp", "127.0.0.1:0"))
		s := syncsrv.NewServer(syncsrv.Deps{Vault: w.a.v, Logf: t.Logf, Nexus: n}, key, w.a.devs)
		go s.Serve(ln)
		t.Cleanup(func() { s.Shutdown(context.Background()) })
		return New(w.d1.v, nil, syncsrv.ClientTLS(w.d1.k, key.ID), ln.Addr().String(), t.Logf)
	}
	f := &fakeNexus{edges: []aiqueue.Edge{
		{A: a.ID, B: b.ID, Reason: "same idea", Score: 0.9},
		{A: a.ID, B: "zzzzzzzzzzzzzzzzzzzzzzzzzz", Reason: "a note that is gone", Score: 0.9},
	}}
	ctx := context.Background()
	ask := func(e *Engine) nexusJSON {
		t.Helper()
		var got nexusJSON
		if err := json.Unmarshal(must(e.Nexus(ctx)), &got); err != nil {
			t.Fatal(err)
		}
		return got
	}

	got := ask(serve(f))
	if len(got.Nodes) != 3 || len(got.Edges) != 1 || len(got.Topics) != 1 || f.saves != 1 {
		t.Fatalf("first map: %+v, saved %d times", got, f.saves)
	}
	byID := map[string]int{}
	for i, n := range got.Nodes {
		byID[n.ID] = i
	}
	na, nb, nc := got.Nodes[byID[a.ID]], got.Nodes[byID[b.ID]], got.Nodes[byID[c.ID]]
	if na.Title != "a" || na.Folder != "Ideas" || na.Kind != "note" || nc.Folder != "Other" {
		t.Fatalf("a note as sent: %+v", na)
	}
	if na.Topic != 0 || nb.Topic != 0 || nc.Topic != -1 || got.Topics[0].Name != "Sample topic" {
		t.Fatalf("topics: %+v %+v %+v %+v", na, nb, nc, got.Topics)
	}
	e := got.Edges[0]
	if e.Reason != "same idea" || e.Score < 0.89 || e.Score > 0.91 || !((e.A == byID[a.ID] && e.B == byID[b.ID]) || (e.A == byID[b.ID] && e.B == byID[a.ID])) {
		t.Fatalf("link: %+v", e)
	}
	if p := f.layout[a.ID]; p[0] != na.X || p[1] != na.Y || p[2] != got.Topics[0].Tone || f.layout[c.ID][2] != -1 {
		t.Fatalf("saved %v for a note sent at %v, %v", p, na.X, na.Y)
	}

	// Asked again: the saved map as it was, and nothing to save.
	again := ask(serve(f))
	if f.saves != 1 || again.Nodes[byID[a.ID]].X != na.X || again.Nodes[byID[b.ID]].Y != nb.Y {
		t.Fatalf("second map moved or saved again (%d saves)", f.saves)
	}

	if _, err := serve(nil).Nexus(ctx); !errors.Is(err, ErrNoReader) {
		t.Fatal("an atrium with no AI:", err)
	}
	must(0, w.a.devs.Revoke(w.d1.k.ID))
	if _, err := serve(f).Nexus(ctx); err == nil || f.saves != 1 {
		t.Fatal("a revoked device was answered")
	}
	if everything(t, w.a.v, w.d1.v) != before {
		t.Fatal("asking changed a note")
	}
}

// The device keeps the last map the atrium sent. While the atrium is away the Nexus still shows: exactly the atrium's
// map while nothing changed here, then fitted to the notes here (a note trashed here drops out with its links, a note
// moved here shows its new folder, a note made here joins with no link, a note cleared to the atrium stays), topics
// keep their names, a map kept for another atrium or none at all is not shown, and the notes never change.
func TestNexusIsKeptForWhenTheAtriumIsAway(t *testing.T) {
	withNotebooks(t)
	w := newWorld(t)
	a := must(w.d1.v.CreateNote("Ideas/a.md", []byte("sample a")))
	b := must(w.d1.v.CreateNote("Ideas/b.md", []byte("sample b")))
	c := must(w.d1.v.CreateNote("Other/c.md", []byte("sample c")))
	d := must(w.d1.v.CreateNote("Other/d.md", []byte("sample d")))
	settle(t, w.a, w.devices()...)
	f := &fakeNexus{edges: []aiqueue.Edge{
		{A: a.ID, B: b.ID, Reason: "same idea", Score: 0.9},
		{A: b.ID, B: c.ID, Reason: "follows on", Score: 0.8},
	}}
	key := must(devicekey.Load(t.TempDir()))
	ln := must(net.Listen("tcp", "127.0.0.1:0"))
	srv := syncsrv.NewServer(syncsrv.Deps{Vault: w.a.v, Logf: t.Logf, Nexus: f}, key, w.a.devs)
	go srv.Serve(ln)
	addr := ln.Addr().String()
	file := filepath.Join(t.TempDir(), NexusFileName)
	e := New(w.d1.v, nil, syncsrv.ClientTLS(w.d1.k, key.ID), addr, t.Logf)
	e.NexusFile, e.NexusAtrium = file, key.ID
	ctx := context.Background()
	read := func(b []byte) nexusWire {
		t.Helper()
		var m nexusWire
		if err := json.Unmarshal(b, &m); err != nil {
			t.Fatal(err)
		}
		return m
	}

	// An empty map that says the atrium is away: what shows with nothing kept and no atrium.
	emptyAway := func(what string, b []byte, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(what+":", err)
		}
		if m := read(b); !m.Away || m.Saved != "" || len(m.Nodes)+len(m.Edges)+len(m.Topics) != 0 || m.Nodes == nil {
			t.Fatalf("%s: %s", what, b)
		}
	}
	srv.Shutdown(ctx)
	got, err := e.NexusHere(ctx)
	emptyAway("no map kept and no atrium", got, err)
	ln = must(net.Listen("tcp", addr))
	srv = syncsrv.NewServer(syncsrv.Deps{Vault: w.a.v, Logf: t.Logf, Nexus: f}, key, w.a.devs)
	go srv.Serve(ln)

	liveJSON := must(e.NexusHere(ctx))
	live := read(liveJSON)
	if live.Saved != "" || len(live.Nodes) != 4 || len(live.Edges) != 2 {
		t.Fatalf("the live map: %+v", live)
	}
	if _, err := os.Stat(file); err != nil {
		t.Fatal("the map was not kept:", err)
	}
	// d is cleared to the atrium: on the atrium, not here.
	must(0, e.Clear(ctx, d.ID))
	before := everything(t, w.a.v, w.d1.v)
	srv.Shutdown(ctx)

	away := read(must(e.NexusHere(ctx)))
	if away.Saved == "" || !away.Away {
		t.Fatal("a kept map does not say when it was saved, or that the atrium is away")
	}
	away.Saved, away.Away = "", false
	if !reflect.DeepEqual(away, live) {
		t.Fatalf("with nothing changed here, the kept map differs from the atrium's:\n%+v\n%+v", away, live)
	}
	names, _ := e.NexusTopicNames([][]string{{a.ID, b.ID, c.ID}, {d.ID}})
	if names[0] != live.Topics[0].Name || names[0] == "" || names[1] != "" {
		t.Fatalf("topic names from the kept map: %q", names)
	}
	if everything(t, w.a.v, w.d1.v) != before {
		t.Fatal("showing the kept map changed a note")
	}

	// Changes here while the atrium is away.
	must(0, w.d1.v.Trash(c.ID))
	must(0, w.d1.v.Move(a.ID, "Moved"))
	n := must(w.d1.v.CreateNote("New/n.md", []byte("sample n")))
	if err := e.Sync(ctx); err == nil || !e.unreachable() {
		t.Fatal("a pass with the atrium away:", err)
	}
	fit := read(must(e.NexusHere(ctx)))
	byID := map[string]nexusNode{}
	for _, nd := range fit.Nodes {
		byID[nd.ID] = nd
	}
	if _, ok := byID[c.ID]; ok || len(fit.Nodes) != 4 {
		t.Fatalf("the trashed note is still on the map: %+v", fit.Nodes)
	}
	if byID[a.ID].Folder != "Moved" || byID[d.ID].Title != "d" || byID[n.ID].Title != "n" || byID[n.ID].Topic != -1 {
		t.Fatalf("notes as fitted: %+v", fit.Nodes)
	}
	if len(fit.Edges) != 1 || fit.Edges[0].Reason != "same idea" {
		t.Fatalf("links as fitted: %+v", fit.Edges)
	}
	if t0 := byID[a.ID].Topic; t0 < 0 || fit.Topics[t0].Name != live.Topics[0].Name {
		t.Fatalf("the topic lost its name: %+v", fit.Topics)
	}
	for _, id := range []string{a.ID, b.ID} {
		var was nexusNode
		for _, nd := range live.Nodes {
			if nd.ID == id {
				was = nd
			}
		}
		if byID[id].X != was.X || byID[id].Y != was.Y {
			t.Fatalf("a kept note moved: %+v, was %+v", byID[id], was)
		}
	}

	// The kept map can be had without asking the atrium, and only when one is kept.
	if string(e.NexusKept()) != string(must(e.NexusHere(ctx))) {
		t.Fatal("the kept map is not the one shown with the atrium away")
	}

	// A map kept for another atrium is never shown.
	other := New(w.d1.v, nil, syncsrv.ClientTLS(w.d1.k, key.ID), addr, t.Logf)
	other.NexusFile, other.NexusAtrium = file, "another-atrium"
	if b := other.NexusKept(); b != nil {
		t.Fatalf("another atrium's map: %s", b)
	}
	got, err = other.NexusHere(ctx)
	emptyAway("a map from another atrium", got, err)
	// A broken file is not shown either.
	must(0, os.WriteFile(file, []byte("not json"), 0o600))
	got, err = e.NexusHere(ctx)
	emptyAway("a broken kept map", got, err)
}

// An atrium whose address takes calls but never answers (as one out of reach can look from a phone): the empty chart
// comes after nexusQuick, not after the caller's whole wait, so the screen shows it without being asked again.
func TestNexusDoesNotWaitLongForAnAtriumThatNeverAnswers(t *testing.T) {
	withNotebooks(t)
	w := newWorld(t)
	ln := must(net.Listen("tcp", "127.0.0.1:0"))
	defer ln.Close()
	held := make(chan net.Conn, 8)
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			held <- c // kept open, never answered
		}
	}()
	defer func() {
		for len(held) > 0 {
			(<-held).Close()
		}
	}()
	was := nexusQuick
	nexusQuick = 300 * time.Millisecond
	defer func() { nexusQuick = was }()
	key := must(devicekey.Load(t.TempDir()))
	e := New(w.d1.v, nil, syncsrv.ClientTLS(w.d1.k, key.ID), ln.Addr().String(), t.Logf)
	e.NexusFile, e.NexusAtrium = filepath.Join(t.TempDir(), NexusFileName), key.ID
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	start := time.Now()
	b, err := e.NexusHere(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var m nexusWire
	if err := json.Unmarshal(b, &m); err != nil || !m.Away || len(m.Nodes) != 0 {
		t.Fatalf("not the empty chart: %s (%v)", b, err)
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Fatalf("waited %v for an atrium that never answers", d)
	}
}

// countingNexus counts how often the atrium was asked for the map.
type countingNexus struct {
	fakeNexus
	asked int
}

func (c *countingNexus) Edges() ([]aiqueue.Edge, error) { c.asked++; return c.fakeNexus.Edges() }

// After a sync pass that works the map is fetched to keep, at most every NexusRefresh; an atrium with no AI only stops
// the keeping, never the pass.
func TestNexusIsRefreshedAfterSync(t *testing.T) {
	withNotebooks(t)
	w := newWorld(t)
	a := must(w.d1.v.CreateNote("Ideas/a.md", []byte("sample a")))
	settle(t, w.a, w.devices()...)
	f := &countingNexus{}
	key := must(devicekey.Load(t.TempDir()))
	ln := must(net.Listen("tcp", "127.0.0.1:0"))
	srv := syncsrv.NewServer(syncsrv.Deps{Vault: w.a.v, Logf: t.Logf, Nexus: f}, key, w.a.devs)
	go srv.Serve(ln)
	t.Cleanup(func() { srv.Shutdown(context.Background()) })
	e := New(w.d1.v, nil, syncsrv.ClientTLS(w.d1.k, key.ID), ln.Addr().String(), t.Logf)
	ctx := context.Background()

	e.refreshNexus(ctx) // no file set: nothing asked
	if f.asked != 0 {
		t.Fatal("asked with nowhere to keep it")
	}
	e.NexusFile, e.NexusAtrium = filepath.Join(t.TempDir(), NexusFileName), key.ID
	e.refreshNexus(ctx)
	e.refreshNexus(ctx)
	if f.asked != 1 {
		t.Fatalf("asked %d times in a row", f.asked)
	}
	s, ok := e.savedNexus()
	if !ok || !strings.Contains(string(s.Map), a.ID) {
		t.Fatal("the refreshed map was not kept")
	}
	e.nexus.tried = time.Now().Add(-NexusRefresh)
	e.refreshNexus(ctx)
	if f.asked != 2 {
		t.Fatal("not asked again once due")
	}
}
