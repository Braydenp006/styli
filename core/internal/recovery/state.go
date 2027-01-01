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
	"sort"
	"sync"
	"time"

	"styli/core/internal/atomicfile"
	"styli/core/internal/devices"
)

// StateFile is the atrium's record of a recovery, in its config folder: that
// it is waiting to be confirmed, the statement once it is, and the recovery
// report. It is beside the atrium's key, which the statement is about.
const StateFile = "recovery.json"

// MaxReported is the most notes one device's report may list, and the most kept from all of them together.
var MaxReported = 200000

var (
	ErrNotRecovering = errors.New("recovery: this atrium is not waiting to be confirmed")
	ErrReportClosed  = errors.New("recovery: the recovery report is closed")
)

// KnownNote is a note a device knows of but does not hold (online-only, or
// cleared from it), as it reports it to a recovered atrium.
type KnownNote struct {
	ID   string `json:"id"`
	Path string `json:"path"`
}

// ReportDevice is a device that has sent its report.
type ReportDevice struct {
	ID   string    `json:"id"`
	Name string    `json:"name"`
	At   time.Time `json:"at"`
}

type report struct {
	Opened  time.Time      `json:"opened"`
	Closed  *time.Time     `json:"closed,omitempty"`
	Devices []ReportDevice `json:"devices"`
	Notes   []KnownNote    `json:"notes"` // every note a device reported, once each
}

type stateFile struct {
	Version int       `json:"version"`
	Started time.Time `json:"started"`
	// Former is the key this machine had as a device, if it started from a
	// device's folder: it is removed from the device list once confirmed.
	Former    string     `json:"former,omitempty"`
	Confirmed *time.Time `json:"confirmed,omitempty"`
	Statement *Statement `json:"statement,omitempty"`
	Report    *report    `json:"report,omitempty"`
}

// State is an atrium's recovery. Safe for concurrent use. A State for an
// atrium that never recovered is empty: not pending, no statement.
type State struct {
	path string
	mu   sync.Mutex
	f    stateFile
	now  func() time.Time
}

// Open reads the recovery state in configDir. A missing file is an atrium
// that never recovered; a damaged one is an error.
func Open(configDir string) (*State, error) {
	s := &State{path: filepath.Join(configDir, StateFile), now: time.Now}
	b, err := os.ReadFile(s.path)
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, &s.f); err != nil {
		return nil, fmt.Errorf("recovery: %s is damaged: %w", s.path, err)
	}
	if s.f.Version > 1 {
		return nil, fmt.Errorf("recovery: %s was written by a newer version of Styli; update this one", s.path)
	}
	return s, nil
}

// Begin records that this atrium starts in recovery mode, waiting to be
// confirmed. It is the last step of preparing the folder (see the app), so a
// start that stopped halfway prepares again. former is the key this machine
// had as a device ("" if it was none). Beginning again while a recovery is
// under way, or after one, changes nothing and reports false.
func (s *State) Begin(former string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.f.Started.IsZero() {
		return false, nil
	}
	f := stateFile{Version: 1, Started: s.now().UTC(), Former: former}
	if err := s.save(f); err != nil {
		return false, err
	}
	s.f = f
	return true, nil
}

// Started reports whether this atrium was ever started in recovery mode.
func (s *State) Started() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return !s.f.Started.IsZero()
}

// Pending reports whether this atrium is waiting to be confirmed.
func (s *State) Pending() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return !s.f.Started.IsZero() && s.f.Confirmed == nil
}

// Confirm saves the statement a trusted device signed for this atrium, ends
// recovery mode and opens the recovery report. The caller has checked the
// statement (pairing does, on the connection the device confirmed on).
func (s *State) Confirm(st Statement) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.f.Started.IsZero() || s.f.Confirmed != nil {
		return ErrNotRecovering
	}
	now := s.now().UTC()
	f := s.f
	f.Confirmed, f.Statement = &now, &st
	f.Report = &report{Opened: now, Devices: []ReportDevice{}, Notes: []KnownNote{}}
	if err := s.save(f); err != nil {
		return err
	}
	s.f = f
	return nil
}

// Accept is what the atrium does when a device confirms it (see
// pairing.Atrium.SetRecovery): it takes in the device list the device kept
// (adding the devices it lacks and revoking those marked revoked, never the
// other way), keeps the device itself, revokes this machine's own former key,
// and saves the statement.
func (s *State) Accept(devs *devices.List) func(deviceID, name string, st Statement, list []KnownDevice) error {
	return func(deviceID, name string, st Statement, list []KnownDevice) error {
		if err := devs.Merge(ToDevices(list, s.now())); err != nil {
			return err
		}
		if !devs.Trusted(deviceID) {
			if err := devs.Add(deviceID, name); err != nil && !errors.Is(err, devices.ErrExists) {
				return err
			}
		}
		if f := s.Former(); f != "" && f != deviceID {
			if err := devs.Revoke(f); err != nil && !errors.Is(err, devices.ErrNotFound) {
				return err
			}
		}
		return s.Confirm(st)
	}
}

