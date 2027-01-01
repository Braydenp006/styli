package mobile

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"styli/core/internal/aiqueue"
	"styli/core/internal/app"
	"styli/core/internal/devicekey"
	"styli/core/internal/devices"
	"styli/core/internal/discovery"
	"styli/core/internal/handover"
	"styli/core/internal/localai"
	"styli/core/internal/maid"
	"styli/core/internal/pairing"
	"styli/core/internal/recorder"
	"styli/core/internal/recovery"
	"styli/core/internal/settings"
	"styli/core/internal/syncdev"
	"styli/core/internal/syncsrv"
	"styli/core/internal/vault"
)

// Logger receives the core's log lines (the app writes them to logcat).
type Logger interface{ Log(line string) }

// ChangeListener hears that notes in the folder changed on their own (a sync pulled a note, moved one, deleted one), so
// the app can look at the folder again. It is called from a background thread, at most about once a second.
type ChangeListener interface{ OnChanged() }

// NotebookKeeper is the app's side of the lock on the notebooks' folders, which both write in (see vault.Keeper). Folders
// are paths inside the notes folder, with slashes. It is called from background threads with the core locked: it must
// answer at once, and not call the core.
type NotebookKeeper interface {
	Free(dir string) bool
	Hold(dir string) bool
	Release(from string, to string)
}

// PairListener hears how a pairing goes. OnEmoji is called once the words matched: the person must check that the
// atrium shows the same six symbols and answer with Core.ConfirmEmoji. OnFinished is called once, at the end, with an
// empty code if the device is now paired, otherwise a short code ("wrong_words", "busy", "no_pairing", "known_key",
// "revoked_key", "bad_name", "cancelled", "unreachable" or "error") and a sentence for the person.
type PairListener interface {
	OnEmoji(chars string, names string)
	OnFinished(code string, message string)
}

// Core is this device's sync with its atrium over one notes folder (the tablet's Documents/Tabularium). The app keeps
// owning the files; the core records them in a hidden .ids folder beside them, scans for what the app changed, and
// syncs. It makes no network connection until the device is paired, and then only to that one atrium, which it checks
// by the key it saved at pairing.
type Core struct {
	mu        sync.Mutex
	logf      func(string, ...any)
	v         *vault.Vault
	set       *settings.Store
	configDir string
	key       *devicekey.Key
	engine    *syncdev.Engine
	moved     *recovery.Watcher // looks for an atrium that replaced this one; see recovery.go
	followMu  sync.Mutex        // one follow at a time
	bg        sync.WaitGroup    // syncs started in the background (GetBack); Close waits for them

	runCtx  context.Context    // the context of the current Start; nil while stopped
	cancel  context.CancelFunc // non-nil while running
	wg      sync.WaitGroup
	poke    chan struct{} // asks the scan loop to look now
	pairing *pairSession
	changes ChangeListener
	filling sync.Map           // notes being filled out now (audire.go)
	models  *recorder.Recorder // speech model downloads (speech.go); made on first use

	atriumCancel context.CancelFunc // non-nil while running as the atrium (atrium.go)
	atriumDone   chan struct{}
	atrium       *app.AtriumHandles

	localAI  *localai.Store // per-device local AI settings & models (localai.go)
	nativeAI NativeAIRunner
	embedder SpeakerEmbedder // optional on-device speaker voiceprint extractor (voiceprint.go)

	hereQ    *aiqueue.Queue // reads notebooks on this device, once Convert first asks (converthere.go)
	links    linksHere      // the notes read by the on-device linking model, for Related, search and the Nexus (nexushere.go)
	hereStop context.CancelFunc
	hereDone chan struct{}
}

type pairSession struct {
	cancel context.CancelFunc
	answer chan bool
}

// Open opens the notes folder vaultDir for syncing. configDir holds this device's key and settings and must NOT be
// inside the notes folder (use the app's private storage). deviceName is what the atrium will call this device; it
// is only used the first time. keeper is asked before a notebook is changed. Nothing runs until Start.
func Open(vaultDir, configDir, deviceName string, log Logger, keeper NotebookKeeper) (*Core, error) {
	c := &Core{configDir: configDir, poke: make(chan struct{}, 1)}
	c.logf = func(f string, a ...any) {
		if log != nil {
			log.Log(fmt.Sprintf(f, a...))
		}
	}
	if within(vaultDir, configDir) {
		return nil, errors.New("the settings folder must not be inside the notes folder")
	}
	v, err := vault.OpenWith(vaultDir, keeper)
	if err != nil {
		return nil, err
	}
	v.SetNotebooks(true)
	set, err := settings.Open(vaultDir, configDir)
	if err != nil {
		return nil, err
	}
	if err := set.ApplyTo(v); err != nil {
		return nil, err
	}
	// Before the counter's copy, which marks this folder as one this device has run on.
	_, ranErr := os.Stat(filepath.Join(configDir, "seq"))
	if err := devices.Remember(vaultDir, configDir, ranErr == nil); err != nil {
		return nil, err
	}
	if _, err := v.SetSeqMirror(filepath.Join(configDir, "seq")); err != nil {
		return nil, err
	}
	key, err := devicekey.Load(configDir)
	if err != nil {
		return nil, err
	}
	if d := set.Device(); d.Name == "" && deviceName != "" {
		d.Name = deviceName
		if err := set.SetDevice(d); err != nil {
			return nil, err
		}
	}
	c.v, c.set, c.key = v, set, key
	c.buildEngine()
	return c, nil
}

