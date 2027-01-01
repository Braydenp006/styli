package pairing_test

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	"styli/core/internal/devicekey"
	"styli/core/internal/devices"
	"styli/core/internal/pairing"
	"styli/core/internal/recovery"
	"styli/core/internal/syncsrv"
	"styli/core/internal/vault"
)

// A new atrium that replaces a lost one is confirmed on one trusted device, as
// a pairing (see recovery).

// recoveringAtrium is a real sync port in recovery mode, from a vault that
// holds devs (nil: an empty folder).
func recoveringAtrium(t *testing.T, devs func(*devices.List)) (*atrium, *recovery.State) {
	t.Helper()
	root := t.TempDir()
	v, err := vault.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	list, err := devices.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	if devs != nil {
		devs(list)
	}
	key := newKey(t)
	state, err := recovery.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := state.Begin(""); err != nil {
		t.Fatal(err)
	}
	pair := pairing.NewAtrium(key.ID, list)
	pair.SetRecovery(state.Pending, v.Epoch, state.Accept(list))
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s := syncsrv.NewServer(syncsrv.Deps{Vault: v, Logf: t.Logf, Pairing: pair, Recovery: state}, key, list)
	go s.Serve(ln)
	t.Cleanup(func() { s.Shutdown(context.Background()) })
	return &atrium{key, list, pair, ln.Addr().String()}, state
}

func confirm(t *testing.T, a *atrium, key *devicekey.Key, current string, known []recovery.KnownDevice) (string, error) {
	t.Helper()
	words := a.pair.Open().Words
	shown := make(chan []pairing.Symbol, 1)
	a.approveWhenAsked(t, shown, true)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	return pairing.ConfirmAtrium(ctx, a.addr, key, words, "Tablet", current, known, func(row []pairing.Symbol) bool {
		shown <- row
		return true
	})
}

