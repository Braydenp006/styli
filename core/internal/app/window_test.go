package app

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"styli/core/internal/vaultlock"
)

// The desktop app's window gets its handler in memory and the web UI opens no
// port; the window needs no sign-in, even on an atrium.
func TestTheWindowGetsItsHandlerAndNoPortOpens(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	got := make(chan http.Handler, 1)
	readyAddr := make(chan string, 1)
	done := make(chan error, 1)
	var mu sync.Mutex
	var logs strings.Builder
	go func() {
		done <- Run(ctx, Config{Vault: t.TempDir(), DataDir: t.TempDir(), ConfigDir: t.TempDir(),
			Logf:   func(f string, a ...any) { t.Logf(f, a...); mu.Lock(); logs.WriteString(f + "\n"); mu.Unlock() },
			Window: func(h http.Handler) { got <- h }, WindowOrigin: "wails://wails",
			Ready: func(addr string) { readyAddr <- addr }})
	}()
	var h http.Handler
	select {
	case h = <-got:
	case err := <-done:
		t.Fatalf("Run: %v", err)
	case <-time.After(10 * time.Second):
		t.Fatal("no handler")
	}
	if a := <-readyAddr; a != "" {
		t.Errorf("listening on %q, want no port", a)
	}
	r := httptest.NewRequest("POST", "wails://wails/api/notes", strings.NewReader(`{"path":"a.md","text":"hi"}`))
	r.Host = "wails"
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Origin", "wails://wails")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 201 {
		t.Fatalf("POST from the window: %d %s", w.Code, w.Body)
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if strings.Contains(logs.String(), "open this link") {
		t.Error("printed a sign-in link with no web page to open it on")
	}
}

// Without a port to clash on, the vault lock is what keeps a second copy (the
// desktop app beside styli serve) from writing the same vault.
func TestASecondCopyOnTheSameVaultIsRefused(t *testing.T) {
	vault := t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	got := make(chan http.Handler, 1)
	done := make(chan error, 1)
	go func() {
		done <- Run(ctx, Config{Vault: vault, DataDir: t.TempDir(), ConfigDir: t.TempDir(), Logf: t.Logf,
			Window: func(h http.Handler) { got <- h }, WindowOrigin: "wails://wails"})
	}()
	select {
	case <-got:
	case err := <-done:
		t.Fatalf("first copy: %v", err)
	}
	err := Run(context.Background(), Config{Vault: vault, DataDir: t.TempDir(), ConfigDir: t.TempDir(), Logf: t.Logf,
		Window: func(http.Handler) { t.Error("the second copy got a window") }, WindowOrigin: "wails://wails"})
	if !errors.Is(err, vaultlock.ErrHeld) {
		t.Fatalf("second copy: %v, want ErrHeld", err)
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	// Closed cleanly, so the vault opens again.
	ctx2, cancel2 := context.WithCancel(context.Background())
	go func() {
		done <- Run(ctx2, Config{Vault: vault, DataDir: t.TempDir(), ConfigDir: t.TempDir(), Logf: t.Logf,
			Window: func(h http.Handler) { got <- h }, WindowOrigin: "wails://wails"})
	}()
	select {
	case <-got:
	case err := <-done:
		t.Fatalf("reopening: %v", err)
	}
	cancel2()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
