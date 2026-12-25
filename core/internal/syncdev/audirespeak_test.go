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
	"styli/core/internal/speak"
	"styli/core/internal/syncsrv"
)

type fakeSpeaker struct {
	got syncsrv.SpeakRequest
	err error
}

func (f *fakeSpeaker) FillOut(context.Context, string, bool) (string, error) { return "", nil }
func (f *fakeSpeaker) AddSpoken(_ context.Context, id, words string, place speak.Place) (speak.Addition, error) {
	f.got = syncsrv.SpeakRequest{Note: id, Words: words, Place: place}
	return speak.Addition{Text: "- Milk\n", Items: []string{"Milk"}}, f.err
}

func TestWhatIsSpokenIsAskedOfTheAtrium(t *testing.T) {
	w := newWorld(t)
	serve := func(f syncsrv.AudireFiller) *Engine {
		key := must(devicekey.Load(t.TempDir()))
		ln := must(net.Listen("tcp", "127.0.0.1:0"))
		s := syncsrv.NewServer(syncsrv.Deps{Vault: w.a.v, Logf: t.Logf, Audire: f}, key, w.a.devs)
		go s.Serve(ln)
		t.Cleanup(func() { s.Shutdown(context.Background()) })
		return New(w.d1.v, nil, syncsrv.ClientTLS(w.d1.k, key.ID), ln.Addr().String(), t.Logf)
	}
	id := must(w.d1.v.CreateNote("Spoken.md", []byte("x"))).ID
	f := &fakeSpeaker{}
	want := syncsrv.SpeakRequest{Note: id, Words: "get \"milk\"", Place: speak.Place{List: true}}
	b, err := serve(f).AudireSpeak(context.Background(), id, want.Words, want.Place)
	var add speak.Addition
	if err != nil || json.Unmarshal(b, &add) != nil || !reflect.DeepEqual(add.Items, []string{"Milk"}) || f.got != want {
		t.Fatalf("%s %v, asked %+v", b, err, f.got)
	}
	f.err = aiqueue.ErrLockedNote
	if _, err := serve(f).AudireSpeak(context.Background(), id, "x", speak.Place{}); AudireRefusal(err) != "locked" {
		t.Fatal(err)
	}
	f.err = aiqueue.ErrNoReader
	if _, err := serve(f).AudireSpeak(context.Background(), id, "x", speak.Place{}); !errors.Is(err, ErrNoReader) {
		t.Fatal(err)
	}
	f.got = syncsrv.SpeakRequest{}
	if _, err := serve(f).AudireSpeak(context.Background(), "../x", "x", speak.Place{}); err == nil || f.got.Words != "" {
		t.Fatal("a bad note was asked about", err)
	}
}
