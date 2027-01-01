// Package web is the atrium's HTTP API (and, later, its web UI). It listens on
// loopback only, because login does not exist yet, and every request passes
// the guard below. Handlers never touch the filesystem themselves: every path
// goes through the vault's own checks.
package web

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"mime"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"styli/core/internal/activity"
	"styli/core/internal/aiqueue"
	"styli/core/internal/background"
	"styli/core/internal/browsers"
	"styli/core/internal/crashlog"
	"styli/core/internal/update"
	"styli/core/internal/devices"
	"styli/core/internal/handover"
	"styli/core/internal/legal"
	"styli/core/internal/tour"
	"styli/core/internal/localai"
	"styli/core/internal/maid"
	"styli/core/internal/pairing"
	"styli/core/internal/recorder"
	"styli/core/internal/recovery"
	"styli/core/internal/settings"
	"styli/core/internal/store"
	"styli/core/internal/syncdev"
	"styli/core/internal/vault"
	"styli/core/internal/windowlock"
)

// MaxBody is the largest JSON request body accepted (note text, settings).
// Files are never uploaded through the API.
const MaxBody = 8 << 20

// Deps is everything the API needs.
type Deps struct {
	Vault    *vault.Vault
	Store    *store.Store
	Settings *settings.Store
	Maid     *maid.Maid
	Logf     func(string, ...any)
	// Activity is the event feed (nil drops events and lists none).
	Activity *activity.Log
	Version  string // the build version, shown on the dashboard
	// Pairing, if set, lets the Settings screen pair new devices (nil when
	// sync is off).
	Pairing *pairing.Atrium
	// Devices is the paired-device list, shown on Settings (nil when sync is off).
	Devices *devices.List
	// AI, if set, is the atrium's queue of pages to read (nil on a device).
	AI *aiqueue.Queue
	// Sync, if set, is this device's sync with its atrium (nil on an atrium).
	Sync *syncdev.Engine
	// Recovery, on an atrium, is its state as one that replaced a lost atrium
	// (nil or not started otherwise). Moved, on a device, finds and follows
	// such an atrium.
	Recovery *recovery.State
	Moved    Mover
	// Handover, on an atrium, is its move to another machine (see
	// handover.go): its page is read-only while it moves. HandoverCopy, on a
	// device that can be an atrium, is the copy when the atrium moves to it.
	Handover     *handover.State
	HandoverCopy *handover.Copier
	// RecoverHere, on a desktop device, makes this computer the atrium that
	// replaces one that is gone; the app then starts again (see app).
	RecoverHere func() error
	// Browsers, if set, is the atrium's list of trusted browsers: every API
	// call then needs a signed-in browser (see auth). nil on a device, whose
	// page is for this machine only.
	Browsers *browsers.List
	// Names are host names the server may also be reached by, on Addr's
	// port: the names in its HTTPS certificate.
	Names []string
	// LinkHost is the host:port written into sign-in links, the name another
	// device can reach the atrium by ("" uses the name the request came in on).
	LinkHost string
	// CA, if set, is the atrium's own certificate authority, which phones and
	// laptops install once (served at /ca.crt).
	CA *CA
	// Addr is the address the server listens on, for example "127.0.0.1:7878".
	// Only requests addressed to that port on a loopback name are accepted.
	Addr string
	// Window, if set, makes this the desktop app's own handler: the origin of
	// its window ("wails://wails", or "http://wails.localhost" on Windows).
	// Only that origin is accepted (Addr and Names are not), and no sign-in is
	// asked, so this handler must never be given to a listener: only the
	// window, which calls it in memory, may reach it.
	Window string
	// OpenURL, with Window, opens a link from a note in the system browser.
	OpenURL func(string)
	// PickFolder, with Window, asks for a folder with the system's own dialog: "" if it was closed.
	PickFolder func() (string, error)
	// Background, with Window, is the desktop app's choice to keep running
	// with its window closed and to open at sign-in, and its Quit Styli.
	Background *background.Controller
	// Crashes, with Window, is the report of the desktop app's last crash, for the page that offers to send it.
	Crashes *crashlog.Log
	// Updates, with Window, brings the desktop app up to date (see update.go).
	Updates *update.App
	// WindowLock, with Window on the atrium, is atrium lock: the window
	// behind the atrium's password (see windowlock.go). nil on a device.
	WindowLock *windowlock.Lock
	// SystemLockSupported, with WindowLock, says the desktop app can tell
	// when this computer locks (Linux for now).
	SystemLockSupported bool
	// Recorder, with Window, records and transcribes Audire recordings on this computer (see recorder.go). Only the
	// window can reach it: a browser elsewhere must never start this computer's microphone.
	Recorder *recorder.Recorder
	// LocalAI, on the desktop window, manages per-device local AI model overrides.
	LocalAI *localai.Store
}

