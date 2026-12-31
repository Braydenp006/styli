// Package settings stores the user's settings in two layers, as the design
// says: atrium settings (vault-wide defaults, kept inside the vault so they travel
// with its backups and handover) and device settings (this device only, kept in
// the user's config folder). A device setting, where it has one, wins over the
// atrium's.
package settings

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"styli/core/internal/atomicfile"
	"styli/core/internal/localnet"
	"styli/core/internal/vault"
)

const fileVersion = 1

var (
	// ErrInvalid means a value was rejected; nothing was written.
	ErrInvalid = errors.New("settings: invalid value")
	// ErrNewer means a settings file was written by a newer build.
	ErrNewer = errors.New("settings: file is newer than this build")
)

// History holds the version-history defaults. Zero limits are off.
type History struct {
	On            bool   `json:"on"`
	WindowMinutes int    `json:"window_minutes"`   // edits within this fold into one version
	MaxVersions   int    `json:"max_versions"`     // per note
	MaxAgeDays    int    `json:"max_age_days"`     // delete versions older than this
	PerPeriod     int    `json:"per_period"`       // keep at most this many per finished period
	Period        string `json:"period,omitempty"` // "day", "week" or "month"
}

// TimeCheck asks a time server whether this machine's clock is right before
// the maid deletes anything. Off by default: it is a call to an outside
// server (it sends no notes, only reveals that this address asked the time).
type TimeCheck struct {
	On     bool   `json:"on"`
	Server string `json:"server"` // host or host:port; port 123 if left out
}

// DefaultTimeServer is the public NTP pool; a local server can replace it.
const DefaultTimeServer = "pool.ntp.org"

// Reader is one AI reader: an OpenAI-compatible server and a model on it.
// An empty Server means the task that uses it is off.
type Reader struct {
	Server string `json:"server"` // e.g. http://localhost:11434/v1
	Model  string `json:"model"`
	// APIKey is for a hosted model. It is kept in this machine's own settings folder (see readerKeys), never in the
	// vault, which every device syncs, and never sent to a browser: Hub fills it in, and SetHub ignores it.
	APIKey string `json:"-"`
}

// AI holds the readers, one per task, and the filer switch. The zero value is
// everything off: nothing calls out until the user sets a reader.
type AI struct {
	Conversion Reader `json:"conversion"`
	Filing     Reader `json:"filing"`
	Linking    Reader `json:"linking"`
	FilerOn    bool   `json:"filer_on"`  // off by default (design, 2026-12-01)
	LinkerOn   bool   `json:"linker_on"` // off by default: the linker embeds notes so the later passes can link them
	// QuickNotesStay turns "File quick notes" off: notes in Quick notes are then left where they are. Stored this way
	// round so the zero value, and every settings file written before quick notes, files them (design: "Quick notes").
	QuickNotesStay bool `json:"quick_notes_stay,omitempty"`
	// IdleMinutes is how long a page must go unchanged before it converts; 0 means DefaultIdleMinutes.
	IdleMinutes int `json:"idle_minutes,omitempty"`
	// LinkThreshold is how alike two notes must be, between 0 and 1, for the linker to call them linked; 0 means
	// DefaultLinkThreshold.
	LinkThreshold float64 `json:"link_threshold,omitempty"`
	// LinkNightly is whether once a night, at LinkHour, the atrium finds related notes as "Find related notes now" does.
	LinkNightly bool `json:"link_nightly"`
	// LinkHour is the hour that starts, between 0 and 23, in the atrium's own time zone; 0 is midnight.
	LinkHour int `json:"link_hour"`
	// PathOrderByAI is the AI path maker: a suggested path is put in the order the reader chooses, not by date.
	PathOrderByAI bool `json:"path_order_by_ai,omitempty"`
	// DefaultProfile is the kind of notebook the reader is told about when a notebook has none of its own: "page",
	// "slides" or "textbook" (aiqueue.Profiles); empty means "page".
	DefaultProfile string `json:"default_profile,omitempty"`
	// DefaultPDFProfile is the same for a notebook made from a PDF; empty means "slides".
	DefaultPDFProfile string `json:"default_pdf_profile,omitempty"`
	// PDFPresets are the person's presets for adding a PDF (see Presets); none saved means the two templates.
	PDFPresets []PDFPreset `json:"pdf_presets,omitempty"`
	// DefaultPDFPreset is the ID of the preset offered first; "" or one not there means the first.
	DefaultPDFPreset string `json:"default_pdf_preset,omitempty"`
	// AudireTapOnly is Settings, Audire, "Fill out notes": "Only when I tap". Off (the default), a recording's notes are
	// filled out by themselves once its transcript is done, as Granola does when a call ends.
	AudireTapOnly bool `json:"audire_tap_only,omitempty"`
}

