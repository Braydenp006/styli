package syncdev

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"slices"
	"testing"

	"styli/core/internal/aiqueue"
	"styli/core/internal/devicekey"
	"styli/core/internal/syncsrv"
)

type fakeAI struct {
	now, later []string
	p          aiqueue.Progress
}

func (f *fakeAI) ConvertNow(id string) (int, error)             { f.now = append(f.now, id); return 1, nil }
func (f *fakeAI) Later(id string) error                         { f.later = append(f.later, id); return nil }
func (f *fakeAI) NoteProgress(string) (aiqueue.Progress, error) { return f.p, nil }

// serveAI puts another server, with an AI, in front of the atrium's vault, and points the device at it.
func serveAI(t *testing.T, d *device, ai syncsrv.Converter, protocol int) *Engine {
	t.Helper()
	key := must(devicekey.Load(t.TempDir()))
	ln := must(net.Listen("tcp", "127.0.0.1:0"))
	s := syncsrv.NewServer(syncsrv.Deps{Vault: d.a.v, Logf: t.Logf, Converter: ai, Protocol: protocol}, key, d.a.devs)
	go s.Serve(ln)
	t.Cleanup(func() { s.Shutdown(context.Background()) })
	return New(d.v, nil, syncsrv.ClientTLS(d.k, key.ID), ln.Addr().String(), t.Logf)
}

func TestConvertIsAskedOfTheAtrium(t *testing.T) {
	withNotebooks(t)
	w := newWorld(t)
	realNotebook(w)
	note := must(w.d1.v.CreateNote("a.md", []byte("x")))
	settle(t, w.a, w.devices()...)
	id := w.on(w.d1.v).group("Maths/N.ink").ID
	before := everything(t, w.a.v, w.d1.v)
	ctx := context.Background()

	ai := &fakeAI{p: aiqueue.Progress{Reader: true, Converting: true, Done: 1, Total: 3}}
	e := serveAI(t, w.d1, ai, 0)
	for _, ask := range []func(context.Context, string) ([]byte, error){e.Convert, e.Conversion, e.ConvertLater} {
		var p aiqueue.Progress
		if err := json.Unmarshal(must(ask(ctx, id)), &p); err != nil || p != ai.p {
			t.Fatalf("%+v %v", p, err)
		}
	}
	if !slices.Equal(ai.now, []string{id}) || !slices.Equal(ai.later, []string{id}) {
		t.Fatal(ai.now, ai.later)
	}
	if _, err := e.Convert(ctx, "aaaaaaaaaaaaaaaaaaaaaaaaaa"); !errors.Is(err, ErrNotThere) {
		t.Fatal(err)
	}
	if _, err := e.Convert(ctx, note.ID); err == nil {
		t.Fatal("a Markdown note was converted")
	}
	ai.p.Reader = false
	if _, err := e.Convert(ctx, id); !errors.Is(err, ErrNoReader) {
		t.Fatal(err)
	}
	if _, err := serveAI(t, w.d1, nil, 0).Convert(ctx, id); !errors.Is(err, ErrNoReader) {
		t.Fatal(err)
	}
	if len(ai.now) != 1 {
		t.Fatal("asked again:", ai.now)
	}
	// A device that does not know notebooks, or is not paired any more, gets nowhere.
	ai.p.Reader = true
	old := serveAI(t, w.d1, ai, 1)
	if _, err := old.Convert(ctx, id); err == nil {
		t.Fatal("an old one was answered")
	}
	must(0, w.a.devs.Revoke(w.d1.k.ID))
	if _, err := serveAI(t, w.d1, ai, 0).Convert(ctx, id); err == nil || len(ai.now) != 1 {
		t.Fatal("a revoked device was answered")
	}
	if everything(t, w.a.v, w.d1.v) != before {
		t.Fatal("asking changed something")
	}
}

// An atrium from before this answers with its own 404.
func TestConvertOfAnOldAtrium(t *testing.T) {
	withNotebooks(t)
	w := newWorld(t)
	_, err := w.d1.e.convert(context.Background(), "POST", "aaaaaaaaaaaaaaaaaaaaaaaaaa", "/nothing-here")
	if !errors.Is(err, ErrOldAtrium) {
		t.Fatal(err)
	}
}
