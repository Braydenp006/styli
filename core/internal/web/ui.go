package web

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strings"
	"sync"
	"time"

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
	mime.AddExtensionType(".js", "text/javascript; charset=utf-8") // on Windows the registry may say otherwise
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
	mux.Handle("GET /static/", revalidated(root, s.Window == "", http.FileServerFS(root)))
	mux.HandleFunc("GET /ca.crt", s.caCert)
}

// uiFile is one of the UI's files as it is sent: its ETag, and its content zipped (nil for one that isn't worth it).
type uiFile struct {
	tag string
	gz  []byte
}

// revalidated lets the browser keep the UI's files, asking each time whether
// they changed: each file's ETag is its content's hash, so an unchanged file
// comes back as a 304 with no body, and a new version of Styli is seen at once.
// With zip, text goes out gzipped to a browser that takes it, about a third of
// the size (not to the desktop window, which reads from memory).
func revalidated(root fs.FS, zip bool, next http.Handler) http.Handler {
	var files sync.Map // file name -> uiFile; they are part of the binary, so each is hashed and zipped once
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(r.URL.Path, "/")
		have, ok := files.Load(name)
		if !ok {
			if b, err := fs.ReadFile(root, name); err == nil {
				sum := sha256.Sum256(b)
				f := uiFile{tag: hex.EncodeToString(sum[:16])}
				if zip && zipped[path.Ext(name)] {
					var buf bytes.Buffer
					zw, _ := gzip.NewWriterLevel(&buf, gzip.BestCompression) // a level it knows: never an error
					zw.Write(b)
					zw.Close()
					f.gz = buf.Bytes()
				}
				have, _ = files.LoadOrStore(name, f)
				ok = true
			}
		}
		if ok {
			f, h := have.(uiFile), w.Header()
			h.Set("Cache-Control", "no-cache")
			h.Set("ETag", `"`+f.tag+`"`)
			if f.gz != nil {
				h.Set("Vary", "Accept-Encoding")
				if strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
					h.Set("ETag", `"`+f.tag+`-gz"`)
					h.Set("Content-Encoding", "gzip")
					h.Set("Content-Type", mime.TypeByExtension(path.Ext(name)))
					http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(f.gz))
					return
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}

// zipped are the UI's text files; pictures and fonts are packed already.
var zipped = map[string]bool{".js": true, ".mjs": true, ".css": true, ".svg": true}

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

// render turns a note's Markdown into safe HTML (see mdrender, which limits
// how long and how many renders run).
func (s *server) render(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Text string `json:"text"`
	}
	if err := readJSON(w, r, &req); err != nil {
		s.failErr(w, err)
		return
	}
	out, err := mdrender.Render([]byte(req.Text))
	if err != nil {
		s.failErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"html": string(out)})
}