type server struct {
	Deps
	hosts  map[string]bool
	joins  joinLimit
	shapes shapeCache // page sizes by page log version, for page lists

	filling sync.Map // note IDs being filled out now (see audire.go)
	seen    seenHub  // the atrium's settings as a device's page last read them (atriumsettings.go)

	confirmMu     sync.Mutex
	confirm       *joinSession
	confirmAns    chan bool
	confirmCancel func()
}

// New returns the API handler.
func New(d Deps) http.Handler {
	s := newServer(d)
	mux := http.NewServeMux()
	s.routes(mux)
	return s.recoverer(s.logger(s.guard(s.windowGate(s.auth(s.readOnly(mux))))))
}

// newServer checks d and works out the hosts the guard accepts.
func newServer(d Deps) *server {
	if d.Logf == nil {
		d.Logf = log.Printf
	}
	s := &server{Deps: d, hosts: map[string]bool{}}
	if d.Window != "" {
		u, err := url.Parse(d.Window)
		if err != nil || u.Host == "" || u.Path != "" {
			panic("web: bad window origin " + d.Window) // a constant from the desktop app, never user input
		}
		s.Window = strings.ToLower(d.Window)
		s.hosts[strings.ToLower(u.Host)] = true
	} else {
		_, port, _ := net.SplitHostPort(d.Addr)
		for _, h := range append([]string{"127.0.0.1", "localhost", "[::1]"}, d.Names...) {
			s.hosts[strings.ToLower(h)+":"+port] = true
		}
	}
	return s
}

