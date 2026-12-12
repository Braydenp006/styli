package devices

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var (
	idA = strings.Repeat("a", 64)
	idB = strings.Repeat("b", 64)
)

func open(t *testing.T) (*List, string) {
	t.Helper()
	root := t.TempDir()
	os.Mkdir(filepath.Join(root, ".ids"), 0o700)
	l, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	return l, root
}

func TestPairRevokeAndReopen(t *testing.T) {
	l, root := open(t)
	if l.Trusted(idA) {
		t.Fatal("unknown device trusted")
	}
	if err := l.Add(idA, "Laptop"); err != nil {
		t.Fatal(err)
	}
	if err := l.Add(idB, "Tablet"); err != nil {
		t.Fatal(err)
	}
	if !l.Trusted(idA) || !l.Trusted(idB) {
		t.Fatal("paired device not trusted")
	}
	var hooked string
	l.OnRevoke = func(id string) { hooked = id }
	if err := l.Revoke(idA); err != nil || hooked != idA {
		t.Fatalf("revoke: %v, hook %q", err, hooked)
	}
	if l.Trusted(idA) {
		t.Fatal("revoked device still trusted")
	}
	// A revoked key cannot simply be paired again.
	if err := l.Add(idA, "Laptop"); !errors.Is(err, ErrExists) {
		t.Fatalf("re-add revoked: %v", err)
	}

	l2, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	if l2.Trusted(idA) || !l2.Trusted(idB) {
		t.Fatal("trust changed on reopen")
	}
	ds := l2.List()
	if len(ds) != 2 || ds[0].Name != "Laptop" || ds[0].RevokedAt == nil || ds[1].Name != "Tablet" {
		t.Fatalf("list: %+v", ds)
	}
	if fi, _ := os.Stat(filepath.Join(root, ".ids", "devices.json")); fi.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v", fi.Mode())
	}
}

func TestBadInput(t *testing.T) {
	l, _ := open(t)
	if err := l.Add("short", "x"); !errors.Is(err, ErrBadID) {
		t.Fatalf("bad id: %v", err)
	}
	if err := l.Revoke(idA); !errors.Is(err, ErrNotFound) {
		t.Fatalf("revoke unknown: %v", err)
	}
}

// A damaged list must never read as "no devices", which would lock everyone
// out without saying why, nor as anything else.
func TestDamagedListIsAnError(t *testing.T) {
	for name, content := range map[string]string{
		"garbage": "{not json",
		"newer":   `{"version":99,"devices":[]}`,
		"bad id":  `{"version":1,"devices":[{"id":"nope","name":"x"}]}`,
	} {
		t.Run(name, func(t *testing.T) {
			_, root := open(t)
			os.WriteFile(filepath.Join(root, ".ids", "devices.json"), []byte(content), 0o600)
			if _, err := Open(root); err == nil {
				t.Fatal("damaged list opened")
			}
		})
	}
}

func TestLastSeenIsWrittenNowAndThen(t *testing.T) {
	l, root := open(t)
	l.Add(idA, "Laptop")
	now := time.Now()
	l.Seen(idA, now)
	l.Seen(idA, now.Add(time.Minute)) // kept in memory only
	if got := l.List()[0].LastSeen; !got.Equal(now.Add(time.Minute).UTC()) {
		t.Fatalf("in memory: %v", got)
	}
	l2, _ := Open(root)
	if got := l2.List()[0].LastSeen; !got.Equal(now.UTC()) {
		t.Fatalf("on disk: %v, want %v", got, now.UTC())
	}
	l.Seen(idB, now) // unknown device: ignored
}

func TestUnrevoke(t *testing.T) {
	l, root := open(t)
	if err := l.Unrevoke(idA); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unrevoke unknown: %v", err)
	}
	l.Add(idA, "Laptop")
	if err := l.Unrevoke(idA); err != nil || !l.Trusted(idA) {
		t.Fatalf("unrevoke an active device: %v", err)
	}
	l.Revoke(idA)
	if err := l.Unrevoke(idA); err != nil || !l.Trusted(idA) {
		t.Fatalf("unrevoke: %v", err)
	}
	l2, _ := Open(root)
	if !l2.Trusted(idA) || l2.List()[0].RevokedAt != nil {
		t.Fatal("restore did not survive a reopen")
	}
}

