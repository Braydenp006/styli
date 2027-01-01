// Package app wires the pieces into a running atrium: vault, settings, search
// index, file watcher, maid and the HTTP API.
package app

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"styli/core/internal/activity"
	"styli/core/internal/background"
	"styli/core/internal/crashlog"
	"styli/core/internal/update"
	"sync"
	"time"

	"styli/core/internal/aiqueue"
	"styli/core/internal/atomicfile"
	"styli/core/internal/browsers"
	"styli/core/internal/devicekey"
	"styli/core/internal/devices"
	"styli/core/internal/discovery"
	"styli/core/internal/handover"
	"styli/core/internal/maid"
	"styli/core/internal/pairing"
	"styli/core/internal/push"
	"styli/core/internal/recorder"
	"styli/core/internal/recovery"
	"styli/core/internal/settings"
	"styli/core/internal/store"
	"styli/core/internal/syncdev"
	"styli/core/internal/syncsrv"
	"styli/core/internal/vault"
	"styli/core/internal/vaultlock"
	"styli/core/internal/watch"
	"styli/core/internal/web"
	"styli/core/internal/webtls"
	"styli/core/internal/windowlock"
)

// DefaultAddr is where the atrium listens unless told otherwise.
const DefaultAddr = "127.0.0.1:7878"

// DefaultSyncAddr is where an atrium listens for its devices unless told otherwise.
const DefaultSyncAddr = ":7879"

// SigninLinkFile is where the first sign-in link is saved, in the config folder, when there is no terminal to print it on.
const SigninLinkFile = "signin-link.txt"

// Config says what to run.
type Config struct {
	Vault      string // the notes folder; it must already exist
	Addr       string // loopback only until login exists; default DefaultAddr
	SyncAddr   string // where devices sync, behind mutual TLS; "" means no sync listener. A device opens none.
	NoAnnounce bool   // do not announce the atrium on the local network (mDNS)
	DataDir    string // search index; default: the user cache folder
	ConfigDir  string // this device's settings; default: the user config folder
	Logf       func(string, ...any)
	Version    string            // shown on the dashboard
	Ready      func(addr string) // called once the atrium is listening
	// NewBrowserLink prints a one-time sign-in link at start even when some
	// browser is already trusted (one is always printed when none is).
	NewBrowserLink bool
	// LinkTerminal, if set, is the terminal the first sign-in link is printed on. Otherwise the link is never logged
	// (logs are often kept or shared): it is saved to SigninLinkFile in the config folder, readable only by this
	// user, and the log says where.
	LinkTerminal io.Writer
	// ClearPassword removes the atrium's web password, for when it is
	// forgotten: having this machine is the proof.
	ClearPassword bool
	// BrowserLink, if set, is also given that link (tests sign in with it).
	BrowserLink func(url string)
	// HTTPS for the web UI, needed to listen beyond loopback. Without
	// TLSCert/TLSKey the atrium uses its own certificate authority.
	TLSCert, TLSKey string
	WebNames        []string // more names phones reach the atrium by (a VPN name); the first is used in links
	NewCA           bool     // replace the atrium's certificate authority (every phone installs the new one)
	// Window, if set, runs the desktop app: it is given the window's own
	// handler once the vault is scanned, for WindowOrigin (see web.Deps.Window).
	// The web UI then opens no port, unless Addr is given: an atrium on the
	// network, for its phones.
	Window       func(http.Handler)
	WindowOrigin string
	OpenURL      func(string)           // opens a link from a note in the system browser (the window only)
	PickFolder   func() (string, error) // asks for a folder with the system's own dialog ("" if closed; the window only)
	// Background, with Window, is the desktop app's keep-running and
	// open-at-sign-in choices and its Quit Styli (see web.Deps.Background).
	Background *background.Controller
	// Crashes, with Window, is the report of the desktop app's last crash.
	Crashes *crashlog.Log
	// Updates, with Window, brings the desktop app up to date.
	Updates *update.App
	// WindowLock, with Window, is atrium lock (see web.Deps.WindowLock). It
	// is given the atrium's password here; on a device it stays unused.
	// SystemLockSupported says the desktop app can tell when the computer locks.
	WindowLock          *windowlock.Lock
	SystemLockSupported bool
	// Recover starts this machine as an atrium that replaces one that is gone,
	// from whatever the vault folder holds (see prepareRecovery). It needs a
	// sync address.
	Recover bool
	// BecameAtrium, if set, is called when this machine takes over as the
	// atrium from another (see handover.go), before Run carries on as one:
	// the desktop app records that it is the atrium now.
	BecameAtrium func() error
	// RecoverHere, if set, lets a device's page make this computer the atrium
	// that replaces one that is gone ("My atrium is gone"): it records the
	// choice, and Run returns ErrRecoverHere so the app starts again with
	// Recover. The desktop app sets it.
	RecoverHere func() error
	// OpenVault, if set, is an already-open vault (with its Keeper attached)
	// used by an Android tablet running in atrium mode instead of opening a
	// second Vault over the same folder (docs/ANDROID-ATRIUM.md).
	OpenVault *vault.Vault
	// OpenSettings, given with OpenVault, is the embedded host's own settings: one copy, so neither undoes the other's
	// saves.
	OpenSettings *settings.Store
	// NoWeb skips starting the web UI listener (Android atrium mode has no web UI).
	NoWeb bool
	// AtriumReady, if set, is called once the atrium's sync server is listening,
	// giving an embedded caller (Android) direct access to pairing and devices.
	AtriumReady func(AtriumHandles)
}

