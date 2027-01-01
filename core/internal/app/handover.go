package app

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"styli/core/internal/aiqueue"
	"styli/core/internal/devicekey"
	"styli/core/internal/devices"
	"styli/core/internal/discovery"
	"styli/core/internal/handover"
	"styli/core/internal/maid"
	"styli/core/internal/recovery"
	"styli/core/internal/settings"
	"styli/core/internal/syncdev"
	"styli/core/internal/vault"
)

// Moving the atrium to another machine while it still works (see handover and
// docs/ATRIUM-HANDOVER.md). The old atrium freezes, the new machine copies
// its vault as a device, and once the old atrium has signed it over, the new
// machine starts again as the atrium (Run returns ErrBecameAtrium).

// ErrBecameAtrium is Run's answer when this machine took over as the atrium:
// start it again, and it runs as one.
var ErrBecameAtrium = errors.New("this machine is the atrium now; starting again as the atrium")

// ErrRecoverHere is Run's answer when the person made this device the atrium
// that replaces a lost one (Config.RecoverHere): start again with Recover.
var ErrRecoverHere = errors.New("making this machine the atrium that replaces the lost one; starting again")

// HandoverDir is where a device copies the atrium's files, in its config folder.
const HandoverDir = "handover"

// finishHandover puts a finished copy in place, before the vault is opened.
// It returns the statement that made this machine the atrium, or nil.
func finishHandover(cfg Config) (*recovery.Statement, error) {
	dir := filepath.Join(cfg.ConfigDir, HandoverDir)
	if !handover.Ready(dir) {
		return nil, nil
	}
	cfg.Logf("handover: this machine is taking over as the atrium; putting the copied files in place")
	if aside, err := syncdev.SetAside(cfg.Vault); err != nil {
		return nil, err
	} else if aside != "" {
		cfg.Logf("handover: this device's own sync records were moved to %s (nothing was deleted)", aside)
	}
	st, err := handover.Finish(dir, cfg.Vault, cfg.ConfigDir)
	if err != nil {
		return nil, err
	}
	return st, nil
}

// arrived records, once the vault is open, that this machine is the atrium:
// it follows no atrium now, and shows the statement to devices that find it
// before they see the old atrium's. The copy is removed last, so a start cut
// short does it all again.
func arrived(cfg Config, set *settings.Store, st recovery.Statement) error {
	if set.Device().Atrium != nil {
		if err := set.SetAtrium(nil); err != nil {
			return err
		}
	}
	hs, err := handover.Open(cfg.ConfigDir)
	if err != nil {
		return err
	}
	if err := hs.SetArrived(st); err != nil {
		return err
	}
	if cfg.BecameAtrium != nil {
		if err := cfg.BecameAtrium(); err != nil {
			return err
		}
	}
	// The devices came with the atrium, and the person here agreed to the move.
	if err := devices.TrustAll(cfg.Vault, cfg.ConfigDir); err != nil {
		return err
	}
	if err := handover.Clear(filepath.Join(cfg.ConfigDir, HandoverDir)); err != nil {
		return err
	}
	cfg.Logf("handover: this machine is the atrium now; devices follow it by themselves")
	return nil
}

// atriumHandover is the old atrium's side: its record of a move, the copy it
// serves, and the pause of everything that changes the vault while it moves.
func atriumHandover(cfg Config, v *vault.Vault, key *devicekey.Key, ai *aiqueue.Queue, m *maid.Maid) (*handover.State, *handover.Source, error) {
	hs, err := handover.Open(cfg.ConfigDir)
	if err != nil {
		return nil, nil, err
	}
	out := filepath.Join(cfg.ConfigDir, "handover-out")
	freeze := func(i handover.Info) {
		if ai == nil {
			return
		}
		if i.Phase != "" {
			ai.Pause()
		} else {
			ai.Resume()
		}
	}
	hs.OnChange = func(i handover.Info) {
		freeze(i)
		if i.Phase == "" {
			os.RemoveAll(out) // a move that was stopped
		}
	}
	freeze(hs.Info())
	m.SetPaused(hs.Frozen)
	src := &handover.Source{
		State:     hs,
		VaultRoot: cfg.Vault,
		Key:       key,
		Name:      func() string { return "styli-" + key.ID[:8] },
		Epoch:     v.Epoch,
		Seq:       v.Seq,
		Extra: func() (map[string]string, error) {
			extra := map[string]string{}
			if _, err := os.Stat(filepath.Join(cfg.ConfigDir, "seq")); err == nil {
				extra[handover.SeqFile] = filepath.Join(cfg.ConfigDir, "seq")
			}
			if ai != nil {
				if err := os.MkdirAll(out, 0o700); err != nil {
					return nil, err
				}
				db := filepath.Join(out, "ai.db")
				if err := ai.Snapshot(db); err != nil {
					return nil, err
				}
				extra[handover.AIFile] = db
			}
			return extra, nil
		},
	}
	return hs, src, nil
}

// deviceHandover is a device's side: it says it can be an atrium, and when the
// atrium moves to it, it asks the person here (the desktop window, or styli
// take-over), then copies the vault once a sync pass has sent its own changes.
// became is closed once the copy is ready.
func deviceHandover(ctx context.Context, cfg Config, set *settings.Store, key *devicekey.Key, engine *syncdev.Engine, became chan<- struct{}) *handover.Copier {
	engine.SetCanHost()
	_, port, _ := net.SplitHostPort(DefaultSyncAddr)
	p, _ := strconv.Atoi(port)
	cp := &handover.Copier{
		Do:        engine.Request,
		VaultRoot: cfg.Vault,
		Dir:       filepath.Join(cfg.ConfigDir, HandoverDir),
		Addrs:     func() []string { return discovery.LocalAddrs(p) },
		Logf:      cfg.Logf,
		ID:        key.ID,
	}
	go func() {
		t := time.NewTicker(2 * time.Second)
		defer t.Stop()
		wait := time.Time{}
		var seen time.Time // when this machine first saw the atrium moving to it
		told := false      // whether the old atrium knows the person here said no
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
			s := engine.Status()
			h := s.Handover
			if h == nil || h.To != key.ID {
				seen = time.Time{}
				told = false
				cp.NotAsked()
				continue
			}
			link := set.Device().Atrium
			if link == nil {
				continue
			}
			allowed := cp.Asked(link.ID, *h)
			if seen.IsZero() {
				seen = time.Now()
				if !allowed {
					cfg.Logf("handover: the atrium asks to move to this computer. Nothing is copied until you confirm it here: in the Styli window, or with styli take-over --vault %s", cfg.Vault)
				}
			}
			if !allowed {
				if _, no := cp.Question(); no && !told {
					told = true
					if err := cp.Declined(ctx); err != nil {
						cfg.Logf("handover: the atrium couldn't be told that this computer said no; stop the move on the atrium: %v", err)
					}
				}
				continue
			}
			if time.Now().Before(wait) {
				continue
			}
			// Copy once this machine's own changes have gone (a pass that
			// worked after it saw the move), or to go on with a copy started.
			if !(h.Phase == handover.Moving && s.Error == "" && s.LastSync.After(seen)) && h.Phase != handover.Copying {
				continue
			}
			cfg.Logf("handover: the atrium is moving to this machine; copying its vault")
			if _, err := cp.Run(ctx); err != nil {
				if ctx.Err() != nil {
					return
				}
				cfg.Logf("handover: %v; trying again in a minute", err)
				wait = time.Now().Add(time.Minute)
				continue
			}
			cfg.Logf("handover: the copy is checked and signed; starting again as the atrium")
			close(became)
			return
		}
	}()
	return cp
}