// PDFPreset is how a PDF that is added is handled (DESIGN.md, "PDF presets").
type PDFPreset struct {
	ID     string `json:"id"`               // a-z, 0-9 and "-", at most 40; kept in the notebook's note.json
	Name   string `json:"name"`             // what the person sees
	Kind   string `json:"kind"`             // what the AI writes: "slides", "textbook" or "none"
	Folder string `json:"folder,omitempty"` // where the notebook goes, from the top; "" for the folder the person is in
	Manual bool   `json:"manual,omitempty"` // read only when asked (Convert now), never after the idle wait
}

// PresetTemplates are the presets while none are saved.
var PresetTemplates = []PDFPreset{{ID: "slides", Name: "Lecture slides", Kind: "slides"}, {ID: "textbook", Name: "Textbook", Kind: "textbook"}}

// Presets is the saved presets, or the templates when none are.
func (a AI) Presets() []PDFPreset {
	if len(a.PDFPresets) == 0 {
		return PresetTemplates
	}
	return a.PDFPresets
}

// Preset is the preset with this ID.
func (a AI) Preset(id string) (PDFPreset, bool) {
	for _, p := range a.Presets() {
		if p.ID == id {
			return p, true
		}
	}
	return PDFPreset{}, false
}

// DefaultPreset is the preset offered first.
func (a AI) DefaultPreset() PDFPreset {
	if p, ok := a.Preset(a.DefaultPDFPreset); ok {
		return p
	}
	return a.Presets()[0]
}

var presetIDRe = regexp.MustCompile(`^[a-z0-9-]{1,40}$`)

func validPresets(ps []PDFPreset) bool {
	if len(ps) > 50 {
		return false
	}
	seen := map[string]bool{}
	for _, p := range ps {
		if !presetIDRe.MatchString(p.ID) || seen[p.ID] || strings.TrimSpace(p.Name) == "" || utf8.RuneCountInString(p.Name) > 60 ||
			strings.ContainsFunc(p.Name, unicode.IsControl) || (p.Kind != "slides" && p.Kind != "textbook" && p.Kind != "none") || !validFolder(p.Folder) {
			return false
		}
		seen[p.ID] = true
	}
	return true
}

// validFolder is "" or a folder path from the top: parts that are not empty, ".", "..", hidden or a notebook.
func validFolder(f string) bool {
	if f == "" {
		return true
	}
	if len(f) > 200 || strings.ContainsAny(f, "\\:") || strings.ContainsFunc(f, unicode.IsControl) {
		return false
	}
	for _, part := range strings.Split(f, "/") {
		if part == "" || strings.HasPrefix(part, ".") || strings.HasSuffix(strings.ToLower(part), ".ink") {
			return false
		}
	}
	return true
}

// DefaultIdleMinutes is the design's 20 minutes without use.
const DefaultIdleMinutes = 20

// Idle is how long a page must be left alone before it converts.
func (a AI) Idle() time.Duration {
	if a.IdleMinutes <= 0 {
		return DefaultIdleMinutes * time.Minute
	}
	return time.Duration(a.IdleMinutes) * time.Minute
}

// DefaultLinkThreshold is the design's likeness for two notes to be called linked.
const DefaultLinkThreshold = 0.75

