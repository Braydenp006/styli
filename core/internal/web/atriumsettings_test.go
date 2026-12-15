package web

import (
	"context"
	"errors"
	"net"
	"testing"

	"styli/core/internal/browsers"
	"styli/core/internal/devicekey"
	"styli/core/internal/devices"
	"styli/core/internal/maid"
	"styli/core/internal/settings"
	"styli/core/internal/syncdev"
	"styli/core/internal/syncsrv"
	"styli/core/internal/vault"
)

type samplePassword struct{}

func (samplePassword) HasPassword() bool { return true }
func (samplePassword) CheckPassword(_, pw string) error {
	if pw != "sample-pw" {
		return errors.New("wrong")
	}
	return nil
}

// The desktop app's Atrium sections are the atrium's own settings: the page sends its whole form, and only what was
// changed on it reaches the atrium, so another device's change made meanwhile stays. The atrium's password is asked for
// when it wants it, and with the atrium away the page shows the copy and saves nothing.
func TestTheDesktopAppChangesTheAtriumsSettings(t *testing.T) {
	e := newEnv(t)
	root := t.TempDir()
	av := must(vault.Open(root))
	devs := must(devices.Open(root))
	st := must(settings.Open(root, t.TempDir()))
	atriumKey := must(devicekey.Load(t.TempDir()))
	ln := must(net.Listen("tcp", "127.0.0.1:0"))
	srv := syncsrv.NewServer(syncsrv.Deps{Vault: av, Logf: t.Logf, Settings: st, Password: samplePassword{}}, atriumKey, devs)
	go srv.Serve(ln)
	t.Cleanup(func() { srv.Shutdown(context.Background()) })
	key := must(devicekey.Load(t.TempDir()))
	devs.Add(key.ID, "Laptop")
	eng := syncdev.New(e.v, nil, syncsrv.ClientTLS(key, atriumKey.ID), ln.Addr().String(), t.Logf)
	e.ts.Config.Handler = New(Deps{Vault: e.v, Store: e.st, Settings: e.set, Maid: maid.New(e.v, e.set, t.Logf), Logf: t.Logf, Addr: e.host, Sync: eng})

	page := e.call(t, "GET", "/api/settings", nil, 200)
	form := page["hub"].(map[string]any)
	// Meanwhile another device changes a different setting on the atrium.
	h := st.Hub()
	h.AI.LinkHour = 4
	must(0, st.SetHub(h))

	form["name"] = "Home"
	got := e.call(t, "PUT", "/api/settings/hub", form, 200)
	if a := st.Hub(); a.Name != "Home" || a.AI.LinkHour != 4 {
		t.Fatalf("on the atrium: name %q, link hour %d", a.Name, a.AI.LinkHour)
	}
	if got["hub"].(map[string]any)["name"] != "Home" || e.set.Hub().Name != "Home" {
		t.Fatalf("the page or the copy: %v", got["hub"])
	}

	h = st.Hub()
	h.DevicesNeedPassword = true
	must(0, st.SetHub(h))
	form = e.call(t, "GET", "/api/settings", nil, 200)["hub"].(map[string]any)
	form["name"] = "Asked"
	if m := e.call(t, "PUT", "/api/settings/hub", form, 403); m["code"] != "confirm_password" {
		t.Fatalf("before the password: %v", m)
	}
	e.call(t, "POST", "/api/confirm", map[string]any{"password": "nope"}, 403)
	e.call(t, "POST", "/api/confirm", map[string]any{"password": "sample-pw"}, 200)
	e.call(t, "PUT", "/api/settings/hub", form, 200)
	if st.Hub().Name != "Asked" {
		t.Fatal("not changed after the password")
	}

	srv.Shutdown(context.Background())
	if m := e.call(t, "GET", "/api/settings", nil, 200); m["atrium_offline"] != true || m["hub"].(map[string]any)["name"] != "Asked" {
		t.Fatalf("offline read: %v", m)
	}
	form["name"] = "Later"
	if m := e.call(t, "PUT", "/api/settings/hub", form, 503); m["code"] != "atrium_offline" {
		t.Fatalf("offline save: %v", m)
	}
}

func TestHubPatchHasOnlyWhatChanged(t *testing.T) {
	a := settings.DefaultHub()
	b := a
	b.AI.FilerOn = !a.AI.FilerOn
	b.Name = "x"
	p := must(hubPatch(a, b))
	if len(p) != 2 || p["name"] != "x" || p["ai"].(map[string]any)["filer_on"] != b.AI.FilerOn || len(p["ai"].(map[string]any)) != 1 {
		t.Fatalf("patch: %v", p)
	}
	// A switch turned off is left out of the JSON (omitempty), and still sent as off.
	a.AI.QuickNotesStay, b = true, a
	b.AI.QuickNotesStay = false
	if p := must(hubPatch(a, b)); p["ai"].(map[string]any)["quick_notes_stay"] != false {
		t.Fatalf("switched off: %v", p)
	}
	if p := must(hubPatch(a, a)); len(p) != 0 {
		t.Fatalf("no change: %v", p)
	}
}

// "Ask for the atrium's password first" can only be turned on while the atrium has a password.
func TestDevicesNeedAPasswordOnlyWithOne(t *testing.T) {
	e := newEnv(t)
	if m := e.call(t, "PUT", "/api/settings/hub", map[string]any{"devices_need_password": true}, 400); m["code"] != "no_password" {
		t.Fatalf("with no password: %v", m)
	}
	must(0, e.br.SetPassword(browsers.ThisMachine, "", "correct horse"))
	e.call(t, "POST", "/api/confirm", map[string]any{"password": "correct horse"}, 200)
	e.call(t, "PUT", "/api/settings/hub", map[string]any{"devices_need_password": true}, 200)
	if !e.set.Hub().DevicesNeedPassword {
		t.Fatal("not on")
	}
	e.call(t, "PUT", "/api/settings/hub", map[string]any{"devices_need_password": false}, 200)
	if e.set.Hub().DevicesNeedPassword {
		t.Fatal("not off")
	}
}
