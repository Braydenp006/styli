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
	"os/exec"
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
	"styli/core/internal/crashlog"
	"styli/core/internal/notesfolder"
	"styli/core/internal/notify"
	"styli/core/internal/pdftext"
	"styli/core/internal/settings"
	"styli/core/internal/update"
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
	pdftext.Main()
	log.SetFlags(0)
	vault := flag.String("vault", "", "the notes folder (it must exist); without it, the one chosen on the first start")
	hidden := flag.Bool("hidden", false, "start with the window hidden, if Styli keeps running with its window closed (opening at sign-in uses this)")
	clearPassword := flag.Bool("clear-password", false, "atrium only: remove the web password, for when it is forgotten (this also unlocks the window and turns atrium lock off)")
	finishUpdate := flag.Bool(update.FinishFlag, false, "used by Styli itself: watch over an update, and put the old version back if the new one doesn't start")
	flag.Parse()
	if *finishUpdate {
		if err := update.Finish(os.Stdin, log.Printf); err != nil {
			log.Fatalf("styli: update: %v", err)
		}
		return
	}
	// Opened from a menu or with a double click there is no --vault: open the folder chosen before, or ask for one.
	remembered := *vault == ""
	if remembered {
		dir, err := notesfolder.Remembered()
		if err != nil {
			log.Printf("styli: %v; asking for the notes folder", err)
		}
		if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
			if err := chooseFolder(dir); err != nil {
				log.Fatalf("styli: %v", err)
			}
			return
		}
		*vault = dir
	}
	if err := run(*vault, *hidden, *clearPassword, remembered); err != nil {
		log.Fatalf("styli: %v", err)
	}
}

// chooseFolder is the first start's window: it asks for the notes folder, then opens Styli again on it. A new start and
// not this one going on, because the window's one-copy lock is the folder's (see run) and is taken before a window opens.
// missing is the folder chosen before, if it has gone.
func chooseFolder(missing string) error {
	suggested, err := notesfolder.Suggested()
	if err != nil {
		return err
	}
	var wctx atomic.Pointer[context.Context]
	h := web.NewFolderSetup(web.FolderDeps{Window: windowOrigin(), Suggested: suggested, Missing: missing, Logf: log.Printf,
		PickFolder: folderDialog(&wctx, "Choose a folder for your notes"),
		Use: func(dir string) error {
			if err := notesfolder.Use(dir); err != nil {
				return err
			}
			return startAgain(&wctx)
		}})
	return wails.Run(&options.App{
		Title: "Styli", Width: defaultSize.W, Height: defaultSize.H, MinWidth: 480, MinHeight: 400,
		SingleInstanceLock: &options.SingleInstanceLock{UniqueId: "app.styli.desktop.first",
			OnSecondInstanceLaunch: func(options.SecondInstanceData) { showWindow(&wctx) }},
		AssetServer: &assetserver.Options{Handler: h},
		OnStartup:   func(c context.Context) { wctx.Store(&c) },
		Linux:       linuxOptions(),
	})
}

// startAgain opens Styli anew, without --vault, and closes this window once the new one has had time to open over it.
func startAgain(wctx *atomic.Pointer[context.Context]) error {
	cmd := exec.Command(programPath())
	if err := cmd.Start(); err != nil {
		log.Printf("styli: opening again: %v", err)
		return errors.New("Styli couldn't open again. Close this window and open Styli yourself.")
	}
	time.AfterFunc(time.Second, func() {
		if c := wctx.Load(); c != nil {
			wruntime.Quit(*c)
		}
	})
	return nil
}

func showWindow(wctx *atomic.Pointer[context.Context]) {
	if c := wctx.Load(); c != nil {
		wruntime.WindowShow(*c)
		wruntime.WindowUnminimise(*c)
	}
}

// folderDialog asks for a folder with the system's own dialog.
func folderDialog(wctx *atomic.Pointer[context.Context], title string) func() (string, error) {
	return func() (string, error) {
		c := wctx.Load()
		if c == nil {
			return "", errors.New("the window isn't up")
		}
		return wruntime.OpenDirectoryDialog(*c, wruntime.OpenDialogOptions{Title: title, CanCreateDirectories: true})
	}
}

// Wails turns the GPU off on Linux unless asked, and the editor crawls
// without it (measured with the spike, 2026-12-10).
func linuxOptions() *linux.Options {
	return &linux.Options{WebviewGpuPolicy: linux.WebviewGpuPolicyAlways, Icon: icon, ProgramName: "styli"}
}

// roleFile, in this computer's settings folder, says the person chose to make
// it the atrium ("atrium"), or the atrium that replaces one that is gone
// ("recover": it starts in recovery mode, which a second time changes
// nothing). A paired device needs none: its saved atrium says so.
const roleFile = "desktop-atrium"

// run opens the window on vault. remembered says it was chosen in the app, so setup may still change it.
func run(vault string, hidden, clearPassword, remembered bool) error {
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
	pickFolder := folderDialog(&wctx, "Choose a folder of notes")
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
	crashes := crashlog.New(configDir, version)
	var args []string // to open again on the same notes after an update
	if !remembered {
		args = []string{"--vault", vault}
	}
	updates, err := update.NewApp(version, programPath(), args, quit, log.Printf)
	if err != nil {
		log.Printf("styli: updates are off: %v", err)
	} else {
		go updates.Run(ctx)
	}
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
					if err := crashes.Start(); err != nil { // here the vault is ours: a second copy never gets this far
						log.Printf("styli: a crash will leave no report: %v", err)
					}
					current.Store(&h)
					appUp.Store(true)
					if updates != nil {
						updates.Started()
					}
					select { // a start after a handover finds the window up already
					case ready <- struct{}{}:
					default:
					}
				}, WindowOrigin: windowOrigin(), OpenURL: openURL, PickFolder: pickFolder,
				Background: bg, Crashes: crashes, Updates: updates, WindowLock: lock, SystemLockSupported: systemlock.Supported, ClearPassword: clearPassword,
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
		var changeFolder func() error
		if remembered {
			changeFolder = func() error {
				if err := notesfolder.Forget(); err != nil {
					return err
				}
				return startAgain(&wctx)
			}
		}
		h := web.NewSetup(web.SetupDeps{Window: windowOrigin(), Settings: set, ConfigDir: configDir, Vault: vault, Logf: log.Printf, ChangeFolder: changeFolder,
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
			UniqueId:               "app.styli.desktop." + background.InstanceID(vault),
			OnSecondInstanceLaunch: func(options.SecondInstanceData) { showWindow(&wctx) },
		},
		AssetServer: &assetserver.Options{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { (*current.Load()).ServeHTTP(w, r) })},
		OnStartup:   func(c context.Context) { wctx.Store(&c) },
		Linux:       linuxOptions(),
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

var defaultSize = windowSize{1280, 800}

// loadSize is the size the window last had, or defaultSize.
func loadSize(configDir string) windowSize {
	s := defaultSize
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