// Former is the key this machine had as a device before it became the atrium.
func (s *State) Former() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.f.Former
}

// Statement is the confirmation devices check before they follow this
// atrium; nil if it has none.
func (s *State) Statement() *Statement {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.f.Statement == nil {
		return nil
	}
	st := *s.f.Statement
	return &st
}

// AddReport records one device's report: the notes it knows of but does not
// hold. A device that reports again replaces nothing, it only adds. Reports
// that come after the report was closed are not kept (ErrReportClosed); with
// no recovery at all, ErrNotRecovering.
func (s *State) AddReport(deviceID, name string, notes []KnownNote) error {
	if len(notes) > MaxReported {
		return fmt.Errorf("recovery: a report of %d notes is too long", len(notes))
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	r := s.f.Report
	if r == nil {
		return ErrNotRecovering
	}
	if r.Closed != nil {
		return ErrReportClosed
	}
	nr := *r
	nr.Devices = slices.DeleteFunc(slices.Clone(r.Devices), func(d ReportDevice) bool { return d.ID == deviceID })
	nr.Devices = append(nr.Devices, ReportDevice{deviceID, name, s.now().UTC()})
	have := map[string]bool{}
	for _, n := range r.Notes {
		have[n.ID] = true
	}
	nr.Notes = slices.Clone(r.Notes)
	for _, n := range notes {
		if len(nr.Notes) >= MaxReported {
			break // every device's report together
		}
		if n.ID != "" && !have[n.ID] {
			have[n.ID] = true
			nr.Notes = append(nr.Notes, n)
		}
	}
	f := s.f
	f.Report = &nr
	if err := s.save(f); err != nil {
		return err
	}
	s.f = f
	return nil
}

// CloseReport is the person saying every device is back: what is still
// missing then is lost.
func (s *State) CloseReport() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.f.Report == nil {
		return ErrNotRecovering
	}
	if s.f.Report.Closed != nil {
		return nil
	}
	now := s.now().UTC()
	nr := *s.f.Report
	nr.Closed = &now
	f := s.f
	f.Report = &nr
	if err := s.save(f); err != nil {
		return err
	}
	s.f = f
	return nil
}

// Report is the recovery report as the dashboard shows it.
type Report struct {
	Recovering bool       `json:"recovering"`          // waiting to be confirmed
	Confirmed  *time.Time `json:"confirmed,omitempty"` // when, and by whom:
	By         string     `json:"by,omitempty"`
	// Open: devices are still reporting. Closed: the person said every device
	// is back, and Missing is what was lost.
	Open    bool           `json:"open"`
	Closed  *time.Time     `json:"closed,omitempty"`
	Devices []ReportDevice `json:"devices"` // the devices that have reported
	Waiting []KnownDevice  `json:"waiting"` // paired devices that have not
	Missing []KnownNote    `json:"missing"` // known to a device, on no machine that reported
}

// Report works out the report: has says whether this atrium holds a note now
// (in its notes or its trash), and paired is its device list.
func (s *State) Report(has func(id string) bool, paired []KnownDevice) Report {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := Report{Recovering: !s.f.Started.IsZero() && s.f.Confirmed == nil, Devices: []ReportDevice{}, Waiting: []KnownDevice{}, Missing: []KnownNote{}}
	if s.f.Statement != nil {
		if b, err := Read(*s.f.Statement); err == nil {
			out.By = b.ByName
		}
	}
	out.Confirmed = s.f.Confirmed
	r := s.f.Report
	if r == nil {
		return out
	}
	out.Open, out.Closed = r.Closed == nil, r.Closed
	out.Devices = slices.Clone(r.Devices)
	reported := map[string]bool{}
	for _, d := range r.Devices {
		reported[d.ID] = true
	}
	for _, d := range paired {
		if !d.Revoked && !reported[d.ID] {
			out.Waiting = append(out.Waiting, d)
		}
	}
	for _, n := range r.Notes {
		if !has(n.ID) {
			out.Missing = append(out.Missing, n)
		}
	}
	sort.Slice(out.Missing, func(i, j int) bool { return out.Missing[i].Path < out.Missing[j].Path })
	return out
}

func (s *State) save(f stateFile) error {
	b, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	_, err = atomicfile.Write(s.path, bytes.NewReader(b), true)
	return err
}
