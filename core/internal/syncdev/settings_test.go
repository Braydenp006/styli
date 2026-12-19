package syncdev

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"testing"

	"styli/core/internal/devicekey"
	"styli/core/internal/settings"
	"styli/core/internal/syncsrv"
)

// A device reads and changes the atrium's settings; a setting for the web page alone, a bad value and an atrium that
// can't be reached come back as errors, and nothing is kept to be sent later.
func TestAtriumSettingsFromADevice(t *testing.T) {
	w := newWorld(t)
	st := must(settings.Open(w.a.v.Root(), t.TempDir()))
	key := must(devicekey.Load(t.TempDir()))
	ln := must(net.Listen("tcp", "127.0.0.1:0"))
	s := syncsrv.NewServer(syncsrv.Deps{Vault: w.a.v, Logf: t.Logf, Settings: st}, key, w.a.devs)
	go s.Serve(ln)
	e := New(w.d1.v, nil, syncsrv.ClientTLS(w.d1.k, key.ID), ln.Addr().String(), t.Logf)
	ctx := context.Background()

	b, err := e.SetAtriumSettings(ctx, []byte(`{"ai":{"filer_on":true}}`))
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Hub settings.Hub `json:"hub"`
	}
	if err := json.Unmarshal(b, &got); err != nil || !got.Hub.AI.FilerOn || !st.Hub().AI.FilerOn {
		t.Fatalf("filer not on: %v %s", err, b)
	}
	if _, err := e.SetAtriumSettings(ctx, []byte(`{"signin_per_address":true}`)); !errors.Is(err, ErrWebOnly) {
		t.Fatalf("web-only setting: %v", err)
	}
	if _, err := e.SetAtriumSettings(ctx, []byte(`{"ai":{"link_hour":99}}`)); err == nil || errors.Is(err, ErrUnreachable) {
		t.Fatalf("bad value: %v", err)
	}
	if _, err := e.SetAtriumReaderKey(ctx, "linking", "k1"); err == nil || st.Hub().AI.Linking.APIKey != "" {
		t.Fatalf("reader key (the AI is local only, so none is taken): %v", err)
	}

	s.Shutdown(ctx)
	if _, err := e.SetAtriumSettings(ctx, []byte(`{"name":"Offline"}`)); !errors.Is(err, ErrUnreachable) {
		t.Fatalf("offline: %v", err)
	}
	if st.Hub().Name == "Offline" {
		t.Fatal("a change made offline reached the atrium")
	}
}
