package syncdev

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"styli/core/internal/syncsrv"
	"styli/core/internal/vault"
)

// Why Clear refused. Nothing was removed in any of these cases.
var (
	ErrUnsynced      = errors.New("this note has changes the atrium doesn't have yet")
	ErrAtriumDiffers = errors.New("the atrium doesn't hold this exact version yet")
	ErrUnreachable   = errors.New("the atrium couldn't be reached to confirm it holds this version")
)

// Clear removes group id from this device only: its copy goes to this
// device's trash, and the note stays on the atrium. It goes ahead only when
// the copy here is exactly what this device and the atrium last agreed on (no
// unsynced change, none waiting to be scanned) and the atrium confirms, now,
// that it holds that same state. See "safe clearing" in DESIGN.md.
//
// Order, for crashes: the base is marked Cleared first, then the copy moves.
// A crash in between leaves a live copy with a cleared base, which the next
// pass treats as a copy that came back (cleared).
func (e *Engine) Clear(ctx context.Context, id string) error { return e.clear(ctx, id, nil) }

// errReopened: the note was opened while it was being cleared to make room.
var errReopened = errors.New("sync: opened again meanwhile")

// clear is Clear that, if keep is given, clears only if keep still says so
// once the atrium has confirmed it (the note was not opened meanwhile).
func (e *Engine) clear(ctx context.Context, id string, keep func() bool) error {
	e.passMu.Lock()
	defer e.passMu.Unlock()
	local, err := e.v.Verify(id)
	if errors.Is(err, vault.ErrConflict) {
		return ErrUnsynced // edited outside the app, not scanned yet
	}
	if err != nil {
		return err
	}
	base, err := e.rec.base(id)
	if err != nil {
		return err
	}
	if base == nil || base.Cleared || base.Deleted != 0 || base.Parked != nil || !vault.SameState(local, base.Group(id)) {
		return ErrUnsynced
	}
	// The same protocol rule as a pass, before anything is asked of the atrium.
	h, err := e.c.hello(ctx)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrUnreachable, err)
	}
	if err := e.checkProtocol(h.Protocol); err != nil {
		return err
	}
	r, err := e.c.group(ctx, id)
	if err != nil {
		var ae *apiError
		if errors.As(err, &ae) && ae.Status < 500 {
			return ErrAtriumDiffers // changed there and not scanned yet, or gone
		}
		return fmt.Errorf("%w: %w", ErrUnreachable, err)
	}
	if r.Deleted || !vault.SameState(fromWire(r), local) {
		return ErrAtriumDiffers
	}

	if keep != nil && !keep() {
		return errReopened
	}
	nb := *base
	nb.Cleared = true
	if err := e.rec.saveBase(id, nb); err != nil {
		return err
	}
	if err := e.v.TrashIfVerified(id, local.Rev); err != nil {
		// Changed here in between: the copy stays, so its base must not say
		// cleared. If even that fails, the next pass checks it again anyway.
		if uerr := e.rec.saveBase(id, *base); uerr != nil {
			return errors.Join(err, uerr)
		}
		if errors.Is(err, vault.ErrConflict) {
			return ErrUnsynced
		}
		return err
	}
	e.unindex(id)
	e.logf("sync: %s removed from this device only; it stays on the atrium", firstPath(local))
	return nil
}

// clearedInDoubt handles a group cleared from this device when the atrium has
// been restored from a backup since. It was cleared because the atrium held it;
// if it does not hold that version now, the copy comes back out of this device's
// trash and syncs, before someone empties it.
func (e *Engine) clearedInDoubt(ctx context.Context, p *pass, id string, base *Base, remote *syncsrv.Group) error {
	if remote == nil {
		now, err := e.c.group(ctx, id)
		var ae *apiError
		switch {
		case err == nil:
			remote = &now
		case errors.As(err, &ae) && ae.Code == "not_found":
		default:
			return groupErr(err, "asking the restored atrium about a note removed from this device failed")
		}
	}
	if remote != nil && !remote.Deleted && vault.SameState(fromWire(*remote), base.Group(id)) {
		base.Rev, base.Epoch = remote.Rev, e.epoch
		return e.rec.saveBase(id, *base)
	}
	there := remote != nil && !remote.Deleted
	if _, err := e.v.Trashed(id); errors.Is(err, vault.ErrNotFound) {
		// No copy here at all: this device has no version to defend, and takes over what the atrium has now.
		nb := *base
		if there {
			nb = e.baseOf(fromWire(*remote), nil)
			nb.Cleared, nb.OnlineOnly, nb.Wanted = true, true, base.Wanted
		} else {
			gone := goneThere(id, base)
			nb.There, nb.Rev, nb.Epoch = &gone, 0, e.epoch
		}
		if err := e.rec.saveBase(id, nb); err != nil || !nb.Wanted {
			return err
		}
		return e.downloadWanted(ctx, p, id, &nb)
	}
	err := e.v.Restore(id, "") // this copy's own place first, as the atrium's may be from the backup
	if errors.Is(err, vault.ErrExists) && there {
		err = e.putBack(id, base, *remote)
	}
	if err != nil {
		return groupErr(err, "putting back a note the restored atrium does not hold failed")
	}
	local, err := e.v.Get(id)
	if err != nil {
		return err
	}
	e.logf("sync: the restored atrium does not hold %s as it was when it was removed from this device; putting it back", firstPath(local))
	e.refresh(id)
	return e.cleared(ctx, p, id, base, local)
}