func within(dir, sub string) bool {
	rel, err := filepath.Rel(dir, sub)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// buildEngine makes the sync engine for the paired atrium, if there is one. The caller holds no lock that Run needs.
func (c *Core) buildEngine() {
	link := c.set.Device().Atrium
	if link == nil {
		c.engine = nil
		return
	}
	e := syncdev.New(c.v, nil, syncsrv.ClientTLS(c.key, link.ID), link.Addr, c.logf)
	e.DeviceName = c.set.Device().Name
	e.OnlineOnly = c.set.Device().OnlineOnlyKinds()
	e.SetCacheLimit(int64(c.set.Device().CacheLimitMB) << 20)
	e.NexusFile, e.NexusAtrium = filepath.Join(c.configDir, syncdev.NexusFileName), link.ID
	e.Fallback(link.Addrs...)
	e.Discover(func(ctx context.Context) []string {
		found, err := discovery.Browse(ctx, 2*time.Second)
		if err != nil {
			c.logf("discovery: %v", err)
		}
		now := c.set.Device().Atrium // it changes when this device follows a new atrium
		for _, f := range found {
			if now != nil && f.ID == now.ID {
				return f.Addrs
			}
		}
		return nil
	}, func(addr string) {
		c.logf("sync: reached the atrium at %s", addr)
		if err := c.set.RememberAddr(addr); err != nil {
			c.logf("sync: could not save the atrium's address: %v", err)
		}
	})
	c.wireRecovery(e)
	c.engine = e
}

// SetChangeListener sets who hears about changes (see ChangeListener). Call it before Start.
func (c *Core) SetChangeListener(l ChangeListener) {
	c.mu.Lock()
	c.changes = l
	c.mu.Unlock()
}

// Start begins scanning the folder and, if paired, syncing. Call it when the app comes to the front. Safe to call again.
func (c *Core) Start() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cancel != nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	c.runCtx, c.cancel = ctx, cancel
	c.wg.Add(1)
	go func() { defer c.wg.Done(); c.scanLoop(ctx) }()
	m := maid.New(c.v, c.set, c.logf)
	c.wg.Add(1)
	go func() { defer c.wg.Done(); m.Run(ctx, maid.StartDelay, maid.Interval) }()
	if l := c.changes; l != nil {
		c.wg.Add(1)
		go func() { defer c.wg.Done(); c.tellChanges(ctx, l) }()
	}
	c.startEngineLocked()
}

// tellChanges calls l whenever the vault's records change, after a short pause so a burst is one call.
func (c *Core) tellChanges(ctx context.Context, l ChangeListener) {
	for {
		ch := c.v.Changed()
		select {
		case <-ctx.Done():
			return
		case <-ch:
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(700 * time.Millisecond):
		}
		l.OnChanged()
	}
}

// startEngineLocked runs the sync engine, if there is one, under the context Start made. The caller holds c.mu.
func (c *Core) startEngineLocked() {
	if c.engine == nil || c.runCtx == nil {
		return
	}
	e, w, ctx := c.engine, c.moved, c.runCtx
	c.wg.Add(2)
	go func() { defer c.wg.Done(); e.Run(ctx) }()
	go func() { defer c.wg.Done(); w.Run(ctx) }()
}

// Stop ends scanning and syncing and waits for them. Call it when the app goes to the background. A sync pass cut off
// halfway is finished by the next one; nothing is lost.
func (c *Core) Stop() {
	c.mu.Lock()
	cancel := c.cancel
	c.cancel, c.runCtx = nil, nil
	c.mu.Unlock()
	if cancel == nil {
		return
	}
	cancel()
	c.wg.Wait()
}

// Close stops everything and cancels a pairing in progress.
func (c *Core) Close() {
	c.CancelPair()
	c.StopAtrium()
	c.Stop()
	c.stopHere()
	c.bg.Wait()
	c.mu.Lock()
	m := c.models
	c.models = nil
	c.mu.Unlock()
	if m != nil {
		m.Close()
	}
}

