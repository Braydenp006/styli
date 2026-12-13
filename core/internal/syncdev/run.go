package syncdev

import (
	"context"
	"errors"
	"time"
)

// How long Run waits before trying again: after a pass that could not finish
// (the atrium is unreachable), growing up to MaxBackoff; after a pass that
// left groups waiting, Retry.
var (
	MinBackoff = 2 * time.Second
	MaxBackoff = 5 * time.Minute
	Retry      = time.Minute
	// After an edit here, Run waits until the vault has been still for
	// Debounce (at most MaxDebounce), so typing makes one pass, not one a save.
	Debounce    = 750 * time.Millisecond
	MaxDebounce = 5 * time.Second
)

// Run syncs until ctx ends: a pass now, then another whenever the atrium
// reports a change (a long poll), this vault changes, or a retry is due.
func (e *Engine) Run(ctx context.Context) {
	backoff := time.Duration(0)
	for {
		changed := e.v.Changed() // taken first, so an edit during the pass starts another
		err := e.Sync(ctx)
		if ctx.Err() != nil {
			return
		}
		if err == nil {
			if terr := e.trimCache(ctx); terr != nil {
				e.logf("sync: making room for cached notes: %v", terr)
			}
			e.refreshNexus(ctx)
		}
		switch {
		case errors.Is(err, ErrMoving):
			backoff = 0 // not a failure: look again soon, to follow it once it has moved
			if !sleep(ctx, Retry, nil, e.poke) {
				return
			}
		case err != nil:
			backoff = min(max(2*backoff, MinBackoff), MaxBackoff)
			e.logf("sync: %v; trying again in %s", err, backoff)
			if !sleep(ctx, backoff, nil, e.poke) {
				return
			}
		case e.holding():
			backoff = 0
			if !sleep(ctx, Retry, changed, e.poke) || !e.stillHere(ctx, changed) {
				return
			}
		default:
			backoff = 0
			if !e.waitForChange(ctx, changed) || !e.stillHere(ctx, changed) {
				return
			}
		}
	}
}

// stillHere, if changed has fired (this vault changed), waits until the vault
// has had no change for Debounce, or MaxDebounce has passed. False means ctx
// ended.
func (e *Engine) stillHere(ctx context.Context, changed <-chan struct{}) bool {
	select {
	case <-changed:
	default:
		return true // woken by the atrium or a retry: no edit to wait out
	}
	end := time.Now().Add(MaxDebounce)
	for {
		next := e.v.Changed()
		left := time.Until(end)
		if left <= 0 {
			return true
		}
		t := time.NewTimer(min(Debounce, left))
		select {
		case <-ctx.Done():
			t.Stop()
			return false
		case <-next:
			t.Stop() // another change: wait again
		case <-e.poke:
			t.Stop() // asked to sync now (a new atrium): go ahead
			return true
		case <-t.C:
			return true
		}
	}
}

// holding reports whether the last pass left groups waiting.
func (e *Engine) holding() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return len(e.status.Waiting) > 0
}

// waitForChange returns once the atrium has a change past the cursor (or the
// long poll ends), or this vault changes. False means ctx ended.
func (e *Engine) waitForChange(ctx context.Context, local <-chan struct{}) bool {
	cur, err := e.rec.cursor()
	if err != nil {
		return sleep(ctx, Retry, local, e.poke)
	}
	pollCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	done := make(chan struct{})
	go func() {
		defer close(done)
		e.client().changes(pollCtx, cur.Since, int(30))
	}()
	select {
	case <-ctx.Done():
		return false
	case <-local:
	case <-done:
	case <-e.poke:
	}
	return true
}

// sleep waits d, or until wake is closed or poke gets a value. False means ctx
// ended.
func sleep(ctx context.Context, d time.Duration, wake, poke <-chan struct{}) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
	case <-wake:
	case <-poke:
	}
	return true
}