// Threshold is how alike two notes must be to be linked.
func (a AI) Threshold() float64 {
	if a.LinkThreshold == 0 {
		return DefaultLinkThreshold
	}
	return a.LinkThreshold
}

// Hub is the vault-wide settings.
type Hub struct {
	Name               string    `json:"name"`
	History            History   `json:"history"`
	TrashRetentionDays int       `json:"trash_retention_days"` // 0 keeps trash forever
	TimeCheck          TimeCheck `json:"time_check"`
	AI                 AI        `json:"ai"`
	// SignInPerAddress counts failed sign-ins, joins and password changes per network address, so wrong tries from
	// one address no longer stop everyone else for a minute. Off by default: behind a reverse proxy every browser
	// comes from the proxy's address, and the shared count is then the same as before.
	SignInPerAddress bool `json:"signin_per_address,omitempty"`
	// DevicesNeedPassword makes a paired device give the atrium's password before it changes these settings (it then
	// stays trusted for a while, as a browser does). Off by default; only the atrium's web page changes it, never a device,
	// and it can only be on while the atrium has a password (the web page checks that).
	DevicesNeedPassword bool `json:"devices_need_password,omitempty"`
}

// Device is this device's own settings.
type Device struct {
	Name string `json:"name"`
	// TrashRetentionDays overrides the atrium's default. nil means "use the atrium's";
	// a pointer to 0 means "keep forever on this device".
	TrashRetentionDays *int `json:"trash_retention_days,omitempty"`
	// Atrium is the atrium this device paired with; nil until it pairs. Only
	// pairing changes it (SetAtrium): SetDevice keeps whatever is saved.
	Atrium *AtriumLink `json:"atrium,omitempty"`
	// OnlineOnly lists the kinds of note ("markdown", "ink", "pdf") that arrive
	// from other devices online-only. Empty keeps every note on this device.
	OnlineOnly []string `json:"online_only,omitempty"`
	// FullSyncPending is set, in the same save, when this device switches to
	// Full sync, and cleared once every note not here is queued to download.
	// Still set at the next start means the app stopped in between: the app
	// tells the person, and continuing queues them (mobile's ContinueFullSync).
	FullSyncPending bool `json:"full_sync_pending,omitempty"`
	// History overrides the atrium's history settings on this device; nil
	// uses the atrium's.
	History *History `json:"history,omitempty"`
	// MaidOff stops the maid on this device: it keeps every version and
	// everything in its trash until deleted by hand.
	MaidOff bool `json:"maid_off,omitempty"`
	// CacheLimitMB is how much room, in MiB, notes opened while not on this
	// device may take before the least recently opened are cleared; 0 is no
	// limit.
	CacheLimitMB int `json:"cache_limit_mb,omitempty"`
	// AudireHere is Settings, AI, Audire, "Fill out notes on": This device (true) or the reader (false, the default:
	// the atrium's conversion reader). This device uses AudireReader, a reader on this computer (Ollama, llama.cpp or
	// LM Studio, by its address).
	AudireHere   bool    `json:"audire_here,omitempty"`
	AudireReader *Reader `json:"audire_reader,omitempty"`
	// SpeechModel is the whisper.cpp model this computer transcribes with (Settings, Audire, "Speech model"): a
	// file downloaded into the app's own folder or chosen by the person. "" until one is set.
	SpeechModel string `json:"speech_model,omitempty"`
	// WhisperPath is another whisper-cli to transcribe with (one built for this computer's GPU, say) in place of the
	// one that ships beside the app ("" uses that one).
	WhisperPath string `json:"whisper_path,omitempty"`
	// AudireNoticeSeen says the recording notice was shown on this device (it shows once).
	AudireNoticeSeen bool `json:"audire_notice_seen,omitempty"`
}

// DefaultOnlineOnly is the storage choice a newly paired device starts on:
// every note it did not make stays on the atrium until it is opened or
// downloaded.
var DefaultOnlineOnly = []string{"markdown", "ink", "pdf"}

