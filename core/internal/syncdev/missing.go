package syncdev

import (
	"context"
	"errors"
	"fmt"

	"styli/core/internal/vault"
)

// Why GetBack refused. Nothing was changed in any of these cases.
var (
	ErrNeverSynced    = errors.New("this note never reached the atrium, so it cannot be brought back from there")
	ErrDeletedThere   = errors.New("this note was deleted everywhere, so the atrium has no copy to bring back")
	ErrNotMissingHere = errors.New("this note's files are here, so there is nothing to bring back")
)

// GetBack brings back from the atrium a note whose files were all removed
// from this device outside the app. The atrium must hold the note now. Its
// version comes down whole on the next pass, as a download does; what this
// device last had of it is gone with its files already, and an edit made
// elsewhere since is kept, since the atrium's latest is what comes.
//
// Order, for crashes: the base is marked cleared and wanted first, then the
// record is forgotten. A crash in between leaves a cleared base with a live
// record, which waits as before until GetBack is asked again; the other order
// would leave a synced base with no record, which a pass sends as a delete.
func (e *Engine) GetBack(ctx context.Context, id string) error {
	e.passMu.Lock()
	defer e.passMu.Unlock()
	local, err := e.v.Get(id)
	if err != nil {
		return err
	}
	base, err := e.rec.base(id)
	if err != nil {
		return err
	}
	if base == nil || base.Deleted != 0 || base.Parked != nil {
		return ErrNeverSynced
	}
	if gone, err := e.v.AllMissing(id); err != nil {
		return err
	} else if !gone {
		return ErrNotMissingHere
	}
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
		if errors.As(err, &ae) && ae.Code == "not_found" {
			return ErrDeletedThere
		}
		if errors.As(err, &ae) && ae.Status < 500 {
			return held("the atrium is catching up on an edit made there; try again soon")
		}
		return fmt.Errorf("%w: %w", ErrUnreachable, err)
	}
	if r.Deleted {
		return ErrDeletedThere
	}

	nb := *base
	nb.Cleared, nb.Wanted = true, true
	if err := e.rec.saveBase(id, nb); err != nil {
		return err
	}
	if err := e.v.ForgetMissing(id, local.Rev); err != nil {
		// A file came back, or the note changed in between: it stays as it
		// was, and so must its base.
		if uerr := e.rec.saveBase(id, *base); uerr != nil {
			return errors.Join(err, uerr)
		}
		if errors.Is(err, vault.ErrNotMissing) || errors.Is(err, vault.ErrConflict) {
			return ErrNotMissingHere
		}
		return err
	}
	e.unindex(id)
	e.logf("sync: %s was missing from this device; bringing it back from the atrium", firstPath(local))
	return nil
}
