package web

import (
	"context"
	"net"
	"testing"

	"styli/core/internal/devicekey"
	"styli/core/internal/devices"
	"styli/core/internal/maid"
	"styli/core/internal/syncdev"
	"styli/core/internal/syncsrv"
	"styli/core/internal/vault"
)

// A note cleared from this device is still on the atrium: its path entry is
// "not here" (found by ID, and by link), not "missing" and not "trash". Real
// atrium and engine, as in syncdev's tests; sample notes only.
func TestPathEntryForANoteNotOnThisDevice(t *testing.T) {
	e := newEnv(t)
	a := e.create(t, "ideas/a.md", "# A")
	b := e.create(t, "ideas/b.md", "# B")
	id := e.create(t, "paths/p.md", pathMarker+"# Path\n\n"+
		"1. [A](../ideas/a.md) <!-- styli:id="+a+" -->\n"+
		"1. [B](../ideas/b.md)\n") // no ID: found by its link

	root := t.TempDir()
	av := must(vault.Open(root))
	devs := must(devices.Open(root))
	akey := must(devicekey.Load(t.TempDir()))
	ln := must(net.Listen("tcp", "127.0.0.1:0"))
	srv := syncsrv.NewServer(syncsrv.Deps{Vault: av, Logf: t.Logf, Version: "test"}, akey, devs)
	go srv.Serve(ln)
	t.Cleanup(func() { srv.Shutdown(context.Background()) })
	dkey := must(devicekey.Load(t.TempDir()))
	must(0, devs.Add(dkey.ID, "Test device"))

	eng := syncdev.New(e.v, nil, syncsrv.ClientTLS(dkey, akey.ID), ln.Addr().String(), t.Logf)
	e.ts.Config.Handler = New(Deps{Vault: e.v, Store: e.st, Settings: e.set, Maid: maid.New(e.v, e.set, t.Logf), Logf: t.Logf, Addr: e.host, Browsers: e.br, Sync: eng})

	if err := eng.Sync(context.Background()); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{a, b} {
		if err := eng.Clear(context.Background(), n); err != nil {
			t.Fatal(err)
		}
	}
	for i, got := range entries(e.openPath(t, id)) {
		if got["state"] != entryNotHere {
			t.Fatalf("entry %d: %v", i, got)
		}
	}
}
