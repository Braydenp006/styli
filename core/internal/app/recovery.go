package app

import (
	"context"
	"crypto/tls"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"time"

	"styli/core/internal/devicekey"
	"styli/core/internal/devices"
	"styli/core/internal/discovery"
	"styli/core/internal/pairing"
	"styli/core/internal/recovery"
	"styli/core/internal/settings"
	"styli/core/internal/syncdev"
	"styli/core/internal/syncsrv"
	"styli/core/internal/vault"
)

// Replacing an atrium that is gone (see docs/ATRIUM-HANDOVER.md, Recovery).
// The new atrium starts from any folder (a backup, a device's own folder, an
// empty one) with a new key and a new epoch, and waits to be confirmed on one
// trusted device; every other device then follows after one tap. The existing
// restore logic does the rest: every device checks everything and pushes what
// the atrium lacks.

// ErrNothingToFollow means no confirmed atrium has been found to follow.
var ErrNothingToFollow = errors.New("no new atrium has been found to follow")

// prepareRecovery makes this machine an atrium that replaces a lost one: if it
// was a device, its own sync records go aside and its link is dropped; its key
// is retired, so it starts with a new one; and the vault starts a new epoch.
// Each step can be done again, and recovery mode is recorded last, so a start
// cut short does it all again. Once recorded, a second --recover changes
// nothing.
func prepareRecovery(cfg Config, v *vault.Vault, set *settings.Store) error {
	state, err := recovery.Open(cfg.ConfigDir)
	if err != nil {
		return err
	}
	if state.Started() {
		if state.Pending() {
			cfg.Logf("recovery: this atrium is still waiting to be confirmed on one of your devices")
		} else {
			cfg.Logf("recovery: this atrium was already confirmed; --recover changes nothing now")
		}
		return nil
	}
	if aside, err := syncdev.SetAside(cfg.Vault); err != nil {
		return err
	} else if aside != "" {
		cfg.Logf("recovery: this folder's own sync records were moved to %s (nothing was deleted)", aside)
	}
	if set.Device().Atrium != nil {
		if err := set.SetAtrium(nil); err != nil {
			return err
		}
	}
	former := ""
	if _, err := os.Stat(filepath.Join(cfg.ConfigDir, devicekey.FileName)); err == nil {
		k, err := devicekey.Load(cfg.ConfigDir)
		if err != nil {
			return err
		}
		former = k.ID
		if err := devicekey.Retire(cfg.ConfigDir); err != nil {
			return err
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := v.NewEpoch(); err != nil {
		return err
	}
	// Devices find numbers this atrium never handed out, as after a rollback,
	// and would wait for a person to choose. Starting over from what the
	// devices hold is the choice already: their versions go up, and anything
	// this folder has that differs is merged with them, never dropped.
	if err := v.Choose(vault.KeepDevices); err != nil {
		return err
	}
	if _, err := state.Begin(former); err != nil {
		return err
	}
	cfg.Logf("recovery: this machine is now an atrium with a new key, waiting to be confirmed")
	return nil
}

// atriumRecovery wires recovery into an atrium's pairing: while it waits to be
// confirmed, a pairing confirms it instead of adding a device, and the device
// that confirms brings its list of paired devices.
func atriumRecovery(cfg Config, v *vault.Vault, pair *pairing.Atrium, devs *devices.List) (*recovery.State, error) {
	state, err := recovery.Open(cfg.ConfigDir)
	if err != nil {
		return nil, err
	}
	if !state.Started() {
		return state, nil
	}
	pair.SetRecovery(state.Pending, v.Epoch, state.Accept(devs))
	if state.Pending() {
		cfg.Logf("recovery: to confirm this atrium, pair one of your devices with it as usual (Settings, Devices, Pair a device). The device confirms it instead of pairing; your other devices then offer to follow it")
	}
	return state, nil
}

// mover is a device's side of recovery: it looks for an atrium that replaced
// its own while sync fails, and follows one only when the person says so.
type mover struct {
	cfg    Config
	set    *settings.Store
	key    *devicekey.Key
	engine *syncdev.Engine
	w      *recovery.Watcher

	mu sync.Mutex // one Follow at a time
}

func deviceRecovery(cfg Config, set *settings.Store, key *devicekey.Key, engine *syncdev.Engine) *mover {
	m := &mover{cfg: cfg, set: set, key: key, engine: engine}
	engine.KeepDevices = func(list []recovery.KnownDevice) {
		if err := recovery.SaveKnown(cfg.ConfigDir, list); err != nil {
			cfg.Logf("sync: keeping the list of paired devices: %v", err)
		}
	}
	m.w = &recovery.Watcher{
		Failing: func() bool { return engine.Status().Error != "" },
		Look:    m.look,
		Follow: func(o recovery.Offer) error {
			m.mu.Lock()
			defer m.mu.Unlock()
			return m.follow(o)
		},
		Logf: cfg.Logf,
	}
	engine.ID = key.ID
	engine.OnHandover = m.handover
	return m
}

// look checks the atriums announced nearby that are not this device's, and the
// addresses it knows (a new machine may have taken the old one's address).
func (m *mover) look(ctx context.Context) (*recovery.Offer, error) {
	link := m.set.Device().Atrium
	if link == nil {
		return nil, recovery.ErrNoneFound
	}
	known, err := recovery.LoadKnown(m.cfg.ConfigDir)
	if err != nil {
		return nil, err
	}
	if len(known) == 0 {
		return nil, recovery.ErrNoneFound // nothing to check a statement against
	}
	var addrs []string
	if found, err := discovery.Browse(ctx, 2*time.Second); err == nil {
		for _, f := range found {
			if f.ID != link.ID {
				addrs = append(addrs, f.Addrs...)
			}
		}
	}
	addrs = append(addrs, link.Addr)
	addrs = append(addrs, link.Addrs...)
	seen, err := recovery.LastSeen(m.cfg.ConfigDir)
	if err != nil {
		return nil, err
	}
	return recovery.Look(ctx, m.key, link.ID, addrs, known, seen)
}

// Offer is the confirmed atrium found to follow, if any.
func (m *mover) Offer() *recovery.Offer { return m.w.Offer() }

// LookNow looks for one at once.
func (m *mover) LookNow(ctx context.Context) *recovery.Offer { return m.w.LookNow(ctx) }

// Follow saves the new atrium's key and addresses and syncs with it from the
// next pass. This device's vault and sync records stay: the new epoch makes
// the next pass check every note and send what the atrium lacks.
func (m *mover) Follow() (*recovery.Offer, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	o := m.w.Offer()
	if o == nil {
		return nil, ErrNothingToFollow
	}
	return o, m.follow(*o)
}

// Confirm confirms a replacement atrium using magic words and emoji, then
// switches this device to follow it.
func (m *mover) Confirm(ctx context.Context, addr string, typed bool, words string, compare func([]pairing.Symbol) bool) (*recovery.Offer, error) {
	link := m.set.Device().Atrium
	if link == nil {
		return nil, errors.New("this device is not paired with an atrium, so it can't confirm a new one")
	}
	name := m.set.Device().Name
	if !pairing.ValidName(name) {
		return nil, pairing.ErrBadName
	}
	known, err := recovery.LoadKnown(m.cfg.ConfigDir)
	if err != nil {
		return nil, err
	}
	atriumID, err := pairing.ConfirmAtrium(ctx, addr, m.key, words, name, link.ID, known, compare)
	if err != nil {
		return nil, err
	}
	o := recovery.Offer{Atrium: atriumID, Addr: addr, By: name}
	if typed {
		o.Addrs = []string{addr}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.follow(o); err != nil {
		return nil, err
	}
	return &o, nil
}

// follow follows o; the caller holds mu.
func (m *mover) follow(o recovery.Offer) error {
	link := recovery.FollowLink(m.set.Device().Atrium, o)
	if err := m.set.SetAtrium(link); err != nil {
		return err
	}
	m.engine.Follow(syncsrv.ClientTLS(m.key, link.ID), link.Addr, link.Addrs)
	m.w.Clear()
	if o.Handover {
		m.cfg.Logf("sync: the atrium moved to another machine, %s; now following it", o.Name)
	} else {
		m.cfg.Logf("sync: now following the atrium %s, confirmed by %s", o.Name, o.By)
	}
	return nil
}

// handover is the engine's HandoverFunc: the atrium this device follows signed
// itself over to another machine, and said so in its hello. The statement is
// checked against the atrium this device follows; nobody else's counts.
//
// It runs inside a sync pass, so it takes no lock that Follow holds while it
// waits for the pass to end.
func (m *mover) handover(st recovery.Statement) (*tls.Config, string, []string, error) {
	link, err := recovery.HandoverLink(m.set.Device().Atrium, st)
	if err != nil {
		return nil, "", nil, err
	}
	if err := m.set.SetAtrium(link); err != nil {
		return nil, "", nil, err
	}
	m.w.Clear()
	return syncsrv.ClientTLS(m.key, link.ID), link.Addr, link.Addrs, nil
}