// AtriumLink is what a device keeps about its atrium: the atrium's key (sync
// talks to nothing else) and where to reach it.
type AtriumLink struct {
	ID   string `json:"id"`   // the atrium's key fingerprint
	Addr string `json:"addr"` // host:port of its sync port that last worked
	// Addrs are the addresses the person gave when pairing (a home name, a VPN
	// name). They are never dropped, so one that only works away from home
	// survives the home address changing; Addr is tried first, these after.
	Addrs    []string  `json:"addrs,omitempty"`
	PairedAt time.Time `json:"paired_at"`
}

// DefaultHub is what a new atrium starts with.
func DefaultHub() Hub {
	return Hub{
		History:            History{On: true, WindowMinutes: 30},
		TrashRetentionDays: 30,
		TimeCheck:          TimeCheck{Server: DefaultTimeServer},
	}
}

type hubFile struct {
	Version int `json:"version"`
	Hub     Hub `json:"hub"`
}

type deviceFile struct {
	Version int    `json:"version"`
	Device  Device `json:"device"`
}

// Store holds both layers and saves changes.
type Store struct {
	mu      sync.RWMutex
	hubPath string
	devPath string
	keyPath string
	hub     Hub
	device  Device
	keys    readerKeys
}

// readerKeys are the readers' API keys, by task, in keys.json beside device.json (private to this user, never synced).
type readerKeys struct {
	Version    int    `json:"version"`
	Conversion string `json:"conversion,omitempty"`
	Filing     string `json:"filing,omitempty"`
	Linking    string `json:"linking,omitempty"`
}

// ReaderTasks are the tasks a reader (and so an API key) is set for.
var ReaderTasks = []string{"conversion", "filing", "linking"}

func (k *readerKeys) of(task string) *string {
	switch task {
	case "conversion":
		return &k.Conversion
	case "filing":
		return &k.Filing
	case "linking":
		return &k.Linking
	}
	return nil
}

// DeviceDir is the default folder for this device's settings for a vault.
func DeviceDir(vaultRoot string) (string, error) {
	abs, err := filepath.Abs(vaultRoot)
	if err != nil {
		return "", err
	}
	cfg, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(abs))
	return filepath.Join(cfg, "styli", hex.EncodeToString(sum[:4])), nil
}

// Open loads both files. A missing file means defaults (nothing is written
// until a setter is called). A file that cannot be read, understood or that
// comes from a newer build is an error: it is never replaced by defaults,
// because that could silently change what the app deletes.
func Open(vaultRoot, deviceDir string) (*Store, error) {
	if err := os.MkdirAll(deviceDir, 0o700); err != nil {
		return nil, err
	}
	if err := os.Chmod(deviceDir, 0o700); err != nil {
		return nil, err
	}
	s := &Store{
		hubPath: filepath.Join(vaultRoot, ".ids", "settings.json"),
		devPath: filepath.Join(deviceDir, "device.json"),
		keyPath: filepath.Join(deviceDir, "keys.json"),
	}
	hf := hubFile{Hub: DefaultHub()}
	if err := load(s.hubPath, &hf); err != nil {
		return nil, err
	}
	if err := validateHub(hf.Hub, false); err != nil {
		return nil, fmt.Errorf("%s: %w", s.hubPath, err)
	}
	df := deviceFile{}
	if err := load(s.devPath, &df); err != nil {
		return nil, err
	}
	if err := validateDevice(df.Device); err != nil {
		return nil, fmt.Errorf("%s: %w", s.devPath, err)
	}
	// Styli's AI is local only, so no reader takes an API key any more: one an
	// earlier version kept is removed, not left on disk unused.
	if err := os.Remove(s.keyPath); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	s.hub, s.device = hf.Hub, df.Device
	return s, nil
}