func (s *server) routes(mux *http.ServeMux) {
	s.staticRoutes(mux)

	s.audireRoutes(mux)
	mux.HandleFunc("GET /api/legal/{name}", getLegal)
	mux.HandleFunc("GET /api/tour/sample", getTourSample)
	mux.HandleFunc("POST /api/tour/first", s.firstNotes)
	mux.HandleFunc("POST /api/tour/join", s.joinFirstNotes)
	mux.HandleFunc("GET /api/notes", s.listNotes)
	mux.HandleFunc("GET /api/search/meaning", s.searchMeaning)
	mux.HandleFunc("GET /api/paths", s.listPaths)
	mux.HandleFunc("GET /api/paths/suggested", s.suggestedPaths)
	mux.HandleFunc("POST /api/paths/suggested/{key}/accept", s.acceptSuggested)
	mux.HandleFunc("POST /api/paths/suggested/{key}/dismiss", s.dismissSuggested)
	mux.HandleFunc("GET /api/paths/{id}", s.getPath)
	mux.HandleFunc("PUT /api/paths/{id}", s.savePath)
	mux.HandleFunc("POST /api/paths/overview", s.writePathOverview)
	mux.HandleFunc("GET /api/notes/{id}/cards", s.getCards)
	mux.HandleFunc("POST /api/notes/{id}/cards", s.changeCards)
	mux.HandleFunc("POST /api/notes", s.createNote)
	mux.HandleFunc("POST /api/import", s.importNotes)
	mux.HandleFunc("GET /api/notes/{id}", s.getNote)
	mux.HandleFunc("PUT /api/notes/{id}", s.saveNote)
	mux.HandleFunc("POST /api/notes/{id}/move", s.moveNote)
	mux.HandleFunc("POST /api/notes/{id}/rename", s.renameNote)
	mux.HandleFunc("POST /api/notes/{id}/trash", s.trashNote)
	mux.HandleFunc("POST /api/notes/{id}/clear", s.clearNote)
	mux.HandleFunc("POST /api/notes/{id}/download", s.downloadNote)
	mux.HandleFunc("POST /api/notes/{id}/open", s.openNote)
	mux.HandleFunc("GET /api/nothere", s.notHere)
	mux.HandleFunc("GET /api/atrium/search", s.searchAtrium)
	mux.HandleFunc("GET /api/notes/{id}/files/{n}", s.getFile)
	mux.HandleFunc("GET /api/notes/{id}/pages", s.listPages)
	mux.HandleFunc("GET /api/notes/{id}/pages/{n}", s.getPage)
	mux.HandleFunc("GET /api/notes/{id}/markdown", s.getMarkdown)
	mux.HandleFunc("PUT /api/notes/{id}/markdown", s.saveMarkdown)
	mux.HandleFunc("GET /api/notes/{id}/convert", s.convert(nil))
	mux.HandleFunc("POST /api/notes/{id}/convert", s.convert(func(q *aiqueue.Queue, id string) error { _, err := q.ConvertNow(id); return err }))
	mux.HandleFunc("POST /api/notes/{id}/convert/later", s.convert(func(q *aiqueue.Queue, id string) error { return q.Later(id) }))
	mux.HandleFunc("PUT /api/notes/{id}/ai-lock", s.setLock)
	mux.HandleFunc("PUT /api/notes/{id}/ai-profile", s.setProfile)
	mux.HandleFunc("PUT /api/notes/{id}/ai-pin", s.setPin)
	mux.HandleFunc("GET /api/notes/{id}/related", s.related)
	mux.HandleFunc("POST /api/notes/{id}/related/{other}/dismiss", s.dismissRelated)
	mux.HandleFunc("GET /api/nexus", s.nexus)
	mux.HandleFunc("POST /api/nexus/topics", s.nexusTopics)
	mux.HandleFunc("PUT /api/nexus/layout", s.nexusLayout)
	mux.HandleFunc("GET /api/ai/moves", s.getMoves)
	mux.HandleFunc("POST /api/ai/moves/{id}/undo", s.undoMove)
	mux.HandleFunc("GET /api/ai/folders", s.folderAsks)
	mux.HandleFunc("POST /api/ai/folders/{id}/accept", s.answerFolder(true))
	mux.HandleFunc("POST /api/ai/folders/{id}/dismiss", s.answerFolder(false))
	mux.HandleFunc("POST /api/ai/link-now", s.linkNow)
	mux.HandleFunc("GET /api/ai", s.getAI)
	mux.HandleFunc("POST /api/ai/convert-all", s.convertAll)
	mux.HandleFunc("POST /api/ai/stop", s.stopAll)
	mux.HandleFunc("GET /api/notes/{id}/export.pdf", s.exportPDF)
	mux.HandleFunc("GET /api/notes/{id}/clash/merged", s.clashMerged)
	mux.HandleFunc("POST /api/notes/{id}/clash/settle", s.settleClash)
	mux.HandleFunc("GET /api/notes/{id}/history", s.listVersions)
	mux.HandleFunc("GET /api/notes/{id}/history/{vid}", s.getVersion)
	mux.HandleFunc("POST /api/notes/{id}/history/{vid}/restore", s.restoreVersion)
	mux.HandleFunc("PUT /api/notes/{id}/history-enabled", s.setHistoryEnabled)
	mux.HandleFunc("DELETE /api/notes/{id}/conflict", s.clearConflict)
	mux.HandleFunc("GET /api/conflicts", s.listConflicts)

	mux.HandleFunc("POST /api/render", s.render)

	mux.HandleFunc("GET /api/folders", s.listFolders)
	mux.HandleFunc("POST /api/folders", s.createFolder)
	mux.HandleFunc("GET /api/tags", s.listTags)

	mux.HandleFunc("GET /api/trash", s.listTrash)
	mux.HandleFunc("GET /api/trash/{id}/text", s.trashText)
	mux.HandleFunc("POST /api/trash/{id}/restore", s.restoreTrash)
	mux.HandleFunc("POST /api/trash/{id}/delete-forever", s.admin(s.deleteForever))
	mux.HandleFunc("GET /api/recovery", s.listCandidates)
	mux.HandleFunc("POST /api/recovery/{key}/restore", s.restoreCandidate)
	mux.HandleFunc("POST /api/recovery/{key}/delete-forever", s.admin(s.deleteCandidate))

	mux.HandleFunc("GET /api/missing", s.listMissing)
	mux.HandleFunc("GET /api/status", s.status)
	mux.HandleFunc("GET /api/activity", s.listActivity)
	mux.HandleFunc("POST /api/rollback", s.admin(s.chooseRollback))
	mux.HandleFunc("POST /api/sync/failed/{name}/dismiss", s.dismissFailedCommit)
	mux.HandleFunc("GET /api/pairing", s.getPairing)
	mux.HandleFunc("POST /api/pairing", s.admin(s.openPairing))
	mux.HandleFunc("POST /api/pairing/approve", s.admin(s.approvePairing))
	mux.HandleFunc("POST /api/pairing/cancel", s.cancelPairing)
	mux.HandleFunc("GET /api/sync", s.syncStatus)
	mux.HandleFunc("GET /api/sync/recovery", s.recoveryReport)
	mux.HandleFunc("POST /api/sync/recovery/close", s.closeRecoveryReport)
	mux.HandleFunc("GET /api/sync/moved", s.movedAtrium)
	mux.HandleFunc("POST /api/sync/moved", s.movedAtrium)
	mux.HandleFunc("POST /api/sync/follow", s.admin(s.followAtrium))
	mux.HandleFunc("GET /api/handover", s.handoverState)
	mux.HandleFunc("POST /api/handover", s.admin(s.beginHandover))
	mux.HandleFunc("POST /api/handover/cancel", s.cancelHandover)
	if s.Window != "" { // only someone at this computer may answer
		mux.HandleFunc("POST /api/handover/answer", s.answerHandover)
	}
	mux.HandleFunc("POST /api/sync/recover-here", s.admin(s.recoverHere))
	mux.HandleFunc("GET /api/devices", s.listDevices)
	mux.HandleFunc("POST /api/devices/{id}/revoke", s.admin(s.revokeDevice))
	mux.HandleFunc("POST /api/devices/{id}/unrevoke", s.admin(s.unrevokeDevice))
	mux.HandleFunc("POST /api/devices/{id}/trust", s.admin(s.trustDevice))
	mux.HandleFunc("POST /api/devices/{id}/ai-undo", s.admin(s.undoDeviceAI))
	mux.HandleFunc("POST /api/devices/{id}/admin", s.admin(s.setDeviceAdmin))
	mux.HandleFunc("GET /api/maid/preview", s.maidPreview)
	mux.HandleFunc("POST /api/maid/run", s.admin(s.maidRun))

	mux.HandleFunc("GET /api/session", s.getSession)
	mux.HandleFunc("POST /api/join", s.join)
	mux.HandleFunc("GET /api/signin", s.signinOptions)
	mux.HandleFunc("POST /api/signin", s.signin)
	mux.HandleFunc("POST /api/signout", s.signout)
	mux.HandleFunc("POST /api/password", s.setPassword)
	if s.Sync != nil {
		mux.HandleFunc("POST /api/confirm", s.confirmAtrium) // the atrium's password, for its settings
	} else {
		mux.HandleFunc("POST /api/confirm", s.confirmPassword)
	}
	mux.HandleFunc("GET /api/browsers", s.listBrowsers)
	mux.HandleFunc("POST /api/browsers/links", s.admin(s.newBrowserLink))
	mux.HandleFunc("POST /api/browsers/{id}/remove", s.admin(s.removeBrowser))

	if s.Window != "" && s.OpenURL != nil {
		mux.HandleFunc("POST /api/open-link", s.openLink)
	}
	if s.Window != "" && s.Background != nil {
		mux.HandleFunc("GET /api/window/background", s.getBackground)
		mux.HandleFunc("PUT /api/window/background", s.putBackground)
		mux.HandleFunc("POST /api/window/quit", s.quitApp)
	}
	if s.Window != "" && s.Crashes != nil {
		mux.HandleFunc("GET /api/window/crash", s.getCrash)
		mux.HandleFunc("DELETE /api/window/crash", s.clearCrash)
	}
	if s.Window != "" && s.Updates != nil {
		mux.HandleFunc("GET /api/window/update", s.getUpdate)
		mux.HandleFunc("PUT /api/window/update", s.putUpdate)
		mux.HandleFunc("POST /api/window/update/check", s.checkUpdate)
		mux.HandleFunc("POST /api/window/update/offered", s.updateOffered)
		mux.HandleFunc("POST /api/window/update/install", s.installUpdate)
	}

	if s.Window != "" {
		s.importFolderRoutes(mux)
	}
	if s.Window != "" && s.Recorder != nil {
		s.recorderRoutes(mux)
	}
	if s.Window != "" && s.LocalAI != nil {
		s.localAIRoutes(mux)
	}
	if s.Window != "" && s.Moved != nil {
		mux.HandleFunc("GET /api/sync/confirm", s.confirmState)
		mux.HandleFunc("POST /api/sync/confirm", s.startConfirm)
		mux.HandleFunc("POST /api/sync/confirm/answer", s.answerConfirm)
		mux.HandleFunc("POST /api/sync/confirm/cancel", s.cancelConfirm)
	}
	if s.Window != "" && s.WindowLock != nil {
		mux.HandleFunc("GET /api/window/lock", s.getWindowLock)
		mux.HandleFunc("PUT /api/window/lock", s.putWindowLock)
		mux.HandleFunc("POST /api/window/lock", s.lockWindow)
		mux.HandleFunc("POST /api/window/unlock", s.unlockWindow)
	}
	if s.Sync != nil {
		mux.HandleFunc("GET /api/atrium-window", s.atriumWindow)
		mux.HandleFunc("POST /api/atrium-window/lock", s.lockAtriumWindow)
	}

	mux.HandleFunc("GET /api/settings", s.getSettings)
	if s.Sync != nil { // a device: the Atrium sections are the atrium's own settings (atriumsettings.go)
		mux.HandleFunc("PUT /api/settings/hub", s.admin(s.putAtriumHub))
		mux.HandleFunc("PUT /api/settings/reader-key", s.admin(s.putAtriumReaderKey))
	} else {
		mux.HandleFunc("PUT /api/settings/hub", s.admin(s.putHub))
		mux.HandleFunc("PUT /api/settings/reader-key", s.admin(s.putReaderKey))
	}
	mux.HandleFunc("PUT /api/settings/device", s.admin(s.putDevice))
}

