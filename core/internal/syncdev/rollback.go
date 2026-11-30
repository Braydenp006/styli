package syncdev

import (
	"context"
	"errors"
	"slices"

	"styli/core/internal/syncsrv"
	"styli/core/internal/vault"
)

// What a person chose about a rollback, carried out note by note (see Rollbacks
// in DESIGN.md). Every step leaves a base that is agreed, so it is done once;
// one cut short is found in the state it left and finished.

// chosen is what to keep for a doubted base: what was chosen first after it was
// agreed, or "" if nothing was yet.
func (e *Engine) chosen(b *Base) string {
	next := 0
	if b.Choice != "" {
		next = len(e.choices)
		for i, c := range e.choices {
			if c.ID == b.Choice {
				next = i + 1
			}
		}
	}
	if next < len(e.choices) {
		return e.choices[next].Keep
	}
	return ""
}

// placed reports whether the base's choice is one the atrium still knows.
func (e *Engine) placed(b *Base) bool {
	for _, c := range e.choices {
		if c.ID == b.Choice {
			return true
		}
	}
	return b.Choice == ""
}

// surelyBefore is the highest number that is surely from before the rollback
// just seen: the end of the range that the newest number this device and the
// atrium both know is in. The atrium may know more, so a version it numbered
// later may have been made since, and is never written over. known is where
// the ranges this device knew of start.
func (e *Engine) surelyBefore(known []uint64) (uint64, error) {
	for i := len(e.ranges) - 2; i > 0; i-- { // the first starts at 0 in every vault
		if slices.Contains(known, e.ranges[i].From) {
			return e.ranges[i].To, nil
		}
	}
	ids, err := e.rec.baseIDs()
	if err != nil {
		return 0, err
	}
	var end uint64
	for _, id := range ids {
		b, err := e.rec.base(id)
		if err != nil {
			return 0, err
		}
		if b == nil || e.doubts(b) {
			continue
		}
		for _, r := range e.ranges[:len(e.ranges)-1] { // the last is since the rollback
			if b.Rev >= r.From && b.Rev <= r.To {
				end = max(end, r.To)
			}
		}
	}
	return end, nil
}

// rollForward keeps the device's version.
func (e *Engine) rollForward(ctx context.Context, p *pass, id string, base *Base, local vault.Group, hasLocal bool, remote *syncsrv.Group, r vault.Group) error {
	before := r.Rev <= e.until // the atrium's version was not made since
	switch {
	case base.isParked(local): // its name is another note's there
		if sameContent(local, r) {
			return e.pull(ctx, p, id, &local, r)
		}
		return e.merge(ctx, p, id, nil, local, r)
	case remote == nil: // only here
		if err := e.rec.removeBase(id); err != nil {
			return err
		}
		return e.push(ctx, p, id, local, nil, vault.Group{})
	case remote.Deleted && before:
		return e.push(ctx, p, id, local, base, vault.Group{Rev: r.Rev})
	case remote.Deleted: // by a person, since
		return e.keepAsCandidate(ctx, p, id, local, base)
	case hasLocal && before && !drops(r, local):
		return e.push(ctx, p, id, local, nil, r)
	case hasLocal:
		return e.merge(ctx, p, id, nil, local, r)
	case before:
		return e.pushDelete(ctx, p, id, base, r.Rev)
	}
	// Deleted here, and written on there since: both come back.
	if t, err := e.v.Trashed(id); err != nil || vault.SameFiles(t.Group, r) {
		return e.pullRestored(ctx, p, id, r)
	}
	return e.mergeTrashed(ctx, p, id, nil, r)
}

// sameContent reports whether two groups hold the same content, whatever it is called.
func sameContent(a, b vault.Group) bool {
	x, y := allFiles(a), allFiles(b)
	if a.Dir != "" || b.Dir != "" {
		return vault.SameFiles(a.InDir("x"), b.InDir("x"))
	}
	if len(x) != len(y) || (a.Note == nil) != (b.Note == nil) {
		return false
	}
	for i := range x {
		if x[i].Version != y[i].Version {
			return false
		}
	}
	return true
}

