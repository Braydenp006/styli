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
	"errors"
	"flag"
	"fmt"
	"html"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/linux"
	wruntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"styli/core/internal/app"
	"styli/core/internal/background"
	"styli/core/internal/notify"
	"styli/core/internal/settings"
	"styli/core/internal/web"
	"styli/core/internal/windowlock"

	"styli/core/desktop/systemlock"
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
	hidden := flag.Bool("hidden", false, "start with the window hidden, if Styli keeps running with its window closed (opening at sign-in uses this)")
	clearPassword := flag.Bool("clear-password", false, "atrium only: remove the web password, for when it is forgotten (this also unlocks the window and turns atrium lock off)")
	flag.Parse()
	if *vault == "" {
		fmt.Fprintln(os.Stderr, "usage: styli-desktop --vault DIR [--hidden] [--clear-password]")
		os.Exit(2)
	}
	if err := run(*vault, *hidden, *clearPassword); err != nil {
		log.Fatalf("styli: %v", err)
	}
}

// roleFile, in this computer's settings folder, says the person chose to make
// it the atrium ("atrium"), or the atrium that replaces one that is gone
// ("recover": it starts in recovery mode, which a second time changes
// nothing). A paired device needs none: its saved atrium says so.
const roleFile = "desktop-atrium"