// guard applies the rules every request must pass, then sets the security
// headers on the response.
func (s *server) guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		// Scripts only from our own origin; no framing; nothing sent anywhere else.
		h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self' 'unsafe-inline'; "+
			"img-src 'self' data:; media-src 'self'; font-src 'self'; connect-src 'self'; worker-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Cache-Control", "no-store")

		// Host: stops DNS rebinding, where a hostile site's name points at us.
		if !s.hosts[strings.ToLower(r.Host)] {
			fail(w, http.StatusForbidden, "forbidden_host", "unexpected Host header")
			return
		}
		// Fetch Metadata: a browser says where a request comes from. Another
		// site may link to the atrium's page (a top-level navigation), but may not
		// make the browser fetch anything else from it, reads included: even
		// unreadable answers can be timed, which would let a site test whether
		// your notes contain a word. Old browsers send no such header and fall
		// back to the checks below.
		if !sameSiteOK(r) {
			fail(w, http.StatusForbidden, "forbidden_origin", "request came from another site")
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			// JSON only: other sites cannot send this type without a CORS
			// preflight, and we never answer one.
			if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mt != "application/json" {
				fail(w, http.StatusUnsupportedMediaType, "unsupported_media_type", "send application/json")
				return
			}
			// A browser always sends Origin on a cross-site write; curl does not.
			if o := r.Header.Get("Origin"); s.Window != "" && o != "" {
				if strings.ToLower(o) != s.Window {
					fail(w, http.StatusForbidden, "forbidden_origin", "request came from another origin")
					return
				}
			} else if o != "" {
				if u, err := url.Parse(o); err != nil || u.Scheme != scheme(r) || strings.ToLower(u.Host) != strings.ToLower(r.Host) {
					fail(w, http.StatusForbidden, "forbidden_origin", "request came from another origin")
					return
				}
			}
			if sf := r.Header.Get("Sec-Fetch-Site"); sf != "" && sf != "same-origin" && sf != "none" {
				fail(w, http.StatusForbidden, "forbidden_origin", "request came from another site")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// scheme is how this request reached the server.
func scheme(r *http.Request) string {
	if r.TLS != nil {
		return "https"
	}
	return "http"
}

// sameSiteOK applies the Fetch Metadata rule described in guard.
func sameSiteOK(r *http.Request) bool {
	switch r.Header.Get("Sec-Fetch-Site") {
	case "", "same-origin", "none":
		return true
	}
	// From another site: only a plain visit to a page of the app, never the API or its files.
	navigate := r.Header.Get("Sec-Fetch-Mode") == "navigate"
	dest := r.Header.Get("Sec-Fetch-Dest")
	return navigate && (r.Method == http.MethodGet || r.Method == http.MethodHead) &&
		(dest == "" || dest == "document") && !strings.HasPrefix(r.URL.Path, "/api/")
}

func (s *server) recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if p := recover(); p != nil {
				s.Logf("web: panic in %s %s: %v", r.Method, r.URL.Path, p)
				fail(w, http.StatusInternalServerError, "internal", "Something went wrong on the atrium. Try again.")
			}
		}()
		next.ServeHTTP(w, r)
	})
}

