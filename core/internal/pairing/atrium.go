package pairing

import (
	"crypto/hmac"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"filippo.io/cpace"

	"styli/core/internal/devices"
	"styli/core/internal/recovery"
)

// Phase is where a pairing is.
type Phase string

const (
	Idle      Phase = "idle"      // no pairing open
	Waiting   Phase = "waiting"   // words shown, waiting for a device
	Checking  Phase = "checking"  // a device tried the words; waiting for its proof
	Comparing Phase = "comparing" // the words matched; the person compares the emoji
	Vouching  Phase = "vouching"  // confirming a recovered atrium: both approved, waiting for the device's statement
	Paired    Phase = "paired"
	Failed    Phase = "failed"
	Cancelled Phase = "cancelled"
	Expired   Phase = "expired"
)

// Status is what the atrium's screen (or the device, for its own pairing)
// shows. Words are only included for the atrium's own screen.
type Status struct {
	Phase          Phase     `json:"phase"`
	Words          string    `json:"words,omitempty"`
	Expires        time.Time `json:"expires,omitzero"`
	DeviceName     string    `json:"device_name,omitempty"`
	Emoji          []Symbol  `json:"emoji,omitempty"`
	AtriumApproved bool      `json:"atrium_approved,omitempty"`
	DeviceApproved bool      `json:"device_approved,omitempty"`
	Reason         string    `json:"reason,omitempty"`
	// Addr is the network address the pairing is kept to (the first that reached it), and TurnedAway the other
	// addresses that tried meanwhile. Only on the atrium's own screen: a device in the pairing never gets them.
	Addr       string   `json:"addr,omitempty"`
	TurnedAway []string `json:"turned_away,omitempty"`
	// Recovery says this pairing confirms a new atrium that replaces a lost
	// one, rather than pairing a new device (see recovery).
	Recovery bool `json:"recovery,omitempty"`
	// Epoch is the atrium's epoch, given to the device while Vouching: its
	// statement names it.
	Epoch string `json:"epoch,omitempty"`
	// FirstDevice says, while Comparing, that no device was ever paired: this one gets "Can pair new devices" by itself,
	// so the atrium's screen says so instead of asking.
	FirstDevice bool `json:"first_device,omitempty"`
}

// Atrium runs pairings on the atrium. One pairing at a time; opening a new one
// ends the last. Safe for concurrent use.
type Atrium struct {
	id   string // the atrium's own key
	devs *devices.List
	now  func() time.Time

	mu sync.Mutex
	s  *session

	observe func(kind, text string) // see SetObserver

	// See SetRecovery. recovering nil: never in recovery mode.
	recovering func() bool
	epoch      func() string
	vouched    func(deviceID, name string, st recovery.Statement, list []recovery.KnownDevice) error
}

// SetRecovery makes this the atrium that replaces a lost one, while
// recovering says so: each pairing it opens is then for one of the old
// atrium's devices to confirm it, and no new device can pair. Once both sides
// approved, the device sends a statement it signed and its device list;
// vouched is given them (after the statement was checked to be this device's,
// about this atrium) and saves them. epoch is the atrium's epoch. Call it
// once, before pairing starts.
func (a *Atrium) SetRecovery(recovering func() bool, epoch func() string, vouched func(deviceID, name string, st recovery.Statement, list []recovery.KnownDevice) error) {
	a.recovering, a.epoch, a.vouched = recovering, epoch, vouched
}

// SetObserver sets a function told when a device finishes pairing. Call it
// once, before pairing starts.
func (a *Atrium) SetObserver(f func(kind, text string)) { a.observe = f }

type session struct {
	words    string
	expires  time.Time
	phase    Phase
	deviceID string
	name     string
	key      []byte
	exporter []byte
	atrium   bool // the person approved on the atrium
	device   bool // the person approved on the device
	reason   string
	addr     string    // the first address that reached the pairing; no other may (Claim)
	others   []string  // addresses turned away, at most maxOthers
	startBy  time.Time // in Checking: when the device must have proved the words (StartedFor)
	confirm  bool      // this session confirms a recovered atrium (see SetRecovery)
	opener   string    // the paired device that opened it over sync (OpenBy), or "" for the atrium itself
	grant    bool      // the atrium chose "Can pair new devices" for the new device (ApproveAtrium)
	by       string    // the name of the paired device that approved for the atrium, or ""
}

