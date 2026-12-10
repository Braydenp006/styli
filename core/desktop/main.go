// Command styli-desktop is the desktop app: the web UI in a native window
// (Wails), with the Go core inside and its own copy of the vault. The window
// reaches the core in memory; no port is opened for it (see web.Deps.Window).
//
// It is a module of its own so the main styli binary stays free of cgo.
// Build on Linux with: go build -tags desktop,production,webkit2_41 .
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"runtime"
	"sync/atomic"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/linux"
	wruntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"styli/core/internal/app"
)

// version is set at build time (-ldflags "-X main.version=…").
var version = "dev"

// windowOrigin is where Wails serves the window's page from: its own scheme
// on Linux and macOS, a name WebView2 keeps in the app on Windows.
func windowOrigin() string {
	if runtime.GOOS == "windows" {
		return "http://wails.localhost"
	}
	return "wails://wails"
}

func main() {
	log.SetFlags(0)
	vault := flag.String("vault", "", "the notes folder (it must exist)")
	flag.Parse()
	if *vault == "" {
		fmt.Fprintln(os.Stderr, "usage: styli-desktop --vault DIR")
		os.Exit(2)
	}
	if err := run(*vault); err != nil {
		log.Fatalf("styli: %v", err)
	}
}

func run(vault string) error {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	handler := make(chan http.Handler, 1)
	done := make(chan error, 1)
	var wctx atomic.Pointer[context.Context] // Wails' own context, once the window is up
	openURL := func(u string) {
		if c := wctx.Load(); c != nil {
			wruntime.BrowserOpenURL(*c, u)
		}
	}
	go func() {
		done <- app.Run(ctx, app.Config{Vault: vault, Version: version, SyncAddr: app.DefaultSyncAddr, Logf: log.Printf,
			Window: func(h http.Handler) { handler <- h }, WindowOrigin: windowOrigin(), OpenURL: openURL})
	}()
	// The window opens once the vault is scanned, so it never shows an empty list.
	var h http.Handler
	select {
	case h = <-handler:
	case err := <-done:
		return err
	}
	err := wails.Run(&options.App{
		Title:       "Styli",
		Width:       1280,
		Height:      800,
		AssetServer: &assetserver.Options{Handler: h},
		OnStartup:   func(c context.Context) { wctx.Store(&c) },
		// Wails turns the GPU off on Linux unless asked, and the editor crawls
		// without it (measured with the spike, 2026-12-10).
		Linux: &linux.Options{WebviewGpuPolicy: linux.WebviewGpuPolicyAlways},
	})
	cancel() // the window is closed: stop syncing and shut the core down cleanly
	if rerr := <-done; err == nil {
		err = rerr
	}
	return err
}