// AtriumHandles exposes the running atrium's pairing, devices, and actual sync
// address to an embedded host (such as the Android app in atrium mode).
type AtriumHandles struct {
	SyncAddr string
	Pairing  *pairing.Atrium
	Devices  *devices.List
	Activity *activity.Log
}

// windowPassword is the atrium's password for the window's lock, with the
// window's own lock-out count.
type windowPassword struct{ l *browsers.List }

func (p windowPassword) HasPassword() bool { return p.l.HasPassword() }
func (p windowPassword) Check(pw string) error {
	return p.l.CheckPassword(browsers.ThisMachine, pw)
}

// CheckAddr checks a listen address and says whether it is this machine only
// (loopback). Anything else is the network, which only an atrium may listen
// on, and only with HTTPS (see Run). It must be an IP address (0.0.0.0 or ::
// for every interface), or localhost.
func CheckAddr(addr string) (loopback bool, err error) {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return false, fmt.Errorf("bad address %q: %w", addr, err)
	}
	if host == "localhost" {
		return true, nil
	}
	if host == "" {
		return false, nil // every interface
	}
	ip := net.ParseIP(strings.Trim(host, "[]"))
	if ip == nil {
		return false, fmt.Errorf("bad address %q: use an IP address, such as 127.0.0.1 for this machine only or 0.0.0.0 for the network", addr)
	}
	return ip.IsLoopback(), nil
}

