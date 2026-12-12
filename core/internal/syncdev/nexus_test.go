package syncdev

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"testing"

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
