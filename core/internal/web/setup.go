package web

import (
	"context"
	"errors"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"styli/core/internal/devicekey"
	"styli/core/internal/discovery"
	"styli/core/internal/pairing"
	"styli/core/internal/settings"
)

// SetupDeps is what the desktop app's first-run screen needs: the window
// chooses to join an atrium or to be one. Like Deps.Window, the handler is the
// window's alone and must never be given to a listener.
type SetupDeps struct {
	Window    string // the window's origin, as in Deps.Window
	Settings  *settings.Store
	ConfigDir string // where this device's key lives
	Vault     string // the notes folder, shown when this computer replaces a lost atrium
	Logf      func(string, ...any)
	// ChangeFolder goes back to choosing the notes folder. Nil when the app was started with one (--vault).
	ChangeFolder func() error
	// Done is called once, when setup is finished: "device" once paired (the
	// atrium is saved in Settings), "atrium" when chosen, "recover" when this
	// computer replaces an atrium that is gone. The app then starts the core
	// and the page reloads into it.
	Done func(role string)
	// Browse and Join default to discovery.Browse and pairing.Join; tests
	// replace them.
	Browse func(context.Context, time.Duration) ([]discovery.Found, error)
	Join   func(ctx context.Context, addr string, key *devicekey.Key, words, name string, compare func([]pairing.Symbol) bool) (string, error)
}

// SyncPort is the atrium's sync port when a typed address leaves it out.
const SyncPort = "7879"

type setup struct {
	SetupDeps
	srv      *server // for failErr
	mu       sync.Mutex
	finished string       // the role, once Done has been called
	join     *joinSession // the pairing in progress or last finished
	answer   chan bool    // the emoji answer for join
	cancel   context.CancelFunc
}

// joinSession is what the screen shows of a pairing.
type joinSession struct {
	State   string           `json:"state"` // connecting, emoji, done, failed
	Emoji   []pairing.Symbol `json:"emoji,omitempty"`
	Code    string           `json:"code,omitempty"` // why it failed, for the screen to choose what to offer
	Message string           `json:"message,omitempty"`
}

// NewSetup is the first-run handler (see SetupDeps): the app's page, and an
// API for that choice only.
func NewSetup(d SetupDeps) http.Handler {
	if d.Browse == nil {
		d.Browse = discovery.Browse
	}
	if d.Join == nil {
		d.Join = pairing.Join
	}
	s := newServer(Deps{Window: d.Window, Logf: d.Logf})
	if s.Window == "" {
		panic("web: setup is for the window only")
	}
	st := &setup{SetupDeps: d, srv: s}
	st.Logf = s.Logf
	mux := http.NewServeMux()
	s.staticRoutes(mux)
	mux.HandleFunc("GET /api/setup", st.get)
	mux.HandleFunc("GET /api/setup/atriums", st.atriums)
	mux.HandleFunc("POST /api/setup/words", st.readWords)
	mux.HandleFunc("POST /api/setup/join", st.startJoin)
	mux.HandleFunc("POST /api/setup/join/answer", st.answerJoin)
	mux.HandleFunc("POST /api/setup/join/cancel", st.cancelJoin)
	mux.HandleFunc("POST /api/setup/new-key", st.newKey)
	mux.HandleFunc("POST /api/setup/atrium", st.becomeAtrium)
	mux.HandleFunc("POST /api/setup/recover", st.recoverAtrium)
	if st.ChangeFolder != nil {
		mux.HandleFunc("POST /api/setup/change-folder", st.changeFolder)
	}
	return s.recoverer(s.logger(s.guard(mux)))
}

// get is the screen's state: the name to suggest, the pairing if there is one,
// and whether setup is finished (the page then waits for the app and reloads).
func (st *setup) get(w http.ResponseWriter, r *http.Request) {
	st.mu.Lock()
	defer st.mu.Unlock()
	out := map[string]any{"setup": true, "name": st.Settings.Device().Name, "finished": st.finished}
	if out["name"] == "" {
		h, _ := hostName()
		out["name"] = h
	}
	if st.join != nil {
		out["join"] = *st.join
	}
	if st.Vault != "" {
		out["vault"] = st.Vault
		out["vault_empty"] = folderEmpty(st.Vault)
		out["change_folder"] = st.ChangeFolder != nil
	}
	writeJSON(w, http.StatusOK, out)
}

