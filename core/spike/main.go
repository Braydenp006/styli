// Command spike opens a throwaway window on the existing web UI and measures
// how it behaves. It is not part of the app: it builds the same vault, store,
// settings and handlers the app builds, so the numbers come from the real page.
package main

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/linux"

	"styli/core/internal/maid"
	"styli/core/internal/settings"
	"styli/core/internal/store"
	"styli/core/internal/vault"
	"styli/core/internal/watch"
	"styli/core/internal/web"
)

// spikeAddr is the address the app believes it is serving on. The window has
// no port of its own, so the app's host guard is given this one.
const spikeAddr = "127.0.0.1:7878"

// browserAddr is the port -browser listens on.
const browserAddr = "127.0.0.1:7899"

// measureJS is the measuring script, served at /spike/measure.js. The page's
// CSP forbids inline scripts, so it has to be a file.
//
//go:embed measure.js
var measureJS []byte

// env is one throwaway vault with everything the app's handler needs.
type env struct {
	v    *vault.Vault
	root string
	st   *store.Store
	set  *settings.Store
	h    http.Handler
	stop context.CancelFunc
}

// Close stops the watcher and closes the index.
func (e *env) Close() {
	e.stop()
	e.st.Close()
	os.RemoveAll(e.root)
}

func main() {
	log.SetFlags(0)
	browser := flag.Bool("browser", false, "serve the page over HTTP instead of opening a window")
	flag.Parse()

	addr := spikeAddr
	if *browser {
		addr = browserAddr
	}
	e, err := setup(1000, addr)
	if err != nil {
		log.Fatalf("spike: %v", err)
	}
	defer e.Close()

	if *browser {
		log.Printf("spike: open http://%s/", addr)
		if err := http.ListenAndServe(addr, handler(e.h, false, report(false, time.Now()))); err != nil {
			log.Fatalf("spike: %v", err)
		}
		return
	}

	// start is set just before wails.Run, so "ready" reports how long the
	// window took to get there.
	var start time.Time
	result := func(body []byte) {
		report(true, start)(body)
	}
	start = time.Now()
	err = wails.Run(&options.App{
		Title:  "Styli spike",
		Width:  1280,
		Height: 800,
		AssetServer: &assetserver.Options{
			Handler: handler(e.h, true, result),
		},
		// Wails turns the GPU off on Linux unless asked; the editor crawls without it.
		Linux: &linux.Options{WebviewGpuPolicy: linux.WebviewGpuPolicyAlways},
	})
	if err != nil {
		log.Fatalf("spike: %v", err)
	}
}

// setup makes a fresh folder with a vault, a config folder and a data folder,
// seeds it with notes and a long note, and returns the app's handler. No flag
// points it anywhere else: every run starts from an empty vault.
func setup(notes int, addr string) (*env, error) {
	root, err := os.MkdirTemp("", "styli-spike-")
	if err != nil {
		return nil, err
	}
	vaultDir := filepath.Join(root, "vault")
	configDir := filepath.Join(root, "config")
	dataDir := filepath.Join(root, "data")
	for _, dir := range []string{vaultDir, configDir, dataDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, err
		}
	}

	v, err := vault.Open(vaultDir)
	if err != nil {
		return nil, err
	}
	if err := seed(v, notes); err != nil {
		return nil, err
	}
	set, err := settings.Open(vaultDir, configDir)
	if err != nil {
		return nil, err
	}
	st, err := store.Open(dataDir)
	if err != nil {
		return nil, err
	}

	ctx, cancel := context.WithCancel(context.Background())
	ready := make(chan struct{})
	var once sync.Once
	go func() {
		if err := watch.Run(ctx, v, st, watch.Options{
			Ready: func() { once.Do(func() { close(ready) }) },
			Logf:  log.Printf,
		}); err != nil {
			log.Printf("spike: watch: %v", err)
		}
	}()
	select {
	case <-ready:
	case <-time.After(60 * time.Second):
		cancel()
		st.Close()
		return nil, fmt.Errorf("the first scan did not finish in a minute")
	}

	m := maid.New(v, set, log.Printf)
	h := web.New(web.Deps{
		Vault:    v,
		Store:    st,
		Settings: set,
		Maid:     m,
		Logf:     log.Printf,
		Version:  "spike",
		Addr:     addr,
	})
	return &env{root: root, v: v, st: st, set: set, h: h, stop: cancel}, nil
}

// seed writes n short notes into the vault's root plus one long note, so the
// grid and the editor have something realistic to render.
func seed(v *vault.Vault, n int) error {
	for i := 1; i <= n; i++ {
		if _, err := v.CreateNote(fmt.Sprintf("Sample %04d.md", i), []byte(sampleText(i))); err != nil {
			return err
		}
	}
	_, err := v.CreateNote("Long note.md", []byte(longText()))
	return err
}

func sampleText(i int) string {
	return fmt.Sprintf("# Sample %04d\n\nA short note, number %d. One paragraph, a small list and a link.\n\n"+
		"- alpha\n- beta\n- gamma\n\nSee [the first one](Sample%%200001.md).\n", i, i)
}

