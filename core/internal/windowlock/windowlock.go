// Package windowlock is atrium lock: the desktop app's window on the atrium,
// which needs no sign-in, can be locked behind the atrium's web password.
// While it is locked only the window is shut: the core keeps syncing and
// serving devices and the iPhone.
//
// Three triggers, each a switch kept on this computer and all off until turned
// on: when the computer locks (the desktop app watches for it and calls
// SystemLocked), on a timer counted from the last unlock, and from another
// paired device (RemoteLock, over the sync API). Lock now always works.
//
// Nothing here works without a password: the lock can only be turned on, and
// the window can only be locked, once the atrium has one. Removing the
// password (in Settings or with --clear-password) unlocks the window and turns
// every switch off.
//
// It guards the window against someone at the keyboard, not the disk: anyone
// who can read the vault folder can read the notes.
package windowlock

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"

	"styli/core/internal/atomicfile"
)

// stateFile, in this computer's settings folder, keeps the switches, whether
// the window is locked and when it was last unlocked, so a restart while
// locked comes up locked.
const stateFile = "desktop-lock.json"

// Every is how often the timer locks the window: "" (never), "day", "week" or
// "month", counted from the last unlock.
const (
	Never = ""
	Day   = "day"
	Week  = "week"
	Month = "month"
)

var (
	// ErrNoPassword: the atrium has no password, so nothing can lock.
	ErrNoPassword = errors.New("set a password for your atrium first")
	// ErrRemoteOff: locking from another device is switched off.
	ErrRemoteOff = errors.New("locking from another device is switched off on the atrium")
	// ErrBadSetting: an unknown timer choice.
	ErrBadSetting = errors.New("unknown timer choice")
)

// Password is the atrium's web password, as far as the lock goes
// (browsers.List, with the window's own lock-out ID).
type Password interface {
	HasPassword() bool
	Check(password string) error
}

// Settings are the three switches.
type Settings struct {
	OnSystemLock bool   `json:"on_system_lock"`
	Every        string `json:"every"`
	Remote       bool   `json:"remote"`
}

type state struct {
	Settings
	Locked     bool      `json:"locked"`
	UnlockedAt time.Time `json:"unlocked_at,omitzero"`
}

// Lock is the window's lock. Safe for concurrent use.
type Lock struct {
	path string
	now  func() time.Time

	mu       sync.Mutex
	st       state
	pw       Password
	onChange []func(locked bool)
}

// Open reads the lock's state from the settings folder. A missing file is
// all off and unlocked. A damaged one comes up locked with the switches off:
// a broken file must not open the window, and the password still unlocks it.
func Open(configDir string) *Lock {
	l := &Lock{path: filepath.Join(configDir, stateFile), now: time.Now}
	b, err := os.ReadFile(l.path)
	switch {
	case errors.Is(err, os.ErrNotExist):
	case err != nil || json.Unmarshal(b, &l.st) != nil || !validEvery(l.st.Every):
		l.st = state{Locked: true}
	}
	return l
}

func validEvery(e string) bool {
	switch e {
	case Never, Day, Week, Month:
		return true
	}
	return false
}

// Use gives the lock the atrium's password. Until then (and on a device,
// which has none) the window is never locked.
func (l *Lock) Use(pw Password) {
	l.mu.Lock()
	l.pw = pw
	l.mu.Unlock()
}

// OnChange adds f, told (outside the lock's own lock) each time the window
// locks or unlocks.
func (l *Lock) OnChange(f func(locked bool)) {
	l.mu.Lock()
	l.onChange = append(l.onChange, f)
	l.mu.Unlock()
}

// Available says whether the lock can be used: the atrium has a password.
func (l *Lock) Available() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.pw != nil && l.pw.HasPassword()
}

// State is what the window's settings and lock screen show.
type State struct {
	Settings
	Locked    bool `json:"locked"`
	Available bool `json:"available"` // the atrium has a password
}

// State is the lock as it stands now (the timer applied).
func (l *Lock) State() State {
	locked := l.Locked()
	l.mu.Lock()
	defer l.mu.Unlock()
	return State{Settings: l.st.Settings, Locked: locked, Available: l.pw != nil && l.pw.HasPassword()}
}

