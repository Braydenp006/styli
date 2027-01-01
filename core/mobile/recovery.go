package mobile

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"styli/core/internal/discovery"
	"styli/core/internal/pairing"
	"styli/core/internal/recovery"
	"styli/core/internal/syncdev"
	"styli/core/internal/syncsrv"
)

// Replacing an atrium that is gone (see the recovery package). One paired
// device confirms the new atrium with the magic words and the emoji
// (ConfirmAtrium); every other device, while it cannot reach its atrium, looks
// for one so confirmed and follows it only when the person taps yes
// (MovedAtrium, FollowMovedAtrium). Nothing is sent to the new atrium before.

// wireRecovery has e keep the atrium's list of devices, and makes the watcher
// that looks for a new atrium while sync fails.
func (c *Core) wireRecovery(e *syncdev.Engine) {
	e.KeepDevices = func(list []recovery.KnownDevice) {
		if err := recovery.SaveKnown(c.configDir, list); err != nil {
			c.logf("sync: keeping the list of paired devices: %v", err)
		}
	}
	w := &recovery.Watcher{
		Failing: func() bool { return e.Status().Error != "" },
		Look:    c.lookForMoved,
		Logf:    c.logf,
	}
	// A handover needs no tap: the atrium this tablet follows signed it.
	w.Follow = func(o recovery.Offer) error { return c.follow(e, w, o) }
	c.moved = w
	e.ID = c.key.ID
	e.OnHandover = func(st recovery.Statement) (*tls.Config, string, []string, error) {
		// Inside a sync pass: no lock that follow holds while it waits for one.
		link, err := recovery.HandoverLink(c.set.Device().Atrium, st)
		if err != nil {
			return nil, "", nil, err
		}
		if err := c.set.SetAtrium(link); err != nil {
			return nil, "", nil, err
		}
		w.Clear()
		c.logf("sync: the atrium moved to another machine; now following it at %s", link.Addr)
		return syncsrv.ClientTLS(c.key, link.ID), link.Addr, link.Addrs, nil
	}
}

func (c *Core) lookForMoved(ctx context.Context) (*recovery.Offer, error) {
	link := c.set.Device().Atrium
	if link == nil {
		return nil, recovery.ErrNoneFound
	}
	known, err := recovery.LoadKnown(c.configDir)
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
	seen, err := recovery.LastSeen(c.configDir)
	if err != nil {
		return nil, err
	}
	return recovery.Look(ctx, c.key, link.ID, addrs, known, seen)
}

func (c *Core) movedOffer() *recovery.Offer {
	c.mu.Lock()
	w := c.moved
	c.mu.Unlock()
	if w == nil {
		return nil
	}
	return w.Offer()
}

// MovedAtrium is a JSON object {"moved": offer or null}: the new atrium found
// to follow, with "name", "addr", "by" (the device that confirmed it) and "at".
// look true looks now (up to 20 seconds) rather than giving the last result.
func (c *Core) MovedAtrium(look bool) string {
	c.mu.Lock()
	w := c.moved
	c.mu.Unlock()
	var o *recovery.Offer
	if w != nil {
		o = w.Offer()
		if look {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			o = w.LookNow(ctx)
			cancel()
		}
	}
	b, _ := json.Marshal(map[string]any{"moved": o})
	return string(b)
}

// FollowMovedAtrium follows the new atrium MovedAtrium found, after the
// person said yes. This device's notes and sync records stay; the next sync
// checks every note against the new atrium and sends what it lacks.
func (c *Core) FollowMovedAtrium() error {
	c.mu.Lock()
	e, w := c.engine, c.moved
	c.mu.Unlock()
	if e == nil || w == nil {
		return errors.New("this device is not paired with an atrium")
	}
	o := w.Offer()
	if o == nil {
		return errors.New("no new atrium has been found to follow")
	}
	return c.follow(e, w, *o)
}

// follow saves the new atrium as this device's and points the engine at it.
// It holds no lock of the core's: the engine waits for a pass under way.
func (c *Core) follow(e *syncdev.Engine, w *recovery.Watcher, o recovery.Offer) error {
	c.followMu.Lock()
	defer c.followMu.Unlock()
	link := recovery.FollowLink(c.set.Device().Atrium, o)
	if err := c.set.SetAtrium(link); err != nil {
		return err
	}
	if e != nil {
		e.Follow(syncsrv.ClientTLS(c.key, link.ID), link.Addr, link.Addrs)
	}
	if w != nil {
		w.Clear()
	}
	c.logf("sync: now following the atrium %s", link.Addr)
	return nil
}

// ConfirmAtrium confirms, from this paired device, the new atrium that
// replaces a lost one (started with styli serve --recover), using the magic
// words from its screen, and then follows it. Like Pair, it returns at once
// and the listener hears the rest (OnEmoji, then OnFinished). Besides Pair's
// codes, OnFinished may give "same_atrium" or "not_recovering".
func (c *Core) ConfirmAtrium(addr, words string, typed bool, l PairListener) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	link := c.set.Device().Atrium
	if c.engine == nil || link == nil {
		return errors.New("this device is not paired with an atrium, so it can't confirm a new one")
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
	known, err := recovery.LoadKnown(c.configDir)
	if err != nil {
		return err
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
		atriumID, err := pairing.ConfirmAtrium(ctx, addr, c.key, w, name, link.ID, known, compare)
		c.mu.Lock()
		c.pairing = nil
		e, mw := c.engine, c.moved
		c.mu.Unlock()
		if err == nil {
			o := recovery.Offer{Atrium: atriumID, Addr: addr, By: name}
			if typed {
				o.Addrs = []string{addr}
			}
			if ferr := c.follow(e, mw, o); ferr != nil {
				err = fmt.Errorf("confirmed, but this device could not save it: %w", ferr)
			}
		}
		code, msg := confirmResult(err)
		l.OnFinished(code, msg)
	}()
	return nil
}

func confirmResult(err error) (code, msg string) {
	switch {
	case errors.Is(err, pairing.ErrSameAtrium):
		return "same_atrium", "That is the atrium this device already syncs with, not a new one."
	case errors.Is(err, pairing.ErrNotRecovering):
		return "not_recovering", "That atrium isn't waiting to be confirmed. Start the new atrium in recovery mode first."
	case errors.Is(err, pairing.ErrRevokedKey):
		return "revoked_key", "This device was removed from your atrium, so it can't confirm a new one. Use another of your devices."
	case errors.Is(err, pairing.ErrClock):
		return "clock", "This device's clock is more than a day ahead of the new atrium's. Set both clocks right, then start again with new words."
	case errors.Is(err, pairing.ErrNotAdmin):
		return "not_admin", "Confirm the new atrium from a device that can pair new devices. Your other devices only follow one of those."
	}
	return pairResult(err)
}
