// Package syncdev is the device side of sync: it keeps this device's vault in
// step with its atrium (see "Sync protocol" in docs/DESIGN.md). The atrium's
// side is syncsrv.
//
// Each pass compares, for every group that changed on either side, three
// states: the base (what both last agreed on), local (this vault) and remote
// (the atrium). It then pushes, pulls, records a new base or merges. A pass
// looks at what is actually there, never at a log of half-done steps, so a
// crash at any point only means the next pass does the step again.
package syncdev

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"styli/core/internal/notecards"
	"sync"
	"time"

	"styli/core/internal/handover"
	"styli/core/internal/recovery"
	"styli/core/internal/store"
	"styli/core/internal/syncsrv"
	"styli/core/internal/vault"
)

// MergeFunc merges a group changed on both sides. It must leave the local
// group holding the merged result (saving the device's own text as a version
// first); the engine then pushes it on top of remote. base is nil for a group
// both sides have but never agreed on.
type MergeFunc func(ctx context.Context, id string, base *Base, local, remote vault.Group) error

// Engine syncs one device vault with its atrium.
type Engine struct {
	v    *vault.Vault
	st   *store.Store // optional; kept in step with what is pulled
	c    *client      // replaced only by Follow; see client()
	rec  records
	poke chan struct{} // see Poke
	logf func(string, ...any)

	// Merge combines a group changed on both sides (mergeGroup). If nil, such a
	// group is left unsynced and listed in the status; nothing is lost.
	Merge MergeFunc

	// DeviceName is how this device is named in the file it keeps when an
	// attached file changed on both sides ("Photo (Tablet).png").
	DeviceName string

	// KeepDevices, if set, is given the atrium's list of paired devices after
	// each hello that has one, to keep for checking a recovered atrium.
	KeepDevices func([]recovery.KnownDevice)

	// ID is this device's key ID, so it knows when the atrium moves to it.
	ID string
	// OnHandover, if set, follows the atrium when it signs itself over to
	// another machine (see handover.go). Without it the device waits.
	OnHandover HandoverFunc

	// OnlineOnly is the kinds (KindMarkdown, KindInk, KindPDF) of note that
	// arrive from other devices online-only: on the atrium, not fetched. Set
	// before Run. Notes already here, and those made here, are not affected.
	OnlineOnly map[string]bool

	// NexusFile, if set, is where this device keeps the last Nexus map the
	// atrium sent, so the map still shows while the atrium can't be reached
	// (see NexusHere). It must be outside the notes folder. NexusAtrium is the
	// atrium's key ID, kept with the map, so a map from another atrium is never
	// shown. Set both before Run.
	NexusFile   string
	NexusAtrium string
	nexus       nexusKeep

	cacheMu    sync.Mutex // the list of cached notes and cacheLimit; taken before passMu
	openMu     sync.Mutex // openings; taken after every other lock
	openings   map[string]uint64
	cacheLimit int64 // see SetCacheLimit

	mu     sync.Mutex
	status Status

	passMu sync.Mutex // one sync pass or Clear at a time
	epoch  string     // the atrium's, as of this pass

	ranges   []vault.Range  // the numbers the atrium has handed out (none: an older one)
	choices  []vault.Choice // what a person chose about each rollback
	until    uint64         // see Cursor.Until
	reported bool           // whether it may hold a report of a rollback from here

	// missing is what this device knows of but does not hold, to tell an
	// atrium that came back from a backup or was rebuilt; nil when sent.
	missing []recovery.KnownNote
}

// Status is what the device's screens show about sync.
type Status struct {
	Atrium   string    `json:"atrium"`             // the atrium's address
	LastSync time.Time `json:"last_sync,omitzero"` // the last pass that finished
	Error    string    `json:"error,omitempty"`    // why the last pass stopped, if it did
	Waiting  []Waiting `json:"waiting"`            // groups that could not sync yet
	// Handover is the atrium's move to another machine, while it moves.
	Handover *handover.Info `json:"handover,omitempty"`
}

// Waiting is a group that could not sync on the last pass, and why.
type Waiting struct {
	ID     string `json:"id"`
	Path   string `json:"path"`
	Reason string `json:"reason"`
}

// New makes an engine for the vault v, talking to the atrium at addr with the
// pinned TLS setup tc (see syncsrv.ClientTLS).
func New(v *vault.Vault, st *store.Store, tc *tls.Config, addr string, logf func(string, ...any)) *Engine {
	e := &Engine{v: v, st: st, c: newClient(tc, addr), poke: make(chan struct{}, 1), reported: true, rec: newRecords(v.Root()), logf: logf, status: Status{Atrium: addr, Waiting: []Waiting{}}}
	e.Merge = e.mergeGroup
	e.c.protocol = e.protocol
	return e
}

// Follow points the engine at another atrium: one that took over from the
// last, checked by the person (see recovery). tc pins the new atrium's key.
// The next pass sees a new epoch, so it checks every note and merges, as after
// a restore; nothing here is dropped. It waits for a pass under way to end.
func (e *Engine) Follow(tc *tls.Config, addr string, addrs []string) {
	e.passMu.Lock()
	defer e.passMu.Unlock()
	e.follow(tc, addr, addrs)
	e.Poke()
}

// client is the client, for use outside a pass (which holds passMu, so reads
// e.c directly): Follow swaps it holding both locks.
func (e *Engine) client() *client {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.c
}

// Poke ends Run's wait before the next pass, as after following a new atrium.
func (e *Engine) Poke() {
	select {
	case e.poke <- struct{}{}:
	default:
	}
}

// Fallback adds addresses to try, after the one given to New, when the atrium
// cannot be reached there. Call it before Run.
func (e *Engine) Fallback(addrs ...string) { e.c.fallback(addrs...) }

// Discover sets how to find the atrium on the network when the last address
// that worked cannot be reached, and Remember what to do when a different
// address works (save it). Call them before Run. An atrium found this way is
// trusted no more than any other address: the connection still has to show
// the atrium's pinned key.
func (e *Engine) Discover(find func(ctx context.Context) []string, remember func(addr string)) {
	e.c.find, e.c.worked = find, remember
}

// Status returns the last pass's status.
func (e *Engine) Status() Status {
	e.mu.Lock()
	defer e.mu.Unlock()
	s := e.status
	s.Waiting = slices.Clone(s.Waiting)
	return s
}

// skip is a group that cannot sync on this pass. The pass goes on with the
// other groups; hold keeps the cursor from moving past the group's change, so
// it is read again next time.
type skip struct {
	reason string
	hold   bool
}

func (s *skip) Error() string { return s.reason }

func heldOpen() error {
	return held("open on this device; what changed on the atrium comes once it is closed")
}

func held(reason string) error { return &skip{reason, true} }

// groupErr turns an error about one group into a skip, or leaves it as an
// error that ends the pass (the network, the atrium failing, this disk).
func groupErr(err error, reason string) error {
	var ae *apiError
	if errors.As(err, &ae) {
		if ae.Status >= 500 {
			return err
		}
		if ae.Code == "not_portable" {
			return held("This note's name can't be used on Windows")
		}
		if ae.Code == "shortcut" {
			return held("Styli doesn't sync Windows shortcut files")
		}
		return held(fmt.Sprintf("%s (%s)", reason, ae.Code))
	}
	if errors.Is(err, vault.ErrNotPortable) {
		return held("This note's name can't be used on Windows")
	}
	if errors.Is(err, vault.ErrShortcut) {
		return held("Styli doesn't sync Windows shortcut files")
	}
	for _, known := range []error{vault.ErrConflict, vault.ErrExists, vault.ErrTrashed, vault.ErrMissingFile, vault.ErrNotFound,
		vault.ErrNoNote, vault.ErrBadPath, vault.ErrBadGroup, vault.ErrTooLarge, vault.ErrHashMismatch, vault.ErrInUse} {
		if errors.Is(err, known) {
			return held(fmt.Sprintf("%s (%v)", reason, err))
		}
	}
	return err
}

