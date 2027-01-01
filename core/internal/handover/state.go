// Package handover moves the atrium to another machine while the old one still
// works (see docs/ATRIUM-HANDOVER.md, "Handover"). The new machine is paired
// as a device first. The person picks it on the old atrium, which freezes: it
// takes no more changes from devices, its web page turns read-only, and its AI
// queue and maid pause. The new machine copies the whole vault over its sync
// connection and checks every file against the old atrium's list of hashes.
// The old atrium then signs a statement (see recovery.KindHandover) that the
// new machine's key is the atrium now; the new machine starts as the atrium
// with that vault, and every device follows by itself once it sees the
// statement, at the old atrium or at the new one.
//
// No cryptography is written here: hashes are SHA-256 and the statement is
// signed with Ed25519, both from Go's standard library.
package handover

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"time"

	"styli/core/internal/atomicfile"
	"styli/core/internal/recovery"
)

// StateFile is the atrium's record of a handover, in its config folder.
const StateFile = "handover.json"

// The phases of a handover, on the old atrium.
const (
	// Moving: the person picked the new machine. Every other device's changes
	// are refused; the new machine may still send its own, then starts the copy.
	Moving = "moving"
	// Copying: the new machine is copying the vault. No changes are taken.
	Copying = "copying"
	// Moved: the statement is signed. This atrium only shows it now, and
	// lists which devices have followed, until it is stopped.
	Moved = "moved"
)

var (
	ErrBusy       = errors.New("handover: the atrium is already moving")
	ErrNotMoving  = errors.New("handover: the atrium is not moving")
	ErrNotTarget  = errors.New("handover: the atrium is moving to another machine")
	ErrWrongPhase = errors.New("handover: not at that step of the move")
	ErrMoved      = errors.New("handover: the atrium has moved; it cannot be stopped now")
)

// Info is what the atrium says about a handover in its hello, so devices know
// to wait (Moving, Copying) or to follow (Moved, with the statement).
type Info struct {
	Phase     string              `json:"phase"`
	To        string              `json:"to"`      // the new machine's key ID, which becomes the atrium's
	ToName    string              `json:"to_name"` // its name in the device list
	Since     time.Time           `json:"since"`
	From      string              `json:"from,omitempty"`      // this atrium's name, for the question on the new machine
	By        string              `json:"by,omitempty"`        // the browser it was started from ("" for the atrium's own window)
	Statement *recovery.Statement `json:"statement,omitempty"` // once Moved
}

type stateFile struct {
	Version   int                 `json:"version"`
	Phase     string              `json:"phase,omitempty"`
	To        string              `json:"to,omitempty"`
	ToName    string              `json:"to_name,omitempty"`
	Since     time.Time           `json:"since,omitzero"`
	From      string              `json:"from,omitempty"`
	By        string              `json:"by,omitempty"`
	Statement *recovery.Statement `json:"statement,omitempty"`
	// Followed: devices that were shown the statement here, and when.
	Followed map[string]time.Time `json:"followed,omitempty"`
	// Arrived is the statement that made this machine the atrium, on the new
	// one: it is shown to devices that only find the new atrium.
	Arrived *recovery.Statement `json:"arrived,omitempty"`
	// Hosts are the devices that said they can be an atrium (desktop and
	// command line; not the tablet), and when last.
	Hosts map[string]time.Time `json:"hosts,omitempty"`
}

// State is a handover as the atrium records it. Safe for concurrent use.
type State struct {
	path string
	now  func() time.Time
	// OnChange, if set, is called after every change of phase, outside the
	// lock (the app pauses and resumes the AI queue and the maid on it).
	OnChange func(Info)

	mu sync.Mutex
	f  stateFile
}

// Open loads the record in dir (none: no handover).
func Open(dir string) (*State, error) {
	s := &State{path: filepath.Join(dir, StateFile), now: time.Now}
	b, err := os.ReadFile(s.path)
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, &s.f); err != nil {
		return nil, fmt.Errorf("handover: %s: %w", s.path, err)
	}
	if s.f.Version > 1 {
		return nil, fmt.Errorf("handover: %s was written by a newer Styli", s.path)
	}
	return s, nil
}

// Info is the handover now (Phase "" when there is none).
func (s *State) Info() Info {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.info()
}

func (s *State) info() Info {
	return Info{Phase: s.f.Phase, To: s.f.To, ToName: s.f.ToName, Since: s.f.Since, From: s.f.From, By: s.f.By, Statement: s.f.Statement}
}

// Frozen says whether this atrium takes no changes now: from the moment the
// person picks the new machine until it is cancelled, and for good once moved.
func (s *State) Frozen() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.f.Phase != ""
}

