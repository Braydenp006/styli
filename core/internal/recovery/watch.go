package recovery

import (
	"context"
	"errors"
	"sync"
	"time"
)

// LookEvery is how often a device looks for a moved atrium while it cannot
// sync with its own.
var LookEvery = 2 * time.Minute

// Watcher looks for a new atrium while this device cannot sync with the one
// it follows, and keeps the offer it finds for the person to accept. It only
// looks: following is the person's tap (see Follow in the app and the mobile
// core).
type Watcher struct {
	// Failing reports whether sync with the current atrium is failing now.
	Failing func() bool
	// Look looks once (see Look).
	Look func(ctx context.Context) (*Offer, error)
	// Follow, if set, follows an offer that needs no one to say so: one the
	// atrium this device follows signed over itself (Offer.Handover).
	Follow func(Offer) error
	Logf   func(string, ...any)

	mu    sync.Mutex
	offer *Offer
	poke  chan struct{}
}

// Run looks every LookEvery while Failing says so, until ctx ends.
func (w *Watcher) Run(ctx context.Context) {
	w.mu.Lock()
	if w.poke == nil {
		w.poke = make(chan struct{}, 1)
	}
	poke := w.poke
	w.mu.Unlock()
	t := time.NewTicker(LookEvery)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		case <-poke:
		}
		if w.Failing() {
			w.LookNow(ctx)
		}
	}
}

// LookNow looks once, whether sync is failing or not, and returns what it
// found (nil: nothing). A new offer replaces the one kept.
func (w *Watcher) LookNow(ctx context.Context) *Offer {
	o, err := w.Look(ctx)
	if err != nil {
		if !errors.Is(err, ErrNoneFound) || w.Offer() == nil {
			if w.Logf != nil && ctx.Err() == nil {
				w.Logf("recovery: %v", err)
			}
		}
		return nil
	}
	w.mu.Lock()
	changed := w.offer == nil || w.offer.Atrium != o.Atrium
	w.offer = o
	w.mu.Unlock()
	if o.Handover && w.Follow != nil {
		if err := w.Follow(*o); err != nil {
			if w.Logf != nil {
				w.Logf("recovery: following the atrium to the machine it moved to: %v", err)
			}
		}
		return o
	}
	if changed && w.Logf != nil {
		w.Logf("recovery: a new atrium, %s at %s, was confirmed by %q; follow it to sync again", o.Name, o.Addr, o.By)
	}
	return o
}

// Poke asks Run to check now rather than at the next tick.
func (w *Watcher) Poke() {
	w.mu.Lock()
	p := w.poke
	w.mu.Unlock()
	if p != nil {
		select {
		case p <- struct{}{}:
		default:
		}
	}
}

// Offer is the new atrium found, if any.
func (w *Watcher) Offer() *Offer {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.offer == nil {
		return nil
	}
	o := *w.offer
	return &o
}

// Clear forgets the offer (it was followed).
func (w *Watcher) Clear() {
	w.mu.Lock()
	w.offer = nil
	w.mu.Unlock()
}