type statusWriter struct {
	http.ResponseWriter
	code int
}

func (w *statusWriter) WriteHeader(c int) { w.code = c; w.ResponseWriter.WriteHeader(c) }

func (s *server) logger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, code: http.StatusOK}
		next.ServeHTTP(sw, r)
		// Method, path and status only: never bodies or note text.
		s.Logf("web: %s %s %d %s", r.Method, r.URL.Path, sw.code, time.Since(start).Round(time.Millisecond))
	})
}

type apiError struct {
	Error string `json:"error"`
	Code  string `json:"code"`
}

func fail(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, apiError{msg, code})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

// failErr turns a backend error into a status code. Anything unexpected is
// logged and answered with a generic 500, so internals never leak.
func (s *server) failErr(w http.ResponseWriter, err error) {
	var tooBig *http.MaxBytesError
	switch {
	case errors.As(err, &tooBig):
		fail(w, http.StatusRequestEntityTooLarge, "too_large", "That is too large to save.")
	case errors.Is(err, vault.ErrTooLarge):
		fail(w, http.StatusRequestEntityTooLarge, "too_large", fmt.Sprintf("This note is too large to open here (over %d MB).", vault.MaxNoteSize>>20))
	case errors.Is(err, vault.ErrNotFound), errors.Is(err, vault.ErrNoNote):
		fail(w, http.StatusNotFound, "not_found", "That note wasn't found.")
	case errors.Is(err, fs.ErrNotExist), errors.Is(err, vault.ErrMissingFile):
		fail(w, http.StatusNotFound, "missing", "This file is missing from your vault folder.")
	case errors.Is(err, vault.ErrConflict):
		fail(w, http.StatusConflict, "conflict", "This note changed since you opened it.")
	case errors.Is(err, vault.ErrContested):
		fail(w, http.StatusConflict, "contested", "This notebook still has pages with two versions, or text marked as changed on two devices. Settle those first.")
	case errors.Is(err, vault.ErrExists), errors.Is(err, vault.ErrHasNote):
		fail(w, http.StatusConflict, "exists", "Something with that name is already there.")
	case errors.Is(err, vault.ErrNotPortable):
		fail(w, http.StatusBadRequest, "bad_path", "Windows can't use this name. Avoid names like CON or NUL, the characters < > \" | ? *, and a dot or space at the end.")
	case errors.Is(err, vault.ErrShortcut):
		fail(w, http.StatusBadRequest, "bad_path", "Styli doesn't bring in Windows shortcut files.")
	case errors.Is(err, vault.ErrBadPath):
		fail(w, http.StatusBadRequest, "bad_path", "That name or folder isn't allowed. Avoid slashes, colons and a leading dot.")
	case errors.Is(err, vault.ErrBadPolicy), errors.Is(err, settings.ErrInvalid):
		fail(w, http.StatusBadRequest, "invalid", sentence(strings.TrimPrefix(err.Error(), "settings: invalid value: ")))
	case errors.Is(err, errBadRequest):
		fail(w, http.StatusBadRequest, "bad_request", sentence(strings.TrimPrefix(err.Error(), "bad request: ")))
	default:
		s.Logf("web: internal error: %v", err)
		fail(w, http.StatusInternalServerError, "internal", "Something went wrong on the atrium. Try again.")
	}
}