// rollBack takes the atrium's version. What this device changed and never sent
// is nobody's to roll back: it is kept beside it, as a conflict.
func (e *Engine) rollBack(ctx context.Context, p *pass, id string, base *Base, local vault.Group, hasLocal bool, remote *syncsrv.Group, r vault.Group) error {
	there := remote != nil && !remote.Deleted
	unsent := hasLocal && !vault.SameState(local, base.Group(id)) && !base.isParked(local)
	if base.Deleted != 0 && hasLocal && !there {
		unsent = true // restored here, which never went out
	}
	switch {
	case there && unsent:
		return e.merge(ctx, p, id, nil, local, r)
	case there && hasLocal:
		return e.takeOlder(ctx, p, id, local, r)
	case there:
		if t, err := e.v.Trashed(id); err != nil || vault.SameFiles(t.Group, r) {
			return e.pullRestored(ctx, p, id, r)
		}
		if err := e.v.Restore(id, ""); err != nil {
			return groupErr(err, "taking a note the atrium has out of the trash here failed")
		}
		was, err := e.v.Get(id)
		if err != nil {
			return err
		}
		return e.takeOlder(ctx, p, id, was, r)
	case unsent:
		return e.keepAsCandidate(ctx, p, id, local, base)
	}
	// Made since: to this device's trash.
	if _, err := e.v.TrashIf(id, local.Rev); err != nil {
		return groupErr(err, "moving a note made since the rollback's version to the trash failed")
	}
	e.logf("sync: %s is newer than what the atrium was rolled back to; moved to the trash here", firstPath(local))
	e.unindex(id)
	nb := *base
	nb.Rev, nb.Parked, nb.Deleted, nb.TrashRev, nb.Epoch = 0, nil, forgottenDelete, e.trashRev(id), e.epoch
	if remote != nil {
		nb.Deleted = r.Rev
	}
	return e.rec.saveBase(id, nb)
}

// takeOlder makes the copy here the atrium's older version, keeping what it
// replaces. A copy that would lose a file no version keeps is merged instead.
func (e *Engine) takeOlder(ctx context.Context, p *pass, id string, local, r vault.Group) error {
	if local.Dir != r.Dir && (local.Dir == "" || r.Dir == "") || (local.Note != nil) != (r.Note != nil) || local.Dir == "" && len(local.Files) > len(r.Files) {
		return e.merge(ctx, p, id, nil, local, r)
	}
	if local.Dir == "" {
		for i, f := range local.Files {
			if f.Version != r.Files[i].Version {
				// Attached files have no history: the atrium keeps this copy.
				if _, err := e.upload(ctx, id, local, vault.Group{}); err != nil {
					return err
				}
				if err := e.c.replaced(ctx, id, local); err != nil {
					return groupErr(err, "keeping the version that is rolled back failed")
				}
				break
			}
		}
		return e.pull(ctx, p, id, &local, r)
	}
	if !drops(local, r) {
		return e.pull(ctx, p, id, &local, r)
	}
	// Pages made since become deleted ones: a notebook's record never drops one.
	want, has := r, inkSideOf(r)
	want.Files, want.Gone = append([]vault.File{}, r.Files...), append([]vault.File{}, r.Gone...)
	moved := local.InDir(r.Dir)
	for _, f := range moved.Files {
		if name := moved.Name(f); has.state(name) != (fileState{}) {
			continue
		} else if vault.Deletable(name) {
			want.Gone = append(want.Gone, f)
		} else {
			want.Files = append(want.Files, f)
		}
	}
	for _, f := range moved.Gone {
		if has.state(moved.Name(f)) == (fileState{}) {
			want.Gone = append(want.Gone, f)
		}
	}
	for i, f := range r.Files {
		if versionThere(local, r, i) != f.Version {
			if err := e.download(ctx, id, i, f.Version); err != nil {
				return err
			}
		}
	}
	got, err := e.v.ApplyKeeping(id, local.Rev, want)
	if errors.Is(err, vault.ErrConflict) {
		return held("changed on this device while syncing; trying again")
	}
	if err != nil {
		return groupErr(err, "cannot write the atrium's version here")
	}
	e.refresh(id)
	return e.push(ctx, p, id, got, nil, r)
}
