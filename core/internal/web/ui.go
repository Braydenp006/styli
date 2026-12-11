package web

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"io/fs"
	"mime"
	"net/http"
	"runtime"
	"strings"
	"sync"

	"styli/core/internal/mdrender"
)

// The web UI is plain files in ui/, built into the binary. index.html is
// served at "/" and everything else under /static/.
//
//go:embed ui
var uiFiles embed.FS

func init() {
	// Go's built-in table may not know this one, and the CSP's nosniff means a
	// guess would not be corrected.
	mime.AddExtensionType(".woff2", "font/woff2")
}

// noDirs makes directories look missing, so /static/ shows no file listing.
type noDirs struct{ fs.FS }

func (n noDirs) Open(name string) (fs.File, error) {
	f, err := n.FS.Open(name)
	if err != nil {
		return nil, err
	}
	if fi, err := f.Stat(); err != nil || fi.IsDir() {
		f.Close()
		return nil, fs.ErrNotExist
	}
	return f, nil
}

func (s *server) staticRoutes(mux *http.ServeMux) {
	root, err := fs.Sub(uiFiles, "ui")
	if err != nil {
		panic(err) // the embed is part of the binary; this cannot fail at run time
	}
	root = noDirs{root}
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFileFS(w, r, root, "index.html")
	})
	mux.Handle("GET /static/", revalidated(root, http.FileServerFS(root)))
	mux.HandleFunc("GET /ca.crt", s.caCert)
}

// revalidated lets the browser keep the UI's files, asking each time whether
// they changed: each file's ETag is its content's hash, so an unchanged file
// comes back as a 304 with no body, and a new version of Styli is seen at once.
func revalidated(root fs.FS, next http.Handler) http.Handler {
	var tags sync.Map // file name -> ETag
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(r.URL.Path, "/")
		tag, ok := tags.Load(name)
		if !ok {
			if b, err := fs.ReadFile(root, name); err == nil {
				sum := sha256.Sum256(b)
				tag, _ = tags.LoadOrStore(name, `"`+hex.EncodeToString(sum[:16])+`"`)
			}
		}
		if t, ok := tag.(string); ok {
			w.Header().Set("Cache-Control", "no-cache")
			w.Header().Set("ETag", t)
		}
		next.ServeHTTP(w, r)
	})
}

// CA is the atrium's own certificate authority, for phones to install.
type CA struct {
	DER         []byte
	Fingerprint string // SHA-256, as phones show it: "AB CD …"
}

// caCert hands out the atrium's CA certificate. It needs no sign-in: a phone
// installs it before it can reach the atrium without a warning, and a CA
// certificate is public by nature (the person checks its fingerprint).
func (s *server) caCert(w http.ResponseWriter, r *http.Request) {
	if s.CA == nil {
		fail(w, http.StatusNotFound, "no_ca", "This atrium doesn't use its own certificate.")
		return
	}
	w.Header().Set("Content-Type", "application/x-x509-ca-cert")
	w.Header().Set("Content-Disposition", `attachment; filename="styli-atrium.crt"`)
	w.Write(s.CA.DER)
}

var renderSlots = make(chan struct{}, max(1, runtime.NumCPU()/2))

// render turns a note's Markdown into safe HTML (see mdrender).
func (s *server) render(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Text string `json:"text"`
	}
	if err := readJSON(w, r, &req); err != nil {
		s.failErr(w, err)
		return
	}
	// Some Markdown takes goldmark minutes to render, and a render cannot be
	// stopped once started: at most half the cores render at once, and a
	// request whose browser gave up while it waited never starts.
	select {
	case renderSlots <- struct{}{}:
		defer func() { <-renderSlots }()
	case <-r.Context().Done():
		return
	}
	out, err := mdrender.Render([]byte(req.Text))
	if err != nil {
		s.failErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"html": string(out)})
}
