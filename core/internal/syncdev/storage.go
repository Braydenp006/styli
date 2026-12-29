package syncdev

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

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
// left as it is, and kept for good if it was cached.
func (e *Engine) Download(ctx context.Context, id string) error {
	if err := e.uncache(id); err != nil {
		return err
	}
	return e.fetchHere(ctx, id)
}

func (e *Engine) fetchHere(ctx context.Context, id string) error {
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
	t, err := e.v.Trashed(id)
	if err != nil && !errors.Is(err, vault.ErrNotFound) {
		return err
	}
	now, gerr := e.c.group(ctx, id)
	if gerr != nil {
		var ae *apiError
		switch {
		case errors.As(gerr, &ae) && ae.Code == "not_found":
			now = goneThere(id, base)
		case errors.As(gerr, &ae) && ae.Code == "changed":
			return held("the atrium is catching up on an edit made there; trying again soon")
		default:
			return groupErr(gerr, "downloading a note failed")
		}
	}
	if err == nil && t.LocalOnly && !now.Deleted {
		if err := e.putBack(id, base, now); err != nil {
			return groupErr(err, "putting this device's copy back from its trash failed")
		}
		local, err := e.v.Get(id)
		if err != nil {
			return err
		}
		e.refresh(id)
		return e.cleared(ctx, p, id, base, local)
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

// SetOnlineOnly changes which kinds of note arrive online-only (see
// OnlineOnly), from the next pass. Notes already here stay.
func (e *Engine) SetOnlineOnly(kinds map[string]bool) {
	e.passMu.Lock()
	e.OnlineOnly = kinds
	e.passMu.Unlock()
}

// WantAll asks for every note not on this device, to keep for good (as
// Download), and makes every cached note kept for good too: what switching to
// Full sync does. The downloads run at the next pass.
func (e *Engine) WantAll() error {
	e.cacheMu.Lock()
	defer e.cacheMu.Unlock()
	e.passMu.Lock()
	defer e.passMu.Unlock()
	if err := e.rec.saveCached(map[string]time.Time{}); err != nil {
		return err
	}
	ids, err := e.rec.baseIDs()
	if err != nil {
		return err
	}
	for _, id := range ids {
		b, err := e.rec.base(id)
		if err != nil {
			return err
		}
		if b == nil || !b.Cleared || b.Wanted || (b.There != nil && b.There.Deleted) {
			continue
		}
		b.Wanted = true
		if err := e.rec.saveBase(id, *b); err != nil {
			return err
		}
	}
	return nil
}

// NotHere is a note that is on the atrium but not on this device.
type NotHere struct {
	ID          string `json:"id"`
	Path        string `json:"path"`        // a notebook's folder, or the note's (or its first file's) path
	Kind        string `json:"kind"`        // KindMarkdown, KindInk or KindPDF
	Downloading bool   `json:"downloading"` // asked for, and not here yet
}

// NotHereList lists the notes that are on the atrium but not on this device,
// as the atrium last showed them. Notes deleted everywhere are left out.
//
// shortcut: reads every base each call; keep a list beside them if it gets slow with many notes.
func (e *Engine) NotHereList() ([]NotHere, error) {
	ids, err := e.rec.baseIDs()
	if err != nil {
		return nil, err
	}
	out := []NotHere{}
	for _, id := range ids {
		b, err := e.rec.base(id)
		if err != nil {
			return nil, err
		}
		if b == nil || !b.Cleared || b.Deleted != 0 {
			continue
		}
		if _, err := e.v.Get(id); err == nil {
			continue // a copy came back; the next pass lifts the mark
		}
		g := b.Group(id)
		if b.There != nil {
			if b.There.Deleted {
				continue
			}
			g = fromWire(*b.There)
		}
		p := g.Dir
		if p == "" {
			p = firstPath(g)
		}
		out = append(out, NotHere{ID: id, Path: p, Kind: Kind(g), Downloading: b.Wanted})
	}
	slices.SortFunc(out, func(a, b NotHere) int { return strings.Compare(a.Path, b.Path) })
	return out, nil
}

// Search asks the atrium's search index, as JSON {"hits":[{"id","title",
// "path","snippet"}]}; snippets mark matches as store.MatchStart and MatchEnd
// do. ErrOldAtrium means the atrium cannot search for devices.
// SearchMeaning asks the atrium for the notes closest in meaning to q (GET /sync/v1/search/meaning), answering its
// JSON as it is. NoMeaning tells its refusal when the atrium has no linking reader.
func (e *Engine) SearchMeaning(ctx context.Context, q string) ([]byte, error) {
	return e.askPath(ctx, http.MethodGet, "/sync/v1/search/meaning?q="+url.QueryEscape(q), 1<<20)
}

// NoMeaning is whether err is the atrium saying it cannot search by meaning (no linking reader, or too old to know how).
func NoMeaning(err error) bool {
	var ae *apiError
	return errors.Is(err, ErrOldAtrium) || (errors.As(err, &ae) && ae.Code == "no_meaning")
}

func (e *Engine) Search(ctx context.Context, q string) ([]byte, error) {
	const limit = 4 << 20
	b, err := e.askPath(ctx, http.MethodGet, "/sync/v1/search?q="+url.QueryEscape(q), limit+1)
	if err == nil && len(b) > limit {
		return nil, errors.New("too many search results to send")
	}
	return b, err
}