// putBack takes this device's copy of a cleared group out of its trash, to where the atrium has the group now: its old
// name may be another note's. That place then counts as agreed, so it is never sent as a rename made here. A stop
// between the two leaves a copy where the atrium has it, which is no rename either.
func (e *Engine) putBack(id string, base *Base, remote syncsrv.Group) error {
	r := fromWire(remote)
	if err := e.v.RestoreAs(id, r); errors.Is(err, vault.ErrBadGroup) {
		return e.v.Restore(id, "") // not the same files there: the merge sorts it out
	} else if err != nil {
		return err
	}
	b := base.Group(id)
	if b.Dir != "" {
		at := func(fs []vault.File) (out []vault.File) {
			for _, f := range fs {
				out = append(out, vault.File{Path: r.Dir + strings.TrimPrefix(f.Path, b.Dir), Version: f.Version})
			}
			return out
		}
		base.Dir, base.Files, base.Gone = r.Dir, at(b.Files), at(b.Gone)
		return e.rec.saveBase(id, *base)
	}
	if b.Note != nil {
		base.Note = &vault.File{Path: r.Note.Path, Version: b.Note.Version}
	}
	base.Files = slices.Clone(b.Files)
	for i := range base.Files {
		base.Files[i].Path = r.Files[i].Path
	}
	return e.rec.saveBase(id, *base)
}

// cleared handles a group cleared from this device whose copy is here again:
// restored from this device's trash, or a crash between marking the base and
// moving the copy. Nothing about it synced while it was cleared, so the atrium
// is asked what it holds now, and the group then syncs as usual from the base
// it was cleared at. The mark is lifted only once that has succeeded, so an
// interrupted pass asks again.
func (e *Engine) cleared(ctx context.Context, p *pass, id string, base *Base, local vault.Group) error {
	nb := *base
	nb.Cleared, nb.There, nb.Wanted = false, nil, false
	var remote *syncsrv.Group
	fresh, err := e.c.group(ctx, id)
	if err == nil {
		remote = &fresh
	} else {
		var ae *apiError
		if !errors.As(err, &ae) || ae.Status >= 500 {
			return err
		}
		switch ae.Code {
		case "changed":
			return held("the atrium is catching up on an edit made there; trying again soon")
		case "not_found":
			if e.asks() && e.doubts(base) {
				break // decide asks
			}
			if p.restored || e.doubts(base) {
				// The restored atrium's backup is older than this copy: send it as new.
				e.logf("sync: %s is not on the restored atrium; sending it again", firstPath(local))
				if err := e.rec.removeBase(id); err != nil {
					return err
				}
				return e.push(ctx, p, id, local, nil, vault.Group{})
			}
			if vault.SameState(local, base.Group(id)) {
				// Deleted everywhere and emptied from the atrium's trash while
				// cleared here: the copy goes back to this device's trash.
				if _, err := e.v.TrashIf(id, local.Rev); err != nil {
					return groupErr(err, "moving a note deleted everywhere to the trash failed")
				}
				e.logf("sync: %s was deleted everywhere while removed from this device; moved to the trash here", firstPath(local))
				e.unindex(id)
				e.forgotten(id, &nb)
				return e.rec.saveBase(id, nb)
			}
			// Changed here: the push finds it gone and keeps it as a candidate.
		default:
			return groupErr(err, "asking the atrium about a note removed from this device failed")
		}
	}
	if err := e.decide(ctx, p, id, &nb, local, true, remote); err != nil {
		return err
	}
	// Steps that write a new base already lifted the mark; the rest did not
	// need to write one.
	b, err := e.rec.base(id)
	if err != nil || b == nil || !b.Cleared {
		return err
	}
	b.Cleared, b.There, b.Wanted = false, nil, false
	return e.rec.saveBase(id, *b)
}
