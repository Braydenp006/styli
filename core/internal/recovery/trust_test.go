package recovery

import (
	"errors"
	"testing"
	"time"

	"styli/core/internal/devices"
)

// When any device can pair new devices, only those may confirm a new atrium:
// one stolen phone without the switch can't move the others. With none, any
// device may, as before, so a vault with no admin can still recover.
func TestOnlyAdminsConfirmWhenThereAreAny(t *testing.T) {
	admin, phone, atrium := newKey(t), newKey(t), newKey(t)
	withAdmin := []KnownDevice{{ID: admin.ID, Name: "Laptop", Admin: true}, {ID: phone.ID, Name: "Phone"}}
	noAdmin := []KnownDevice{{ID: admin.ID, Name: "Laptop"}, {ID: phone.ID, Name: "Phone"}}
	fromPhone, _ := Sign(phone, body(atrium.ID))
	fromAdmin, _ := Sign(admin, body(atrium.ID))

	if _, err := Verify(fromPhone, atrium.ID, withAdmin, time.Time{}); !errors.Is(err, ErrNotAdmin) {
		t.Fatalf("a non-admin's statement with an admin known: %v, want ErrNotAdmin", err)
	}
	if _, err := Verify(fromAdmin, atrium.ID, withAdmin, time.Time{}); err != nil {
		t.Fatalf("an admin's statement: %v", err)
	}
	if _, err := Verify(fromPhone, atrium.ID, noAdmin, time.Time{}); err != nil {
		t.Fatalf("any device's statement when none is an admin: %v", err)
	}
	// A revoked admin is no admin: the others may confirm again.
	revoked := []KnownDevice{{ID: admin.ID, Admin: true, Revoked: true}, {ID: phone.ID}}
	if _, err := Verify(fromPhone, atrium.ID, revoked, time.Time{}); err != nil {
		t.Fatalf("with only a revoked admin: %v", err)
	}
	// The atrium's list says who is an admin; a revoked device never is.
	now := time.Now()
	list := FromDevices([]devices.Device{{ID: admin.ID, Admin: true}, {ID: phone.ID, Admin: true, RevokedAt: &now}})
	if !list[0].Admin || list[1].Admin {
		t.Fatalf("FromDevices admin flags: %+v", list)
	}
}

// A statement made well before this device last reached its atrium can't be
// about that atrium being gone: it is an old one used again. Nothing expires:
// a device that hasn't synced since still believes it.
func TestOldStatementsStopCountingAfterASync(t *testing.T) {
	tablet, atrium := newKey(t), newKey(t)
	known := []KnownDevice{{ID: tablet.ID, Name: "Tablet"}}
	at := func(ago time.Duration) Statement {
		b := body(atrium.ID)
		b.At = time.Now().Add(-ago)
		st, _ := Sign(tablet, b)
		return st
	}
	seen := time.Now()
	if _, err := Verify(at(3*time.Hour), atrium.ID, known, seen); !errors.Is(err, ErrStale) {
		t.Fatalf("made 3 hours before the last sync: %v, want ErrStale", err)
	}
	if _, err := Verify(at(time.Hour), atrium.ID, known, seen); err != nil {
		t.Fatalf("made an hour before (clocks differ): %v", err)
	}
	if _, err := Verify(at(30*24*time.Hour), atrium.ID, known, seen.Add(-31*24*time.Hour)); err != nil {
		t.Fatalf("a month old, but newer than the last sync: %v", err)
	}
	if _, err := Verify(at(30*24*time.Hour), atrium.ID, known, time.Time{}); err != nil {
		t.Fatalf("no last sync kept: %v", err)
	}

	// A handover from atrium A to B, later moved back B to A: A's old statement
	// naming B must not move a device that has synced with A since.
	a, b := newKey(t), newKey(t)
	hb := Body{Kind: KindHandover, Atrium: b.ID, Addrs: []string{"10.0.0.2:7879"}, Epoch: "e", ByName: "old", At: time.Now().Add(-5 * 24 * time.Hour)}
	old, _ := Sign(a, hb)
	if _, err := VerifyHandover(old, a.ID, b.ID, time.Now()); !errors.Is(err, ErrStale) {
		t.Fatalf("an undone handover: %v, want ErrStale", err)
	}
	if _, err := VerifyHandover(old, a.ID, b.ID, time.Time{}); err != nil {
		t.Fatalf("inside a sync pass the atrium itself is moving: %v", err)
	}
}

// The device keeps when its atrium last answered, at most hourly, with the list.
func TestKnownListKeepsWhenTheAtriumLastAnswered(t *testing.T) {
	dir := t.TempDir()
	list := []KnownDevice{{ID: newKey(t).ID, Name: "Tablet"}}
	t0 := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
	if err := saveKnown(dir, list, t0); err != nil {
		t.Fatal(err)
	}
	if s, _ := LastSeen(dir); !s.Equal(t0) {
		t.Fatalf("seen %v, want %v", s, t0)
	}
	saveKnown(dir, list, t0.Add(10*time.Minute)) // same list, within the hour: not written
	if s, _ := LastSeen(dir); !s.Equal(t0) {
		t.Fatalf("rewritten within the hour: %v", s)
	}
	saveKnown(dir, list, t0.Add(2*time.Hour))
	if s, _ := LastSeen(dir); !s.Equal(t0.Add(2 * time.Hour)) {
		t.Fatalf("not updated after an hour: %v", s)
	}
	if got, _ := LoadKnown(dir); len(got) != 1 || got[0].ID != list[0].ID {
		t.Fatalf("list %+v", got)
	}
	if s, err := LastSeen(t.TempDir()); err != nil || !s.IsZero() {
		t.Fatalf("no file: %v, %v", s, err)
	}
}

// A recovery dated far ahead would stay believed long after its atrium was back, so one over a day ahead is refused.
// A clock a few hours out still works.
func TestARecoveryDatedFarAheadIsRefused(t *testing.T) {
	tablet, atrium := newKey(t), newKey(t)
	known := []KnownDevice{{ID: tablet.ID, Name: "Tablet"}}
	at := func(ahead time.Duration) Statement {
		b := body(atrium.ID)
		b.At = time.Now().Add(ahead)
		st, _ := Sign(tablet, b)
		return st
	}
	if _, err := Verify(at(25*time.Hour), atrium.ID, known, time.Time{}); !errors.Is(err, ErrFuture) {
		t.Fatalf("25 hours ahead: %v, want ErrFuture", err)
	}
	if _, err := Verify(at(20*time.Hour), atrium.ID, known, time.Now()); err != nil {
		t.Fatalf("20 hours ahead: %v", err)
	}
}
