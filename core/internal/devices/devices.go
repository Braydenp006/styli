// Package devices is the atrium's list of paired devices: who may sync. It
// lives in the vault (.ids/devices.json) so it travels with backups and
// atrium handover. A device is known by its key's fingerprint (see devicekey).
package devices

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"sync"
	"time"

	"styli/core/internal/atomicfile"
)

const fileVersion = 1

var (
	ErrExists   = errors.New("devices: already paired")
	ErrNotFound = errors.New("devices: no such device")
	ErrBadID    = errors.New("devices: bad device ID")
	ErrRevoked  = errors.New("devices: the device is revoked")
)

var idRe = regexp.MustCompile(`^[0-9a-f]{64}$`)

// SeenEvery is how often a device's "last seen" time is written to disk; in
// between it is kept in memory.
var SeenEvery = time.Hour

// Device is one paired device.
type Device struct {
	ID        string     `json:"id"`
	Name      string     `json:"name"`
	PairedAt  time.Time  `json:"paired_at"`
	LastSeen  time.Time  `json:"last_seen,omitzero"`
	RevokedAt *time.Time `json:"revoked_at,omitempty"`
	// Admin is "Can pair new devices": the device may run the atrium's side of a pairing over sync. Only the atrium
	// sets it; revoking turns it off.
	Admin bool `json:"admin,omitempty"`
	// Pending: the folder brought this device and the person has not said whether to trust it, so it can't sync (see
	// known.go). Worked out when the list is opened, never read from it.
	Pending bool `json:"pending,omitempty"`
}

type file struct {
	Version int      `json:"version"`
	Devices []Device `json:"devices"`
}

// List is the paired devices. Safe for concurrent use.
type List struct {
	path      string
	knownPath string // this machine's record of who it trusts (known.go); "" keeps none
	mu        sync.Mutex
	devs      map[string]*Device
	// saved is when each device's last-seen time was last written.
	saved map[string]time.Time
	// OnRevoke, if set, is called after a device is revoked, so its open
	// connections can be closed.
	OnRevoke func(id string)
}

// Open reads the list from the vault. A missing file is an empty list; a
// damaged one or one from a newer build is an error, never an empty list,
// because an empty list would quietly lock out every device.
func Open(vaultRoot string) (*List, error) {
	l := &List{path: filepath.Join(vaultRoot, ".ids", "devices.json"), devs: map[string]*Device{}, saved: map[string]time.Time{}}
	b, err := os.ReadFile(l.path)
	if errors.Is(err, fs.ErrNotExist) {
		return l, nil
	}
	if err != nil {
		return nil, err
	}
	var f file
	if err := json.Unmarshal(b, &f); err != nil {
		return nil, fmt.Errorf("devices: %s is damaged: %w", l.path, err)
	}
	if f.Version > fileVersion {
		return nil, fmt.Errorf("devices: %s was written by a newer version of Styli; update this one", l.path)
	}
	for i := range f.Devices {
		d := f.Devices[i]
		if !idRe.MatchString(d.ID) {
			return nil, fmt.Errorf("devices: %s is damaged: bad ID %q", l.path, d.ID)
		}
		d.Pending = false
		l.devs[d.ID] = &d
		l.saved[d.ID] = d.LastSeen
	}
	return l, nil
}

// Add pairs a new device. A key that was ever paired, even if revoked, is
// refused: to come back, a revoked device is restored (Unrevoke) or makes a
// new key.
func (l *List) Add(id, name string) error { return l.AddAs(id, name, false) }