// load reads path into v (pre-filled with defaults). Unknown fields are refused.
func load(path string, v any) error {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	// Check the version first, leniently: a newer build's file may have fields
	// we do not know, and "newer" is a clearer error than "unknown field".
	var head struct{ Version int }
	if err := json.Unmarshal(b, &head); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	switch {
	case head.Version > fileVersion:
		return fmt.Errorf("%w: %s", ErrNewer, path)
	case head.Version < 1:
		return fmt.Errorf("%s: missing or bad version", path)
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

func save(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	_, err = atomicfile.Write(path, bytes.NewReader(append(b, '\n')), true)
	return err
}

// Hub returns the atrium settings.
func (s *Store) Hub() Hub {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.hub
}

// ReaderKeysSet says which tasks' readers have an API key: none, since Styli's
// AI is local only. Older apps still ask.
func (s *Store) ReaderKeysSet() map[string]bool {
	out := map[string]bool{}
	for _, t := range ReaderTasks {
		out[t] = false
	}
	return out
}

// SetReaderKey is refused for any key: Styli's AI runs on the person's own
// network and takes none. Forgetting one ("") is fine and changes nothing.
func (s *Store) SetReaderKey(task, key string) error {
	if (&readerKeys{}).of(task) == nil {
		return invalid("no such reader")
	}
	if key != "" {
		return invalid("Styli's AI runs on your own network, so it takes no API key")
	}
	return nil
}

// SetHub validates and saves the atrium settings. It changes nothing if the
// values are invalid or the save fails. Call ApplyTo afterwards.
func (s *Store) SetHub(h Hub) error {
	if err := validateHub(h, true); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := save(s.hubPath, hubFile{fileVersion, h}); err != nil {
		return err
	}
	s.hub = h
	return nil
}

// Device returns this device's settings.
func (s *Store) Device() Device {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return copyDevice(s.device)
}

// SetDevice validates and saves this device's settings. The saved atrium is
// kept as it is, whatever d holds: only SetAtrium changes it.
func (s *Store) SetDevice(d Device) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	d.Atrium = s.device.Atrium
	return s.setDevice(d)
}

// SetAtrium saves the atrium this device paired with (nil forgets it).
func (s *Store) SetAtrium(a *AtriumLink) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	d := copyDevice(s.device)
	if d.Atrium == nil && a != nil {
		d.OnlineOnly = slices.Clone(DefaultOnlineOnly) // newly paired: devices paired before keep what they have
	}
	d.Atrium = a
	return s.setDevice(d)
}

// RememberAddr records addr as the address that last worked, so it is tried
// first next time. The first time it changes the address, the one saved at
// pairing is kept in Addrs. It does nothing if there is no saved atrium.
func (s *Store) RememberAddr(addr string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	a := s.device.Atrium
	if a == nil || a.Addr == addr {
		return nil
	}
	d := copyDevice(s.device)
	if len(d.Atrium.Addrs) == 0 {
		d.Atrium.Addrs = []string{d.Atrium.Addr}
	}
	d.Atrium.Addr = addr
	return s.setDevice(d)
}

func (s *Store) setDevice(d Device) error {
	if err := validateDevice(d); err != nil {
		return err
	}
	d = copyDevice(d)
	if err := save(s.devPath, deviceFile{fileVersion, d}); err != nil {
		return err
	}
	s.device = d
	return nil
}

func copyDevice(d Device) Device {
	if d.TrashRetentionDays != nil {
		n := *d.TrashRetentionDays
		d.TrashRetentionDays = &n
	}
	if d.Atrium != nil {
		a := *d.Atrium
		a.Addrs = slices.Clone(a.Addrs)
		d.Atrium = &a
	}
	d.OnlineOnly = slices.Clone(d.OnlineOnly)
	if d.History != nil {
		h := *d.History
		d.History = &h
	}
	return d
}

// TrashRetention is how long trash is kept on this device: the device's own
// setting if it has one, otherwise the atrium's. Zero means keep forever.
func (s *Store) TrashRetention() time.Duration {
	s.mu.RLock()
	defer s.mu.RUnlock()
	days := s.hub.TrashRetentionDays
	if s.device.TrashRetentionDays != nil {
		days = *s.device.TrashRetentionDays
	}
	return time.Duration(days) * 24 * time.Hour
}