// protocolHere, if set, is the sync protocol this device speaks instead of its
// vault's own. Only tests set it, to stand in for another build.
var protocolHere int

func (e *Engine) protocol() int {
	if protocolHere != 0 {
		return protocolHere
	}
	return syncsrv.ProtocolOf(e.v)
}

// unshown says whether g is a notebook this device does not sync (they are off).
func (e *Engine) unshown(g vault.Group) bool { return g.Dir != "" && e.protocol() < 2 }

// ErrNewerDevice means this device speaks a newer sync protocol than the
// atrium. Nothing is sent until the atrium is updated: older devices keep
// syncing with a newer atrium, but not the other way round.
var ErrNewerDevice = errors.New("this device is newer than the atrium")

// checkProtocol allows a pass when the atrium speaks at least this device's
// protocol. An atrium that is newer is fine; an older one pauses sync.
func (e *Engine) checkProtocol(atrium int) error {
	here := e.protocol()
	if atrium >= here {
		return nil
	}
	return fmt.Errorf("%w (sync protocol %d; the atrium has %d). Update the atrium to sync. Nothing was sent", ErrNewerDevice, here, atrium)
}

// AtriumTakes says whether a device that speaks protocol can sync with the atrium, for an update to wait until the
// atrium has had its own. Only a protocol newer than this build's needs asking, and not while notebooks are off: such a
// vault speaks protocol 1 in every build (see syncsrv.ProtocolOf).
func (e *Engine) AtriumTakes(ctx context.Context, protocol int) (bool, error) {
	if protocol <= syncsrv.Protocol || e.protocol() < syncsrv.Protocol {
		return true, nil
	}
	h, err := e.c.hello(ctx)
	return h.Protocol >= protocol, err
}

// pass is the state of one sync pass.
type pass struct {
	waiting  map[string]string // group ID -> why it is waiting
	paths    map[string]string // local path -> group ID; built when a name clash needs it
	merges   map[string]int    // group ID -> merge rounds this pass (see maxMerges)
	restored bool              // the atrium was restored from a backup (a new epoch)

	// Groups that differ because the atrium was rolled back, and how. They wait
	// for a person to choose.
	ask map[string]*int
	dif vault.Differs

	followed   bool // this pass followed the atrium to the machine it moved to
	keep       bool // carrying out a choice: what is replaced is kept, on either side
	unfinished bool // the full check could not finish with a group
}