// folderEmpty says whether a folder holds nothing but hidden files.
func folderEmpty(dir string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return true
	}
	for _, e := range entries {
		if !strings.HasPrefix(e.Name(), ".") {
			return false
		}
	}
	return true
}

// changeFolder undoes a wrong choice of folder, which has been left as it was until setup is finished.
func (st *setup) changeFolder(w http.ResponseWriter, r *http.Request) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.finished != "" || (st.join != nil && (st.join.State == "connecting" || st.join.State == "emoji")) {
		fail(w, http.StatusConflict, "busy", "Finish or cancel the pairing first.")
		return
	}
	if err := st.ChangeFolder(); err != nil {
		st.Logf("setup: changing the folder: %v", err)
		fail(w, http.StatusInternalServerError, "internal", "The folder could not be changed.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// hostName is the computer's name, as a device name the atrium accepts ("" if not).
var hostName = func() (string, error) {
	h, err := os.Hostname()
	if err != nil || !pairing.ValidName(h) {
		return "", err
	}
	return h, nil
}

// atriums looks on this network for two seconds. Finding one grants no trust:
// the words decide.
func (st *setup) atriums(w http.ResponseWriter, r *http.Request) {
	found, err := st.Browse(r.Context(), 2*time.Second)
	type item struct {
		Name  string   `json:"name"`
		Addrs []string `json:"addrs"`
	}
	out := []item{}
	for _, f := range found {
		out = append(out, item{f.Name, f.Addrs})
	}
	if err != nil && len(out) == 0 {
		st.Logf("setup: looking for atriums: %v", err)
	}
	writeJSON(w, http.StatusOK, map[string]any{"atriums": out})
}

// storageKinds is the storage choice on the join form, as the kinds of note
// that stay on the atrium until opened (nil: Full sync).
var storageKinds = map[string][]string{
	"default": settings.DefaultOnlineOnly,
	"text":    {"ink", "pdf"},
	"full":    nil,
}

// maxCacheLimitMB is the largest room for opened notes the join form takes:
// 100000 GB, as Settings, Storage allows.
const maxCacheLimitMB = 100000 * 1024

// startJoin starts pairing and returns at once; the screen polls get. Words
// that are not four of the list are refused before anything is sent, so a
// readWords says how the magic words typed so far read, as the join screen
// shows them while they are typed. A POST, so the words never land in a log.
func (st *setup) readWords(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Words string `json:"words"`
	}
	if err := readJSON(w, r, &req); err != nil {
		st.srv.failErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, pairing.Read(req.Words))
}

// typo does not use up the atrium's one try.
func (st *setup) startJoin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Addr    string `json:"addr"`
		Typed   bool   `json:"typed"` // the person typed addr: kept as a way back in
		Words   string `json:"words"`
		Name    string `json:"name"`
		Storage string `json:"storage"`
		// CacheLimitMB is the room for opened notes, in MiB; 0 is no limit.
		CacheLimitMB int `json:"cache_limit_mb"`
	}
	if err := readJSON(w, r, &req); err != nil {
		st.srv.failErr(w, err)
		return
	}
	words, err := pairing.NormalizeWords(req.Words)
	if err != nil {
		fail(w, http.StatusBadRequest, "bad_words", "Those aren't four of the magic words. Check them and try again (they have not been used up).")
		return
	}
	name := strings.TrimSpace(req.Name)
	if !pairing.ValidName(name) {
		fail(w, http.StatusBadRequest, "bad_name", "Give this computer a name, up to 100 characters.")
		return
	}
	kinds, ok := storageKinds[req.Storage]
	if !ok {
		fail(w, http.StatusBadRequest, "bad_storage", "Choose what this computer keeps.")
		return
	}
	if req.CacheLimitMB < 0 || req.CacheLimitMB > maxCacheLimitMB {
		fail(w, http.StatusBadRequest, "bad_cache_limit", "Give the room for opened notes in GB, or leave it empty for no limit.")
		return
	}
	cacheMB := req.CacheLimitMB
	if kinds == nil {
		cacheMB = 0 // Full sync keeps every note, so nothing is opened from the atrium to make room for
	}
	addr := strings.TrimSpace(req.Addr)
	if _, _, err := net.SplitHostPort(addr); err != nil {
		addr = net.JoinHostPort(strings.Trim(addr, "[]"), SyncPort)
	}
	if h, _, _ := net.SplitHostPort(addr); h == "" {
		fail(w, http.StatusBadRequest, "bad_addr", "Give the atrium's address, or choose one found on this network.")
		return
	}
	key, err := devicekey.Load(st.ConfigDir)
	if err != nil {
		st.Logf("setup: %v", err)
		fail(w, http.StatusInternalServerError, "internal", "This computer's key could not be read.")
		return
	}

	st.mu.Lock()
	defer st.mu.Unlock()
	switch {
	case st.finished != "":
		fail(w, http.StatusConflict, "finished", "This computer is already set up.")
		return
	case st.join != nil && (st.join.State == "connecting" || st.join.State == "emoji"):
		fail(w, http.StatusConflict, "busy", "A pairing is already in progress.")
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*pairing.Window)
	answer := make(chan bool, 1)
	js := &joinSession{State: "connecting"}
	st.join, st.answer, st.cancel = js, answer, cancel
	go st.run(ctx, cancel, js, answer, addr, req.Typed, key, words, name, kinds, cacheMB)
	writeJSON(w, http.StatusAccepted, *js)
}