// FrozenFor is Frozen for a change from the device id: the new machine may
// still send its own changes until it starts the copy.
func (s *State) FrozenFor(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.f.Phase != "" && !(s.f.Phase == Moving && id == s.f.To)
}

// Begin starts moving the atrium to the device to (named name). from is this
// atrium's name and by the browser the person used, which the new machine
// shows when it asks.
func (s *State) Begin(to, name, from, by string) error {
	return s.change(func(f *stateFile) error {
		if f.Phase != "" {
			return ErrBusy
		}
		f.Phase, f.To, f.ToName, f.Since, f.From, f.By = Moving, to, name, s.now().UTC(), from, by
		return nil
	})
}

// StartCopy is the new machine (caller) starting to copy.
func (s *State) StartCopy(caller string) error {
	return s.change(func(f *stateFile) error {
		if err := target(f, caller); err != nil {
			return err
		}
		if f.Phase == Copying {
			return nil // again, after it stopped halfway
		}
		if f.Phase != Moving {
			return ErrWrongPhase
		}
		f.Phase = Copying
		return nil
	})
}

// Done records the signed statement: the atrium has moved.
func (s *State) Done(caller string, st recovery.Statement) error {
	return s.change(func(f *stateFile) error {
		if err := target(f, caller); err != nil {
			return err
		}
		if f.Phase != Copying {
			return ErrWrongPhase
		}
		f.Phase, f.Statement = Moved, &st
		return nil
	})
}

// Cancel stops a handover that has not finished: the atrium takes changes again.
func (s *State) Cancel() error {
	return s.change(func(f *stateFile) error {
		switch f.Phase {
		case "":
			return ErrNotMoving
		case Moved:
			return ErrMoved
		}
		f.Phase, f.To, f.ToName, f.Since, f.From, f.By = "", "", "", time.Time{}, "", ""
		return nil
	})
}

// Decline is the person at the new machine (caller) saying no: the move stops.
func (s *State) Decline(caller string) error {
	s.mu.Lock()
	err := target(&s.f, caller)
	s.mu.Unlock()
	if err != nil {
		return err
	}
	return s.Cancel()
}

func target(f *stateFile, caller string) error {
	if f.Phase == "" {
		return ErrNotMoving
	}
	if caller != f.To {
		return ErrNotTarget
	}
	return nil
}

func (s *State) change(do func(*stateFile) error) error {
	s.mu.Lock()
	f := s.f
	f.Version = 1
	if err := do(&f); err != nil {
		s.mu.Unlock()
		return err
	}
	if err := s.save(f); err != nil {
		s.mu.Unlock()
		return err
	}
	s.f = f
	info, on := s.info(), s.OnChange
	s.mu.Unlock()
	if on != nil {
		on(info)
	}
	return nil
}

// Followed records that the device id was shown the statement here.
func (s *State) Followed(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.f.Phase != Moved {
		return
	}
	if _, ok := s.f.Followed[id]; ok {
		return
	}
	f := s.f
	f.Followed = cloneTimes(f.Followed)
	f.Followed[id] = s.now().UTC()
	if s.save(f) == nil {
		s.f = f
	}
}

// Followers are the devices shown the statement here, and when.
func (s *State) Followers() map[string]time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()
	return cloneTimes(s.f.Followed)
}

// CanHost records that the device id said it can be an atrium. It saves at
// most once a day per device.
func (s *State) CanHost(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now().UTC()
	if t, ok := s.f.Hosts[id]; ok && now.Sub(t) < 24*time.Hour {
		return
	}
	f := s.f
	f.Version = 1
	f.Hosts = cloneTimes(f.Hosts)
	f.Hosts[id] = now
	if s.save(f) == nil {
		s.f = f
	}
}

// Hosts are the devices that said they can be an atrium.
func (s *State) Hosts() map[string]time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()
	return cloneTimes(s.f.Hosts)
}

// Arrived is the statement that made this machine the atrium, if one did.
func (s *State) Arrived() *recovery.Statement {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.f.Arrived == nil {
		return nil
	}
	st := *s.f.Arrived
	return &st
}

// SetArrived records the statement that made this machine the atrium.
func (s *State) SetArrived(st recovery.Statement) error {
	return s.change(func(f *stateFile) error {
		f.Arrived = &st
		return nil
	})
}

func cloneTimes(m map[string]time.Time) map[string]time.Time {
	out := make(map[string]time.Time, len(m)+1)
	for k, v := range m {
		out[k] = v
	}
	return out
}

func (s *State) save(f stateFile) error {
	b, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return err
	}
	_, err = atomicfile.Write(s.path, bytes.NewReader(b), true)
	return err
}
