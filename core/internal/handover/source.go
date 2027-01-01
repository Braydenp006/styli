package handover

import (
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"styli/core/internal/devicekey"
	"styli/core/internal/recovery"
)

// The handover endpoints, on the old atrium's sync port. Only the new machine
// reaches them, and only while the atrium is moving to it (see syncsrv).
const (
	StartPath    = "/handover/v1/start"    // POST: start copying (the atrium stops taking any change)
	ManifestPath = "/handover/v1/manifest" // GET: every file, with its hash
	FilePath     = "/handover/v1/file"     // GET ?path=: one file of the manifest
	DonePath     = "/handover/v1/done"     // POST {digest, addrs}: sign the statement
	DeclinePath  = "/handover/v1/decline"  // POST: the person at the new machine said no
)

// CanHostHeader is sent by a device that can be an atrium (desktop and command
// line). Only such a device is offered as the new atrium.
const CanHostHeader = "Styli-Can-Host"

var (
	ErrChanged = errors.New("handover: the atrium's files changed since they were listed; copy them again")
	ErrBadPath = errors.New("handover: not a file the atrium hands over")
)

// Source is the old atrium's side of the copy.
type Source struct {
	State     *State
	VaultRoot string
	Key       *devicekey.Key // the atrium's own key, which signs the statement
	// Name is what the statement calls the old atrium (the hub's name).
	Name  func() string
	Epoch func() string
	Seq   func() uint64
	// Extra, called when the copy starts, gives the files from outside the
	// vault to hand over (manifest path → file on disk), such as a fresh copy
	// of the AI queue's database made while it is paused.
	Extra func() (map[string]string, error)
	Now   func() time.Time

	h     hasher
	mu    sync.Mutex
	extra map[string]string
}

// Start is the new machine (caller) starting to copy.
func (s *Source) Start(caller string) error {
	if err := s.State.StartCopy(caller); err != nil {
		return err
	}
	extra := map[string]string{}
	if s.Extra != nil {
		e, err := s.Extra()
		if err != nil {
			return fmt.Errorf("handover: getting the files from outside the vault ready: %w", err)
		}
		for p, f := range e {
			if p != SeqFile && p != AIFile {
				return fmt.Errorf("handover: %s is not a file that is handed over", p)
			}
			extra[p] = f
		}
	}
	s.mu.Lock()
	s.extra = extra
	s.mu.Unlock()
	return nil
}

// copying checks that caller is the new machine and the copy has started.
func (s *Source) copying(caller string) (map[string]string, error) {
	i := s.State.Info()
	if i.Phase == "" {
		return nil, ErrNotMoving
	}
	if caller != i.To {
		return nil, ErrNotTarget
	}
	if i.Phase != Copying {
		return nil, ErrWrongPhase
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.extra == nil {
		return nil, ErrWrongPhase // started before a restart: start again, which makes the extra files again
	}
	return s.extra, nil
}

// Manifest lists every file to copy.
func (s *Source) Manifest(caller string) (Manifest, error) {
	extra, err := s.copying(caller)
	if err != nil {
		return Manifest{}, err
	}
	return s.h.makeManifest(s.VaultRoot, extra, s.Epoch(), s.Seq())
}

// Open opens one file of the manifest for the new machine to copy.
func (s *Source) Open(caller, p string) (*os.File, error) {
	extra, err := s.copying(caller)
	if err != nil {
		return nil, err
	}
	if !ValidPath(p) {
		return nil, ErrBadPath
	}
	if rel, ok := strings.CutPrefix(p, VaultPrefix); ok {
		// Only what a manifest can list: a plain file, never a link that
		// points out of the vault, nor the files that stay behind.
		full := filepath.Join(s.VaultRoot, filepath.FromSlash(rel))
		if fi, err := os.Lstat(full); err != nil {
			return nil, err
		} else if !fi.Mode().IsRegular() || skip(rel) {
			return nil, ErrBadPath
		}
		return os.Open(full)
	}
	full, ok := extra[p]
	if !ok {
		return nil, ErrBadPath
	}
	return os.Open(full)
}

// Done signs the statement once the new machine has copied and checked every
// file of the manifest whose digest it sends. addrs are where devices reach
// the new atrium.
func (s *Source) Done(caller, digest string, addrs []string) (recovery.Statement, error) {
	m, err := s.Manifest(caller)
	if err != nil {
		return recovery.Statement{}, err
	}
	if m.Digest() != digest {
		return recovery.Statement{}, ErrChanged
	}
	var clean []string
	for _, a := range addrs {
		if _, _, err := net.SplitHostPort(a); err == nil && len(a) < 300 && len(clean) < 16 {
			clean = append(clean, a)
		}
	}
	now := time.Now
	if s.Now != nil {
		now = s.Now
	}
	name := ""
	if s.Name != nil {
		name = s.Name()
	}
	st, err := recovery.Sign(s.Key, recovery.Body{Kind: recovery.KindHandover, Atrium: caller, Addrs: clean, Epoch: m.Epoch, Seq: m.Seq, ByName: name, At: now().UTC()})
	if err != nil {
		return recovery.Statement{}, err
	}
	if err := s.State.Done(caller, st); err != nil {
		return recovery.Statement{}, err
	}
	return st, nil
}
