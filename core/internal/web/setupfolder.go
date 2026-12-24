package web

import (
	"net/http"
	"sync"
)

// FolderDeps is what the desktop app's very first screen needs, when it was started without a notes folder. Like
// SetupDeps, the handler is the window's alone and must never be given to a listener.
type FolderDeps struct {
	Window     string                 // the window's origin, as in Deps.Window
	Suggested  string                 // the folder offered to someone who has none
	Missing    string                 // the folder used before, if it isn't there now
	PickFolder func() (string, error) // the system's own dialog: "" if it was closed
	Use        func(dir string) error // remembers the folder and opens Styli on it; its error is shown to the person
	Logf       func(string, ...any)
}

type folderSetup struct {
	FolderDeps
	srv *server
	mu  sync.Mutex // one choice at a time
}

// NewFolderSetup asks where the notes live. The page never names a folder: it takes the suggested one, or what the
// person picks in the system's dialog.
func NewFolderSetup(d FolderDeps) http.Handler {
	s := newServer(Deps{Window: d.Window, Logf: d.Logf})
	if s.Window == "" {
		panic("web: setup is for the window only")
	}
	fs := &folderSetup{FolderDeps: d, srv: s}
	mux := http.NewServeMux()
	s.staticRoutes(mux)
	mux.HandleFunc("GET /api/setup", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"setup": true, "folder": map[string]string{"suggested": d.Suggested, "missing": d.Missing}})
	})
	mux.HandleFunc("POST /api/setup/folder", fs.choose)
	return s.recoverer(s.logger(s.guard(mux)))
}

func (fs *folderSetup) choose(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Pick bool `json:"pick"` // ask with the system's dialog, instead of the suggested folder
	}
	if err := readJSON(w, r, &req); err != nil {
		fs.srv.failErr(w, err)
		return
	}
	if !fs.mu.TryLock() {
		fail(w, http.StatusConflict, "busy", "A folder is being chosen already.")
		return
	}
	defer fs.mu.Unlock()
	dir := fs.Suggested
	if req.Pick {
		var err error
		if dir, err = fs.PickFolder(); err != nil {
			fs.srv.Logf("setup: choosing a folder: %v", err)
			fail(w, http.StatusInternalServerError, "internal", "The folder window could not be opened.")
			return
		}
	}
	if dir != "" {
		if err := fs.Use(dir); err != nil {
			fail(w, http.StatusBadRequest, "bad_folder", err.Error())
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]bool{"opening": dir != ""})
}