// longText is about 3000 lines, which is what makes the editor work hard.
func longText() string {
	var b strings.Builder
	b.WriteString("# Long note\n\n")
	for i := 1; i <= 3000; i++ {
		fmt.Fprintf(&b, "Line %04d: the quick brown fox jumps over the lazy dog and keeps jumping until the line ends.\n", i)
	}
	return b.String()
}

// handler wraps the app's handler with the two spike endpoints and the script
// tag that loads measure.js into the page.
func handler(app http.Handler, window bool, result func([]byte)) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Spike only, and never in the app itself: a Wails window sends its
		// own scheme and host (wails://wails), which the app's host guard
		// rightly refuses. The window has no port, so this rewrites the
		// request into one the app would accept from a local browser.
		if window {
			r.Host = spikeAddr
			r.Header.Del("Origin")
			r.Header.Del("Sec-Fetch-Site")
		}
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/spike/measure.js":
			w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			_, _ = w.Write(measureJS)
		case r.Method == http.MethodPost && r.URL.Path == "/spike/result":
			body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
			if err != nil {
				log.Printf("spike: reading result: %v", err)
			} else {
				result(body)
			}
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodGet && r.URL.Path == "/":
			index(app, w, r)
		default:
			app.ServeHTTP(w, r)
		}
	})
}

// index records the app's response for the front page and adds the script tag
// before </head>, fixing Content-Length to match.
func index(app http.Handler, w http.ResponseWriter, r *http.Request) {
	rec := &recorder{header: http.Header{}}
	app.ServeHTTP(rec, r)

	body := bytes.Replace(rec.body.Bytes(),
		[]byte("</head>"),
		[]byte(`<script src="/spike/measure.js" defer></script></head>`), 1)

	for k, vs := range rec.header {
		if http.CanonicalHeaderKey(k) == "Content-Length" {
			continue
		}
		for _, v := range vs {
			w.Header().Add(k, v)
		}
	}
	w.Header().Set("Content-Length", fmt.Sprintf("%d", len(body)))
	status := rec.status
	if status == 0 {
		status = http.StatusOK
	}
	w.WriteHeader(status)
	_, _ = w.Write(body)
}

// recorder keeps what the app wrote so the body can be edited before it goes
// out.
type recorder struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func (rc *recorder) Header() http.Header { return rc.header }

func (rc *recorder) WriteHeader(status int) {
	if rc.status == 0 {
		rc.status = status
	}
}

func (rc *recorder) Write(b []byte) (int, error) {
	if rc.status == 0 {
		rc.status = http.StatusOK
	}
	return rc.body.Write(b)
}

// message is what measure.js posts back.
type message struct {
	Event      string    `json:"event"`
	ReadyMS    float64   `json:"ready_ms"`
	UA         string    `json:"ua"`
	Idle       []float64 `json:"idle"`
	GridScroll []float64 `json:"grid_scroll"`
	GridPx     float64   `json:"grid_px"`
	NoteScroll []float64 `json:"note_scroll"`
	NotePx     float64   `json:"note_px"`
	Typing     []float64 `json:"typing"`
	Message    string    `json:"message"`
}

// report prints what the page sent back: how long start-up took, then the
// medians and tails of each series.
func report(window bool, start time.Time) func([]byte) {
	return func(body []byte) {
		var m message
		if err := json.Unmarshal(body, &m); err != nil {
			log.Printf("spike: unreadable result: %v", err)
			return
		}
		switch m.Event {
		case "ready":
			if window {
				log.Printf("startup: %d ms", time.Since(start).Milliseconds())
			} else {
				log.Printf("page load: %.0f ms", m.ReadyMS)
			}
		case "done":
			log.Printf("user agent: %s", m.UA)
			for _, s := range []struct {
				name string
				xs   []float64
			}{
				{"idle", m.Idle},
				{"grid_scroll", m.GridScroll},
				{"note_scroll", m.NoteScroll},
				{"typing", m.Typing},
			} {
				median, p95, max := stats(s.xs)
				log.Printf("%s: median %.1f ms, p95 %.1f ms, max %.1f ms", s.name, median, p95, max)
			}
			log.Printf("grid scrolled: %.0f px", m.GridPx)
			log.Printf("note scrolled: %.0f px", m.NotePx)
		case "error":
			log.Printf("spike: page error: %s", m.Message)
		default:
			log.Printf("spike: unknown event %q", m.Event)
		}
	}
}

// stats returns the median, the 95th percentile and the maximum of xs. p95 is
// sorted[ceil(0.95*n)-1]; an empty series gives zeros.
func stats(xs []float64) (median, p95, max float64) {
	if len(xs) == 0 {
		return 0, 0, 0
	}
	s := append([]float64(nil), xs...)
	sort.Float64s(s)
	n := len(s)
	if n%2 == 1 {
		median = s[n/2]
	} else {
		median = (s[n/2-1] + s[n/2]) / 2
	}
	i := int(math.Ceil(0.95*float64(n))) - 1
	if i < 0 {
		i = 0
	}
	return median, s[i], s[n-1]
}