// History is the history settings on this device: its own if it has them,
// otherwise the atrium's.
func (s *Store) History() History {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.device.History != nil {
		return *s.device.History
	}
	return s.hub.History
}

// ApplyTo pushes the history settings into the vault. Call it at startup and
// after SetHub. It deletes nothing; pruning happens when the vault next saves
// a version or PruneHistory runs.
func (s *Store) ApplyTo(v *vault.Vault) error {
	h := s.History()
	if err := v.SetHistoryPolicy(vault.HistoryPolicy{
		MaxVersions: h.MaxVersions,
		MaxAge:      time.Duration(h.MaxAgeDays) * 24 * time.Hour,
		PerPeriod:   h.PerPeriod,
		Period:      periods[h.Period],
	}); err != nil {
		return err
	}
	v.SetHistoryDefault(h.On)
	v.SetHistoryWindow(time.Duration(h.WindowMinutes) * time.Minute)
	return nil
}

var periods = map[string]vault.Period{"day": vault.PeriodDay, "week": vault.PeriodWeek, "month": vault.PeriodMonth}

// validateHub checks the atrium settings. strict adds the checks for a new reader address, which an older build did
// not make: a saved file that fails only those still opens, so the atrium starts, but it cannot be saved that way again.
func validateHub(h Hub, strict bool) error {
	if err := validateHistory(h.History); err != nil {
		return err
	}
	switch {
	case !validName(h.Name):
		return invalid("atrium name must be 100 characters or fewer, with no control characters")
	case h.TrashRetentionDays < 0 || h.TrashRetentionDays > 36500:
		return invalid("trash retention must be between 0 and 36500 days")
	case !validServer(h.TimeCheck.Server, h.TimeCheck.On):
		return invalid("time server must be a host name or address, with an optional :port")
	case h.AI.IdleMinutes < 0 || h.AI.IdleMinutes > 24*60:
		return invalid("idle time must be between 0 minutes and 24 hours")
	case h.AI.LinkThreshold != 0 && (h.AI.LinkThreshold < 0.3 || h.AI.LinkThreshold > 0.99):
		return invalid("link threshold must be between 0.3 and 0.99")
	case h.AI.LinkHour < 0 || h.AI.LinkHour > 23:
		return invalid("nightly hour must be between 0 and 23")
	case !validPresets(h.AI.PDFPresets):
		return invalid("a PDF preset needs a name of 60 characters or fewer, a kind (slides, textbook or none), a short id, and a folder that is a plain path")
	case h.AI.DefaultPDFPreset != "" && !slices.ContainsFunc(h.AI.Presets(), func(p PDFPreset) bool { return p.ID == h.AI.DefaultPDFPreset }):
		return invalid("the default PDF preset must be one of the presets")
	case !validReader(h.AI.Conversion, strict) || !validReader(h.AI.Filing, strict) || !validReader(h.AI.Linking, strict):
		return invalid("a reader needs an http or https address (with no user name, ? or #: put an API key in its own field) and a model name of 200 characters or fewer")
	}
	return nil
}

func validateHistory(hi History) error {
	switch {
	case hi.WindowMinutes < 0 || hi.WindowMinutes > 7*24*60:
		return invalid("history window must be between 0 minutes and 7 days")
	case hi.MaxVersions < 0 || hi.MaxVersions > 100000:
		return invalid("max versions must be between 0 and 100000")
	case hi.MaxAgeDays < 0 || hi.MaxAgeDays > 36500:
		return invalid("max age must be between 0 and 36500 days")
	case hi.PerPeriod < 0 || hi.PerPeriod > 1000:
		return invalid("versions per period must be between 0 and 1000")
	case hi.Period != "" && periods[hi.Period] == 0:
		return invalid("period must be day, week or month")
	case hi.PerPeriod > 0 && hi.Period == "":
		return invalid("versions per period needs a period")
	}
	return nil
}