func (st *setup) run(ctx context.Context, cancel context.CancelFunc, js *joinSession, answer chan bool, addr string, typed bool, key *devicekey.Key, words, name string, kinds []string, cacheMB int) {
	defer cancel()
	compare := func(row []pairing.Symbol) bool {
		st.mu.Lock()
		js.State, js.Emoji = "emoji", row
		st.mu.Unlock()
		select {
		case ok := <-answer:
			return ok
		case <-ctx.Done():
			return false
		}
	}
	atriumID, err := st.Join(ctx, addr, key, words, name, compare)
	if err == nil {
		err = st.save(atriumID, addr, typed, name, kinds, cacheMB)
	}
	st.mu.Lock()
	if err == nil {
		js.State, js.Emoji = "done", nil
		st.finished = "device"
	} else {
		js.State, js.Emoji = "failed", nil
		js.Code, js.Message = joinFailure(err)
		st.Logf("setup: pairing with %s: %v", addr, err)
	}
	done := st.finished == "device"
	st.mu.Unlock()
	if done {
		st.Done("device")
	}
}

// save keeps the atrium, then this computer's name, storage choice and room
// for opened notes. The atrium goes first: a stop in between leaves the
// default storage (less on this computer, nothing lost), never an unsaved
// pairing.
func (st *setup) save(atriumID, addr string, typed bool, name string, kinds []string, cacheMB int) error {
	link := &settings.AtriumLink{ID: atriumID, Addr: addr, PairedAt: time.Now().UTC()}
	if typed {
		link.Addrs = []string{addr}
	}
	if err := st.Settings.SetAtrium(link); err != nil {
		return errors.Join(errSaveFailed, err)
	}
	d := st.Settings.Device()
	d.Name = name
	d.OnlineOnly = append([]string(nil), kinds...)
	d.CacheLimitMB = cacheMB
	if err := st.Settings.SetDevice(d); err != nil {
		return errors.Join(errSaveFailed, err)
	}
	return nil
}

var errSaveFailed = errors.New("paired, but this computer could not save it")

