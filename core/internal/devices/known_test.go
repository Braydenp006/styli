package devices

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func id(c string) string { return strings.Repeat(c, 64) }

// A folder may bring a device list, from someone else or from an old copy. This machine trusts only the devices it
// already knew; the others wait for the person's yes.
func TestAFoldersDevicesWaitForAYes(t *testing.T) {
	vault := t.TempDir()
	theirs, err := Open(vault)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []string{"a", "b", "c"} {
		if err := theirs.AddAs(id(c), "Their "+c, true); err != nil {
			t.Fatal(err)
		}
	}
	theirs.Revoke(id("c"))

	cfg := t.TempDir()
	open := func(ranHere bool) *List {
		t.Helper()
		if err := Remember(vault, cfg, ranHere); err != nil {
			t.Fatal(err)
		}
		l, err := OpenKnown(vault, cfg)
		if err != nil {
			t.Fatal(err)
		}
		return l
	}
	l := open(false)
	if l.Trusted(id("a")) || l.Trusted(id("b")) || l.Admin(id("a")) || !l.List()[0].Pending {
		t.Fatalf("devices of an unknown folder are trusted: %+v", l.List())
	}
	if d := l.List()[2]; d.Pending || d.RevokedAt == nil {
		t.Fatal("a removed device is offered")
	}
	if err := l.Unrevoke(id("a")); err != nil || l.Trusted(id("a")) {
		t.Fatal("restoring access let a waiting device in")
	}
	if err := l.Accept(id("a")); err != nil || !l.Trusted(id("a")) || l.Admin(id("a")) {
		t.Fatalf("after a yes: %v %+v", err, l.List())
	}
	if err := l.Revoke(id("b")); err != nil {
		t.Fatal(err)
	}
	if err := l.Accept(id("b")); !errors.Is(err, ErrRevoked) {
		t.Fatalf("a no was undone by Accept: %v", err)
	}
	// Both answers hold over a restart, and the list still travels with the folder.
	l = open(false)
	if !l.Trusted(id("a")) || l.Trusted(id("b")) || l.List()[1].Pending {
		t.Fatalf("after a restart: %+v", l.List())
	}
	if b, _ := os.ReadFile(filepath.Join(vault, ".ids", "devices.json")); strings.Contains(string(b), "pending") || !strings.Contains(string(b), id("a")) {
		t.Fatalf("the folder's list: %s", b)
	}

	// An old copy of the list put back: the device removed since waits, and is not back by itself.
	old, err := os.ReadFile(filepath.Join(vault, ".ids", "devices.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := l.Revoke(id("a")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(vault, ".ids", "devices.json"), old, 0o600); err != nil {
		t.Fatal(err)
	}
	l = open(true) // it has a record already, so having run here before changes nothing
	if l.Trusted(id("a")) || !l.List()[0].Pending {
		t.Fatal("an old copy brought back a removed device")
	}
	// Pairing it again with the words is a yes too.
	if err := l.Add(id("a"), "Mine"); err != nil || !l.Trusted(id("a")) {
		t.Fatalf("pairing a waiting device: %v", err)
	}
}

// An atrium from before this record keeps its devices when it is updated.
func TestAnUpdateKeepsTheDevices(t *testing.T) {
	vault, cfg := t.TempDir(), t.TempDir()
	l, err := Open(vault)
	if err != nil {
		t.Fatal(err)
	}
	if err := l.AddAs(id("a"), "Tablet", true); err != nil {
		t.Fatal(err)
	}
	if err := Remember(vault, cfg, true); err != nil {
		t.Fatal(err)
	}
	if l, err = OpenKnown(vault, cfg); err != nil || !l.Trusted(id("a")) || !l.Admin(id("a")) {
		t.Fatalf("%v %+v", err, l.List())
	}
}

// A replacement atrium started from a backup: the device that confirms it vouches for the devices it knows.
func TestMergeTrustsWhatTheConfirmingDeviceKnows(t *testing.T) {
	vault, cfg := t.TempDir(), t.TempDir()
	l, _ := Open(vault)
	l.Add(id("a"), "Tablet")
	l.Add(id("b"), "Sold phone")
	Remember(vault, cfg, false)
	l, err := OpenKnown(vault, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := l.Merge([]Device{{ID: id("a"), Name: "Tablet"}}); err != nil || !l.Trusted(id("a")) || l.Trusted(id("b")) {
		t.Fatalf("%v %+v", err, l.List())
	}
}