// validServer allows host, host:port, an IPv6 address or [v6]:port, made only
// of the characters those use. Empty is allowed only while the check is off.
func validServer(s string, on bool) bool {
	if s == "" {
		return !on
	}
	if len(s) > 255 {
		return false
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune(".-:[]", r)) {
			return false
		}
	}
	return true
}

// validReader allows an empty reader (task off), or an http(s) address with a
// host plus a model name with no control characters. strict also refuses what
// new addresses may not hold (see validateHub).
func validReader(r Reader, strict bool) bool {
	if r.Server == "" && r.Model == "" {
		return true
	}
	u, err := url.Parse(r.Server)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" ||
		len(r.Server) > 300 || r.Model == "" || len(r.Model) > 200 || strings.ContainsFunc(r.Model+r.Server, unicode.IsControl) {
		return false
	}
	// The app adds the endpoint's path to the address, so a query or fragment
	// would swallow it and point the reader at whatever the rest names. A user
	// name or password in the address would be stored in the synced vault and
	// shown to every admin browser: an API key has its own field.
	// An address off the person's network is refused when it is set, not when it
	// is read back: one saved by an older build must not keep the atrium from
	// starting, and localnet refuses the connection anyway.
	return !strict || (localnet.HostOK(u.Hostname()) && u.User == nil && !strings.ContainsAny(r.Server, "?#"))
}

func validateDevice(d Device) error {
	if d.History != nil {
		if err := validateHistory(*d.History); err != nil {
			return err
		}
	}
	switch {
	case !validName(d.Name):
		return invalid("device name must be 100 characters or fewer, with no control characters")
	case d.TrashRetentionDays != nil && (*d.TrashRetentionDays < 0 || *d.TrashRetentionDays > 36500):
		return invalid("trash retention must be between 0 and 36500 days")
	case d.Atrium != nil && !atriumIDRe.MatchString(d.Atrium.ID):
		return invalid("the saved atrium's key is not valid")
	case d.Atrium != nil && !validAddr(d.Atrium.Addr):
		return invalid("the saved atrium's address must be host:port")
	case d.Atrium != nil && (len(d.Atrium.Addrs) > 8 || slices.ContainsFunc(d.Atrium.Addrs, func(a string) bool { return !validAddr(a) })):
		return invalid("the saved atrium's other addresses must be at most 8, each host:port")
	case slices.ContainsFunc(d.OnlineOnly, func(k string) bool { return k != "markdown" && k != "ink" && k != "pdf" }):
		return invalid(`online-only kinds must be "markdown", "ink" or "pdf"`)
	case d.CacheLimitMB < 0 || d.CacheLimitMB > 100<<20:
		return invalid("the room for opened notes must be between 0 (no limit) and 100 TiB")
	case !validProgram(d.SpeechModel) || !validProgram(d.WhisperPath):
		return invalid("the speech model and whisper-cli must be full paths to files")
	}
	return nil
}

// validProgram says p is empty or a full path with no control characters (the desktop app runs it, never a shell).
func validProgram(p string) bool {
	if p == "" {
		return true
	}
	return len(p) <= 4096 && filepath.IsAbs(p) && !strings.ContainsFunc(p, unicode.IsControl)
}

// OnlineOnlyKinds is OnlineOnly as a set, as syncdev.Engine takes it.
func (d Device) OnlineOnlyKinds() map[string]bool {
	m := map[string]bool{}
	for _, k := range d.OnlineOnly {
		m[k] = true
	}
	return m
}

func validName(n string) bool {
	if !utf8.ValidString(n) || utf8.RuneCountInString(n) > 100 {
		return false
	}
	for _, r := range n {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}

var atriumIDRe = regexp.MustCompile(`^[0-9a-f]{64}$`)

func validAddr(a string) bool {
	host, port, err := net.SplitHostPort(a)
	return err == nil && host != "" && port != "" && validServer(a, true)
}

func invalid(msg string) error { return fmt.Errorf("%w: %s", ErrInvalid, msg) }