// Rescan asks for a look at the folder now (after the app saved or moved something). It returns at once.
func (c *Core) Rescan() {
	select {
	case c.poke <- struct{}{}:
	default:
	}
}

// NotebookClosed says the app let a notebook go, so what waited for it is tried now. It returns at once.
func (c *Core) NotebookClosed() {
	c.Rescan()
	go c.v.Wake()
}

// scanLoop notices what the app changed in the folder: on Rescan, every 20 seconds, and soon after a pass found files
// too fresh to read. The vault tells the sync engine about what it finds.
func (c *Core) scanLoop(ctx context.Context) {
	tick := time.NewTicker(20 * time.Second)
	defer tick.Stop()
	for {
		changes, pending, err := c.v.Rescan()
		if err != nil {
			c.logf("scan: %v", err)
		} else if len(changes) > 0 {
			c.logf("scan: %d changes", len(changes))
		}
		var wait <-chan time.Time // files too fresh to read: look again once they have settled
		var t *time.Timer
		if pending {
			t = time.NewTimer(vault.Settle + 500*time.Millisecond)
			wait = t.C
		}
		select {
		case <-ctx.Done():
			if t != nil {
				t.Stop()
			}
			return
		case <-c.poke:
		case <-tick.C:
		case <-wait:
		}
		if t != nil {
			t.Stop()
		}
	}
}

// Paired says whether this device has an atrium.
func (c *Core) Paired() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.engine != nil
}

// DeviceName is what the atrium knows this device as.
func (c *Core) DeviceName() string { return c.set.Device().Name }

// SyncNow runs one sync pass and returns when it is done: an error says why it could not (offline, atrium not found).
func (c *Core) SyncNow() error {
	c.mu.Lock()
	e := c.engine
	c.mu.Unlock()
	if e == nil {
		return errors.New("this device is not paired with an atrium yet")
	}
	if _, _, err := c.v.Rescan(); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	return e.Sync(ctx)
}

// Status is a JSON object for the Sync settings screen:
// {"paired":bool,"device":"name","atrium":"host:port","last_sync":"RFC3339 or empty","error":"","waiting":[{"path":"..","reason":".."}],"notebooks":bool}
func (c *Core) Status() string {
	c.mu.Lock()
	e := c.engine
	c.mu.Unlock()
	out := struct {
		Paired   bool        `json:"paired"`
		Device   string      `json:"device"`
		Atrium   string      `json:"atrium,omitempty"`
		LastSync string      `json:"last_sync,omitempty"`
		Error    string      `json:"error,omitempty"`
		Waiting  []waitingJS `json:"waiting"`
		// Notebooks says whether notebooks sync.
		Notebooks bool `json:"notebooks"`
		// Moved is a new atrium, confirmed by another of this device's
		// devices, that it can follow after the person says yes (see
		// FollowMovedAtrium).
		Moved *recovery.Offer `json:"moved,omitempty"`
		// Handover: the atrium is moving to another machine (phase moving or
		// copying: what changes here waits) or has moved (this device
		// follows it by itself).
		Handover *handover.Info `json:"handover,omitempty"`
	}{Device: c.DeviceName(), Notebooks: c.v.Notebooks(), Waiting: []waitingJS{}}
	if e != nil {
		s := e.Status()
		out.Paired, out.Atrium, out.Error = true, s.Atrium, s.Error
		if !s.LastSync.IsZero() {
			out.LastSync = s.LastSync.Format(time.RFC3339)
		}
		for _, w := range s.Waiting {
			out.Waiting = append(out.Waiting, waitingJS{w.Path, w.Reason})
		}
		out.Moved = c.movedOffer()
		out.Handover = s.Handover
	}
	b, _ := json.Marshal(out)
	return string(b)
}

type waitingJS struct {
	Path   string `json:"path"`
	Reason string `json:"reason"`
}

// FindAtriums looks on the local network for atriums for two seconds and returns a JSON list
// [{"name":"styli-ab12cd34","addrs":["192.168.2.178:7879"]}]. Finding one grants no trust: pairing still needs the words.
func FindAtriums() (string, error) {
	found, err := discovery.Browse(context.Background(), 2*time.Second)
	type item struct {
		Name  string   `json:"name"`
		Addrs []string `json:"addrs"`
	}
	out := []item{}
	for _, f := range found {
		out = append(out, item{f.Name, f.Addrs})
	}
	b, _ := json.Marshal(out)
	return string(b), err
}

// CheckWords says "" if typed is four of the magic words, otherwise what is wrong with it. Checking first means a typo
// does not use up the atrium's one try.
func CheckWords(typed string) string {
	if _, err := pairing.NormalizeWords(typed); err != nil {
		return err.Error()
	}
	return ""
}

