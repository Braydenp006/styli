package web

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"styli/core/internal/crashlog"
)

func TestTheWindowOffersTheLastCrashOnce(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "desktop-crash-last.txt"), []byte("panic: the inkpot fell over"), 0o600); err != nil {
		t.Fatal(err)
	}
	e := newEnvDeps(t, nil, func(d *Deps) { d.Window = "wails://wails"; d.Crashes = crashlog.New(dir, "9.9") })
	e.cookie = ""
	if resp, b := e.req(t, "GET", "/api/window/crash", nil, "Host", "wails"); resp.StatusCode != 200 || !strings.Contains(string(b), "the inkpot fell over") {
		t.Fatalf("after a crash: %d %s", resp.StatusCode, b)
	}
	if resp, b := e.req(t, "DELETE", "/api/window/crash", map[string]any{}, "Host", "wails"); resp.StatusCode != 204 {
		t.Fatalf("clearing it: %d %s", resp.StatusCode, b)
	}
	if resp, b := e.req(t, "GET", "/api/window/crash", nil, "Host", "wails"); resp.StatusCode != 200 || strings.Contains(string(b), "inkpot") {
		t.Fatalf("once cleared: %d %s", resp.StatusCode, b)
	}
}

func TestABrowserNeverSeesACrashReport(t *testing.T) {
	e := newEnvDeps(t, nil, func(d *Deps) { d.Crashes = crashlog.New(t.TempDir(), "9.9") })
	if resp, _ := e.req(t, "GET", "/api/window/crash", nil); resp.StatusCode != 404 {
		t.Fatalf("a browser on the atrium: %d, want 404", resp.StatusCode)
	}
}