const maxOthers = 5

// NewAtrium makes the pairing service for an atrium with key atriumID.
func NewAtrium(atriumID string, devs *devices.List) *Atrium {
	return &Atrium{id: atriumID, devs: devs, now: time.Now}
}

// tick moves a session past its deadline to Expired. Call with the lock held.
func (a *Atrium) tick() {
	s := a.s
	if s == nil {
		return
	}
	switch s.phase {
	case Waiting, Checking, Comparing, Vouching:
		if !a.now().Before(s.expires) {
			s.phase, s.reason = Expired, "The pairing timed out. Start again for new words."
			s.key = nil
		}
	}
	if s.phase == Checking && !a.now().Before(s.startBy) {
		s.end(Failed, fmt.Sprintf("“%s” at %s used the words but did not finish pairing. If that wasn't your device, someone else on the network tried. Restart for new words.", s.name, s.addr))
	}
}

// Claim keeps a pairing to the first network address that reaches it. The sync server calls it for every pairing
// request with the request's address; another address gets ErrBusy, and is listed on the atrium's screen.
func (a *Atrium) Claim(addr string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.tick()
	s := a.s
	if s == nil {
		return nil // the endpoints answer that no pairing is open
	}
	switch s.phase {
	case Waiting, Checking, Comparing, Vouching:
	default:
		return nil
	}
	switch s.addr {
	case "":
		s.addr = addr
		return nil
	case addr:
		return nil
	}
	if !slices.Contains(s.others, addr) && len(s.others) < maxOthers {
		s.others = append(s.others, addr)
	}
	return ErrBusy
}

// end finishes a session that did not pair. Call with the lock held.
func (s *session) end(p Phase, reason string) {
	s.phase, s.reason, s.key = p, reason, nil
}

// Open starts a new pairing with new words, ending any other.
func (a *Atrium) Open() Status { return a.OpenBy("") }

// OpenBy is Open by a paired device with "Can pair new devices" (deviceID), over sync; "" is the atrium itself.
// Revoking that device cancels the pairing (CancelOpenedBy).
func (a *Atrium) OpenBy(deviceID string) Status {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.s = &session{words: newWords(), expires: a.now().Add(Window), phase: Waiting, confirm: a.recovering != nil && a.recovering(), opener: deviceID}
	return a.status()
}

// Underway reports whether a pairing is open and not finished (its words or emoji still up).
func (a *Atrium) Underway() bool {
	switch a.Status().Phase {
	case Waiting, Checking, Comparing, Vouching:
		return true
	}
	return false
}

// Status is the pairing as the atrium's screen shows it.
func (a *Atrium) Status() Status {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.tick()
	return a.status()
}

func (a *Atrium) status() Status {
	s := a.s
	if s == nil {
		return Status{Phase: Idle}
	}
	st := Status{Phase: s.phase, DeviceName: s.name, AtriumApproved: s.atrium, DeviceApproved: s.device, Reason: s.reason,
		Recovery: s.confirm, Addr: s.addr, TurnedAway: slices.Clone(s.others)}
	switch s.phase {
	case Waiting:
		st.Words, st.Expires = s.words, s.expires
	case Checking:
		st.Expires = s.expires
	case Comparing:
		st.Expires, st.Emoji = s.expires, emojiFor(s.exporter, a.id, s.deviceID)
		st.FirstDevice = !s.confirm && a.devs.Empty()
	case Vouching:
		st.Expires = s.expires
		if a.epoch != nil {
			st.Epoch = a.epoch()
		}
	}
	return st
}