// ReadWords says how the magic words being typed read so far, as JSON
// {"words":["copper",""],"ready":false,"problem":"","suggest":["otter"]}: each word as it reads ("" where it fits no
// word or several), whether all four read and Pair can be pressed, what is wrong with the words finished so far, and
// up to six words the one being typed could become. A word may be typed by its first three or more letters when they
// fit only one word; Pair takes them the same way.
func ReadWords(typed string) string {
	b, _ := json.Marshal(pairing.Read(typed))
	return string(b)
}

// Pair starts pairing with the atrium at addr (host:port of its sync port, the port 7879 unless it was changed) using
// the magic words from its screen. It returns at once; the listener hears the rest. typed says addr was typed by the
// person (rather than found on the network), so it is kept as a way back in when the home address changes.
func (c *Core) Pair(addr, words string, typed bool, l PairListener) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.engine != nil {
		return errors.New("this device is already paired with an atrium")
	}
	if c.pairing != nil {
		return errors.New("a pairing is already in progress")
	}
	w, err := pairing.NormalizeWords(words)
	if err != nil {
		return err
	}
	name := c.set.Device().Name
	if !pairing.ValidName(name) {
		return pairing.ErrBadName
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*pairing.Window)
	s := &pairSession{cancel: cancel, answer: make(chan bool, 1)}
	c.pairing = s
	go func() {
		defer cancel()
		compare := func(row []pairing.Symbol) bool {
			var chars, names []string
			for _, sym := range row {
				chars = append(chars, sym.Char)
				names = append(names, sym.Name)
			}
			l.OnEmoji(strings.Join(chars, " "), strings.Join(names, ", "))
			select {
			case ok := <-s.answer:
				return ok
			case <-ctx.Done():
				return false
			}
		}
		atriumID, err := pairing.Join(ctx, addr, c.key, w, name, compare)
		c.mu.Lock()
		c.pairing = nil
		if err == nil {
			link := &settings.AtriumLink{ID: atriumID, Addr: addr, PairedAt: time.Now().UTC()}
			if typed {
				link.Addrs = []string{addr}
			}
			if serr := c.set.SetAtrium(link); serr != nil {
				err = fmt.Errorf("paired, but this device could not save it: %w", serr)
			} else {
				c.buildEngine()
				c.startEngineLocked() // if the app is in front, start syncing now
			}
		}
		c.mu.Unlock()
		code, msg := pairResult(err)
		l.OnFinished(code, msg)
	}()
	return nil
}

func pairResult(err error) (code, msg string) {
	switch {
	case err == nil:
		return "", ""
	case errors.Is(err, pairing.ErrWrongWords):
		return "wrong_words", "The words did not match. They are used up now: start a new pairing on the atrium for new words."
	case errors.Is(err, pairing.ErrBusy):
		return "busy", "Another device is pairing with the atrium right now, and the words were not used. If it isn't yours, choose Restart on the atrium for new words."
	case errors.Is(err, pairing.ErrNoPairing):
		return "no_pairing", "The atrium has no pairing open. On the atrium, choose File, Pair new device (or Settings, Devices)."
	case errors.Is(err, pairing.ErrKnownKey):
		return "known_key", "The atrium already knows this device's key. Remove it there first."
	case errors.Is(err, pairing.ErrRevokedKey):
		return "revoked_key", "This device was removed from the atrium before. It needs a new key to pair again."
	case errors.Is(err, pairing.ErrBadName):
		return "bad_name", "This device's name is not allowed. Change it and try again."
	case errors.Is(err, pairing.ErrCancelled), errors.Is(err, context.Canceled):
		return "cancelled", "Pairing was cancelled. Nothing was saved."
	case strings.Contains(err.Error(), "cannot reach"):
		return "unreachable", "The atrium could not be reached. Check the address and that it is running on the same network. (" + err.Error() + ")"
	}
	return "error", err.Error()
}

// ConfirmEmoji answers OnEmoji: true if the atrium shows the same six symbols in the same order.
func (c *Core) ConfirmEmoji(match bool) {
	c.mu.Lock()
	s := c.pairing
	c.mu.Unlock()
	if s != nil {
		select {
		case s.answer <- match:
		default:
		}
	}
}

// CancelPair ends a pairing in progress. Nothing is saved.
func (c *Core) CancelPair() {
	c.mu.Lock()
	s := c.pairing
	c.mu.Unlock()
	if s != nil {
		s.cancel()
	}
}

// NewKey makes this device a new key, after OnFinished said "revoked_key" (the atrium refuses a removed device's old key). The old key file
// is moved aside, never deleted.
func (c *Core) NewKey() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.engine != nil || c.pairing != nil {
		return errors.New("not while paired or pairing")
	}
	if err := devicekey.Retire(c.configDir); err != nil {
		return err
	}
	key, err := devicekey.Load(c.configDir)
	if err != nil {
		return err
	}
	c.key = key
	return nil
}
