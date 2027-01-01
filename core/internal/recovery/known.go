package recovery

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"

	"styli/core/internal/atomicfile"
	"styli/core/internal/devices"
)

// KnownDevice is one paired device as every device knows it: enough to tell
// whether a statement it signed is to be believed. The atrium sends the list
// with every sync (GET /sync/v1/hello), and each device keeps the latest copy.
type KnownDevice struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Revoked bool   `json:"revoked,omitempty"`
	// Admin is "Can pair new devices". When any device in a list has it, only
	// those may confirm a new atrium (see Verify).
	Admin bool `json:"admin,omitempty"`
}

// KnownFile is the device's copy of the list, in its config folder (outside
// the vault: it is about this device's trust, not the notes).
const KnownFile = "known-devices.json"

// MaxKnown is the most devices a list may hold. It only bounds what a device
// or atrium accepts from the other side.
const MaxKnown = 1000

type knownFile struct {
	Version int           `json:"version"`
	Devices []KnownDevice `json:"devices"`
	// Seen is when the atrium this device follows last answered it (SaveKnown,
	// at most every seenEvery). A statement made well before then can't be about
	// replacing that atrium: it was still there.
	Seen time.Time `json:"seen,omitzero"`
}

// seenEvery is how often SaveKnown writes a new Seen when the list is the same.
const seenEvery = time.Hour

// LoadKnown reads the device list kept in configDir. A missing file is an
// empty list (this device never synced with an atrium that sends it); a
// damaged one is an error, never an empty list.
func LoadKnown(configDir string) ([]KnownDevice, error) {
	f, err := loadKnown(configDir)
	return f.Devices, err
}

// LastSeen is when the atrium this device follows last answered it, as SaveKnown
// kept it: zero if never.
func LastSeen(configDir string) (time.Time, error) {
	f, err := loadKnown(configDir)
	return f.Seen, err
}

func loadKnown(configDir string) (knownFile, error) {
	b, err := os.ReadFile(filepath.Join(configDir, KnownFile))
	if errors.Is(err, fs.ErrNotExist) {
		return knownFile{}, nil
	}
	if err != nil {
		return knownFile{}, err
	}
	var f knownFile
	if err := json.Unmarshal(b, &f); err != nil {
		return knownFile{}, fmt.Errorf("recovery: %s is damaged: %w", KnownFile, err)
	}
	if f.Version > 1 {
		return knownFile{}, fmt.Errorf("recovery: %s was written by a newer version of Styli; update this one", KnownFile)
	}
	return f, CheckKnown(f.Devices)
}

// SaveKnown keeps the list in configDir, given by the atrium this device follows
// just now, and notes that it answered (Seen). The file is written only when the
// list changed or Seen is older than seenEvery.
func SaveKnown(configDir string, list []KnownDevice) error {
	return saveKnown(configDir, list, time.Now())
}

func saveKnown(configDir string, list []KnownDevice, now time.Time) error {
	if err := CheckKnown(list); err != nil {
		return err
	}
	old, err := loadKnown(configDir)
	if err == nil && slices.Equal(old.Devices, list) && now.Sub(old.Seen) < seenEvery && !old.Seen.After(now) {
		return nil
	}
	b, err := json.MarshalIndent(knownFile{1, list, now.UTC()}, "", "  ")
	if err != nil {
		return err
	}
	_, err = atomicfile.Write(filepath.Join(configDir, KnownFile), bytes.NewReader(b), true)
	return err
}

// CheckKnown refuses a list that is too long or holds a bad ID.
func CheckKnown(list []KnownDevice) error {
	if len(list) > MaxKnown {
		return fmt.Errorf("recovery: a device list of %d is too long", len(list))
	}
	for _, d := range list {
		if !validID(d.ID) || len(d.Name) > 400 {
			return fmt.Errorf("recovery: the device list holds a bad entry")
		}
	}
	return nil
}

func find(list []KnownDevice, id string) (KnownDevice, bool) {
	for _, d := range list {
		if d.ID == id {
			return d, true
		}
	}
	return KnownDevice{}, false
}

// Revoked reports whether the list marks the device id as removed.
func Revoked(list []KnownDevice, id string) bool {
	d, ok := find(list, id)
	return ok && d.Revoked
}

// FromDevices is an atrium's device list as devices keep it.
func FromDevices(list []devices.Device) []KnownDevice {
	out := make([]KnownDevice, 0, len(list))
	for _, d := range list {
		if d.Pending {
			continue // not trusted here, so the devices must not trust what it signs
		}
		out = append(out, KnownDevice{ID: d.ID, Name: d.Name, Revoked: d.RevokedAt != nil, Admin: d.Admin && d.RevokedAt == nil})
	}
	return out
}

// HasAdmins says whether any device in list may pair new devices.
func HasAdmins(list []KnownDevice) bool {
	return slices.ContainsFunc(list, func(d KnownDevice) bool { return d.Admin && !d.Revoked })
}

// ToDevices is a device's kept list as an atrium's, for devices.List.Merge.
func ToDevices(list []KnownDevice, now time.Time) []devices.Device {
	out := make([]devices.Device, 0, len(list))
	for _, d := range list {
		e := devices.Device{ID: d.ID, Name: d.Name, PairedAt: now}
		if d.Revoked {
			t := now
			e.RevokedAt = &t
		}
		out = append(out, e)
	}
	return out
}