// Locked says whether the window is locked now. It is where the timer fires,
// and where a removed password turns everything off.
func (l *Lock) Locked() bool {
	l.mu.Lock()
	if l.pw == nil {
		l.mu.Unlock()
		return false
	}
	if !l.pw.HasPassword() {
		if l.st != (state{}) {
			was := l.st
			l.st = state{}
			l.saveLocked()
			l.mu.Unlock()
			if was.Locked {
				l.tell(false)
			}
			return false
		}
		l.mu.Unlock()
		return false
	}
	if l.st.Locked {
		l.mu.Unlock()
		return true
	}
	if due := l.dueLocked(); !due.IsZero() && !l.now().Before(due) {
		l.st.Locked = true
		l.saveLocked()
		l.mu.Unlock()
		l.tell(true)
		return true
	}
	l.mu.Unlock()
	return false
}

// dueLocked is when the timer locks the window next (zero: no timer).
func (l *Lock) dueLocked() time.Time {
	t := l.st.UnlockedAt
	if t.IsZero() {
		return time.Time{}
	}
	switch l.st.Every {
	case Day:
		return t.AddDate(0, 0, 1)
	case Week:
		return t.AddDate(0, 0, 7)
	case Month:
		return t.AddDate(0, 1, 0)
	}
	return time.Time{}
}

// NextTimer is when the timer will lock the window, zero if it won't. The
// desktop app checks again then, so the window locks without being touched.
func (l *Lock) NextTimer() time.Time {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.pw == nil || l.st.Locked {
		return time.Time{}
	}
	return l.dueLocked()
}

// Set changes the switches. Turning any on needs a password; turning the
// timer on (or changing it) starts its count now.
func (l *Lock) Set(s Settings) (State, error) {
	if !validEvery(s.Every) {
		return State{}, ErrBadSetting
	}
	l.mu.Lock()
	on := s.OnSystemLock || s.Remote || s.Every != Never
	if on && (l.pw == nil || !l.pw.HasPassword()) {
		l.mu.Unlock()
		return State{}, ErrNoPassword
	}
	was := l.st
	if s.Every != l.st.Every {
		l.st.UnlockedAt = l.now().UTC()
	}
	l.st.Settings = s
	if err := l.saveLocked(); err != nil {
		l.st = was
		l.mu.Unlock()
		return State{}, err
	}
	l.mu.Unlock()
	return l.State(), nil
}

// LockNow locks the window (Lock now, in the window's menu).
func (l *Lock) LockNow() error {
	return l.lock(func(state) bool { return true })
}

// SystemLocked is called when the computer locks: it locks the window if that
// switch is on, and does nothing otherwise.
func (l *Lock) SystemLocked() error {
	err := l.lock(func(st state) bool { return st.OnSystemLock })
	if errors.Is(err, errSwitchOff) || errors.Is(err, ErrNoPassword) {
		return nil
	}
	return err
}

// RemoteLock is a paired device asking to lock the window.
func (l *Lock) RemoteLock() error {
	err := l.lock(func(st state) bool { return st.Remote })
	if errors.Is(err, errSwitchOff) {
		return ErrRemoteOff
	}
	return err
}

var errSwitchOff = errors.New("switch off")

func (l *Lock) lock(allowed func(state) bool) error {
	l.mu.Lock()
	if l.pw == nil || !l.pw.HasPassword() {
		l.mu.Unlock()
		return ErrNoPassword
	}
	if !allowed(l.st) {
		l.mu.Unlock()
		return errSwitchOff
	}
	if l.st.Locked {
		l.mu.Unlock()
		return nil
	}
	l.st.Locked = true
	if err := l.saveLocked(); err != nil {
		// Locked in memory all the same: a disk that can't save must not
		// keep the window open. A restart then comes up unlocked.
		l.mu.Unlock()
		l.tell(true)
		return err
	}
	l.mu.Unlock()
	l.tell(true)
	return nil
}

// Unlock opens the window with the atrium's password. A wrong one counts
// towards the window's lock-out, as at sign-in.
func (l *Lock) Unlock(password string) error {
	l.mu.Lock()
	pw := l.pw
	l.mu.Unlock()
	if pw == nil || !pw.HasPassword() {
		return nil // nothing can be locked
	}
	if err := pw.Check(password); err != nil {
		return err
	}
	l.mu.Lock()
	was := l.st.Locked
	l.st.Locked = false
	l.st.UnlockedAt = l.now().UTC()
	err := l.saveLocked()
	l.mu.Unlock()
	if was {
		l.tell(false)
	}
	return err
}

func (l *Lock) saveLocked() error {
	b, err := json.Marshal(l.st)
	if err != nil {
		return err
	}
	_, err = atomicfile.Write(l.path, bytes.NewReader(append(b, '\n')), true)
	return err
}

func (l *Lock) tell(locked bool) {
	l.mu.Lock()
	fs := append([]func(bool){}, l.onChange...)
	l.mu.Unlock()
	for _, f := range fs {
		f(locked)
	}
}
