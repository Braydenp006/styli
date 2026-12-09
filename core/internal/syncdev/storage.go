package syncdev

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"styli/core/internal/syncsrv"
	"styli/core/internal/vault"
)

// Storage states (see "Storage states in phase 5" in DESIGN.md): a note of a
// kind this device keeps online-only arrives as cleared, with no files fetched.

// The kinds a device can keep online-only.
const (
	KindMarkdown = "markdown" // any group that is not a notebook
	KindInk      = "ink"      // a notebook
	KindPDF      = "pdf"      // a notebook made from a PDF, or an imported PDF with no Markdown yet
)

// Kind is which of the kinds above g is.
func Kind(g vault.Group) string {
	pdf := false
	for _, f := range g.Files {
		pdf = pdf || strings.HasSuffix(strings.ToLower(f.Path), ".pdf")
	}
	switch {
	case g.Dir != "" && pdf, g.Dir == "" && g.Note == nil && pdf:
		return KindPDF
	case g.Dir != "":
		return KindInk
	}
	return KindMarkdown
}

// arrivesOnlineOnly reports whether a group new to this device stays on the
// atrium only. Not one this device has in its trash, nor one it already holds
// a never-synced copy of (adopted, as in pull, so it is not sent twice): those
// sync as before.
func (e *Engine) arrivesOnlineOnly(p *pass, id string, remote *syncsrv.Group) (bool, error) {
	if remote == nil || remote.Deleted || !e.OnlineOnly[Kind(fromWire(*remote))] {
		return false, nil
	}
	if _, err := e.v.Trashed(id); !errors.Is(err, vault.ErrNotFound) {
		return false, err
	}
	_, here, err := e.adoptable(p, fromWire(*remote))
	return !here, err
}

// arriveOnlineOnly records a new group as on the atrium only: a cleared base
// with no text, since no copy was ever here (a download pulls it whole).
func (e *Engine) arriveOnlineOnly(id string, remote syncsrv.Group) error {
	b := e.baseOf(fromWire(remote), nil)
	b.Cleared, b.OnlineOnly = true, true
	return e.rec.saveBase(id, b)
}

// ErrQueued means a download could not finish now (the atrium is out of reach,
// or busy with the note); it is tried again at every sync until it is here.
var ErrQueued = errors.New("it downloads at the next sync")

// Download brings a note that is not on this device (cleared, or arrived
// online-only) here, to keep and sync like any other. The wish is saved first,
// so if it cannot finish now it is queued (ErrQueued). A note already here is
// left as it is.
func (e *Engine) Download(ctx context.Context, id string) error {
	if err := e.want(id); err != nil {
		return err
	}
	serr := e.Sync(ctx)
	b, err := e.rec.base(id)
	if err != nil {
		return err
	}
	if b == nil || !b.Cleared {
		return nil
	}
	if b.Wanted {
		why := ""
		for _, w := range e.Status().Waiting {
			if w.ID == id {
				why = w.Reason
			}
		}
		if why == "" && serr != nil {
			why = serr.Error()
		}
		if why == "" {
			return ErrQueued
		}
		return fmt.Errorf("%w: %s", ErrQueued, why)
	}
	return errors.New("this note was deleted everywhere, so there is nothing to download")
}

// want marks a cleared group as wanted here.
func (e *Engine) want(id string) error {
	e.passMu.Lock()
	defer e.passMu.Unlock()
	if _, err := e.v.Get(id); err == nil {
		return nil // here already
	} else if !errors.Is(err, vault.ErrNotFound) {
		return err
	}
	b, err := e.rec.base(id)
	if err != nil {
		return err
	}
	if b == nil || !b.Cleared {
		return vault.ErrNotFound
	}
	if b.Wanted {
		return nil
	}
	if b.There != nil && b.There.Deleted {
		return errors.New("this note was deleted everywhere, so there is nothing to download")
	}
	b.Wanted = true
	return e.rec.saveBase(id, *b)
}

// downloadWanted downloads a wanted cleared group. A copy in this device's trash
// (cleared from here) comes back and syncs from the base it was cleared at, so
// the atrium's newer version is pulled over it and nothing is thrown away.
// Otherwise the atrium's version is pulled whole; the base stays cleared until
// the pull writes the new one, so an interrupted download is tried again.
func (e *Engine) downloadWanted(ctx context.Context, p *pass, id string, base *Base) error {
	if t, err := e.v.Trashed(id); err == nil && t.LocalOnly {
		if err := e.v.Restore(id, ""); err != nil {
			return groupErr(err, "putting this device's copy back from its trash failed")
		}
		local, err := e.v.Get(id)
		if err != nil {
			return err
		}
		e.refresh(id)
		return e.cleared(ctx, p, id, base, local)
	} else if err != nil && !errors.Is(err, vault.ErrNotFound) {
		return err
	}
	now, err := e.c.group(ctx, id)
	if err != nil {
		var ae *apiError
		switch {
		case errors.As(err, &ae) && ae.Code == "not_found":
			now = goneThere(id, base)
		case errors.As(err, &ae) && ae.Code == "changed":
			return held("the atrium is catching up on an edit made there; trying again soon")
		default:
			return groupErr(err, "downloading a note failed")
		}
	}
	if now.Deleted {
		nb := *base
		nb.Wanted, nb.There = false, &now
		if err := e.rec.saveBase(id, nb); err != nil {
			return err
		}
		return &skip{"this note was deleted everywhere, so it was not downloaded", false}
	}
	return e.decide(ctx, p, id, nil, vault.Group{}, false, &now)
}