// Admits reports whether the TLS handshake may let in a key that is not
// paired: only while words are waiting to be tried, or for the one device
// whose pairing is in progress. The pairing endpoints still check everything.
func (a *Atrium) Admits(deviceID string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.tick()
	s := a.s
	if s == nil {
		return false
	}
	switch s.phase {
	case Waiting:
		return true
	case Checking, Comparing, Vouching, Paired:
		return s.deviceID == deviceID
	}
	return false
}

// Start is the device's first message: its CPace share and its name. It uses
// up the words, whatever happens next. exporter is taken from the TLS
// connection the request came on. It returns the atrium's share and proof.
func (a *Atrium) Start(deviceID, name string, exporter, msgA []byte) (msgB, atriumProof []byte, err error) {
	return a.StartAs(deviceID, name, exporter, msgA, false)
}

// StartAs is Start for a device that pairs (confirm false) or that confirms
// this atrium after the old one was lost (confirm true). A device that
// confirms may be one this atrium already knows, but not one that was removed.
func (a *Atrium) StartAs(deviceID, name string, exporter, msgA []byte, confirm bool) (msgB, atriumProof []byte, err error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.tick()
	s := a.s
	if s == nil || s.phase != Waiting {
		return nil, nil, ErrNoPairing
	}
	// Checks that do not test the words leave them unused.
	switch {
	case s.confirm && !confirm:
		return nil, nil, ErrRecovering
	case !s.confirm && confirm:
		return nil, nil, ErrNotRecovering
	}
	for _, d := range a.devs.List() {
		if d.ID == deviceID {
			if d.RevokedAt != nil {
				return nil, nil, ErrRevokedKey
			}
			if !confirm && !d.Pending {
				return nil, nil, ErrKnownKey
			}
		}
	}
	if !ValidName(name) {
		return nil, nil, ErrBadName
	}
	if len(exporter) != ExporterLen {
		return nil, nil, errors.New("pairing: no TLS connection to bind to")
	}

	// From here the words are used up: one try.
	s.phase, s.deviceID, s.name, s.exporter, s.startBy = Checking, deviceID, name, exporter, a.now().Add(StartedFor)
	msgB, key, err := cpace.Exchange(s.words, contextInfo(deviceID, a.id, exporter), msgA)
	if err != nil {
		s.end(Failed, fmt.Sprintf("“%s” at %s sent something that was not valid. Restart for new words.", name, s.addr))
		return nil, nil, ErrWrongWords
	}
	s.key = key
	return msgB, proof(key, "atrium"), nil
}

// Confirm checks the device's proof. If it matches, the words were right and
// nobody relayed the connection; the emoji are then shown on both sides.
func (a *Atrium) Confirm(deviceID string, deviceProof []byte) ([]Symbol, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.tick()
	s := a.s
	if s == nil || s.phase != Checking || s.deviceID != deviceID {
		return nil, ErrNoPairing
	}
	if !hmac.Equal(deviceProof, proof(s.key, "device")) {
		s.end(Failed, fmt.Sprintf("“%s” at %s tried the words, and they did not match. If that wasn't your device, someone else on the network tried. Restart for new words.", s.name, s.addr))
		return nil, ErrWrongWords
	}
	s.phase, s.expires = Comparing, a.now().Add(Window)
	return emojiFor(s.exporter, a.id, deviceID), nil
}

// Approve records that the person confirmed the emoji match, on the atrium
// (deviceID "") or on the device. Once both have, the device is paired.
func (a *Atrium) Approve(deviceID string) (Status, error) {
	if deviceID == "" {
		return a.ApproveAtrium(false, "")
	}
	return a.approve(deviceID, false, "")
}

// ApproveAtrium is the atrium's side approving: grant gives the new device "Can pair new devices" (only the atrium's
// own screens may ask for it; the first device ever paired gets it anyway), and by names the paired device that
// approved for the atrium over sync, or is "".
func (a *Atrium) ApproveAtrium(grant bool, by string) (Status, error) {
	return a.approve("", grant, by)
}