var errBadRequest = errors.New("bad request")

func badRequest(format string, a ...any) error {
	return fmt.Errorf("%w: %s", errBadRequest, fmt.Sprintf(format, a...))
}

// readJSON decodes the request body into dst (which may be pre-filled).
// An empty body is allowed and leaves dst alone. Unknown fields and extra data
// after the object are errors.
func readJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, MaxBody))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		if errors.Is(err, io.EOF) {
			return nil
		}
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			return err
		}
		return badRequest("invalid JSON: %v", err)
	}
	if dec.More() {
		return badRequest("unexpected data after the JSON object")
	}
	return nil
}

// sentence capitalises the first letter and ends with a full stop, so a message
// built from an error reads like the rest of the UI.
func sentence(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return s
	}
	if r, n := utf8.DecodeRuneInString(s); unicode.IsLower(r) {
		s = string(unicode.ToUpper(r)) + s[n:]
	}
	if !strings.HasSuffix(s, ".") && !strings.HasSuffix(s, "?") && !strings.HasSuffix(s, "!") {
		s += "."
	}
	return s
}

// openLink opens a link from a note in the system browser (the window only).
// Web and mail links only: anything else could start a program on this machine.
func (s *server) openLink(w http.ResponseWriter, r *http.Request) {
	var req struct {
		URL string `json:"url"`
	}
	if err := readJSON(w, r, &req); err != nil {
		s.failErr(w, err)
		return
	}
	u, err := url.Parse(req.URL)
	if err != nil || len(req.URL) > 4096 || !(((u.Scheme == "http" || u.Scheme == "https") && u.Host != "") || (u.Scheme == "mailto" && u.Opaque != "")) {
		fail(w, http.StatusBadRequest, "bad_link", "Only web and mail links open from here.")
		return
	}
	s.OpenURL(u.String())
	w.WriteHeader(http.StatusNoContent)
}