// Run starts the atrium and blocks until ctx ends, then shuts down cleanly.
func Run(parent context.Context, cfg Config) error {
	if cfg.Logf == nil {
		cfg.Logf = log.Printf
	}
	listen := !cfg.NoWeb && (cfg.Window == nil || cfg.Addr != "") // the window reaches its handler in memory
	if cfg.Addr == "" {
		cfg.Addr = DefaultAddr
	}
	loopback, aerr := CheckAddr(cfg.Addr)
	if aerr != nil {
		return aerr
	}
	if fi, err := os.Stat(cfg.Vault); err != nil || !fi.IsDir() {
		return fmt.Errorf("vault folder %q does not exist; create it first", cfg.Vault)
	}
	var err error
	if cfg.DataDir == "" {
		if cfg.DataDir, err = store.DataDir(cfg.Vault); err != nil {
			return err
		}
	}
	if cfg.ConfigDir == "" {
		if cfg.ConfigDir, err = settings.DeviceDir(cfg.Vault); err != nil {
			return err
		}
	}

	// One copy at a time: the desktop app has no port to clash on, so this is
	// what stops it and styli serve writing the same vault. An embedded host
	// that passes OpenVault already owns the folder.
	if cfg.OpenVault == nil {
		lock, err := vaultlock.Acquire(cfg.Vault, cfg.Logf)
		if err != nil {
			return err
		}
		defer lock.Release()
	}
	took, err := finishHandover(cfg)
	if err != nil {
		return fmt.Errorf("handover: %w", err)
	}
	if took != nil && cfg.SyncAddr == "" {
		cfg.SyncAddr = DefaultSyncAddr // devices must reach the new atrium
	}
	v := cfg.OpenVault
	if v == nil {
		v, err = vault.Open(cfg.Vault)
		if err != nil {
			return err
		}
	}
	v.SetNotebooks(true)
	set := cfg.OpenSettings
	if set == nil {
		if set, err = settings.Open(cfg.Vault, cfg.ConfigDir); err != nil {
			return err
		}
	}
	if err := set.ApplyTo(v); err != nil {
		return err
	}
	if took != nil {
		if err := arrived(cfg, set, *took); err != nil {
			return fmt.Errorf("handover: %w", err)
		}
	}
	// Before the counter's copy below, which marks this folder as one this machine has run on.
	_, ranErr := os.Stat(filepath.Join(cfg.ConfigDir, "seq"))
	if err := devices.Remember(cfg.Vault, cfg.ConfigDir, ranErr == nil); err != nil {
		return err
	}
	if cfg.Recover {
		if cfg.SyncAddr == "" {
			return errors.New("recovery needs sync: give a sync address, which devices reach this atrium on")
		}
		if err := prepareRecovery(cfg, v, set); err != nil {
			return fmt.Errorf("recovery: %w", err)
		}
	}
	// settings.Open made the config folder; the counter's copy lives there,
	// outside the vault, so a vault restored from a backup is noticed.
	if cfg.SyncAddr != "" && set.Device().Atrium == nil {
		if err := v.StartRanges(); err != nil { // before the copy, which it would hide
			return err
		}
	}
	if restored, err := v.SetSeqMirror(filepath.Join(cfg.ConfigDir, "seq")); err != nil {
		return err
	} else if restored {
		cfg.Logf("the vault's change counter went backwards (restored from a backup?); devices will do a full check")
	}
	if cfg.SyncAddr != "" && set.Device().Atrium == nil {
		// Notes whose names differ only in case can't sit side by side on most
		// devices: the atrium renames all but one, and devices pull the renames.
		twins, err := v.RenameTwins()
		for _, t := range twins {
			cfg.Logf("renamed %s to %s: another note in its folder has the same name in another case", t.From, t.To)
		}
		if err != nil {
			cfg.Logf("renaming notes whose names differ only in case: %v", err)
		}
		// Names Windows can't use (CON.md, a trailing dot) are renamed the same way, so a Windows device can hold them.
		bad, err := v.RenameUnportable()
		for _, t := range bad {
			cfg.Logf("renamed %s to %s: Windows can't use the old name", t.From, t.To)
		}
		if err != nil {
			cfg.Logf("renaming notes whose names Windows can't use: %v", err)
		}
	}
	st, err := store.Open(cfg.DataDir)
	if err != nil {
		return err
	}
	defer st.Close()
	m := maid.New(v, set, cfg.Logf)
	feed := activity.Open(cfg.ConfigDir)
	m.SetObserver(feed.Add)
	v.SetObserver(feed.Add)

	ctx, cancel := context.WithCancel(parent)
	var wg sync.WaitGroup
	// On every way out: stop the watcher and the maid, wait for them, and only
	// then (st.Close was deferred earlier, so it runs after this) close the index.
	defer func() { cancel(); wg.Wait() }()

	// First scan and index rebuild, so the UI never opens onto an empty list.
	cfg.Logf("scanning %s…", cfg.Vault)
	ready := make(chan struct{})
	watchErr := make(chan error, 1)
	wg.Add(1)
	go func() {
		defer wg.Done()
		watchErr <- watch.Run(ctx, v, st, watch.Options{Ready: func() { close(ready) }, Logf: cfg.Logf})
	}()
	select {
	case <-ready:
	case err := <-watchErr:
		return fmt.Errorf("scanning the vault: %w", err)
	case <-ctx.Done():
		return nil
	}

	wg.Add(1)
	go func() { defer wg.Done(); m.Run(ctx, maid.StartDelay, maid.Interval) }()

	// The AI queue runs on an atrium only (a device syncs with one). It lives in the config folder, not the cache: it
	// holds the AI's output, which cannot be rebuilt. With no reader set in Settings it does nothing.
	var ai *aiqueue.Queue
	if set.Device().Atrium == nil {
		q, err := aiqueue.Open(filepath.Join(cfg.ConfigDir, "ai"), v, set, feed.Add, aiqueue.Options{Wrote: func(id string) {
			if err := st.Refresh(v, id); err != nil {
				cfg.Logf("AI queue: index %s: %v", id, err)
			}
		}})
		if err != nil {
			return err
		}
		ai = q
		wg.Add(1)
		go func() { defer wg.Done(); defer q.Close(); q.Run(ctx) }()
	}

	var frozen func() bool // while the atrium moves to another machine (set below)
	var frozenMu sync.Mutex
	isFrozen := func() bool {
		frozenMu.Lock()
		f := frozen
		frozenMu.Unlock()
		return f != nil && f()
	}
	// Uploads from devices that never got committed: tidy them every hour, not
	// only at startup, so an atrium that runs for months does not collect them.
	wg.Add(1)
	go func() {
		defer wg.Done()
		t := time.NewTicker(time.Hour)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				if isFrozen() {
					continue // the vault being copied must not change
				}
				if n, err := v.CleanBlobs(); err != nil {
					cfg.Logf("sync: tidying uploads: %v", err)
				} else if n > 0 {
					cfg.Logf("sync: removed %d unused uploads", n)
				}
			}
		}
	}()

	// A machine that has paired with an atrium is a device: it syncs with that
	// atrium and opens no sync port, so nothing can pair with it.
	var engine *syncdev.Engine
	var moved *mover
	var handoverCopy *handover.Copier
	became := make(chan struct{})      // closed when this device has copied the atrium that moves to it
	recoverHere := make(chan struct{}) // closed when the person makes this device the new atrium
	var recoverOnce sync.Once
	if link := set.Device().Atrium; link != nil {
		if cfg.SyncAddr != "" && cfg.SyncAddr != DefaultSyncAddr {
			return fmt.Errorf("this machine is a device of the atrium at %s, so it opens no sync port; leave out --sync-addr", link.Addr)
		}
		if cfg.ClearPassword {
			return fmt.Errorf("this machine is a device of the atrium at %s; the web password is the atrium's, so clear it there", link.Addr)
		}
		cfg.SyncAddr = ""
		key, err := devicekey.Load(cfg.ConfigDir)
		if err != nil {
			return err
		}
		engine = syncdev.New(v, st, syncsrv.ClientTLS(key, link.ID), link.Addr, cfg.Logf)
		engine.DeviceName = set.Device().Name
		engine.OnlineOnly = set.Device().OnlineOnlyKinds()
		engine.SetCacheLimit(int64(set.Device().CacheLimitMB) << 20)
		engine.NexusFile, engine.NexusAtrium = filepath.Join(cfg.ConfigDir, syncdev.NexusFileName), link.ID
		// Other ways to the atrium when the last one that worked is down: the
		// addresses given at pairing, and the atrium announcing itself nearby
		// (only the atrium holding the pinned key counts; see discovery).
		engine.Fallback(link.Addrs...)
		engine.Discover(func(ctx context.Context) []string {
			found, err := discovery.Browse(ctx, 2*time.Second)
			if err != nil {
				cfg.Logf("discovery: %v", err)
			}
			now := set.Device().Atrium // it changes when this device follows a new atrium
			for _, f := range found {
				if now != nil && f.ID == now.ID {
					return f.Addrs
				}
			}
			return nil
		}, func(addr string) {
			cfg.Logf("sync: reached the atrium at %s", addr)
			if err := set.RememberAddr(addr); err != nil {
				cfg.Logf("sync: could not save the atrium's address: %v", err)
			}
		})
		moved = deviceRecovery(cfg, set, key, engine)
		handoverCopy = deviceHandover(ctx, cfg, set, key, engine, became)
		wg.Add(2)
		go func() { defer wg.Done(); engine.Run(ctx) }()
		go func() { defer wg.Done(); moved.w.Run(ctx) }()
		cfg.Logf("this device syncs with the atrium at %s", link.Addr)
	}

	// The sync API, for paired devices only (mutual TLS with pinned keys). It
	// may face the network; the web UI below stays on this machine.
	// The atrium's web UI is for trusted browsers only (see browsers); devices give its password too, when the atrium
	// asks for it before they change its settings (syncsrv, atriumsettings.go). A
	// device's page is for that machine alone, until the desktop app replaces it.
	var brs *browsers.List
	if engine == nil {
		if brs, err = browsers.Open(cfg.Vault); err != nil {
			return err
		}
		if cfg.ClearPassword {
			if err := brs.ClearPassword(); err != nil {
				return err
			}
			cfg.Logf("the web password was removed; set a new one in Settings, Browsers")
		}
		if cfg.Window != nil && cfg.WindowLock != nil {
			cfg.WindowLock.Use(windowPassword{brs})
		}
	}

	syncErr := make(chan error, 1)
	var pair *pairing.Atrium
	var devList *devices.List
	var recovering *recovery.State
	var moving *handover.State
	var src *handover.Source
	if cfg.SyncAddr != "" {
		key, err := devicekey.Load(cfg.ConfigDir)
		if err != nil {
			return err
		}
		devs, err := devices.OpenKnown(cfg.Vault, cfg.ConfigDir)
		if err != nil {
			return err
		}
		sln, err := net.Listen("tcp", cfg.SyncAddr)
		if err != nil {
			return fmt.Errorf("cannot listen for sync on %s: %w", cfg.SyncAddr, err)
		}
		devList = devs
		waiting := 0
		for _, d := range devs.List() {
			if d.Pending {
				waiting++
			}
		}
		if waiting > 0 {
			cfg.Logf("sync: this folder brought %d paired devices that this machine doesn't know. They can't sync until you trust them in Settings, Devices", waiting)
		}
		pair = pairing.NewAtrium(key.ID, devs)
		pair.SetObserver(feed.Add)
		// `styli pair` on this machine runs the atrium's side of a pairing, so no browser is needed (pairing.ServeLocal).
		if stopLocal, err := pairing.ServeLocal(cfg.ConfigDir, pair); err != nil {
			cfg.Logf("pairing: styli pair won't work on this machine: %v", err)
		} else {
			defer stopLocal()
			cfg.Logf("to pair a new device, run styli pair on this machine")
		}
		if recovering, err = atriumRecovery(cfg, v, pair, devs); err != nil {
			return err
		}
		if moving, src, err = atriumHandover(cfg, v, key, ai, m); err != nil {
			return err
		}
		frozenMu.Lock()
		frozen = moving.Frozen
		frozenMu.Unlock()
		if took != nil {
			cfg.Logf("handover: this atrium carries on from %s", key.ID)
		}
		deps := syncsrv.Deps{Vault: v, Store: st, Logf: cfg.Logf, Version: cfg.Version, Observe: feed.Add, Pairing: pair, Recovery: recovering, Handover: moving, HandoverSource: src}
		deps.Settings = set
		deps.Activity = feed
		if brs != nil { // a nil *List in the interface would not be nil
			deps.Password = brs
		}
		if cfg.Window != nil && cfg.WindowLock != nil { // a nil *Lock in the interface would not be nil
			deps.WindowLock = cfg.WindowLock
		}
		deps.Presets = func() ([]settings.PDFPreset, string) {
			ai := set.Hub().AI
			return ai.Presets(), ai.DefaultPreset().ID
		}
		if ai != nil { // a nil *Queue in the interface would not be nil
			deps.Converter = ai
			deps.Relater = ai
			deps.AIFlags = ai
			deps.Nexus = ai
			deps.Suggester = ai
			deps.PathOverviews = ai
			deps.Meaning = ai
			deps.Audire = ai
		}
		pushStore := push.Open(cfg.ConfigDir, os.Getenv("STYLI_PUSH_RELAY"), os.Getenv("STYLI_PUSH_RELAY_SECRET"), cfg.Logf)
		pushStore.Trusted = devs.Trusted
		feed.OnAdd = func(activity.Event) { pushStore.Wake() }
		deps.Push = pushStore
		ss := syncsrv.NewServer(deps, key, devs)
		go func() { syncErr <- ss.Serve(sln) }()
		defer func() {
			shutdown, stop := context.WithTimeout(context.Background(), 5*time.Second)
			defer stop()
			ss.Shutdown(shutdown)
		}()
		cfg.Logf("sync is listening on %s for %d paired devices; this atrium's key: %s", sln.Addr(), len(devs.List()), key.ID)
		if cfg.AtriumReady != nil {
			cfg.AtriumReady(AtriumHandles{SyncAddr: sln.Addr().String(), Pairing: pair, Devices: devs, Activity: feed})
		}
		if !cfg.NoAnnounce {
			if err := discovery.Announce(ctx, key.ID, sln.Addr().(*net.TCPAddr).Port, cfg.Logf); err != nil {
				cfg.Logf("%v: devices will need this machine's address to pair and sync", err)
			} else {
				cfg.Logf("discovery: announced on the local network as styli-%s (--no-announce turns this off)", key.ID[:8])
			}
		}
	}

	// How the web UI is reached and secured. A device has no web page: its
	// notes are shown by the desktop app's window (decided 2026-12-10; a page
	// with no sign-in let any program on the machine read them), so a device
	// run by styli serve only syncs. The atrium may listen on the network, but
	// only with HTTPS: its own certificate authority (see webtls), or a
	// certificate brought with --tls-cert and --tls-key.
	if engine != nil && (!loopback || cfg.TLSCert != "" || cfg.TLSKey != "") {
		return fmt.Errorf("this machine is a device of the atrium at %s: a device has no web page (the desktop app shows its notes), so leave out --addr and --tls-cert", set.Device().Atrium.Addr)
	}
	if engine != nil {
		listen = false
		if cfg.Window == nil {
			cfg.Logf("this device only syncs; open the desktop app to see its notes")
		}
	}
	var webTLS *tls.Config
	var webCA *web.CA
	var webNames []string
	linkName := "" // the name sign-in links use: one another device can reach
	switch {
	case cfg.TLSCert != "" || cfg.TLSKey != "":
		cert, err := tls.LoadX509KeyPair(cfg.TLSCert, cfg.TLSKey)
		if err != nil {
			return fmt.Errorf("--tls-cert and --tls-key: %w", err)
		}
		leaf, err := x509.ParseCertificate(cert.Certificate[0])
		if err != nil {
			return fmt.Errorf("--tls-cert: %w", err)
		}
		webNames = append(webNames, leaf.DNSNames...)
		for _, ip := range leaf.IPAddresses {
			webNames = append(webNames, hostLiteral(ip))
		}
		webTLS = &tls.Config{Certificates: []tls.Certificate{cert}}
		if len(cfg.WebNames) > 0 {
			linkName = cfg.WebNames[0]
		} else if len(leaf.DNSNames) > 0 {
			linkName = leaf.DNSNames[0]
		}
	case !loopback:
		key, err := devicekey.Load(cfg.ConfigDir)
		if err != nil {
			return err
		}
		local := "styli-" + key.ID[:8] + ".local" // the name discovery announces
		setup, err := webtls.Load(cfg.ConfigDir, append([]string{local, "localhost"}, cfg.WebNames...), cfg.NewCA, time.Now())
		if err != nil {
			return err
		}
		webTLS = &tls.Config{Certificates: []tls.Certificate{setup.Cert}}
		webCA = &web.CA{DER: setup.CADER, Fingerprint: setup.Fingerprint}
		webNames = setup.Names
		linkName = local
		if len(cfg.WebNames) > 0 {
			linkName = cfg.WebNames[0]
		} else if cfg.NoAnnounce || cfg.SyncAddr == "" {
			cfg.Logf("this atrium does not announce itself, so phones cannot find %s: give it a name they can reach with --web-name", local)
		}
	}
	if webTLS != nil {
		webTLS.MinVersion = tls.VersionTLS12
	}

	var mv web.Mover
	if moved != nil { // a nil *mover in the interface would not be nil
		mv = moved
	}
	deps := web.Deps{Moved: mv, Vault: v, Store: st, Settings: set, Maid: m, Activity: feed, Logf: cfg.Logf, Version: cfg.Version, Pairing: pair, Devices: devList, Sync: engine, Recovery: recovering, AI: ai, Browsers: brs, CA: webCA, Handover: moving, HandoverCopy: handoverCopy}
	// deps.LocalAI stays nil, so Settings hides On-device AI: nothing on the desktop runs its choices yet (2026-12-15).
	if engine != nil && cfg.RecoverHere != nil {
		deps.RecoverHere = func() error {
			if err := cfg.RecoverHere(); err != nil {
				return err
			}
			recoverOnce.Do(func() { close(recoverHere) })
			return nil
		}
	}
	var srv *http.Server
	serveErr := make(chan error, 1) // stays empty without a listener
	addr := ""
	if listen {
		ln, err := net.Listen("tcp", cfg.Addr)
		if err != nil {
			return fmt.Errorf("cannot listen on %s (is the atrium already running?): %w", cfg.Addr, err)
		}
		if tcp, ok := ln.Addr().(*net.TCPAddr); !ok || (!tcp.IP.IsLoopback() && webTLS == nil) {
			ln.Close()
			return fmt.Errorf("refusing to serve on %s without HTTPS", ln.Addr())
		}
		addr = ln.Addr().String()
		_, port, _ := net.SplitHostPort(addr)
		if linkName != "" {
			deps.LinkHost = net.JoinHostPort(linkName, port)
		}
		d := deps
		d.Addr, d.Names = addr, webNames
		srv = &http.Server{
			Handler: web.New(d),
			// No WriteTimeout: a big PDF must be able to stream.
			ReadHeaderTimeout: 10 * time.Second,
			ReadTimeout:       30 * time.Second,
			IdleTimeout:       2 * time.Minute,
		}
		if webTLS != nil {
			srv.TLSConfig = webTLS
			go func() { serveErr <- srv.ServeTLS(ln, "", "") }()
		} else {
			go func() { serveErr <- srv.Serve(ln) }()
		}
	}
	if cfg.Window != nil {
		d := deps
		d.Window, d.OpenURL, d.Background, d.PickFolder, d.Crashes, d.Updates = cfg.WindowOrigin, cfg.OpenURL, cfg.Background, cfg.PickFolder, cfg.Crashes, cfg.Updates
		if brs != nil { // the lock is the atrium's alone: a device has no password
			d.WindowLock, d.SystemLockSupported = cfg.WindowLock, cfg.SystemLockSupported
		}
		// Recording on this computer, for the window alone (see web.Deps.Recorder). What it keeps while recording and
		// its speech models are in this device's own folder, never synced.
		rec := recorder.New(recorder.Options{Dir: filepath.Join(cfg.ConfigDir, "audire"), Vault: v, Settings: set, Logf: cfg.Logf})
		defer rec.Close()
		d.Recorder = rec
		cfg.Window(web.New(d)) // never given to a listener: see web.Deps.Window
	}
	linkHost := deps.LinkHost
	scheme := "http"
	if webTLS != nil {
		scheme = "https"
	}
	if listen {
		cfg.Logf("atrium is listening on %s://%s", scheme, addr)
	}
	if linkHost != "" {
		cfg.Logf("other devices reach it at %s://%s", scheme, linkHost)
	}
	if webCA != nil {
		cfg.Logf("each phone or laptop installs this atrium's certificate once, from %s://%s/ca.crt (it warns that the connection isn't private until then). Check that its SHA-256 fingerprint is:\n\n    %s\n", scheme, linkHost, webCA.Fingerprint)
	}
	if listen && brs != nil && (brs.Count() == 0 || cfg.NewBrowserLink) {
		secret, expires, err := brs.NewLink(browsers.SetupLinkLife)
		if err != nil {
			srv.Close()
			return err
		}
		host := linkHost
		if host == "" {
			host = addr
		}
		link := web.JoinURL(webTLS != nil, host, secret)
		until := expires.Local().Format("15:04")
		if cfg.LinkTerminal != nil {
			fmt.Fprintf(cfg.LinkTerminal, "\nTo sign in, open this link in a browser. It works once, until %s:\n\n    %s\n\n", until, link)
		} else {
			p := filepath.Join(cfg.ConfigDir, SigninLinkFile)
			text := fmt.Sprintf("Open this link in a browser to sign in to the atrium. It works once, until %s.\n\n%s\n", until, link)
			if _, err := atomicfile.Write(p, strings.NewReader(text), true); err != nil { // a 0600 file
				srv.Close()
				return fmt.Errorf("saving the sign-in link: %w", err)
			}
			cfg.Logf("to sign in, open the one-time link saved in %s (only this user can read it). It works once, until %s.", p, until)
		}
		if cfg.BrowserLink != nil {
			cfg.BrowserLink(link)
		}
	}
	if cfg.Ready != nil {
		cfg.Ready(addr)
	}

	select {
	case err := <-serveErr:
		return err
	case err := <-syncErr:
		if srv != nil {
			srv.Close()
		}
		return fmt.Errorf("sync server: %w", err)
	case <-became:
		cfg.Logf("shutting down, to start again as the atrium…")
		shutdownFor(srv)
		return ErrBecameAtrium
	case <-recoverHere:
		cfg.Logf("shutting down, to start again as the atrium that replaces the lost one…")
		shutdownFor(srv)
		return ErrRecoverHere
	case <-ctx.Done():
	}
	cfg.Logf("shutting down…")
	if srv == nil {
		return nil
	}
	shutdown, stop := context.WithTimeout(context.Background(), 5*time.Second)
	defer stop()
	if err := srv.Shutdown(shutdown); err != nil && !errors.Is(err, http.ErrServerClosed) {
		srv.Close()
	}
	return nil
}

// hostLiteral is ip as a Host header writes it ([::1] for IPv6).
func hostLiteral(ip net.IP) string {
	if ip.To4() != nil {
		return ip.String()
	}
	return "[" + ip.String() + "]"
}

// shutdownFor stops the web server, if any, before Run returns to start again:
// the request that asked for it gets its answer first.
func shutdownFor(srv *http.Server) {
	if srv == nil {
		return
	}
	shutdown, stop := context.WithTimeout(context.Background(), 5*time.Second)
	defer stop()
	if err := srv.Shutdown(shutdown); err != nil {
		srv.Close()
	}
}