// joinFailure is what the screen says when pairing fails, with a code to
// choose what to offer (new words, a new key, another address).
func joinFailure(err error) (code, msg string) {
	switch {
	case errors.Is(err, errSaveFailed):
		return "save_failed", "Paired, but this computer could not save it. Remove it from the atrium's device list and pair again."
	case errors.Is(err, pairing.ErrWrongWords):
		return "wrong_words", "The words did not match. They are used up now: start a new pairing on the atrium for new words."
	case errors.Is(err, pairing.ErrNoPairing):
		return "no_pairing", "The atrium has no pairing open. On the atrium, choose File, Pair new device (or Settings, Devices)."
	case errors.Is(err, pairing.ErrKnownKey):
		return "known_key", "The atrium already knows this computer's key. Remove it there first."
	case errors.Is(err, pairing.ErrRevokedKey):
		return "revoked_key", "This computer was removed from the atrium before. It needs a new key to pair again."
	case errors.Is(err, pairing.ErrBadName):
		return "bad_name", "The atrium did not accept this computer's name. Change it and try again."
	case errors.Is(err, pairing.ErrCancelled), errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return "cancelled", "Pairing was cancelled. Nothing was saved."
	case strings.Contains(err.Error(), "cannot reach"):
		return "unreachable", "The atrium could not be reached. Check the address and that it is running on the same network."
	}
	return "error", "Pairing did not work: " + err.Error()
}

// answerJoin is the person's answer to the emoji: true if both screens show
// the same six symbols in the same order.
func (st *setup) answerJoin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Match bool `json:"match"`
	}
	if err := readJSON(w, r, &req); err != nil {
		st.srv.failErr(w, err)
		return
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.join == nil || st.join.State != "emoji" {
		fail(w, http.StatusConflict, "no_emoji", "There are no symbols to compare right now.")
		return
	}
	select {
	case st.answer <- req.Match:
	default:
	}
	w.WriteHeader(http.StatusNoContent)
}

// cancelJoin ends a pairing in progress. Nothing is saved.
func (st *setup) cancelJoin(w http.ResponseWriter, r *http.Request) {
	st.mu.Lock()
	if st.cancel != nil {
		st.cancel()
	}
	st.mu.Unlock()
	w.WriteHeader(http.StatusNoContent)
}

// newKey makes this computer a new key after the atrium said its old one was
// removed. The old key file is moved aside, never deleted.
func (st *setup) newKey(w http.ResponseWriter, r *http.Request) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.finished != "" || st.join == nil || st.join.Code != "revoked_key" {
		fail(w, http.StatusConflict, "not_revoked", "A new key is only needed when the atrium removed this computer.")
		return
	}
	if err := devicekey.Retire(st.ConfigDir); err != nil {
		st.Logf("setup: %v", err)
		fail(w, http.StatusInternalServerError, "internal", "A new key could not be made.")
		return
	}
	if _, err := devicekey.Load(st.ConfigDir); err != nil {
		st.Logf("setup: %v", err)
		fail(w, http.StatusInternalServerError, "internal", "A new key could not be made.")
		return
	}
	st.join = nil
	w.WriteHeader(http.StatusNoContent)
}

// becomeAtrium makes this computer the atrium, under the given name.
func (st *setup) becomeAtrium(w http.ResponseWriter, r *http.Request) { st.finishAs(w, r, "atrium") }

// recoverAtrium makes this computer the atrium that replaces one that is
// gone, from whatever its notes folder holds (see app/recovery.go).
func (st *setup) recoverAtrium(w http.ResponseWriter, r *http.Request) { st.finishAs(w, r, "recover") }

func (st *setup) finishAs(w http.ResponseWriter, r *http.Request, role string) {
	var req struct {
		Name string `json:"name"`
	}
	if err := readJSON(w, r, &req); err != nil {
		st.srv.failErr(w, err)
		return
	}
	name := strings.TrimSpace(req.Name)
	if !pairing.ValidName(name) {
		fail(w, http.StatusBadRequest, "bad_name", "Give this computer a name, up to 100 characters.")
		return
	}
	st.mu.Lock()
	if st.finished != "" || (st.join != nil && (st.join.State == "connecting" || st.join.State == "emoji")) {
		st.mu.Unlock()
		fail(w, http.StatusConflict, "busy", "Finish or cancel the pairing first.")
		return
	}
	d := st.Settings.Device()
	d.Name = name
	if err := st.Settings.SetDevice(d); err != nil {
		st.mu.Unlock()
		st.Logf("setup: %v", err)
		fail(w, http.StatusInternalServerError, "internal", "The name could not be saved.")
		return
	}
	st.finished = role
	st.mu.Unlock()
	st.Done(role)
	w.WriteHeader(http.StatusNoContent)
}
