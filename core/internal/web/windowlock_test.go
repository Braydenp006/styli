package web

import (
	"encoding/json"
	"testing"

	"styli/core/internal/browsers"
	"styli/core/internal/windowlock"
)

type testWindowPassword struct{ l *browsers.List }

func (p testWindowPassword) HasPassword() bool { return p.l.HasPassword() }
func (p testWindowPassword) Check(pw string) error {
	return p.l.CheckPassword(browsers.ThisMachine, pw)
}

// newLockedWindowEnv is the atrium's window with atrium lock, and the
// atrium's password set.
func newLockedWindowEnv(t *testing.T) (*tenv, *windowlock.Lock) {
	t.Helper()
	lock := windowlock.Open(t.TempDir())
	e := newEnvDeps(t, nil, func(d *Deps) {
		d.Window, d.WindowLock, d.SystemLockSupported = "wails://wails", lock, true
		lock.Use(testWindowPassword{d.Browsers})
	})
	e.cookie = ""
	return e, lock
}

func TestALockedWindowRefusesEverythingButItsLockScreen(t *testing.T) {
	e, lock := newLockedWindowEnv(t)
	// No password yet: nothing locks.
	if resp, b := e.req(t, "POST", "/api/window/lock", map[string]any{}, "Host", "wails"); resp.StatusCode != 409 {
		t.Fatalf("lock with no password: %d %s", resp.StatusCode, b)
	}
	if resp, _ := e.req(t, "PUT", "/api/window/lock", map[string]any{"remote": true}, "Host", "wails"); resp.StatusCode != 409 {
		t.Fatalf("a switch on with no password: %d", resp.StatusCode)
	}
	e.req(t, "POST", "/api/password", map[string]string{"new": "correct horse"}, "Host", "wails")

	if resp, b := e.req(t, "POST", "/api/window/lock", map[string]any{}, "Host", "wails"); resp.StatusCode != 200 || !lock.Locked() {
		t.Fatalf("lock now: %d %s", resp.StatusCode, b)
	}
	for _, c := range []struct{ method, path string }{
		{"GET", "/api/folders"}, {"GET", "/api/session"}, {"POST", "/api/notes"}, {"GET", "/api/settings"},
		{"POST", "/api/password"}, {"PUT", "/api/window/lock"}, {"GET", "/api/window/background"},
	} {
		var body any
		if c.method != "GET" {
			body = map[string]any{}
		}
		if resp, _ := e.req(t, c.method, c.path, body, "Host", "wails"); resp.StatusCode != 423 {
			t.Errorf("%s %s while locked: %d, want 423", c.method, c.path, resp.StatusCode)
		}
	}
	// The page itself and the lock screen's state still load.
	if resp, _ := e.req(t, "GET", "/", nil, "Host", "wails"); resp.StatusCode != 200 {
		t.Errorf("the page while locked: %d", resp.StatusCode)
	}
	resp, b := e.req(t, "GET", "/api/window/lock", nil, "Host", "wails")
	var st map[string]any
	if resp.StatusCode != 200 || json.Unmarshal(b, &st) != nil || st["locked"] != true || st["available"] != true {
		t.Fatalf("state while locked: %d %s", resp.StatusCode, b)
	}

	if resp, _ := e.req(t, "POST", "/api/window/unlock", map[string]string{"password": "wrong one!"}, "Host", "wails"); resp.StatusCode != 400 || !lock.Locked() {
		t.Fatalf("a wrong password: %d", resp.StatusCode)
	}
	if resp, b := e.req(t, "POST", "/api/window/unlock", map[string]string{"password": "correct horse"}, "Host", "wails"); resp.StatusCode != 200 || lock.Locked() {
		t.Fatalf("unlock: %d %s", resp.StatusCode, b)
	}
	if resp, _ := e.req(t, "GET", "/api/folders", nil, "Host", "wails"); resp.StatusCode != 200 {
		t.Fatalf("after unlocking: %d", resp.StatusCode)
	}
}

func TestWrongPasswordsLockTheLockScreenOut(t *testing.T) {
	e, lock := newLockedWindowEnv(t)
	e.req(t, "POST", "/api/password", map[string]string{"new": "correct horse"}, "Host", "wails")
	lock.LockNow()
	for range browsers.MaxTries {
		e.req(t, "POST", "/api/window/unlock", map[string]string{"password": "wrong one!"}, "Host", "wails")
	}
	if resp, _ := e.req(t, "POST", "/api/window/unlock", map[string]string{"password": "correct horse"}, "Host", "wails"); resp.StatusCode != 429 || !lock.Locked() {
		t.Fatalf("after %d wrong tries: %d", browsers.MaxTries, resp.StatusCode)
	}
}

func TestWindowLockSwitches(t *testing.T) {
	e, lock := newLockedWindowEnv(t)
	e.req(t, "POST", "/api/password", map[string]string{"new": "correct horse"}, "Host", "wails")
	resp, b := e.req(t, "PUT", "/api/window/lock", map[string]any{"on_system_lock": true, "every": "month", "remote": true}, "Host", "wails")
	if resp.StatusCode != 200 {
		t.Fatalf("set: %d %s", resp.StatusCode, b)
	}
	if s := lock.State().Settings; !s.OnSystemLock || s.Every != "month" || !s.Remote {
		t.Fatalf("saved %+v", s)
	}
	if resp, _ := e.req(t, "PUT", "/api/window/lock", map[string]any{"every": "hourly"}, "Host", "wails"); resp.StatusCode != 400 {
		t.Fatalf("a bad timer: %d", resp.StatusCode)
	}
	// Removing the password unlocks and turns every switch off.
	lock.LockNow()
	e.br.ClearPassword()
	if resp, _ := e.req(t, "GET", "/api/folders", nil, "Host", "wails"); resp.StatusCode != 200 {
		t.Fatalf("locked with no password: %d", resp.StatusCode)
	}
	if s := lock.State().Settings; s != (windowlock.Settings{}) {
		t.Fatalf("switches left on: %+v", s)
	}
}

func TestTheLockRoutesAreWindowOnly(t *testing.T) {
	lock := windowlock.Open(t.TempDir())
	e := newEnvDeps(t, nil, func(d *Deps) { d.WindowLock = lock }) // the network listener's handler
	lock.Use(testWindowPassword{e.br})
	e.br.SetPassword(browsers.ThisMachine, "", "correct horse")
	lock.LockNow()
	for _, p := range []string{"/api/window/lock", "/api/window/unlock"} {
		if resp, _ := e.req(t, "POST", p, map[string]any{}); resp.StatusCode != 404 && resp.StatusCode != 405 {
			t.Errorf("POST %s on the listener: %d", p, resp.StatusCode)
		}
	}
	// A locked window never shuts the iPhone out.
	if resp, _ := e.req(t, "GET", "/api/folders", nil); resp.StatusCode != 200 {
		t.Fatalf("the listener while the window is locked: %d", resp.StatusCode)
	}
}
