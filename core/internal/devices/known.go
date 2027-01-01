package devices

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"styli/core/internal/atomicfile"
)

// The device list travels in the notes folder, so a folder from someone else,
// or an old copy of this one, brings a list this machine never agreed to. So
// this machine keeps, in its own config folder, which devices it trusts: a
// device the folder lists that is not in here waits (Device.Pending) until the
// person says yes (Accept) or no (Revoke), and can't sync meanwhile.

// KnownFile is this machine's record, in its config folder.
const KnownFile = "trusted-devices.json"

type known struct {
	Version int             `json:"version"`
	Devices map[string]bool `json:"devices"` // key ID of each trusted device, and whether it may pair others
}

// Remember makes this machine's record for the vault if it has none. ranHere
// says this machine has run on this folder before, with a Styli that kept no
// record: its list is then the person's own, and is taken as it is. Call it
// each time the folder is opened, before anything else marks it as used.
func Remember(vaultRoot, configDir string, ranHere bool) error {
	p := filepath.Join(configDir, KnownFile)
	if _, err := os.Stat(p); err == nil || !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if ranHere {
		return TrustAll(vaultRoot, configDir)
	}
	return saveKnown(p, map[string]bool{})
}

// TrustAll takes the folder's list as it is: the atrium moved to this machine
// and the person here agreed to it.
func TrustAll(vaultRoot, configDir string) error {
	l, err := Open(vaultRoot)
	if err != nil {
		return err
	}
	ids := map[string]bool{}
	for _, d := range l.devs {
		if d.RevokedAt == nil {
			ids[d.ID] = d.Admin
		}
	}
	return saveKnown(filepath.Join(configDir, KnownFile), ids)
}

// OpenKnown is Open for the machine whose config folder is configDir: devices
// it does not know are Pending.
func OpenKnown(vaultRoot, configDir string) (*List, error) {
	l, err := Open(vaultRoot)
	if err != nil {
		return nil, err
	}
	l.knownPath = filepath.Join(configDir, KnownFile)
	var k known
	b, err := os.ReadFile(l.knownPath)
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, &k); err != nil {
		return nil, fmt.Errorf("devices: %s is damaged: %w", l.knownPath, err)
	}
	if k.Version > fileVersion {
		return nil, fmt.Errorf("devices: %s was written by a newer version of Styli; update this one", l.knownPath)
	}
	for id, d := range l.devs {
		admin, ok := k.Devices[id]
		d.Pending = !ok && d.RevokedAt == nil
		d.Admin = d.Admin && admin
	}
	return l, nil
}

// Accept trusts a device the folder brought. It can pair new devices only once the person turns that on.
func (l *List) Accept(id string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	d, ok := l.devs[id]
	switch {
	case !ok:
		return ErrNotFound
	case d.RevokedAt != nil:
		return ErrRevoked
	case !d.Pending:
		return nil
	}
	d.Pending, d.Admin = false, false
	if err := l.save(); err != nil {
		d.Pending = true
		return err
	}
	return nil
}

// remember saves which devices this machine trusts now; the caller holds mu.
func (l *List) remember() error {
	if l.knownPath == "" {
		return nil
	}
	ids := map[string]bool{}
	for _, d := range l.devs {
		if d.RevokedAt == nil && !d.Pending {
			ids[d.ID] = d.Admin
		}
	}
	return saveKnown(l.knownPath, ids)
}

func saveKnown(p string, ids map[string]bool) error {
	b, err := json.MarshalIndent(known{fileVersion, ids}, "", "  ")
	if err != nil {
		return err
	}
	_, err = atomicfile.Write(p, bytes.NewReader(b), true)
	return err
}