// Sync runs one pass. It returns an error only when the pass could not reach
// the end (the atrium is unreachable, a disk error); groups that cannot sync
// yet are in the status instead.
func (e *Engine) Sync(ctx context.Context) error {
	e.passMu.Lock()
	defer e.passMu.Unlock()
	p := &pass{waiting: map[string]string{}}
	err := e.sync(ctx, p)
	if err == nil && e.missing != nil {
		// Only a notice too; it goes again after the next pass that works.
		if rerr := e.c.reportMissing(ctx, e.missing); rerr != nil {
			e.logf("sync: telling the atrium what is not on this device: %v", rerr)
		} else {
			e.missing = nil
		}
	}
	if err == nil && e.asks() && (p.dif.Any() || e.reported) {
		// Only a notice: if it does not get there, the next pass sends it.
		if rerr := e.c.reportRollback(ctx, p.dif); rerr != nil {
			e.logf("sync: telling the atrium about the rollback: %v", rerr)
		} else {
			e.reported = p.dif.Any()
		}
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.status.Atrium = e.c.current()
	if err != nil {
		e.status.Error = err.Error()
		return err
	}
	e.status.Error = ""
	e.status.LastSync = time.Now()
	e.status.Waiting = []Waiting{}
	for id, why := range p.waiting {
		w := Waiting{ID: id, Reason: why}
		if g, err := e.v.Get(id); err == nil {
			w.Path = firstPath(g)
		} else if b, _ := e.rec.base(id); b != nil {
			w.Path = firstPath(b.Group(id))
		}
		e.status.Waiting = append(e.status.Waiting, w)
	}
	slices.SortFunc(e.status.Waiting, func(a, b Waiting) int { return strings.Compare(a.Path, b.Path) })
	return nil
}

func (e *Engine) sync(ctx context.Context, p *pass) error {
	h, err := e.c.hello(ctx)
	if err != nil {
		return fmt.Errorf("cannot reach the atrium: %w", err)
	}
	if err := e.checkProtocol(h.Protocol); err != nil {
		return err
	}
	if h.Devices != nil && e.KeepDevices != nil {
		e.KeepDevices(h.Devices)
	}
	if followed, err := e.handover(h.Handover, p); err != nil {
		return err
	} else if followed {
		return e.sync(ctx, p)
	}
	cur, err := e.rec.cursor()
	if err != nil {
		return err
	}
	// Full check: a new epoch (restored atrium) or a cursor ahead of the atrium
	// means the cursor can't be trusted, a cursor below the atrium's forgotten
	// number may have missed deletes, and one from before this device knew
	// notebooks has missed those. Read every group from the start.
	e.ranges, e.epoch = h.Ranges, h.Epoch
	restored := cur.Epoch != h.Epoch || cur.Since > h.Seq
	if e.asks() && cur.Epoch != "" {
		restored = !vault.Handed(e.ranges, cur.Since, cur.Epoch)
	}
	full := restored || cur.Since < h.Forgotten || max(cur.Protocol, 1) < e.protocol()
	p.restored = restored
	e.choices = h.Choices
	choice := ""
	if n := len(h.Choices); n > 0 {
		choice = h.Choices[n-1].ID
	}
	e.rec.at.set(h.Epoch, choice)
	if e.asks() && restored && cur.Epoch != "" && !cur.Rolling {
		if cur.Until, err = e.surelyBefore(cur.Known); err != nil {
			return err
		}
		cur.Rolling = true // before anything is agreed anew, which would change the answer
		if err := e.rec.saveCursor(cur); err != nil {
			return err
		}
	}
	e.until = cur.Until
	if restored && !e.asks() {
		if err := e.doubtBases(cur.Epoch); err != nil {
			return err
		}
	}
	since := cur.Since
	if full {
		since = 0
	}

	// 1. What changed on the atrium.
	seen := map[string]bool{}
	pos, done, holding := since, since, false
	for {
		pg, err := e.c.changes(ctx, pos, 0)
		if err != nil {
			return fmt.Errorf("reading the atrium's changes: %w", err)
		}
		if pg.Epoch != h.Epoch {
			return errors.New("the atrium was restored during sync; trying again")
		}
		for i := range pg.Groups {
			g := pg.Groups[i]
			if !vault.ValidID(g.ID) {
				// Not an ID the atrium could have made: a broken or hostile
				// atrium. Skipped, so it can't name a path outside the vault.
				e.logf("sync: skipping a note the atrium sent with an invalid ID")
				if !holding {
					done = g.Rev
				}
				continue
			}
			seen[g.ID] = true
			if err := e.group(ctx, p, g.ID, &g); err != nil {
				var sk *skip
				if !errors.As(err, &sk) {
					return err
				}
				p.waiting[g.ID] = sk.reason
				holding = holding || sk.hold
			}
			if !holding {
				done = g.Rev
			}
		}
		pos = pg.Next
		if !pg.More {
			break
		}
	}
	if !holding {
		done = max(done, pos)
	}
	// A delete emptied from the atrium's trash while the pages were read is in
	// none of them. The cursor then stays where it was, and the next pass does
	// a full check.
	missed := false
	if pos != since {
		now, err := e.c.hello(ctx)
		if err != nil {
			return fmt.Errorf("cannot reach the atrium: %w", err)
		}
		missed = now.Forgotten != h.Forgotten
	}
	locals, err := e.v.List()
	if err != nil {
		return err
	}
	if full {
		if err := e.gone(p, locals, seen, restored, restored && cur.Epoch != ""); err != nil {
			return err
		}
		if locals, err = e.v.List(); err != nil {
			return err
		}
	}

	// Only now: a full check cut short before here, or that could not finish
	// with a group, is done again.
	var known []uint64
	for _, r := range e.ranges {
		known = append(known, r.From)
	}
	if missed {
		e.logf("sync: the atrium emptied its trash meanwhile; checking everything on the next pass")
	} else if (full && !p.unfinished) || !full && (done != cur.Since || !slices.Equal(cur.Known, known) || max(cur.Protocol, 1) != e.protocol()) {
		if err := e.rec.saveCursor(Cursor{Epoch: h.Epoch, Since: done, Protocol: e.protocol(), Until: cur.Until, Known: known}); err != nil {
			return err
		}
	}

	// 2. What changed here and wasn't handled above.
	key := fmt.Sprint(e.v.Epoch(), e.epoch, e.ranges) // what else the answer depends on
	for _, l := range locals {
		if seen[l.ID] || e.unshown(l) || e.rec.isClean(l.ID, l.Rev, key) {
			continue
		}
		b, fi, err := e.rec.baseInfo(l.ID)
		if err != nil {
			return err
		}
		if b != nil && b.Deleted == 0 && !b.Cleared && !e.doubts(b) && vault.SameState(l, b.Group(l.ID)) {
			e.rec.markClean(l.ID, l.Rev, fi, key)
			continue // a base marked deleted with a live copy: restored here
		}
		if err := e.group(ctx, p, l.ID, nil); err != nil {
			var sk *skip
			if !errors.As(err, &sk) {
				return err
			}
			p.waiting[l.ID] = sk.reason
		}
	}

	// 3. Groups gone from this vault since they synced (trashed here, or
	// emptied from the trash): deletes to send.
	live := map[string]bool{}
	for _, l := range locals {
		live[l.ID] = true
	}
	ids, err := e.rec.baseIDs()
	if err != nil {
		return err
	}
	for _, id := range ids {
		if seen[id] || live[id] {
			continue
		}
		b, err := e.rec.base(id)
		if err != nil {
			return err
		}
		if full && !restored && b != nil && b.Cleared && b.Deleted == 0 && !e.doubts(b) {
			// Cleared here and gone from the atrium's complete list: deleted
			// everywhere and emptied from its trash while this device was away.
			if err := e.noteThere(id, b, goneThere(id, b)); err != nil {
				return err
			}
			continue
		}
		if b == nil || b.Deleted != 0 && !(e.asks() && e.doubts(b)) || e.unshown(b.Group(id)) {
			continue
		}
		if err := e.group(ctx, p, id, nil); err != nil {
			var sk *skip
			if !errors.As(err, &sk) {
				return err
			}
			p.waiting[id] = sk.reason
		}
	}
	if restored && cur.Epoch != "" {
		missing, err := e.notHeld(seen, live)
		if err != nil {
			return err
		}
		e.missing = missing
	}
	return nil
}

// notHeld lists the notes this device knows of but holds no copy of (online
// only, or cleared to save space) that the atrium did not list: after the
// atrium came back from a backup or was rebuilt, they may be on no device.
func (e *Engine) notHeld(seen, live map[string]bool) ([]recovery.KnownNote, error) {
	ids, err := e.rec.baseIDs()
	if err != nil {
		return nil, err
	}
	out := []recovery.KnownNote{}
	for _, id := range ids {
		if seen[id] || live[id] {
			continue
		}
		b, err := e.rec.base(id)
		if err != nil {
			return nil, err
		}
		if b == nil || !b.Cleared || b.Deleted != 0 {
			continue
		}
		g := b.Group(id)
		if b.There != nil {
			g = fromWire(*b.There)
		}
		out = append(out, recovery.KnownNote{ID: id, Path: firstPath(g)})
	}
	return out, nil
}

// doubts reports whether the atrium was restored from a backup since b was
// agreed. The atrium's copy may then be older than b, so one that differs is
// never taken for a newer one: both are kept. And b's numbers mean nothing.
//
// An atrium that lists its ranges is asked about the base's own number: one it
// never handed out is from before it was rolled back.
func (e *Engine) doubts(b *Base) bool {
	if b == nil {
		return false
	}
	if !e.asks() {
		return b.Epoch != "" && b.Epoch != e.epoch
	}
	n := b.Rev
	switch {
	case b.Deleted == forgottenDelete && b.SeenAt != 0:
		n = b.SeenAt
	case b.Deleted != 0 && b.Deleted != forgottenDelete:
		n = b.Deleted
	}
	if n == 0 { // never numbered
		n = e.ranges[len(e.ranges)-1].To
	}
	return !vault.Handed(e.ranges, n, b.Epoch)
}

// asks reports whether the atrium can tell which numbers it handed out, and so
// asks a person what to do about a rollback. With an older atrium both versions
// are kept without asking.
func (e *Engine) asks() bool { return len(e.ranges) > 0 }

// How a group differs since a rollback (see vault.Differs).
func newer(d *vault.Differs) *int { return &d.Newer }
func only(d *vault.Differs) *int  { return &d.Only }
func back(d *vault.Differs) *int  { return &d.Back }

func how(there, here bool) func(*vault.Differs) *int {
	switch {
	case there && here:
		return newer
	case there:
		return back
	}
	return only
}

// asking leaves a group as it is, here and on the atrium, until a person has
// chosen. Its base stays doubted, so every pass comes back to it, and the
// cursor need not wait for it.
func (p *pass) asking(id string, how func(*vault.Differs) *int) error {
	if p.ask == nil {
		p.ask = map[string]*int{}
	}
	if at := p.ask[id]; at != nil {
		*at-- // seen twice in one pass
	}
	p.ask[id] = how(&p.dif)
	*p.ask[id]++
	return &skip{"the atrium was rolled back to an older version; choose on the Atrium page which to keep", false}
}

// doubtBases makes the bases that do not say their epoch doubted, when a pass
// finds the atrium restored (was is the epoch before). If the epoch is the same
// all the same (the atrium could not tell), all of them are. The cursor moves
// only after the full check, so one cut short does this again.
func (e *Engine) doubtBases(was string) error {
	ids, err := e.rec.baseIDs()
	if err != nil {
		return err
	}
	for _, id := range ids {
		b, err := e.rec.base(id)
		if err != nil {
			return err
		}
		if b != nil && (b.Epoch == "" || was == e.epoch && b.Epoch == e.epoch) {
			b.Epoch = "before"
			if err := e.rec.saveBase(id, *b); err != nil {
				return err
			}
		}
	}
	return nil
}

// gone handles, in a full check, live groups this device has synced that the
// atrium's complete list does not have at all. After a restored atrium (a new
// epoch) they may be newer than its backup, so their bases are dropped and
// they are pushed again as new. Otherwise they were deleted while this device
// was away and the delete was forgotten: an unchanged one goes to the trash
// here; a changed one is left for step 2, whose push finds it gone and keeps
// it on the atrium as a recovery candidate.
func (e *Engine) gone(p *pass, locals []vault.Group, seen map[string]bool, restored, rolledBack bool) error {
	for _, l := range locals {
		if seen[l.ID] || e.unshown(l) {
			continue
		}
		b, err := e.rec.base(l.ID)
		if err != nil {
			return err
		}
		if b == nil || b.Cleared {
			continue // a cleared copy that came back is checked in step 2
		}
		switch {
		case e.asks() && (rolledBack || e.doubts(b)):
			b.Epoch = "before" // doubted from now on, whatever its number: step 2 sees to it
			if err := e.rec.saveBase(l.ID, *b); err != nil {
				return err
			}
		case restored || e.doubts(b):
			e.logf("sync: %s is not on the restored atrium; sending it again", firstPath(l))
			if err := e.rec.removeBase(l.ID); err != nil {
				return err
			}
		case b.Deleted == 0 && (vault.SameState(l, b.Group(l.ID)) || b.isParked(l)):
			if _, err := e.v.TrashIf(l.ID, l.Rev); err != nil {
				p.waiting[l.ID] = groupErr(err, "moving a note deleted everywhere to the trash failed").Error()
				p.unfinished = true
				continue
			}
			e.logf("sync: %s was deleted everywhere while this device was away; moved to the trash here", firstPath(l))
			e.unindex(l.ID)
			e.forgotten(l.ID, b)
			if err := e.rec.saveBase(l.ID, *b); err != nil {
				return err
			}
		}
	}
	return nil
}

// noteThere records what the atrium holds now for a group cleared from this
// device (see Base.There). The base's own state is left as it was cleared.
func (e *Engine) noteThere(id string, base *Base, remote syncsrv.Group) error {
	if base.There != nil && reflect.DeepEqual(*base.There, remote) {
		return nil
	}
	nb := *base
	nb.There = &remote
	return e.rec.saveBase(id, nb)
}

// goneThere is a cleared group the atrium no longer lists at all, as a deletion.
func goneThere(id string, b *Base) syncsrv.Group {
	g := wireOf(b.Group(id))
	if b.There != nil {
		g = *b.There
	}
	g.Deleted = true
	return g
}

// forgottenDelete marks a base whose delete the atrium has emptied from its
// trash: no rev to restore against, so a restore here is sent as new.
const forgottenDelete = ^uint64(0)

// forgotten makes b the base of a group whose delete the atrium has forgotten, noticed now.
func (e *Engine) forgotten(id string, b *Base) {
	b.Deleted, b.Parked, b.TrashRev, b.Epoch, b.SeenAt = forgottenDelete, nil, e.trashRev(id), e.epoch, 0
	if e.asks() {
		b.SeenAt = e.ranges[len(e.ranges)-1].To
	}
}

// unknownRev is the base sent with a delete when this device doesn't know
// which version it deleted: the atrium then keeps its own as a candidate.
const unknownRev = ^uint64(0)

// group decides and carries out what one group needs. remote is the atrium's
// state from the change feed, or nil if the feed did not list it (then the
// atrium still holds the base).
func (e *Engine) group(ctx context.Context, p *pass, id string, remote *syncsrv.Group) error {
	base, err := e.rec.base(id)
	if err != nil {
		return err
	}
	local, err := e.v.Get(id)
	hasLocal := err == nil
	if err != nil && !errors.Is(err, vault.ErrNotFound) {
		return err
	}

	if base != nil && base.Cleared {
		if hasLocal {
			return e.cleared(ctx, p, id, base, local)
		}
		if t, err := e.v.Trashed(id); err == nil && !t.LocalOnly {
			// Trashed by a person after a crash in the middle of clearing it:
			// a delete everywhere, which must still reach the atrium.
			nb := *base
			nb.Cleared, nb.There, nb.Wanted = false, nil, false
			return e.decide(ctx, p, id, &nb, local, false, remote)
		}
		if e.doubts(base) {
			return e.clearedInDoubt(ctx, p, id, base, remote)
		}
		if base.Wanted {
			return e.downloadWanted(ctx, p, id, base)
		}
		if remote != nil {
			return e.noteThere(id, base, *remote)
		}
		return nil // cleared from this device: it stays on the atrium only
	}
	if base == nil && !hasLocal {
		if only, err := e.arrivesOnlineOnly(p, id, remote); err != nil || only {
			if err != nil {
				return err
			}
			return e.arriveOnlineOnly(id, *remote)
		}
	}
	return e.decide(ctx, p, id, base, local, hasLocal, remote)
}

// decide is the decision table for one group (see group).
func (e *Engine) decide(ctx context.Context, p *pass, id string, base *Base, local vault.Group, hasLocal bool, remote *syncsrv.Group) error {
	doubt := e.doubts(base)
	if doubt && remote == nil {
		// Not in this pass's part of the feed, so what the atrium has is not known.
		now, err := e.c.group(ctx, id)
		var ae *apiError
		switch {
		case err == nil:
			remote = &now
		case errors.As(err, &ae) && ae.Code == "not_found":
			if hasLocal && base.Deleted == 0 && !e.asks() {
				e.logf("sync: %s is not on the restored atrium; sending it again", firstPath(local))
				if err := e.rec.removeBase(id); err != nil {
					return err
				}
				base, doubt = nil, false
			}
		default:
			return groupErr(err, "asking the restored atrium about a note failed")
		}
	}
	var r vault.Group
	switch {
	case remote != nil:
		r = fromWire(*remote)
	case base != nil:
		r = base.Group(id)
	}
	if doubt && e.asks() {
		there := remote != nil && !remote.Deleted
		switch {
		case there && hasLocal && vault.SameState(local, r):
			return e.recordBase(id, r)
		case there && base.Deleted == 0 && vault.SameState(r, base.Group(id)):
			// The atrium has what both agreed on, under another number: good again.
		case !there && !hasLocal && remote != nil: // deleted on both
		case e.chosen(base) != "" && (there || hasLocal):
			p.keep = true
			defer func() { p.keep = false }()
			if e.chosen(base) == vault.KeepDevices {
				return e.rollForward(ctx, p, id, base, local, hasLocal, remote, r)
			}
			return e.rollBack(ctx, p, id, base, local, hasLocal, remote, r)
		case (there || hasLocal) && !e.placed(base):
			// Agreed under a choice that was rolled back with the rest: the next
			// one made is about it.
			_, base.Choice = e.rec.at.get()
			if err := e.rec.saveBase(id, *base); err != nil {
				return err
			}
			fallthrough
		case there && hasLocal:
			return p.asking(id, how(there, hasLocal))
		case there || hasLocal:
			return p.asking(id, how(there, hasLocal))
		case remote == nil:
			base.Rev = 0
			e.forgotten(id, base)
			return e.rec.saveBase(id, *base)
		}
	}

	switch {
	case remote != nil && remote.Deleted:
		return e.deletedThere(ctx, p, id, base, local, hasLocal, r)
	case !hasLocal && base != nil && base.Deleted == 0:
		// Synced, then trashed (or emptied from the trash) here.
		rev := base.Rev
		if doubt && vault.SameState(r, base.Group(id)) {
			rev = r.Rev
		} else if doubt {
			rev = unknownRev
		}
		return e.pushDelete(ctx, p, id, base, rev)
	case !hasLocal && base != nil && remote != nil && doubt:
		// Deleted since the backup was made, which brings it back. If this
		// device's trash has another version, that one comes back too.
		if t, err := e.v.Trashed(id); err != nil || vault.SameFiles(t.Group, r) {
			return e.pullRestored(ctx, p, id, r)
		}
		return e.mergeTrashed(ctx, p, id, nil, r)
	case !hasLocal && base != nil && remote != nil:
		// Restored on the atrium after a delete this device had applied,
		// unless someone here restored and trashed it again since: then this
		// is a new delete, of a version changed there (which the atrium keeps
		// as a candidate).
		if t := e.trashRev(id); t != 0 && t != base.TrashRev {
			return e.pushDelete(ctx, p, id, base, base.Rev)
		}
		return e.pullRestored(ctx, p, id, r)
	case !hasLocal && remote == nil:
		return nil
	case !hasLocal:
		if t, err := e.v.Trashed(id); err == nil {
			// In this device's trash with no base: synced, its base lost (a
			// crash, a lost reply), then trashed: a delete to send. If its
			// version differs from the atrium's, which one is newer is unknown,
			// so the atrium keeps its own as a candidate.
			rev := r.Rev
			if !vault.SameFiles(t.Group, r) {
				rev = unknownRev
			}
			nb := e.baseOf(r, nil)
			return e.pushDelete(ctx, p, id, &nb, rev)
		}
		return e.pull(ctx, p, id, nil, r)
	case base != nil && base.Deleted != 0 && remote == nil:
		// Restored here after a delete both agreed on: restore it everywhere.
		// Everything is uploaded, since the atrium's trash may hold another version.
		return e.push(ctx, p, id, local, base, vault.Group{Rev: base.Deleted})
	case base == nil && remote == nil:
		return e.push(ctx, p, id, local, nil, vault.Group{})
	case base == nil:
		// Both have it but never agreed: an earlier push or pull whose base
		// was not written before a crash, or a real clash.
		if vault.SameState(local, r) {
			return e.recordBase(id, r)
		}
		return e.merge(ctx, p, id, nil, local, r)
	}

	b := base.Group(id)
	parked := base.isParked(local)
	lChanged, rChanged := !vault.SameState(local, b) && !parked, !vault.SameState(r, b)
	switch {
	case parked && !rChanged:
		// Parked for a pull that never came (the atrium has it where it was
		// after all): put it back.
		return e.unpark(p, local, base)
	case !lChanged && !rChanged:
		// A restored atrium renumbered it, or a park was written down but the
		// move never happened (a crash in between), or both sides restored it
		// after a delete: tidy the base.
		if r.Rev != base.Rev || base.Parked != nil || base.Deleted != 0 || doubt {
			base.Rev, base.Parked, base.Deleted, base.Epoch = r.Rev, nil, 0, e.epoch
			return e.rec.saveBase(id, *base)
		}
		return nil
	case lChanged && !rChanged && drops(r, local):
		return e.merge(ctx, p, id, base, local, r)
	case lChanged && !rChanged:
		return e.push(ctx, p, id, local, base, r)
	case doubt && !vault.SameState(local, r):
		return e.merge(ctx, p, id, nil, local, r)
	case !lChanged && drops(local, r):
		return e.merge(ctx, p, id, base, local, r)
	case !lChanged:
		return e.pull(ctx, p, id, &local, r)
	case vault.SameState(local, r):
		return e.recordBase(id, r)
	default:
		return e.merge(ctx, p, id, base, local, r)
	}
}

// deletedThere handles a deletion from the atrium's feed (r: the group as it
// was when deleted, r.Rev the delete's number). A copy here that is what both
// last agreed on goes to the trash; a changed copy is first kept on the atrium
// as a recovery candidate.
func (e *Engine) deletedThere(ctx context.Context, p *pass, id string, base *Base, local vault.Group, hasLocal bool, r vault.Group) error {
	doubt := e.doubts(base)
	if !hasLocal {
		// Trashed here too, or never here.
		if doubt && base.Deleted != 0 {
			base.Deleted, base.Epoch = r.Rev, e.epoch
			return e.rec.saveBase(id, *base)
		}
		if base == nil || base.Deleted == r.Rev {
			return nil
		}
		// Deleted here too, before this device knew of the delete there.
		// TrashRev 0 marks the trash entry as this person's own delete, which
		// no one restoring elsewhere has seen: such a restore waits here.
		base.Deleted, base.Parked, base.TrashRev, base.Epoch = r.Rev, nil, 0, e.epoch
		return e.rec.saveBase(id, *base)
	}
	if base != nil && (base.Deleted == r.Rev || doubt && base.Deleted != 0) {
		// Restored here after this very delete: restore it everywhere.
		return e.push(ctx, p, id, local, base, vault.Group{Rev: r.Rev})
	}
	unchanged := vault.SameState(local, r) || (base != nil && !doubt && (vault.SameState(local, base.Group(id)) || base.isParked(local)))
	if !unchanged {
		return e.keepAsCandidate(ctx, p, id, local, base)
	}
	if _, err := e.v.TrashIf(id, local.Rev); err != nil {
		return groupErr(err, "moving a note deleted everywhere to the trash failed")
	}
	e.logf("sync: %s was deleted everywhere; moved to the trash here", firstPath(local))
	e.unindex(id)
	if p.paths != nil {
		for _, at := range places(local) {
			delete(p.paths, fold(at))
		}
	}
	nb := e.baseOf(r, nil)
	if base != nil {
		nb = *base
		nb.Parked = nil
	}
	nb.Deleted, nb.TrashRev, nb.Epoch = r.Rev, e.trashRev(id), e.epoch
	return e.rec.saveBase(id, nb)
}

// pushDelete sends a delete made here, of the version the atrium numbered
// rev. The delete stands; if the atrium has a newer version, it keeps that as
// a recovery candidate first.
func (e *Engine) pushDelete(ctx context.Context, p *pass, id string, base *Base, rev uint64) error {
	if rev == 0 {
		rev = unknownRev // a base that was never numbered (see keepAsCandidate)
	}
	got, err := e.c.deleteGroup(ctx, id, rev)
	if err == nil {
		base.Deleted, base.Parked, base.TrashRev, base.Epoch = got.Rev, nil, e.trashRev(id), e.epoch
		return e.rec.saveBase(id, *base)
	}
	var ae *apiError
	if !errors.As(err, &ae) || ae.Status >= 500 {
		return err
	}
	switch ae.Code {
	case "not_found":
		// Already emptied from the atrium's trash.
		e.forgotten(id, base)
		return e.rec.saveBase(id, *base)
	case "changed":
		return held("the atrium is catching up on an edit made there; trying again soon")
	default:
		return groupErr(err, "the atrium refused the delete")
	}
}

// keepAsCandidate handles a copy changed here of a group deleted everywhere:
// the delete stands, and the atrium keeps this copy as a recovery candidate
// for someone to restore or delete. Only once the atrium has confirmed it does
// this device let the delete stand too (its copy goes to the trash here).
func (e *Engine) keepAsCandidate(ctx context.Context, p *pass, id string, local vault.Group, base *Base) error {
	if e.v.InUse(local) {
		return heldOpen() // or the atrium would be sent a candidate on every pass
	}
	if _, err := e.upload(ctx, id, local, vault.Group{}); err != nil {
		return err
	}
	deletedRev, err := e.c.recovery(ctx, id, local)
	if err != nil {
		var ae *apiError
		if errors.As(err, &ae) && ae.Code == "conflict" {
			return held("restored on the atrium meanwhile; it syncs on the next pass")
		}
		return groupErr(err, "sending the copy changed after the delete failed")
	}
	if _, err := e.v.TrashIf(id, local.Rev); err != nil {
		// Changed again here meanwhile: the next pass sends that version too.
		return groupErr(err, "moving a note deleted everywhere to the trash failed")
	}
	e.logf("sync: %s was deleted everywhere; the copy changed here is kept on the atrium for review", firstPath(local))
	e.unindex(id)
	if p.paths != nil {
		for _, at := range places(local) {
			delete(p.paths, fold(at))
		}
	}
	nb := e.baseOf(local, nil)
	nb.Rev = 0
	if base != nil {
		nb = *base
		nb.Parked = nil
	}
	nb.Deleted, nb.TrashRev, nb.Epoch = deletedRev, e.trashRev(id), e.epoch
	if deletedRev == 0 {
		e.forgotten(id, &nb)
	}
	return e.rec.saveBase(id, nb)
}

// pullRestored pulls a group the atrium restored after a delete this device
// applied. If it is still in this device's trash, the vault restores it there
// first (Apply with the trash's delete number), so nothing is downloaded twice.
func (e *Engine) pullRestored(ctx context.Context, p *pass, id string, r vault.Group) error {
	t, err := e.v.Trashed(id)
	if err != nil {
		return e.pull(ctx, p, id, nil, r) // emptied from the trash here: a fresh pull
	}
	have := t.Group
	have.Rev = t.DeletedRev
	return e.pull(ctx, p, id, &have, r)
}

// mergeTrashed takes a group the atrium has out of this device's trash, and
// merges the two: what is in the trash must not be lost to a pull.
func (e *Engine) mergeTrashed(ctx context.Context, p *pass, id string, base *Base, r vault.Group) error {
	if err := e.v.Restore(id, ""); err != nil {
		return groupErr(err, "taking a note the atrium has out of the trash here failed")
	}
	back, err := e.v.Get(id)
	if err != nil {
		return err
	}
	return e.merge(ctx, p, id, base, back, r)
}

// drops reports whether the notebook g would lose one of its pages if it became
// to: one that to never had (a copy kept as a candidate, perhaps, or an older
// one restored). No record may drop a page, so the two are merged instead.
func drops(g, to vault.Group) bool {
	has := inkSideOf(to)
	for _, f := range append(slices.Clone(g.Files), g.Gone...) {
		if g.Dir != "" && has.state(g.Name(f)) == (fileState{}) {
			return true
		}
	}
	return false
}

// trashRev is this device's number for its trash entry of id, or 0.
func (e *Engine) trashRev(id string) uint64 {
	t, err := e.v.Trashed(id)
	if err != nil {
		return 0
	}
	return t.DeletedRev
}

func (e *Engine) unindex(id string) {
	if e.st == nil {
		return
	}
	if err := e.st.Remove(id); err != nil {
		e.logf("sync: index %s: %v", id, err) // a restart reindexes
	}
}

func (e *Engine) merge(ctx context.Context, p *pass, id string, base *Base, local, remote vault.Group) error {
	if e.Merge == nil {
		return held("changed here and on the atrium; waiting for merging, which isn't built yet")
	}
	if e.v.InUse(local) {
		return heldOpen()
	}
	if p.merges == nil {
		p.merges = map[string]int{}
	}
	if p.merges[id]++; p.merges[id] > maxMerges {
		return held("the atrium keeps changing while merging; trying again soon")
	}
	if err := e.Merge(ctx, id, base, local, remote); err != nil {
		return groupErr(err, "the merge failed")
	}
	merged, err := e.v.Get(id)
	if err != nil {
		return groupErr(err, "the merged note is gone")
	}
	return e.push(ctx, p, id, merged, base, remote)
}

// push sends the local group to the atrium. remote is what the atrium is
// believed to hold (empty for a new group): its rev is the commit's base, and
// only content that differs from it is uploaded.
func (e *Engine) push(ctx context.Context, p *pass, id string, local vault.Group, base *Base, remote vault.Group) error {
	text, err := e.upload(ctx, id, local, remote)
	if err != nil {
		return err
	}
	for try := 0; ; try++ {
		got, err := e.c.commit(ctx, id, remote.Rev, local, p.keep)
		if err == nil {
			return e.saveBase(id, fromWire(got), text)
		}
		var ae *apiError
		if !errors.As(err, &ae) || ae.Status >= 500 {
			return err
		}
		switch {
		case ae.Code == "conflict" && ae.Current != nil:
			cur := fromWire(*ae.Current)
			if vault.SameState(cur, remote) {
				if cur.Rev == remote.Rev || try > 0 {
					// The atrium refused although nothing changed there: it has an
					// outside edit it hasn't scanned yet. Not a merge; try later.
					return held("the atrium is catching up on an edit made there; trying again soon")
				}
				remote.Rev = cur.Rev // only the numbering moved on
				continue
			}
			return e.merge(ctx, p, id, base, local, cur)
		case ae.Code == "deleted":
			return e.keepAsCandidate(ctx, p, id, local, base)
		case ae.Code == "not_found" && base != nil && base.Deleted != 0 && remote.Rev == base.Deleted:
			// A restore of a delete the atrium has since emptied from its
			// trash: send it as new (everything is uploaded already).
			remote = vault.Group{}
			continue
		case ae.Code == "not_found" && base != nil:
			// Deleted while this device was away and emptied since, but changed here.
			return e.keepAsCandidate(ctx, p, id, local, base)
		case (ae.Code == "path_taken" || ae.Code == "twin_names") && local.HasTwins():
			saved, err := e.v.Apply(id, local.Rev, e.twinsApart(local, remote))
			if err != nil {
				return groupErr(err, "renaming one of two files whose names differ only in capitals failed")
			}
			e.moved(p, local, saved)
			local = saved
			continue
		case ae.Code == "path_taken" && remote.Rev != 0 && p.keep:
			if sameContent(local, remote) { // the atrium's name, then
				return e.pull(ctx, p, id, &local, remote)
			}
			return e.merge(ctx, p, id, nil, local, remote)
		case ae.Code == "path_taken" && remote.Rev == 0:
			taken, err := e.atriumPaths()
			if err != nil {
				return err
			}
			if err := e.renameLocal(p, local, taken); err != nil {
				return err
			}
			return held("its name was taken on the atrium, so it was renamed here; it syncs on the next pass")
		default:
			return groupErr(err, "the atrium refused the change")
		}
	}
}

// upload sends the local files that differ from remote at the same position,
// and returns the note's text (needed for the base). Content that no longer
// matches the record (an edit not scanned yet) is not sent.
func (e *Engine) upload(ctx context.Context, id string, local, remote vault.Group) ([]byte, error) {
	var text []byte
	if local.Note != nil {
		t, ver, err := e.v.ReadNote(id)
		if err != nil {
			return nil, groupErr(err, "cannot read the note")
		}
		if ver != local.Note.Version {
			return nil, held("changed on disk; waiting for the scan to catch up")
		}
		text = t
		if remote.Note == nil || remote.Note.Version != ver {
			if err := e.c.putBlob(ctx, ver, strings.NewReader(string(t)), int64(len(t))); err != nil {
				return nil, groupErr(err, "uploading the note failed")
			}
		}
	}
	for i, f := range local.Files {
		if versionThere(remote, local, i) == f.Version {
			continue
		}
		if err := e.uploadFile(ctx, id, i, f.Version); err != nil {
			return nil, err
		}
	}
	return text, nil
}

func (e *Engine) uploadFile(ctx context.Context, id string, i int, version string) error {
	f, _, err := e.v.OpenFile(id, i)
	if err != nil {
		return groupErr(err, "cannot read an attached file")
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return err
	}
	if err := e.c.putBlob(ctx, version, f, fi.Size()); err != nil {
		// hash_mismatch: the file changed since the scan; the next pass sends it.
		return groupErr(err, "uploading an attached file failed")
	}
	return nil
}

// pull makes the local group equal remote. local is nil if this device does
// not have it yet. Local files are only written if they are still what this
// pass saw: vault.Apply refuses otherwise, and the next pass decides again.
func (e *Engine) pull(ctx context.Context, p *pass, id string, local *vault.Group, remote vault.Group) error {
	var have vault.Group
	var localRev uint64
	if local != nil {
		have, localRev = *local, local.Rev
		if e.v.InUse(have) {
			return heldOpen() // before anything is downloaded
		}
	} else if g, ok, err := e.adoptable(p, remote); err != nil {
		return err
	} else if ok {
		return e.adopt(p, g, id, remote) // before downloading what is already here
	}
	if remote.Note != nil && (have.Note == nil || have.Note.Version != remote.Note.Version) {
		if err := e.download(ctx, id, -1, remote.Note.Version); err != nil {
			return err
		}
	}
	for i, f := range remote.Files {
		if versionThere(have, remote, i) == f.Version {
			continue
		}
		if err := e.download(ctx, id, i, f.Version); err != nil {
			return err
		}
	}

	for try := 0; ; try++ {
		apply := e.v.Apply
		if p.keep {
			apply = e.v.ApplyKeeping
		}
		_, err := apply(id, localRev, remote)
		if err == nil {
			break
		}
		if errors.Is(err, vault.ErrExists) && try == 0 {
			// A path the atrium's version needs is taken here.
			if err := e.clearPaths(p, id, remote); err != nil {
				return err
			}
			continue
		}
		if errors.Is(err, vault.ErrConflict) {
			return held("changed on this device while syncing; trying again")
		}
		return groupErr(err, "cannot write the atrium's version here")
	}
	e.refresh(id)

	var text []byte
	if remote.Note != nil {
		t, ver, err := e.v.ReadNote(id)
		if err != nil {
			return groupErr(err, "cannot read the note just written")
		}
		if ver != remote.Note.Version {
			return held("changed on this device while syncing; trying again")
		}
		text = t
	}
	return e.saveBase(id, remote, text)
}

// download fetches one file of the atrium's group into this vault's staging
// area, where vault.Apply takes it from. The vault checks its hash. A download
// that was cut off carries on from the bytes already staged (the part is named
// by the content's hash, so a newer version of the file never joins onto it).
func (e *Engine) download(ctx context.Context, id string, index int, version string) error {
	have, err := e.v.BlobPartSize(version)
	if err != nil {
		return err
	}
	rc, from, err := e.c.download(ctx, id, index, version, have)
	var ae *apiError
	if errors.As(err, &ae) && ae.Status == http.StatusRequestedRangeNotSatisfiable {
		// The part is as long as the file or longer: it cannot be right.
		if err := e.v.DropBlobPart(version); err != nil {
			return err
		}
		rc, from, err = e.c.download(ctx, id, index, version, 0)
	}
	if err != nil {
		return groupErr(err, "downloading from the atrium failed")
	}
	defer rc.Close()
	if err := e.v.StageBlobAt(version, from, rc, syncsrv.MaxBlob); err != nil {
		if errors.Is(err, vault.ErrHashMismatch) || errors.Is(err, vault.ErrTooLarge) || errors.Is(err, vault.ErrOffset) {
			return held(fmt.Sprintf("the download was damaged (%v); trying again", err))
		}
		return err // this disk, or the connection dropped mid-file
	}
	return nil
}

// clearPaths frees the paths remote needs here. A never-synced group in the
// way is renamed for good ("Name 2.md"). A synced one must have moved on the
// atrium (the atrium never has two groups on one path), so if it has no
// local changes it is parked at a spare name until its own pull, later in
// this pass, puts it where the atrium has it. That is what lets two notes
// swap names. A synced group with local changes waits for its merge.
func (e *Engine) clearPaths(p *pass, id string, remote vault.Group) error {
	paths, err := e.pathMap(p)
	if err != nil {
		return err
	}
	for _, at := range places(remote) {
		other, ok := paths[fold(at)]
		if !ok || other == id {
			continue
		}
		b, err := e.rec.base(other)
		if err != nil {
			return err
		}
		g, err := e.v.Get(other)
		if err != nil {
			return groupErr(err, "cannot read the note in the way")
		}
		taken := map[string]bool{}
		for _, at := range places(remote) {
			taken[fold(at)] = true
		}
		switch {
		case b == nil:
			err = e.renameLocal(p, g, taken)
		case e.asks() && e.doubts(b) && e.chosen(b) == "":
			err = held(fmt.Sprintf("%s is still taken here by a note that waits because the atrium was rolled back", at))
		case vault.SameState(g, b.Group(other)) || b.isParked(g):
			err = e.park(p, g, b, taken)
		default:
			err = held(fmt.Sprintf("%s is still taken here by a note with changes on this device; waiting for it to sync", at))
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// pathMap returns the pass's map of local paths to group IDs, building it the
// first time a pass needs it.
func (e *Engine) pathMap(p *pass) (map[string]string, error) {
	if p.paths == nil {
		gs, err := e.v.List()
		if err != nil {
			return nil, err
		}
		p.paths = map[string]string{}
		for _, g := range gs {
			for _, at := range places(g) {
				p.paths[fold(at)] = g.ID
			}
		}
	}
	return p.paths, nil
}

// adoptable returns the never-synced local group that holds exactly remote's
// files at remote's paths, if there is one: a copy of the same note made
// before this device joined (two copies of one vault, for example).
func (e *Engine) adoptable(p *pass, remote vault.Group) (vault.Group, bool, error) {
	paths, err := e.pathMap(p)
	if err != nil {
		return vault.Group{}, false, err
	}
	other, ok := paths[fold(firstPath(remote))]
	if !ok {
		return vault.Group{}, false, nil
	}
	if b, err := e.rec.base(other); err != nil || b != nil {
		return vault.Group{}, false, err // a synced group has a shared ID: never taken over
	}
	g, err := e.v.Get(other)
	if err != nil {
		return vault.Group{}, false, nil // gone since the map was built; the pull decides
	}
	return g, vault.SameLive(g, remote), nil
}

// adopt gives the never-synced local group g the atrium's ID id, since it
// holds the same files: no duplicate, and nothing to download. Its own ID was
// never shared, so nothing else refers to it.
func (e *Engine) adopt(p *pass, g vault.Group, id string, remote vault.Group) error {
	saved, err := e.v.Adopt(g.ID, id, remote)
	if err != nil {
		return groupErr(err, "taking the atrium's ID for the same note here failed")
	}
	e.logf("sync: %s is already here, so it took the atrium's ID %s (was %s)", firstPath(saved), id, g.ID)
	e.unindex(g.ID)
	e.moved(p, g, saved)
	return e.recordBase(id, remote)
}

// park moves a synced group to "Name (moving).md" (every file the same), the
// first such name free here and not in busy. The base records the parked
// paths before anything moves, so a crash in between can't be mistaken for
// a rename made on this device.
func (e *Engine) park(p *pass, g vault.Group, b *Base, busy map[string]bool) error {
	for n := 1; n < 1000; n++ {
		want, free := e.renamed(g, busy, func(path string) string { return moving(path, n) })
		if !free {
			continue
		}
		if e.doubts(b) {
			b.Epoch = "before" // it stays doubted, and of the choice it was
		}
		b.Parked = &Parked{Note: want.Note, Files: want.Files, Dir: want.Dir, Gone: want.Gone}
		if err := e.rec.saveBase(g.ID, *b); err != nil {
			return err
		}
		saved, err := e.v.Apply(g.ID, g.Rev, want)
		if errors.Is(err, vault.ErrExists) {
			continue
		}
		if err != nil {
			return groupErr(err, "moving a note aside failed")
		}
		e.moved(p, g, saved)
		return nil
	}
	return held("no free name was found to move a note aside")
}

// unpark moves a parked group back to its base paths.
func (e *Engine) unpark(p *pass, local vault.Group, b *Base) error {
	saved, err := e.v.Apply(local.ID, local.Rev, b.Group(local.ID))
	if err != nil {
		return groupErr(err, "moving a note back failed")
	}
	e.moved(p, local, saved)
	b.Parked = nil
	return e.rec.saveBase(local.ID, *b)
}

// renameLocal renames a never-synced group to "Name 2.md" (every file the
// same number), the first number whose names are free here and not in busy
// (paths the atrium uses). It goes through vault.Apply, so it never
// overwrites anything.
func (e *Engine) renameLocal(p *pass, g vault.Group, busy map[string]bool) error {
	for n := 2; n < 1000; n++ {
		want, free := e.renamed(g, busy, func(path string) string { return numbered(path, n) })
		if !free {
			continue
		}
		saved, err := e.v.Apply(g.ID, g.Rev, want)
		if errors.Is(err, vault.ErrExists) {
			continue
		}
		if err != nil {
			return groupErr(err, "renaming a note whose name is taken failed")
		}
		e.logf("sync: renamed %s to %s: the atrium has another note with that name", firstPath(g), firstPath(saved))
		e.moved(p, g, saved)
		return nil
	}
	return held("no free name was found for a note whose name is taken")
}

// renamed returns g with every path passed through name, and whether all
// the new paths are free here and not in busy.
func (e *Engine) renamed(g vault.Group, busy map[string]bool, name func(string) string) (vault.Group, bool) {
	if g.Dir != "" {
		to := name(g.Dir)
		return g.InDir(to), !busy[fold(to)] && !exists(e.v.Root(), to)
	}
	want := g
	want.Files = slices.Clone(g.Files)
	if g.Note != nil {
		nf := *g.Note
		want.Note = &nf
	}
	free := true
	for _, f := range allFiles(want) {
		f.Path = name(f.Path)
		free = free && !busy[fold(f.Path)] && !exists(e.v.Root(), f.Path)
	}
	return want, free
}

// moved updates the pass's path map and the search index after a local move.
func (e *Engine) moved(p *pass, from, to vault.Group) {
	if p.paths != nil {
		for _, at := range places(from) {
			delete(p.paths, fold(at))
		}
		for _, at := range places(to) {
			p.paths[fold(at)] = to.ID
		}
	}
	e.refresh(to.ID)
}

// atriumPaths returns the paths of every group this device has synced: what
// it knows of the atrium's names.
func (e *Engine) atriumPaths() (map[string]bool, error) {
	ids, err := e.rec.baseIDs()
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for _, id := range ids {
		b, err := e.rec.base(id)
		if err != nil {
			return nil, err
		}
		for _, at := range places(b.Group(id)) {
			out[fold(at)] = true
		}
	}
	return out, nil
}

func (e *Engine) recordBase(id string, r vault.Group) error {
	var text []byte
	if r.Note != nil {
		t, ver, err := e.v.ReadNote(id)
		if err != nil {
			return groupErr(err, "cannot read the note")
		}
		if ver != r.Note.Version {
			return held("changed on disk; waiting for the scan to catch up")
		}
		text = t
	}
	return e.saveBase(id, r, text)
}

func (e *Engine) saveBase(id string, g vault.Group, text []byte) error {
	b := e.baseOf(g, text)
	if g.Dir != "" {
		b.Text, b.NoteText, b.CardsText = e.noteText(g), e.fileText(g, vault.NoteMD), e.fileText(g, notecards.NotebookFile)
	}
	return e.rec.saveBase(id, b)
}

func (e *Engine) refresh(id string) {
	if e.st == nil {
		return
	}
	if err := e.st.Refresh(e.v, id); err != nil {
		e.logf("sync: index %s: %v", id, err) // the files are right; a restart reindexes
	}
}

// ---- small helpers ----

// wireOf is a vault group as the atrium's feed would send it.
func wireOf(g vault.Group) syncsrv.Group {
	if g.Files == nil {
		g.Files = []vault.File{}
	}
	return syncsrv.Group{ID: g.ID, Rev: g.Rev, Note: g.Note, Files: g.Files, Dir: g.Dir, Gone: g.Gone, History: g.History, Conflict: g.Conflict}
}

func fromWire(g syncsrv.Group) vault.Group {
	files := g.Files
	if files == nil {
		files = []vault.File{}
	}
	return vault.Group{ID: g.ID, Rev: g.Rev, Note: g.Note, Files: files, Dir: g.Dir, Gone: g.Gone, History: g.History, Conflict: g.Conflict, Deleted: g.Deleted}
}

// allFiles returns pointers to the group's files, note first.
func allFiles(g vault.Group) []*vault.File {
	var out []*vault.File
	if g.Note != nil {
		out = append(out, g.Note)
	}
	for i := range g.Files {
		out = append(out, &g.Files[i])
	}
	return out
}

// places returns the names g takes up: a notebook's folder, or a note's files.
func places(g vault.Group) []string {
	if g.Dir != "" {
		return []string{g.Dir}
	}
	var out []string
	for _, f := range allFiles(g) {
		out = append(out, f.Path)
	}
	return out
}

// versionThere is the version in has of g's i-th file ("" if it lacks it): the
// file of the same name for a notebook, at the same position otherwise.
func versionThere(has, g vault.Group, i int) string {
	if g.Dir != "" {
		for _, f := range has.Files {
			if has.Name(f) == g.Name(g.Files[i]) {
				return f.Version
			}
		}
		return ""
	}
	if i < len(has.Files) {
		return has.Files[i].Version
	}
	return ""
}

func firstPath(g vault.Group) string {
	if g.Dir != "" {
		return g.Dir
	}
	if fs := allFiles(g); len(fs) > 0 {
		return fs[0].Path
	}
	return ""
}

// numbered turns "a/Name.md" into "a/Name 2.md".
func numbered(p string, n int) string {
	ext := path.Ext(p)
	return fmt.Sprintf("%s %d%s", strings.TrimSuffix(p, ext), n, ext)
}

// moving turns "a/Name.md" into "a/Name (moving).md", or "(moving 2)" and on.
func moving(p string, n int) string {
	ext := path.Ext(p)
	if n == 1 {
		return fmt.Sprintf("%s (moving)%s", strings.TrimSuffix(p, ext), ext)
	}
	return fmt.Sprintf("%s (moving %d)%s", strings.TrimSuffix(p, ext), n, ext)
}

// exists says whether rel, or a name differing from it only in case, is on
// disk: either way a file cannot go there (see vault's twinOf).
func exists(root, rel string) bool {
	abs := filepath.Join(root, filepath.FromSlash(rel))
	if _, err := os.Lstat(abs); err == nil {
		return true
	}
	es, _ := os.ReadDir(filepath.Dir(abs))
	for _, d := range es {
		if strings.EqualFold(d.Name(), filepath.Base(abs)) {
			return true
		}
	}
	return false
}

// fold is the key the pass's path maps use: two names that differ only in
// case are one name, as on the disks of most devices.
func fold(p string) string { return strings.ToLower(p) }
