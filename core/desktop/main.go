// Command styli-desktop is the desktop app: the web UI in a native window
// (Wails), with the Go core inside and its own copy of the vault. The window
// reaches the core in memory; no port is opened for it (see web.Deps.Window).
//
// It is a module of its own so the main styli binary stays free of cgo.
// Build on Linux with: go build -tags desktop,production,webkit2_41 .
package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"flag"
	"fmt"
	"html"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sync/atomic"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/linux"
	wruntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"styli/core/internal/app"
	"styli/core/internal/settings"
	"styli/core/internal/web"
)

// icon is the window's icon on Linux (made from design/logos with rsvg-convert).
//
//go:embed icon.png
var icon []byte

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

// roleFile, in this computer's settings folder, says the person chose to make
// it the atrium. A paired device needs none: its saved atrium says so.
const roleFile = "desktop-atrium"

func run(vault string) error {
	if fi, err := os.Stat(vault); err != nil || !fi.IsDir() {
		return fmt.Errorf("vault folder %q does not exist; create it first", vault)
	}
	configDir, err := settings.DeviceDir(vault)
	if err != nil {
		return err
	}
	set, err := settings.Open(vault, configDir)
	if err != nil {
		return err
	}
	_, statErr := os.Stat(filepath.Join(configDir, roleFile))
	setUp := set.Device().Atrium != nil || statErr == nil

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var wctx atomic.Pointer[context.Context] // Wails' own context, once the window is up
	openURL := func(u string) {
		if c := wctx.Load(); c != nil {
			wruntime.BrowserOpenURL(*c, u)
		}
	}
	// The window's handler: the setup screen at first if needed, then the app.
	var current atomic.Pointer[http.Handler]
	ready := make(chan struct{}, 1)
	done := make(chan error, 1)
	var started atomic.Bool
	startCore := func() {
		started.Store(true)
		go func() {
			err := app.Run(ctx, app.Config{Vault: vault, ConfigDir: configDir, Version: version, SyncAddr: app.DefaultSyncAddr, Logf: log.Printf,
				Window: func(h http.Handler) { current.Store(&h); ready <- struct{}{} }, WindowOrigin: windowOrigin(), OpenURL: openURL})
			if err != nil {
				log.Printf("styli: %v", err)
				if c := wctx.Load(); c != nil { // after setup the window is up: say why, then close
					wruntime.MessageDialog(*c, wruntime.MessageDialogOptions{Type: wruntime.ErrorDialog, Title: "Styli could not start", Message: err.Error()})
					wruntime.Quit(*c)
				}
			}
			done <- err
		}()
	}
	if setUp {
		startCore()
		// The window opens once the vault is scanned, so it never shows an empty list.
		select {
		case <-ready:
		case err := <-done:
			started.Store(false) // nothing left to wait for
			// Opened from a menu there is no terminal to read: say it in the window.
			h := errorPage(err)
			current.Store(&h)
		}
	} else {
		h := web.NewSetup(web.SetupDeps{Window: windowOrigin(), Settings: set, ConfigDir: configDir, Logf: log.Printf,
			Done: func(role string) {
				if role == "atrium" {
					if err := os.WriteFile(filepath.Join(configDir, roleFile), []byte("atrium\n"), 0o600); err != nil {
						log.Printf("styli: could not save the choice to be the atrium (it will be asked again): %v", err)
					}
				}
				startCore() // the page waits for the app's handler, then reloads into it
			}})
		current.Store(&h)
	}
	size := loadSize(configDir)
	err = wails.Run(&options.App{
		Title:     "Styli",
		Width:     size.W,
		Height:    size.H,
		MinWidth:  480,
		MinHeight: 400,
		OnBeforeClose: func(c context.Context) bool {
			if wruntime.WindowIsNormal(c) { // not maximised: that size would come back as a window that fills the screen
				w, h := wruntime.WindowGetSize(c)
				saveSize(configDir, windowSize{w, h})
			}
			return false
		},
		AssetServer: &assetserver.Options{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { (*current.Load()).ServeHTTP(w, r) })},
		OnStartup:   func(c context.Context) { wctx.Store(&c) },
		// Wails turns the GPU off on Linux unless asked, and the editor crawls
		// without it (measured with the spike, 2026-12-10).
		Linux: &linux.Options{WebviewGpuPolicy: linux.WebviewGpuPolicyAlways, Icon: icon, ProgramName: "styli"},
	})
	cancel() // the window is closed: stop syncing and shut the core down cleanly
	if started.Load() {
		if rerr := <-done; err == nil {
			err = rerr
		}
	}
	return err
}

// windowSize is the window's last size, kept in the settings folder.
type windowSize struct{ W, H int }

const sizeFile = "desktop-window.json"

// loadSize is the size the window last had, or 1280 by 800.
func loadSize(configDir string) windowSize {
	s := windowSize{1280, 800}
	b, err := os.ReadFile(filepath.Join(configDir, sizeFile))
	if err != nil {
		return s
	}
	var got windowSize
	if json.Unmarshal(b, &got) == nil && got.W >= 480 && got.H >= 400 && got.W <= 10000 && got.H <= 10000 {
		return got
	}
	return s // a damaged file only costs the size
}

func saveSize(configDir string, s windowSize) {
	b, _ := json.Marshal(s)
	if err := os.WriteFile(filepath.Join(configDir, sizeFile), b, 0o600); err != nil {
		log.Printf("styli: could not keep the window's size: %v", err)
	}
}

// errorPage is the window's page when the core could not start.
func errorPage(err error) http.Handler {
	page := `<!DOCTYPE html><html lang="en"><head><meta charset="utf-8"><title>Styli could not start</title>
<style>:root{color-scheme:light dark}body{font:16px system-ui,sans-serif;max-width:36em;margin:4em auto;padding:0 1em;line-height:1.5}</style></head>
<body><h1>Styli could not start</h1><p>` + html.EscapeString(err.Error()) + `</p><p>Close this window, fix that, and open Styli again.</p></body></html>`
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'")
		w.Write([]byte(page))
	})
}
