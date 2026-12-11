package syncdev

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"reflect"
	"testing"

	"styli/core/internal/aiqueue"
	"styli/core/internal/devicekey"
	"styli/core/internal/syncsrv"
)

type fakeOverviews struct {
	got [][]string
	err error
}

func (f *fakeOverviews) Overview(_ context.Context, ids []string) (string, string, error) {
	f.got = append(f.got, ids)
	return "Two notes on cells.", "0123456789abcdef", f.err
}

// A device asks the atrium's reader for an overview: the ids go in order, the text and tag come back, a locked note
// is refused by name, and an atrium with no reader says so.
func TestOverviewIsAskedOfTheAtrium(t *testing.T) {
	w := newWorld(t)
	serve := func(o syncsrv.Overviewer) *Engine {
		key := must(devicekey.Load(t.TempDir()))
		ln := must(net.Listen("tcp", "127.0.0.1:0"))
		deps := syncsrv.Deps{Vault: w.a.v, Logf: t.Logf}
		if o != nil {
			deps.Overviews = o
		}
		s := syncsrv.NewServer(deps, key, w.a.devs)
		go s.Serve(ln)
		t.Cleanup(func() { s.Shutdown(context.Background()) })
		return New(w.d1.v, nil, syncsrv.ClientTLS(w.d1.k, key.ID), ln.Addr().String(), t.Logf)
	}
	f := &fakeOverviews{}
	b, err := serve(f).Overview(context.Background(), []string{"b", "a"})
	var got struct{ Text, Made string }
	if err != nil || json.Unmarshal(b, &got) != nil || got.Text != "Two notes on cells." || got.Made != "0123456789abcdef" {
		t.Fatalf("%s %v", b, err)
	}
	if !reflect.DeepEqual(f.got, [][]string{{"b", "a"}}) {
		t.Fatalf("asked %v", f.got)
	}
	f.err = aiqueue.ErrLockedNote
	if _, err := serve(f).Overview(context.Background(), []string{"a"}); OverviewRefusal(err) != "locked" {
		t.Fatalf("locked: %v", err)
	}
	if _, err := serve(nil).Overview(context.Background(), []string{"a"}); !errors.Is(err, ErrNoReader) {
		t.Fatalf("no reader: %v", err)
	}
}