func run(vault string, hidden, clearPassword bool) error {
	if fi, err := os.Stat(vault); err != nil || !fi.IsDir() {
		return fmt.Errorf("vault folder %q does not exist; create it first", vault)
	}
	if abs, err := filepath.Abs(vault); err == nil {
		vault = abs // the autostart entry and the one-copy check need the full path
	}
	configDir, err := settings.DeviceDir(vault)
	if err != nil {
		return err
	}
	set, err := settings.Open(vault, configDir)
	if err != nil {
		return err
	}
	role, statErr := os.ReadFile(filepath.Join(configDir, roleFile))
	setUp := set.Device().Atrium != nil || statErr == nil
	recoverHere := strings.TrimSpace(string(role)) == "recover"
	saveRole := func(r string) error {
		return os.WriteFile(filepath.Join(configDir, roleFile), []byte(r+"\n"), 0o600)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var wctx atomic.Pointer[context.Context] // Wails' own context, once the window is up
	openURL := func(u string) {
		if c := wctx.Load(); c != nil {
			wruntime.BrowserOpenURL(*c, u)
		}
	}
	pickFolder := func() (string, error) {
		c := wctx.Load()
		if c == nil {
			return "", errors.New("the window isn't up")
		}
		return wruntime.OpenDirectoryDialog(*c, wruntime.OpenDialogOptions{Title: "Choose a folder of notes"})
	}
	// quitting is set before the app closes on purpose (Quit Styli, or the
	// core failing), so closing the window then really quits, never hides.
	var quitting atomic.Bool
	quit := func() {
		quitting.Store(true)
		if c := wctx.Load(); c != nil {
			wruntime.Quit(*c)
		}
	}
	// Wails sends a request to stop from outside (Ctrl+C, or the SIGTERM a
	// shutdown or sign-out sends) through OnBeforeClose, like the close
	// button, which would only hide the window: such a request always quits.
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-sigs
		quitting.Store(true)
		if c := wctx.Load(); c != nil {
			wruntime.Quit(*c)
			return
		}
		os.Exit(1) // no window yet: stop, as the signal did before the app caught it
	}()
	bg := background.ForThisSystem(configDir, programPath(), vault, quit)
	// Atrium lock: the window behind the atrium's password (the core gives the
	// lock the password; on a device it stays unused). The page hears of a
	// lock at once, without waiting for its next call.
	lock := windowlock.Open(configDir)
	lock.OnChange(func(locked bool) {
		if c := wctx.Load(); c != nil && locked {
			wruntime.WindowExecJS(*c, `window.dispatchEvent(new CustomEvent("styli:window-locked"))`)
		}
	})
	if systemlock.Supported {
		if err := systemlock.Watch(ctx, func() {
			if err := lock.SystemLocked(); err != nil {
				log.Printf("styli: locking the window: %v", err)
			}
		}); err != nil {
			log.Printf("styli: %v; the window will not lock with the computer", err)
		}
	}
	go lockOnTimer(ctx, lock)
	go notifyLoop(ctx, vault, configDir)
	var appUp atomic.Bool // the notes are on screen, not setup or the error page
	// The window's handler: the setup screen at first if needed, then the app.
	var current atomic.Pointer[http.Handler]
	ready := make(chan struct{}, 1)
	done := make(chan error, 1)
	var started atomic.Bool
	startCore := func() {
		started.Store(true)
		go func() {
			cfg := app.Config{Vault: vault, ConfigDir: configDir, Version: version, SyncAddr: app.DefaultSyncAddr, Logf: log.Printf,
				Window: func(h http.Handler) {
					current.Store(&h)
					appUp.Store(true)
					select { // a start after a handover finds the window up already
					case ready <- struct{}{}:
					default:
					}
				}, WindowOrigin: windowOrigin(), OpenURL: openURL, PickFolder: pickFolder,
				Background: bg, WindowLock: lock, SystemLockSupported: systemlock.Supported, ClearPassword: clearPassword,
				// The atrium moved to this computer: it is the atrium from now on.
				BecameAtrium: func() error { return saveRole("atrium") },
				// My atrium is gone: this computer replaces it.
				RecoverHere: func() error { return saveRole("recover") },
				Recover:     recoverHere}
			err := app.Run(ctx, cfg)
			for errors.Is(err, app.ErrBecameAtrium) || errors.Is(err, app.ErrRecoverHere) {
				log.Printf("styli: %v", err)
				cfg.Recover = cfg.Recover || errors.Is(err, app.ErrRecoverHere)
				err = app.Run(ctx, cfg)
			}
			if err != nil {
				log.Printf("styli: %v", err)
				if c := wctx.Load(); c != nil { // after setup the window is up: say why, then close
					appUp.Store(false)
					wruntime.WindowShow(*c) // it may be hidden: the person has to see why it stops
					wruntime.MessageDialog(*c, wruntime.MessageDialogOptions{Type: wruntime.ErrorDialog, Title: "Styli could not start", Message: err.Error()})
					quit()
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
		h := web.NewSetup(web.SetupDeps{Window: windowOrigin(), Settings: set, ConfigDir: configDir, Vault: vault, Logf: log.Printf,
			Done: func(role string) {
				if role == "atrium" || role == "recover" {
					if err := saveRole(role); err != nil {
						log.Printf("styli: could not save the choice to be the atrium (it will be asked again): %v", err)
					}
					recoverHere = role == "recover"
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
		// Opened at sign-in, the window stays hidden if Styli keeps running
		// with it closed; never during setup or on the error page.
		StartHidden: hidden && appUp.Load() && bg.KeepRunning(),
		OnBeforeClose: func(c context.Context) bool {
			if wruntime.WindowIsNormal(c) { // not maximised: that size would come back as a window that fills the screen
				w, h := wruntime.WindowGetSize(c)
				saveSize(configDir, windowSize{w, h})
			}
			// Keep running: closing only hides the window, and the core
			// goes on syncing (or, on an atrium, serving its devices).
			if !quitting.Load() && appUp.Load() && bg.KeepRunning() {
				wruntime.WindowHide(c)
				return true
			}
			return false
		},
		// One copy per vault: opening Styli again shows the running copy's
		// window, hidden or not, and the second copy leaves before its window
		// opens (its core has already been refused by the vault lock).
		SingleInstanceLock: &options.SingleInstanceLock{
			UniqueId: "app.styli.desktop." + background.InstanceID(vault),
			OnSecondInstanceLaunch: func(options.SecondInstanceData) {
				if c := wctx.Load(); c != nil {
					wruntime.WindowShow(*c)
					wruntime.WindowUnminimise(*c)
				}
			},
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

// lockOnTimer locks the window when atrium lock's timer is due, so it locks
// even if nothing is touched. It looks every minute: the timer counts in days.
func lockOnTimer(ctx context.Context, lock *windowlock.Lock) {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if due := lock.NextTimer(); !due.IsZero() && !time.Now().Before(due) {
				lock.Locked() // locks it, and tells the page
			}
		}
	}
}

// notifyLoop checks the paired atrium's activity feed in the background and
// shows desktop system notifications for new events (docs/NOTIFICATIONS.md).
// On an atrium (not paired as a device), notify.CheckAndSend is a no-op.
func notifyLoop(ctx context.Context, vault, configDir string) {
	// Wait briefly after startup so setup/initial sync can settle first.
	select {
	case <-ctx.Done():
		return
	case <-time.After(30 * time.Second):
	}
	_ = notify.CheckAndSend(ctx, vault, configDir)
	t := time.NewTicker(2 * time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if err := notify.CheckAndSend(ctx, vault, configDir); err != nil {
				log.Printf("styli: notifications check: %v", err)
			}
		}
	}
}

// programPath is what the autostart entry starts: the AppImage itself when run
// from one (the program inside sits in a folder that changes every run), or
// this program.
func programPath() string {
	if p := os.Getenv("APPIMAGE"); filepath.IsAbs(p) {
		return p
	}
	if p, err := os.Executable(); err == nil {
		if r, err := filepath.EvalSymlinks(p); err == nil {
			return r
		}
		return p
	}
	return ""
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