// AddAs is Add with the device's "Can pair new devices" switch.
func (l *List) AddAs(id, name string, admin bool) error {
	if !idRe.MatchString(id) {
		return ErrBadID
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	old, ok := l.devs[id]
	if ok && !old.Pending { // one the folder brought may pair here like any new device
		return ErrExists
	}
	l.devs[id] = &Device{ID: id, Name: name, PairedAt: time.Now().UTC(), Admin: admin}
	if err := l.save(); err != nil {
		delete(l.devs, id)
		if ok {
			l.devs[id] = old
		}
		return err
	}
	return nil
}

// Merge adds the devices in list that this one lacks, and revokes those that
// list marks revoked: a device removed anywhere stays removed. Nothing is ever
// unrevoked or renamed by it. A recovered atrium takes the list a device kept
// this way (see recovery), since it may have started with none.
func (l *List) Merge(list []Device) error {
	l.mu.Lock()
	var revoked []string
	changed := false
	was := map[string]Device{} // revoked here, as they were before
	var added []string
	for _, in := range list {
		if !idRe.MatchString(in.ID) {
			l.mu.Unlock()
			return ErrBadID
		}
		d, ok := l.devs[in.ID]
		if !ok {
			n := in
			n.LastSeen = time.Time{}
			n.Admin = false // a recovered atrium turns the switches back on itself
			if in.RevokedAt != nil {
				t := *in.RevokedAt
				n.RevokedAt = &t
			}
			l.devs[in.ID] = &n
			added = append(added, n.ID)
			changed = true
			if n.RevokedAt != nil {
				revoked = append(revoked, n.ID)
			}
			continue
		}
		if in.RevokedAt == nil && d.Pending { // vouched for by the device that confirmed this atrium
			was[in.ID] = *d
			d.Pending, d.Admin = false, false
			changed = true
		}
		if in.RevokedAt != nil && d.RevokedAt == nil {
			was[in.ID] = *d
			t := *in.RevokedAt
			d.RevokedAt = &t
			changed = true
			revoked = append(revoked, in.ID)
		}
	}
	if changed {
		if err := l.save(); err != nil {
			for id, old := range was { // put it back as it was
				*l.devs[id] = old
			}
			for _, id := range added {
				delete(l.devs, id)
			}
			l.mu.Unlock()
			return err
		}
	}
	hook := l.OnRevoke
	l.mu.Unlock()
	if hook != nil {
		for _, id := range revoked {
			hook(id)
		}
	}
	return nil
}

// Revoke stops a device from syncing, at once and for good.
func (l *List) Revoke(id string) error {
	l.mu.Lock()
	d, ok := l.devs[id]
	if !ok {
		l.mu.Unlock()
		return ErrNotFound
	}
	if d.RevokedAt == nil || d.Admin {
		was, wasAdmin, wasPending := d.RevokedAt, d.Admin, d.Pending
		if d.RevokedAt == nil {
			now := time.Now().UTC()
			d.RevokedAt = &now
		}
		d.Admin, d.Pending = false, false // restoring the device doesn't give the switch back
		if err := l.save(); err != nil {
			d.RevokedAt, d.Admin, d.Pending = was, wasAdmin, wasPending
			l.mu.Unlock()
			return err
		}
	}
	hook := l.OnRevoke
	l.mu.Unlock()
	if hook != nil {
		hook(id)
	}
	return nil
}

// Unrevoke lets a revoked device sync again. Only the atrium's own web UI
// calls it; a revoked device cannot restore itself. A device that is not
// revoked is left as it is.
func (l *List) Unrevoke(id string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	d, ok := l.devs[id]
	if !ok {
		return ErrNotFound
	}
	if d.RevokedAt == nil {
		return nil
	}
	was := d.RevokedAt
	d.RevokedAt = nil
	if err := l.save(); err != nil {
		d.RevokedAt = was
		return err
	}
	return nil
}

// SetAdmin turns a device's "Can pair new devices" switch on or off. A revoked device can't have it on.
func (l *List) SetAdmin(id string, on bool) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	d, ok := l.devs[id]
	if !ok {
		return ErrNotFound
	}
	if on && (d.RevokedAt != nil || d.Pending) {
		return ErrRevoked
	}
	if d.Admin == on {
		return nil
	}
	d.Admin = on
	if err := l.save(); err != nil {
		d.Admin = !on
		return err
	}
	return nil
}

// Admin reports whether a device may pair new devices: trusted, with its switch on.
func (l *List) Admin(id string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	d, ok := l.devs[id]
	return ok && d.RevokedAt == nil && !d.Pending && d.Admin
}

// Empty reports whether no device was ever paired (revoked ones count as paired).
func (l *List) Empty() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.devs) == 0
}

// Trusted reports whether a device may sync: paired, not revoked, and not waiting for a yes (Pending).
func (l *List) Trusted(id string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	d, ok := l.devs[id]
	return ok && d.RevokedAt == nil && !d.Pending
}

// ReturnAfter is how long a device must have been quiet for Seen to say it has
// come back.
const ReturnAfter = 30 * time.Minute

// Seen notes that a device just made a request. It returns the device's name
// and whether this is the first request in ReturnAfter (or ever), so the
// caller can say "connected" once, not on every request.
func (l *List) Seen(id string, now time.Time) (name string, back bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	d, ok := l.devs[id]
	if !ok {
		return "", false
	}
	back = d.LastSeen.IsZero() || now.Sub(d.LastSeen) >= ReturnAfter
	d.LastSeen = now.UTC()
	if now.Sub(l.saved[id]) >= SeenEvery {
		l.saved[id] = now
		l.save() // best effort: only the last-seen time is at stake
	}
	return d.Name, back
}

// List returns every device, revoked ones included, in pairing order.
func (l *List) List() []Device {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.sorted()
}

func (l *List) sorted() []Device {
	out := make([]Device, 0, len(l.devs))
	for _, d := range l.devs {
		out = append(out, *d)
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].PairedAt.Equal(out[j].PairedAt) {
			return out[i].PairedAt.Before(out[j].PairedAt)
		}
		return out[i].ID < out[j].ID
	})
	return out
}

func (l *List) save() error {
	// This machine's record goes first: if the list then can't be written, the worst is being asked about a device again.
	if err := l.remember(); err != nil {
		return err
	}
	list := l.sorted()
	for i := range list {
		list[i].Pending = false
	}
	b, err := json.MarshalIndent(file{fileVersion, list}, "", "  ")
	if err != nil {
		return err
	}
	_, err = atomicfile.Write(l.path, bytes.NewReader(b), true)
	return err
}
