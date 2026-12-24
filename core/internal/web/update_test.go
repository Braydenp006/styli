package web

import (
	"strings"
	"testing"

	"styli/core/internal/recorder"
	"styli/core/internal/update"
)

func newUpdates(t *testing.T) *update.App {
	t.Helper()
	for _, k := range []string{"XDG_CONFIG_HOME", "HOME", "AppData"} { // where each system keeps the updater's state
		t.Setenv(k, t.TempDir())
	}
	u, err := update.NewApp("0.2.1", "styli-desktop", nil, func() { t.Error("the app was closed") }, t.Logf)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func TestTheWindowFollowsUpdates(t *testing.T) {
	u := newUpdates(t)
	e := newEnvDeps(t, nil, func(d *Deps) { d.Window = "wails://wails"; d.Updates = u })
	e.cookie = ""
	if resp, b := e.req(t, "GET", "/api/window/update", nil, "Host", "wails"); resp.StatusCode != 200 || !strings.Contains(string(b), `"version":"0.2.1"`) {
		t.Fatalf("the state: %d %s", resp.StatusCode, b)
	}
	if resp, b := e.req(t, "PUT", "/api/window/update", map[string]any{"auto": false}, "Host", "wails"); resp.StatusCode != 200 || !strings.Contains(string(b), `"auto":false`) {
		t.Fatalf("turning the checks off: %d %s", resp.StatusCode, b)
	}
	if resp, b := e.req(t, "POST", "/api/window/update/install", map[string]any{}, "Host", "wails"); resp.StatusCode != 409 {
		t.Fatalf("installing with nothing newer: %d %s", resp.StatusCode, b)
	}
}

func TestABrowserNeverUpdatesTheApp(t *testing.T) {
	u := newUpdates(t)
	e := newEnvDeps(t, nil, func(d *Deps) { d.Updates = u })
	for _, r := range [][2]string{{"GET", ""}, {"PUT", ""}, {"POST", "/check"}, {"POST", "/offered"}, {"POST", "/install"}} {
		if resp, _ := e.req(t, r[0], "/api/window/update"+r[1], map[string]any{}); resp.StatusCode != 404 && resp.StatusCode != 405 {
			t.Errorf("a browser on the atrium, %s %s: %d, want 404", r[0], r[1], resp.StatusCode)
		}
	}
}

func TestAnUpdateWaitsForARecording(t *testing.T) {
	for name, c := range map[string]struct {
		st    recorder.Status
		waits bool
	}{
		"nothing":           {recorder.Status{}, false},
		"recording":         {recorder.Status{Live: &recorder.Live{}}, true},
		"writing down":      {recorder.Status{Jobs: []recorder.Job{{}}}, true},
		"a job that failed": {recorder.Status{Jobs: []recorder.Job{{Error: "no model"}}}, false},
	} {
		if err := recordingIn(c.st); (err != nil) != c.waits {
			t.Errorf("%s: %v", name, err)
		}
	}
}