func TestConfirmANewAtrium(t *testing.T) {
	a, state := recoveringAtrium(t, nil)
	tablet, phone, lost := newKey(t), newKey(t), newKey(t)
	known := []recovery.KnownDevice{{ID: tablet.ID, Name: "Tablet"}, {ID: phone.ID, Name: "Phone"}, {ID: lost.ID, Name: "Lost laptop", Revoked: true}}
	got, err := confirm(t, a, tablet, newKey(t).ID, known)
	if err != nil {
		t.Fatal(err)
	}
	if got != a.key.ID {
		t.Fatal("the device saved the wrong atrium key")
	}
	if state.Pending() {
		t.Fatal("the atrium is still waiting to be confirmed")
	}
	if !a.devs.Trusted(tablet.ID) || !a.devs.Trusted(phone.ID) || a.devs.Trusted(lost.ID) {
		t.Fatalf("device list after confirming: %+v", a.devs.List())
	}
	if st := a.pair.Status(); st.Phase != pairing.Paired {
		t.Fatalf("phase %s", st.Phase)
	}

	// The phone, which only kept the list, now finds the statement and
	// believes it; nothing else was needed.
	o, err := recovery.Look(context.Background(), phone, newKey(t).ID, []string{a.addr}, known, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if o.Atrium != a.key.ID || o.By != "Tablet" || o.ByID != tablet.ID || o.Addr != a.addr {
		t.Fatalf("offer: %+v", o)
	}
	// The atrium the phone already follows is never offered.
	if _, err := recovery.Look(context.Background(), phone, a.key.ID, []string{a.addr}, known, time.Time{}); !errors.Is(err, recovery.ErrNoneFound) {
		t.Fatalf("its own atrium offered: %v", err)
	}
}

func TestConfirmModeIsKeptApart(t *testing.T) {
	// An ordinary atrium cannot be "confirmed": the words stay unused.
	plain := newAtrium(t)
	words := plain.pair.Open().Words
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	tablet := newKey(t)
	if _, err := pairing.ConfirmAtrium(ctx, plain.addr, tablet, words, "Tablet", newKey(t).ID, nil, func([]pairing.Symbol) bool { return true }); !errors.Is(err, pairing.ErrNotRecovering) {
		t.Fatalf("confirming an atrium not in recovery: %v", err)
	}
	if plain.pair.Status().Phase != pairing.Waiting {
		t.Fatal("the words were used up")
	}

	// A recovering atrium cannot be paired with as a new device.
	a, state := recoveringAtrium(t, nil)
	words = a.pair.Open().Words
	shown := make(chan []pairing.Symbol, 1)
	if _, err := join(t, a.addr, newKey(t), words, shown, true); !errors.Is(err, pairing.ErrRecovering) {
		t.Fatalf("pairing with a recovering atrium: %v", err)
	}
	if !state.Pending() || a.pair.Status().Phase != pairing.Waiting {
		t.Fatal("a refused pairing changed something")
	}
}

func TestConfirmFromABackup(t *testing.T) {
	tablet, laptop := newKey(t), newKey(t)
	a, _ := recoveringAtrium(t, func(l *devices.List) {
		l.Add(tablet.ID, "Tablet")
		l.Add(laptop.ID, "Laptop")
		l.Revoke(laptop.ID)
	})
	// A device the backup knows may confirm (an ordinary pairing refuses it).
	if _, err := confirm(t, a, tablet, newKey(t).ID, nil); err != nil {
		t.Fatalf("a known device confirming: %v", err)
	}

	b, state := recoveringAtrium(t, func(l *devices.List) {
		l.Add(laptop.ID, "Laptop")
		l.Revoke(laptop.ID)
	})
	// One the backup marks removed may not, even if it doesn't know.
	if _, err := confirm(t, b, laptop, newKey(t).ID, nil); !errors.Is(err, pairing.ErrRevokedKey) {
		t.Fatalf("a removed device confirming: %v", err)
	}
	if !state.Pending() {
		t.Fatal("confirmed by a removed device")
	}
}

func TestRemovedDeviceCannotConfirm(t *testing.T) {
	a, state := recoveringAtrium(t, nil)
	laptop := newKey(t)
	known := []recovery.KnownDevice{{ID: laptop.ID, Name: "Laptop", Revoked: true}}
	if _, err := confirm(t, a, laptop, newKey(t).ID, known); !errors.Is(err, pairing.ErrRevokedKey) {
		t.Fatalf("a device that knows it was removed: %v", err)
	}
	if !state.Pending() {
		t.Fatal("confirmed")
	}
}

func TestConfirmTheSameAtriumIsRefused(t *testing.T) {
	a, state := recoveringAtrium(t, nil)
	if _, err := confirm(t, a, newKey(t), a.key.ID, nil); !errors.Is(err, pairing.ErrSameAtrium) {
		t.Fatalf("confirming the atrium it already follows: %v", err)
	}
	if !state.Pending() {
		t.Fatal("confirmed")
	}
}

func TestVouchChecksTheStatement(t *testing.T) {
	a, state := recoveringAtrium(t, nil)
	tablet, other := newKey(t), newKey(t)
	a.pair.Open()
	// Walk a session to Vouching by hand, as the sync port would.
	pairing.ForTest(a.pair, tablet.ID, "Tablet")
	bad, _ := recovery.Sign(other, recovery.Body{Kind: recovery.KindRecovery, Atrium: a.key.ID, ByName: "Tablet", At: time.Now()})
	if _, err := a.pair.Vouch(tablet.ID, bad, nil); err == nil {
		t.Fatal("a statement signed by another key was taken")
	}
	if !state.Pending() || a.pair.Status().Phase != pairing.Failed {
		t.Fatal("a bad statement was saved")
	}

	a.pair.Open()
	pairing.ForTest(a.pair, tablet.ID, "Tablet")
	wrong, _ := recovery.Sign(tablet, recovery.Body{Kind: recovery.KindRecovery, Atrium: newKey(t).ID, ByName: "Tablet", At: time.Now()})
	if _, err := a.pair.Vouch(tablet.ID, wrong, nil); err == nil || !state.Pending() {
		t.Fatal("a statement about another atrium was taken")
	}

	// One dated days ahead would be refused by every other device, and an atrium is confirmed only once.
	a.pair.Open()
	pairing.ForTest(a.pair, tablet.ID, "Tablet")
	ahead, _ := recovery.Sign(tablet, recovery.Body{Kind: recovery.KindRecovery, Atrium: a.key.ID, ByName: "Tablet", At: time.Now().Add(72 * time.Hour)})
	if _, err := a.pair.Vouch(tablet.ID, ahead, nil); !errors.Is(err, pairing.ErrClock) || !state.Pending() {
		t.Fatalf("a statement dated three days ahead: %v", err)
	}
}

// A device without "Can pair new devices" is told at once to use one that has
// it: the others would not believe its confirmation (recovery.Verify).
func TestOnlyAnAdminConfirmsANewAtrium(t *testing.T) {
	phone, laptop := newKey(t), newKey(t)
	known := []recovery.KnownDevice{{ID: laptop.ID, Name: "Laptop", Admin: true}, {ID: phone.ID, Name: "Phone"}}
	_, err := pairing.ConfirmAtrium(context.Background(), "127.0.0.1:1", phone, "a b c d", "Phone", newKey(t).ID, known, nil)
	if !errors.Is(err, pairing.ErrNotAdmin) {
		t.Fatalf("a non-admin confirming: %v, want ErrNotAdmin", err)
	}
}