// getLegal serves one of the documents under Settings, About (privacy, accessibility, licences) as plain text.
// getTourSample is the first-run tour's sample notes and map (internal/tour): made up, never the vault's.
func getTourSample(w http.ResponseWriter, r *http.Request) {
	b, err := tour.Sample(time.Now())
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(b)
}

// firstNotes makes the first start's own notes (tour.MakeFirst). A trial, from Settings, For developers, is only told
// what they would be.
func (s *server) firstNotes(w http.ResponseWriter, r *http.Request) {
	var req struct {
		tour.First
		Trial bool `json:"trial"`
	}
	if err := readJSON(w, r, &req); err != nil {
		s.failErr(w, err)
		return
	}
	var folder string
	var notes []tour.FirstNote
	var err error
	if req.Trial {
		folder, notes, err = req.Notes()
	} else {
		folder, notes, err = tour.MakeFirst(s.Vault, req.First)
	}
	for _, n := range notes { // those made before an error too
		if n.ID != "" {
			s.reindex(n.ID)
		}
	}
	if errors.Is(err, tour.ErrBlank) {
		fail(w, http.StatusBadRequest, "blank", err.Error())
		return
	}
	if err != nil {
		s.failErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"folder": folder, "notes": notes})
}

// joinFirstNotes keeps them as a path (tour.Join).
func (s *server) joinFirstNotes(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Title string   `json:"title"`
		Notes []string `json:"notes"` // their paths from the vault root
	}
	if err := readJSON(w, r, &req); err != nil {
		s.failErr(w, err)
		return
	}
	g, err := tour.Join(s.Vault, req.Title, req.Notes)
	if err != nil {
		s.pathFail(w, err)
		return
	}
	s.reindex(g.ID)
	writeJSON(w, http.StatusCreated, map[string]string{"id": g.ID})
}

func getLegal(w http.ResponseWriter, r *http.Request) {
	text := legal.Text(r.PathValue("name"))
	if text == "" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = io.WriteString(w, text)
}