func (a *Atrium) approve(deviceID string, grant bool, by string) (Status, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.tick()
	s := a.s
	if s == nil || s.phase != Comparing || (deviceID != "" && s.deviceID != deviceID) {
		return a.status(), ErrNoPairing
	}
	if deviceID == "" {
		s.atrium, s.grant, s.by = true, grant, by
	} else {
		s.device = true
	}
	if s.atrium && s.device && s.confirm {
		// Nothing is saved yet: the device now signs its statement (Vouch).
		s.phase, s.key, s.expires = Vouching, nil, a.now().Add(Window)
		return a.status(), nil
	}
	if s.atrium && s.device {
		first := a.devs.Empty()
		if err := a.devs.AddAs(s.deviceID, s.name, s.grant || first); err != nil {
			s.end(Failed, "The device could not be saved: "+err.Error())
			return a.status(), err
		}
		s.phase, s.key = Paired, nil
		if a.observe != nil {
			text := "“" + s.name + "” was paired"
			if s.by != "" {
				text += ", approved on “" + s.by + "”"
			}
			switch {
			case first:
				text += ". It is the first device, so it can pair new devices."
			case s.grant:
				text += ". It can pair new devices."
			default:
				text += "."
			}
			a.observe("device", text)
		}
	}
	return a.status(), nil
}

// Vouch takes the statement the device signed to confirm this atrium, and its
// device list, once both sides approved the emoji. The statement must be
// signed by the key the device paired with on this connection, and be about
// this atrium; it is then saved (see SetRecovery), and recovery is over.
func (a *Atrium) Vouch(deviceID string, st recovery.Statement, list []recovery.KnownDevice) (Status, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.tick()
	s := a.s
	if s == nil || s.phase != Vouching || s.deviceID != deviceID || a.vouched == nil {
		return a.status(), ErrNoPairing
	}
	b, err := recovery.Read(st)
	if err == nil && (b.By != deviceID || b.Atrium != a.id) {
		err = recovery.ErrBadStatement
	}
	if err == nil {
		err = recovery.CheckKnown(list)
	}
	if err == nil && recovery.Future(b.At, a.now()) {
		// The other devices would refuse it, and it can only be confirmed once.
		s.end(Failed, "The clock on “"+s.name+"” is more than a day ahead of this atrium's, so your other devices would not believe it. Set both clocks right, then start again for new words.")
		return a.status(), ErrClock
	}
	if err != nil {
		s.end(Failed, "The device sent a statement that was not valid. Start again for new words.")
		return a.status(), err
	}
	if err := a.vouched(deviceID, s.name, st, list); err != nil {
		s.end(Failed, "The confirmation could not be saved: "+err.Error())
		return a.status(), err
	}
	s.phase = Paired
	if a.observe != nil {
		a.observe("device", "“"+s.name+"” confirmed this atrium. Your other devices can follow it now.")
	}
	return a.status(), nil
}

// Cancel ends the pairing, from the atrium (deviceID "") or the device.
// Nothing is saved.
func (a *Atrium) Cancel(deviceID string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.tick()
	s := a.s
	if s == nil || (deviceID != "" && s.deviceID != deviceID) {
		return
	}
	switch s.phase {
	case Waiting, Checking, Comparing, Vouching:
		if deviceID == "" {
			s.end(Cancelled, "Pairing was cancelled on the atrium.")
		} else {
			s.end(Cancelled, "Pairing was cancelled on the device.")
		}
	}
}

// CancelOpenedBy cancels a pairing under way that deviceID opened over sync; revoking a device calls it.
func (a *Atrium) CancelOpenedBy(deviceID string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.tick()
	s := a.s
	if s == nil || deviceID == "" || s.opener != deviceID {
		return
	}
	switch s.phase {
	case Waiting, Checking, Comparing, Vouching:
		s.end(Cancelled, "The device that started this pairing was removed.")
	}
}

// DeviceStatus is the pairing as the device in it sees it (no words).
func (a *Atrium) DeviceStatus(deviceID string) (Status, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.tick()
	if a.s == nil || a.s.deviceID != deviceID {
		return Status{}, ErrNoPairing
	}
	st := a.status()
	st.Words, st.Addr, st.TurnedAway = "", "", nil
	return st, nil
}
