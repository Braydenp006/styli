package web

import (
	"encoding/json"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"styli/core/internal/background"
)

// newBackgroundEnv is the window's handler with the desktop app's background
// choices, an autostart folder of its own, and a count of Quit Styli.
func newBackgroundEnv(t *testing.T, signIn bool) (*tenv, *atomic.Int32) {
	t.Helper()
	quits := new(atomic.Int32)
	c := background.NewController(t.TempDir(), nil, func() { quits.Add(1) })
	if signIn {
		c = background.NewController(t.TempDir(), &background.Autostart{Dir: filepath.Join(t.TempDir(), "autostart"), Exe: "/opt/styli/styli-desktop", Vault: "/home/b/notes"}, func() { quits.Add(1) })
	}
	e := newEnvDeps(t, nil, func(d *Deps) { d.Window = "wails://wails"; d.Background = c })
	e.cookie = ""
	return e, quits
}

func TestWindowBackgroundChoices(t *testing.T) {
	e, _ := newBackgroundEnv(t, true)
	state := func(resp int, b []byte) background.State {
		t.Helper()
		var s background.State
		if resp != 200 || json.Unmarshal(b, &s) != nil {
			t.Fatalf("answer %d %s", resp, b)
		}
		return s
	}
	resp, b := e.req(t, "GET", "/api/window/background", nil, "Host", "wails")
	if s := state(resp.StatusCode, b); s.KeepRunning || s.OpenAtLogin || !s.OpenAtLoginSupported {
		t.Fatalf("fresh: %+v, want both off", s)
	}
	resp, b = e.req(t, "PUT", "/api/window/background", map[string]any{"keep_running": true}, "Host", "wails", "Origin", "wails://wails")
	if s := state(resp.StatusCode, b); !s.KeepRunning || s.OpenAtLogin {
		t.Fatalf("after keep running on: %+v", s)
	}
	resp, b = e.req(t, "PUT", "/api/window/background", map[string]any{"open_at_login": true}, "Host", "wails")
	if s := state(resp.StatusCode, b); !s.KeepRunning || !s.OpenAtLogin {
		t.Fatalf("after open at sign-in on: %+v (keep running must stay on)", s)
	}
	if resp, _ := e.req(t, "PUT", "/api/window/background", map[string]any{"keep_running": "yes"}, "Host", "wails"); resp.StatusCode != 400 {
		t.Fatalf("a bad value: %d, want 400", resp.StatusCode)
	}
	if resp, _ := e.req(t, "PUT", "/api/window/background", map[string]any{"keep_running": false}, "Host", "wails", "Origin", "https://evil.example.com"); resp.StatusCode != 403 {
		t.Fatalf("from another origin: %d, want 403", resp.StatusCode)
	}
}

func TestWindowBackgroundWithoutSignInSupport(t *testing.T) {
	e, _ := newBackgroundEnv(t, false)
	resp, b := e.req(t, "PUT", "/api/window/background", map[string]any{"open_at_login": true}, "Host", "wails")
	var got struct {
		Code string `json:"code"`
	}
	if resp.StatusCode != 400 || json.Unmarshal(b, &got) != nil || got.Code != "unsupported" {
		t.Fatalf("open at sign-in where it is not built: %d %s", resp.StatusCode, b)
	}
}

func TestWindowQuit(t *testing.T) {
	e, quits := newBackgroundEnv(t, false)
	if resp, _ := e.req(t, "POST", "/api/window/quit", nil, "Host", "wails", "Origin", "https://evil.example.com"); resp.StatusCode != 403 {
		t.Fatalf("quit from another origin: %d, want 403", resp.StatusCode)
	}
	if resp, b := e.req(t, "POST", "/api/window/quit", nil, "Host", "wails"); resp.StatusCode != 204 {
		t.Fatalf("quit: %d %s", resp.StatusCode, b)
	}
	for deadline := time.Now().Add(5 * time.Second); quits.Load() != 1; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("Quit Styli did not quit")
		}
	}
}

// The listener's handler, and a window with no background controller, have
// none of these routes: only the desktop window can quit the app.
func TestBackgroundRoutesAreWindowOnly(t *testing.T) {
	e := newEnv(t)
	for _, r := range [][2]string{{"GET", "/api/window/background"}, {"PUT", "/api/window/background"}, {"POST", "/api/window/quit"}} {
		if resp, _ := e.req(t, r[0], r[1], map[string]any{}); resp.StatusCode != 404 && resp.StatusCode != 405 {
			t.Errorf("%s %s on the listener: %d, want not found", r[0], r[1], resp.StatusCode)
		}
	}
	w := newWindowEnv(t, "wails://wails")
	if resp, _ := w.req(t, "POST", "/api/window/quit", nil, "Host", "wails"); resp.StatusCode != 404 && resp.StatusCode != 405 {
		t.Errorf("quit on a window with no controller: %d, want not found", resp.StatusCode)
	}
}