func TestSeenSaysWhenADeviceComesBack(t *testing.T) {
	l, _ := open(t)
	l.Add(idA, "Laptop")
	now := time.Now()
	if name, back := l.Seen(idA, now); name != "Laptop" || !back {
		t.Fatalf("first request: %q %v", name, back)
	}
	if _, back := l.Seen(idA, now.Add(time.Minute)); back {
		t.Fatal("a request a minute later counts as coming back")
	}
	if _, back := l.Seen(idA, now.Add(time.Minute+ReturnAfter)); !back {
		t.Fatal("a request after a long quiet spell does not count as coming back")
	}
	if name, back := l.Seen(idB, now); name != "" || back {
		t.Fatal("an unknown device was reported")
	}
}

func TestMergeAddsAndRevokesButNeverRestores(t *testing.T) {
	l, root := open(t)
	idC := strings.Repeat("c", 64)
	if err := l.Add(idA, "Tablet"); err != nil {
		t.Fatal(err)
	}
	if err := l.Add(idC, "Old phone"); err != nil {
		t.Fatal(err)
	}
	if err := l.Revoke(idC); err != nil {
		t.Fatal(err)
	}
	var cut []string
	l.OnRevoke = func(id string) { cut = append(cut, id) }
	now := time.Now()
	err := l.Merge([]Device{
		{ID: idA, Name: "Renamed", RevokedAt: &now}, // removed elsewhere
		{ID: idB, Name: "Laptop", PairedAt: now, LastSeen: now},
		{ID: idC, Name: "Old phone"}, // not revoked in the list: stays revoked here
	})
	if err != nil {
		t.Fatal(err)
	}
	if l.Trusted(idA) || !l.Trusted(idB) || l.Trusted(idC) {
		t.Fatalf("after merge: %+v", l.List())
	}
	if len(cut) != 1 || cut[0] != idA {
		t.Fatalf("connections cut for %v", cut)
	}
	for _, d := range l.List() {
		if d.ID == idA && d.Name != "Tablet" {
			t.Fatal("merge renamed a device")
		}
		if d.ID == idB && !d.LastSeen.IsZero() {
			t.Fatal("a merged device came with a last-seen time")
		}
	}
	re, err := Open(root)
	if err != nil || !re.Trusted(idB) || re.Trusted(idA) {
		t.Fatalf("not saved: %v", err)
	}
	if err := l.Merge([]Device{{ID: "short"}}); !errors.Is(err, ErrBadID) {
		t.Fatalf("a bad ID: %v", err)
	}
}

// "Can pair new devices": saved, refused for a revoked device, off after revoking, never brought in by Merge.
func TestAdminSwitch(t *testing.T) {
	root := t.TempDir()
	l, _ := Open(root)
	a, b := strings.Repeat("a", 64), strings.Repeat("b", 64)
	if !l.Empty() {
		t.Fatal("a new list isn't empty")
	}
	if err := l.AddAs(a, "Tablet", true); err != nil {
		t.Fatal(err)
	}
	if l.Empty() || !l.Admin(a) {
		t.Fatal("added with the switch on")
	}
	if again, _ := Open(root); !again.Admin(a) {
		t.Fatal("the switch wasn't saved")
	}
	l.Revoke(a)
	if l.Admin(a) || l.SetAdmin(a, true) != ErrRevoked {
		t.Fatal("a revoked device kept or got the switch")
	}
	l.Merge([]Device{{ID: b, Name: "Phone", Admin: true}})
	if l.Admin(b) {
		t.Fatal("Merge brought the switch in")
	}
	if err := l.SetAdmin(b, true); err != nil || !l.Admin(b) {
		t.Fatalf("SetAdmin: %v", err)
	}
	if l.SetAdmin(strings.Repeat("c", 64), true) != ErrNotFound {
		t.Fatal("unknown device")
	}
}
