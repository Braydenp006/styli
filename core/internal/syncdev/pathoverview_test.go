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

func (f *fakeOverviews) PathOverview(_ context.Context, ids []string) (string, string, []string, error) {
	f.got = append(f.got, ids)
	return "The whole path.", "0123456789abcdef", []string{"x"}, f.err
}

// A device asks the atrium's reader for a path's overview: the stops go in order, and what comes back is the
// reader's; a refusal comes back by name, and an atrium with no reader says so.
func TestPathOverviewIsAskedOfTheAtrium(t *testing.T) {
	w := newWorld(t)
	serve := func(p syncsrv.PathOverviewer) *Engine {
		key := must(devicekey.Load(t.TempDir()))
		ln := must(net.Listen("tcp", "127.0.0.1:0"))
		deps := syncsrv.Deps{Vault: w.a.v, Logf: t.Logf}
		if p != nil {
			deps.PathOverviews = p
		}
		s := syncsrv.NewServer(deps, key, w.a.devs)
		go s.Serve(ln)
		t.Cleanup(func() { s.Shutdown(context.Background()) })
		return New(w.d1.v, nil, syncsrv.ClientTLS(w.d1.k, key.ID), ln.Addr().String(), t.Logf)
	}
	f := &fakeOverviews{}
	b, err := serve(f).PathOverview(context.Background(), []string{"b", "a"})
	var got struct {
		Text, Made string
		Skip       []string
	}
	if err != nil || json.Unmarshal(b, &got) != nil || got.Text != "The whole path." || got.Made != "0123456789abcdef" || !reflect.DeepEqual(got.Skip, []string{"x"}) {
		t.Fatalf("%s %v", b, err)
	}
	if !reflect.DeepEqual(f.got, [][]string{{"b", "a"}}) {
		t.Fatalf("asked %v", f.got)
	}
	f.err = aiqueue.ErrNothingToRead
	if _, err := serve(f).PathOverview(context.Background(), []string{"a"}); OverviewRefusal(err) != "nothing_to_read" {
		t.Fatalf("nothing to read: %v", err)
	}
	f.err = aiqueue.ErrNoText
	if _, err := serve(f).PathOverview(context.Background(), []string{"a"}); OverviewRefusal(err) != "no_text" {
		t.Fatalf("no text: %v", err)
	}
	if _, err := serve(nil).PathOverview(context.Background(), []string{"a"}); !errors.Is(err, ErrNoReader) {
		t.Fatalf("no reader: %v", err)
	}
}
