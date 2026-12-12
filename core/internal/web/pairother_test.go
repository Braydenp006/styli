package web

import (
	"context"
	"net"
	"strings"
	"testing"

	"styli/core/internal/devicekey"
	"styli/core/internal/devices"
	"styli/core/internal/maid"
	"styli/core/internal/pairing"
	"styli/core/internal/syncdev"
	"styli/core/internal/syncsrv"
	"styli/core/internal/vault"
)

// On a device (the desktop app paired with an atrium), the Devices card's pairing calls go on to the atrium, which
// allows them only with "Can pair new devices"; the device can never give the switch itself.
func TestPairingFromADevice(t *testing.T) {
	e := newEnv(t)
	root := t.TempDir()
	av := must(vault.Open(root))
	devs := must(devices.Open(root))
	atriumKey := must(devicekey.Load(t.TempDir()))
	p := pairing.NewAtrium(atriumKey.ID, devs)
	ln := must(net.Listen("tcp", "127.0.0.1:0"))
	srv := syncsrv.NewServer(syncsrv.Deps{Vault: av, Logf: t.Logf, Pairing: p}, atriumKey, devs)
	go srv.Serve(ln)
	t.Cleanup(func() { srv.Shutdown(context.Background()) })

	key := must(devicekey.Load(t.TempDir()))
	devs.Add(key.ID, "Laptop")
	eng := syncdev.New(e.v, nil, syncsrv.ClientTLS(key, atriumKey.ID), ln.Addr().String(), t.Logf)
	e.ts.Config.Handler = New(Deps{Vault: e.v, Store: e.st, Settings: e.set, Maid: maid.New(e.v, e.set, t.Logf), Logf: t.Logf, Addr: e.host, Sync: eng})

	if m := e.call(t, "GET", "/api/pairing", nil, 403); m["code"] != "not_admin" {
		t.Fatalf("without the switch: %v", m)
	}
	devs.SetAdmin(key.ID, true)
	m := e.call(t, "POST", "/api/pairing", nil, 200)
	if m["phase"] != "waiting" || len(strings.Split(m["words"].(string), "-")) != 4 {
		t.Fatalf("open: %v", m)
	}
	if p.Status().Words != m["words"] {
		t.Fatal("the words shown aren't the atrium's")
	}
	// Asking for the switch from a device changes nothing: the atrium gives it alone. (Nothing to approve yet.)
	if m := e.call(t, "POST", "/api/pairing/approve", map[string]any{"admin": true}, 200); m["phase"] != "waiting" {
		t.Fatalf("early approve: %v", m)
	}
	if m := e.call(t, "POST", "/api/pairing/cancel", nil, 200); m["phase"] != "cancelled" {
		t.Fatalf("cancel: %v", m)
	}

	// The atrium out of reach.
	srv.Shutdown(context.Background())
	if m := e.call(t, "GET", "/api/pairing", nil, 502); m["code"] != "unreachable" {
		t.Fatalf("unreachable: %v", m)
	}
}
