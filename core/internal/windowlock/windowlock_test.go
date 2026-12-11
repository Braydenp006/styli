package windowlock

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// fakePassword stands in for the atrium's password ("right").
type fakePassword struct{ set bool }

var errWrong = errors.New("wrong")

func (p *fakePassword) HasPassword() bool { return p.set }
func (p *fakePassword) Check(pw string) error {
	if !p.set || pw != "right" {
		return errWrong
	}
	return nil
}

func open(t *testing.T, dir string, pw Password) (*Lock, *time.Time) {
	t.Helper()
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	l := Open(dir)
	l.now = func() time.Time { return now }
	if pw != nil {
		l.Use(pw)
	}
	return l, &now
}

func TestNothingLocksWithoutAPassword(t *testing.T) {
	l, _ := open(t, t.TempDir(), &fakePassword{})
	if err := l.LockNow(); !errors.Is(err, ErrNoPassword) {
		t.Fatalf("lock now: %v", err)
	}
	if _, err := l.Set(Settings{OnSystemLock: true}); !errors.Is(err, ErrNoPassword) {
		t.Fatalf("turning a switch on: %v", err)
	}
	if l.Locked() {
		t.Fatal("locked without a password")
	}
	// A device has no password at all: never locked, even from a file saying so.
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, stateFile), []byte(`{"locked":true}`), 0o600)
	if d, _ := open(t, dir, nil); d.Locked() {
		t.Fatal("a window with no password backend is locked")
	}
}

func TestLockNowAndUnlock(t *testing.T) {
	dir := t.TempDir()
	l, _ := open(t, dir, &fakePassword{set: true})
	var told []bool
	l.OnChange(func(b bool) { told = append(told, b) })
	if err := l.LockNow(); err != nil {
		t.Fatal(err)
	}
	if !l.Locked() {
		t.Fatal("not locked")
	}
	if err := l.Unlock("wrong"); err == nil || !l.Locked() {
		t.Fatalf("a wrong password unlocked: %v", err)
	}
	// A restart while locked comes up locked.
	if again, _ := open(t, dir, &fakePassword{set: true}); !again.Locked() {
		t.Fatal("a restart came up unlocked")
	}
	if err := l.Unlock("right"); err != nil || l.Locked() {
		t.Fatalf("unlock: %v, locked %v", err, l.Locked())
	}
	if len(told) != 2 || !told[0] || told[1] {
		t.Fatalf("told %v", told)
	}
}

func TestSwitchesDecideWhatLocks(t *testing.T) {
	l, _ := open(t, t.TempDir(), &fakePassword{set: true})
	if err := l.SystemLocked(); err == nil && l.Locked() {
		t.Fatal("the computer locking locked the window with the switch off")
	}
	if err := l.RemoteLock(); !errors.Is(err, ErrRemoteOff) || l.Locked() {
		t.Fatalf("remote lock with the switch off: %v", err)
	}
	if _, err := l.Set(Settings{OnSystemLock: true, Remote: true}); err != nil {
		t.Fatal(err)
	}
	if err := l.SystemLocked(); err != nil || !l.Locked() {
		t.Fatalf("system lock: %v", err)
	}
	l.Unlock("right")
	if err := l.RemoteLock(); err != nil || !l.Locked() {
		t.Fatalf("remote lock: %v", err)
	}
}

func TestTheTimerCountsFromTheLastUnlock(t *testing.T) {
	dir := t.TempDir()
	l, now := open(t, dir, &fakePassword{set: true})
	if _, err := l.Set(Settings{Every: Week}); err != nil {
		t.Fatal(err)
	}
	*now = now.Add(6 * 24 * time.Hour)
	if l.Locked() {
		t.Fatal("locked a day early")
	}
	*now = now.Add(24 * time.Hour)
	if !l.Locked() {
		t.Fatal("not locked after a week")
	}
	l.Unlock("right")
	*now = now.Add(6 * 24 * time.Hour)
	if l.Locked() {
		t.Fatal("the count did not start again at the unlock")
	}
	// The count survives a restart.
	again, n2 := open(t, dir, &fakePassword{set: true})
	*n2 = now.Add(24 * time.Hour)
	if !again.Locked() {
		t.Fatal("the timer was lost on restart")
	}
}

func TestAMonth(t *testing.T) {
	l, now := open(t, t.TempDir(), &fakePassword{set: true})
	l.Set(Settings{Every: Month})
	if got, want := l.NextTimer(), time.Date(2027, 1, 11, 12, 0, 0, 0, time.UTC); !got.Equal(want) {
		t.Fatalf("next %v, want %v", got, want)
	}
	*now = time.Date(2027, 1, 11, 12, 0, 0, 0, time.UTC)
	if !l.Locked() {
		t.Fatal("not locked after a month")
	}
	if !l.NextTimer().IsZero() {
		t.Fatal("a locked window has a next timer")
	}
}

func TestRemovingThePasswordUnlocksAndTurnsEverythingOff(t *testing.T) {
	dir := t.TempDir()
	pw := &fakePassword{set: true}
	l, _ := open(t, dir, pw)
	l.Set(Settings{OnSystemLock: true, Every: Day, Remote: true})
	l.LockNow()
	pw.set = false // Settings, or --clear-password
	if l.Locked() {
		t.Fatal("still locked with no password")
	}
	if s := l.State(); s.Settings != (Settings{}) || s.Available {
		t.Fatalf("switches left on: %+v", s)
	}
	pw.set = true // a new password does not bring the old switches back
	if again, _ := open(t, dir, pw); again.Locked() || again.State().Settings != (Settings{}) {
		t.Fatal("the old lock came back with a new password")
	}
}

func TestADamagedFileComesUpLocked(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, stateFile), []byte("{not json"), 0o600)
	l, _ := open(t, dir, &fakePassword{set: true})
	if !l.Locked() {
		t.Fatal("a damaged file opened the window")
	}
	if err := l.Unlock("right"); err != nil || l.Locked() {
		t.Fatalf("the password does not unlock it: %v", err)
	}
}

func TestABadTimerChoiceIsRefused(t *testing.T) {
	l, _ := open(t, t.TempDir(), &fakePassword{set: true})
	if _, err := l.Set(Settings{Every: "hourly"}); !errors.Is(err, ErrBadSetting) {
		t.Fatalf("got %v", err)
	}
}
