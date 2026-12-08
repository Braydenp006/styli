package syncdev

import (
	"context"
	"errors"
	"net"
	"slices"
	"testing"

	"styli/core/internal/devicekey"
	"styli/core/internal/syncsrv"
)

type fakeFlags struct {
	locked, pinned map[string]bool
	dismissed      [][2]string
}

func (f *fakeFlags) Locked(id string) (bool, error)     { return f.locked[id], nil }
func (f *fakeFlags) SetLocked(id string, on bool) error { f.locked[id] = on; return nil }
func (f *fakeFlags) Pinned(id string) (bool, error)     { return f.pinned[id], nil }
func (f *fakeFlags) SetPinned(id string, on bool) error { f.pinned[id] = on; return nil }
func (f *fakeFlags) Dismiss(a, b string) error {
	f.dismissed = append(f.dismissed, [2]string{a, b})
	return nil
}

func serveFlags(t *testing.T, d *device, f syncsrv.AIFlags) *Engine {
	t.Helper()
	key := must(devicekey.Load(t.TempDir()))
	ln := must(net.Listen("tcp", "127.0.0.1:0"))
	s := syncsrv.NewServer(syncsrv.Deps{Vault: d.a.v, Logf: t.Logf, AIFlags: f}, key, d.a.devs)
	go s.Serve(ln)
	t.Cleanup(func() { s.Shutdown(context.Background()) })
	return New(d.v, nil, syncsrv.ClientTLS(d.k, key.ID), ln.Addr().String(), t.Logf)
}

// A device flips the AI's switches on a notebook and dismisses a related pair: the atrium's AI hears each, the notes do
// not change, and a Markdown note, an unknown note, an atrium with no AI or a revoked device get nowhere.
func TestAIFlagsFromADevice(t *testing.T) {
	withNotebooks(t)
	w := newWorld(t)
	realNotebook(w)
	note := must(w.d1.v.CreateNote("a.md", []byte("x")))
	settle(t, w.a, w.devices()...)
	id := w.on(w.d1.v).group("Maths/N.ink").ID
	before := everything(t, w.a.v, w.d1.v)
	ctx := context.Background()

	f := &fakeFlags{locked: map[string]bool{}, pinned: map[string]bool{}}
	e := serveFlags(t, w.d1, f)
	for _, c := range []struct{ to, want string }{
		{"", `{"locked":false,"pinned":false}`},
		{"lock", `{"locked":true,"pinned":false}`},
		{"pin", `{"locked":true,"pinned":true}`},
		{"unlock", `{"locked":false,"pinned":true}`},
		{"unpin", `{"locked":false,"pinned":false}`},
	} {
		var b []byte
		var err error
		if c.to == "" {
			b, err = e.AIFlags(ctx, id)
		} else {
			b, err = e.SetAIFlag(ctx, id, c.to)
		}
		if err != nil || string(trimNL(b)) != c.want {
			t.Fatalf("%s: %s %v", c.to, b, err)
		}
	}
	if _, err := e.SetAIFlag(ctx, id, "drop"); err == nil {
		t.Fatal("an unknown switch was sent")
	}
	if _, err := e.SetAIFlag(ctx, note.ID, "lock"); err == nil || f.locked[note.ID] {
		t.Fatal("a Markdown note was locked")
	}
	if _, err := e.AIFlags(ctx, "aaaaaaaaaaaaaaaaaaaaaaaaaa"); !errors.Is(err, ErrNotThere) {
		t.Fatal(err)
	}

	if err := e.DismissRelated(ctx, id, note.ID); err != nil || !slices.Equal(f.dismissed, [][2]string{{id, note.ID}}) {
		t.Fatal(f.dismissed, err)
	}
	if err := e.DismissRelated(ctx, id, "aaaaaaaaaaaaaaaaaaaaaaaaaa"); !errors.Is(err, ErrNotThere) || len(f.dismissed) != 1 {
		t.Fatal(err)
	}

	if _, err := serveFlags(t, w.d1, nil).SetAIFlag(ctx, id, "lock"); !errors.Is(err, ErrNoReader) {
		t.Fatal(err)
	}
	must(0, w.a.devs.Revoke(w.d1.k.ID))
	if _, err := serveFlags(t, w.d1, f).SetAIFlag(ctx, id, "lock"); err == nil || f.locked[id] {
		t.Fatal("a revoked device was answered")
	}
	if everything(t, w.a.v, w.d1.v) != before {
		t.Fatal("a switch changed the notes")
	}
}

func trimNL(b []byte) []byte {
	for len(b) > 0 && (b[len(b)-1] == '\n' || b[len(b)-1] == '\r') {
		b = b[:len(b)-1]
	}
	return b
}
