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

type fakeRelater struct{ got []string }

func (f *fakeRelater) Related(id string) ([]aiqueue.Related, error) {
	f.got = append(f.got, id)
	return []aiqueue.Related{{ID: id, Reason: "same topic", Score: 0.9}}, nil
}
func (f *fakeRelater) LinkProgress() (int, error) { return 4, nil }

// A device asks the atrium for the related notes of a note: titles and reasons come back, nothing changes, and a revoked
// device or an atrium with no AI gets nowhere.
func TestRelatedIsAskedOfTheAtrium(t *testing.T) {
	withNotebooks(t)
	w := newWorld(t)
	note := must(w.d1.v.CreateNote("Ideas/a.md", []byte("x")))
	settle(t, w.a, w.devices()...)
	before := everything(t, w.a.v, w.d1.v)
	serve := func(r syncsrv.Relater) *Engine {
		key := must(devicekey.Load(t.TempDir()))
		ln := must(net.Listen("tcp", "127.0.0.1:0"))
		s := syncsrv.NewServer(syncsrv.Deps{Vault: w.a.v, Logf: t.Logf, Relater: r}, key, w.a.devs)
		go s.Serve(ln)
		t.Cleanup(func() { s.Shutdown(context.Background()) })
		return New(w.d1.v, nil, syncsrv.ClientTLS(w.d1.k, key.ID), ln.Addr().String(), t.Logf)
	}
	f := &fakeRelater{}
	b, err := serve(f).Related(context.Background(), note.ID)
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Related []struct{ ID, Title, Folder, Reason string }
		Waiting int
	}
	if err := json.Unmarshal(b, &got); err != nil || len(got.Related) != 1 || got.Related[0].Title != "a" || got.Related[0].Folder != "Ideas" || got.Related[0].Reason != "same topic" || got.Waiting != 4 {
		t.Fatalf("%s %v", b, err)
	}
	if _, err := serve(nil).Related(context.Background(), note.ID); !errors.Is(err, ErrNoReader) {
		t.Fatal(err)
	}
	if _, err := serve(f).Related(context.Background(), "aaaaaaaaaaaaaaaaaaaaaaaaaa"); !errors.Is(err, ErrNotThere) {
		t.Fatal(err)
	}
	must(0, w.a.devs.Revoke(w.d1.k.ID))
	if _, err := serve(f).Related(context.Background(), note.ID); err == nil || len(f.got) != 1 {
		t.Fatal("a revoked device was answered")
	}
	if everything(t, w.a.v, w.d1.v) != before {
		t.Fatal("asking changed something")
	}
}
