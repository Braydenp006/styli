package syncdev

// The sync test harness (see "Tests" under Sync protocol in DESIGN.md): a real
// atrium over TLS and devices in temp folders, a network that can drop any
// request or any reply, and crashes at any file write. faults_test.go and
// random_test.go use it.

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"math/rand/v2"
	"net"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"styli/core/internal/atomicfile"
	"styli/core/internal/devicekey"
	"styli/core/internal/devices"
	"styli/core/internal/recovery"
	"styli/core/internal/syncsrv"
	"styli/core/internal/vault"
)

// ---- the atrium ----

// atrium is a real atrium serving sync over TLS on loopback.
type atrium struct {
	v    *vault.Vault
	devs *devices.List
	key  *devicekey.Key
	addr string
}

func newAtrium(t *testing.T) *atrium { return newAtriumProtocol(t, 0) }

// newAtriumProtocol is newAtrium reporting sync protocol p (0: the build's).
func newAtriumProtocol(t *testing.T, p int) *atrium { t.Helper(); return newAtriumWith(t, p, nil) }

// newAtriumWith is newAtriumProtocol with an app on the atrium itself (a tablet atrium), when k is not nil.
func newAtriumWith(t *testing.T, p int, k vault.Keeper) *atrium {
	t.Helper()
	root := t.TempDir()
	v := must(vault.OpenWith(root, k))
	v.SetNotebooks(notebooksOn)
	v.SetHistoryWindow(0) // every save is its own version, so none can fold away unseen
	devs := must(devices.Open(root))
	key := must(devicekey.Load(t.TempDir()))
	ln := must(net.Listen("tcp", "127.0.0.1:0"))
	s := syncsrv.NewServer(syncsrv.Deps{Vault: v, Logf: t.Logf, Version: "test", Protocol: p}, key, devs)
	go s.Serve(ln)
	t.Cleanup(func() { s.Shutdown(context.Background()) })
	return &atrium{v, devs, key, ln.Addr().String()}
}

// ---- a device ----

// device is a paired device with its own vault and engine.
type device struct {
	t     *testing.T
	a     *atrium
	root  string
	k     *devicekey.Key
	v     *vault.Vault
	e     *Engine
	net   *faultNet
	merge MergeFunc
	old   bool                   // notebooks stay off on this one
	app   *app                   // the app on this device, if it has one
	known []recovery.KnownDevice // the device list the atrium last sent
}

// notebooksOn turns notebooks on for the atrium and devices a test makes.
var notebooksOn bool

func withNotebooks(t *testing.T) {
	notebooksOn = true
	t.Cleanup(func() { notebooksOn = false })
}

// device makes a paired device whose merge fails the test if it is called.
func (a *atrium) device(t *testing.T) *device {
	return a.deviceWith(t, func(context.Context, string, *Base, vault.Group, vault.Group) error {
		t.Error("merge called")
		return nil
	})
}

// deviceWith makes a paired device that merges with merge (nil: the real one).
func (a *atrium) deviceWith(t *testing.T, merge MergeFunc) *device {
	t.Helper()
	d := &device{t: t, a: a, root: t.TempDir(), k: must(devicekey.Load(t.TempDir())), merge: merge, net: &faultNet{}}
	if err := a.devs.Add(d.k.ID, "Test device"); err != nil {
		t.Fatal(err)
	}
	d.build()
	return d
}

// build opens the device's vault and makes a fresh engine: what a restart does
// (opening the vault finishes any commit a crash left half done).
func (d *device) build() {
	if d.app != nil {
		d.v = must(vault.OpenWith(d.root, d.app))
	} else {
		d.v = must(vault.Open(d.root))
	}
	d.v.SetNotebooks(notebooksOn && !d.old)
	d.v.SetHistoryWindow(0)
	// The app scans at start, which picks up a note file a crash wrote before
	// its record.
	vault.Settle = 0
	if _, _, err := d.v.Rescan(); err != nil {
		d.t.Fatal(err)
	}
	d.e = New(d.v, nil, syncsrv.ClientTLS(d.k, d.a.key.ID), d.a.addr, d.t.Logf)
	d.e.KeepDevices = func(l []recovery.KnownDevice) { d.known = l }
	d.hook()
	if d.merge != nil { // nil keeps the real merge
		d.e.Merge = d.merge
	}
}

// hook puts the test network under the engine's client.
func (d *device) hook() {
	d.net.next = d.e.c.hc.Transport
	d.e.c.hc.Transport = d.net
}

// sync runs a pass that must succeed.
func (d *device) sync(t *testing.T) Status {
	t.Helper()
	if err := d.e.Sync(context.Background()); err != nil {
		t.Fatalf("sync: %v", err)
	}
	return d.e.Status()
}

// ---- the network ----

var errDropped = errors.New("test network: dropped")

// faultNet is the device's HTTP transport with faults. A request can be
// dropped before it is sent, or its reply can be lost after the atrium has
// handled it (the interesting one: the device doesn't know it went through).
type faultNet struct {
	mu        sync.Mutex
	next      http.RoundTripper
	n         int  // requests so far
	dropReq   int  // drop the n-th request (1-based); 0 = none
	dropReply int  // lose the reply to the n-th request; 0 = none
	cutReply  int  // cut the n-th reply off after a few bytes of its body; 0 = none
	down      bool // the device is offline: every request fails
	rate      float64
	rng       *rand.Rand // used with rate: each request faults with this chance
	onRequest func()     // if set, runs before each request is sent

	cutFiles  int64    // if > 0, a file download's body fails after this many bytes
	cutUpload int64    // if > 0, a blob upload's body fails after this many bytes
	puts      []string // each blob upload: its Content-Range, or "whole"
	noRange   bool     // the atrium ignores Range requests (the header is removed)
	ranges    []string // the Range header of each file download that had one
}

// reset forgets counts and planned faults; down and rate stay.
func (f *faultNet) reset() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.n, f.dropReq, f.dropReply, f.cutReply = 0, 0, 0, 0
}

func (f *faultNet) requests() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.n
}

func (f *faultNet) RoundTrip(r *http.Request) (*http.Response, error) {
	f.mu.Lock()
	f.n++
	fault := ""
	switch {
	case f.down || f.n == f.dropReq:
		fault = "request"
	case f.n == f.dropReply:
		fault = "reply"
	case f.rate > 0 && f.rng.Float64() < f.rate:
		fault = []string{"request", "reply"}[f.rng.IntN(2)]
	}
	next, hook, cut, noRange := f.next, f.onRequest, f.cutFiles, f.noRange
	cutThis := f.n == f.cutReply
	if cutThis {
		cut = 3
	}
	file := strings.Contains(r.URL.Path, "/files/")
	if rg := r.Header.Get("Range"); rg != "" && file {
		f.ranges = append(f.ranges, rg)
	}
	f.mu.Unlock()
	if hook != nil {
		hook()
	}
	if noRange {
		r.Header.Del("Range")
	}
	if r.Method == http.MethodPut && strings.Contains(r.URL.Path, "/blobs/") {
		rg := r.Header.Get("Content-Range")
		if rg == "" {
			rg = "whole"
		}
		f.mu.Lock()
		f.puts = append(f.puts, rg)
		cutUp := f.cutUpload
		f.mu.Unlock()
		if cutUp > 0 && fault == "" {
			r = r.Clone(r.Context())
			r.Body = &cutBody{r.Body, cutUp}
		}
	}
	if fault == "request" {
		if r.Body != nil {
			r.Body.Close()
		}
		return nil, errDropped
	}
	res, err := next.RoundTrip(r)
	if fault == "reply" && err == nil {
		res.Body.Close()
		return nil, errDropped
	}
	if err == nil && cut > 0 && (file || cutThis) {
		res.Body = &cutBody{res.Body, cut}
	}
	return res, err
}

// cutBody lets left bytes through, then fails: a connection lost mid-file.
type cutBody struct {
	io.ReadCloser
	left int64
}

func (c *cutBody) Read(p []byte) (int, error) {
	if c.left <= 0 {
		return 0, errDropped
	}
	if int64(len(p)) > c.left {
		p = p[:c.left]
	}
	n, err := c.ReadCloser.Read(p)
	c.left -= int64(n)
	return n, err
}

// ---- crashes ----

type crashed struct{}

func noStops() {
	atomicfile.SetBeforeWrite(nil)
	atomicfile.SetBeforeChange(nil)
}

// writes counts this device's file writes, moves and removals, and if crashAt > 0 stops the
// device with a panic just before write number crashAt, as if the process
// had died there. Writes by the atrium (same process) are not counted.
func (d *device) writes(crashAt int) *atomic.Int64 {
	var n atomic.Int64
	prefix := d.root + string(filepath.Separator)
	stop := func(dst string) {
		if strings.HasPrefix(dst, prefix) && int(n.Add(1)) == crashAt {
			panic(crashed{})
		}
	}
	atomicfile.SetBeforeWrite(stop)
	atomicfile.SetBeforeChange(stop)
	d.t.Cleanup(noStops)
	return &n
}

// trySync runs one pass that may fail or crash. After a crash the device
// restarts. The crash hook is cleared afterwards; the network's counts and
// faults stay for the caller to read (see faultNet.reset).
func (d *device) trySync() (crashedNow bool, err error) {
	defer func() {
		noStops()
		if r := recover(); r != nil {
			if _, ok := r.(crashed); !ok {
				panic(r)
			}
			d.build()
			crashedNow = true
		}
	}()
	return false, d.e.Sync(context.Background())
}

// tryClear clears group id from the device only, like trySync: it may fail
// or crash, and after a crash the device restarts.
func (d *device) tryClear(id string) (crashedNow bool, err error) {
	defer func() {
		noStops()
		if r := recover(); r != nil {
			if _, ok := r.(crashed); !ok {
				panic(r)
			}
			d.build()
			crashedNow = true
		}
	}()
	return false, d.e.Clear(context.Background(), id)
}

// clearedHere lists the groups cleared from d (its base says so, and no copy
// is live there).
func (d *device) clearedHere(t *testing.T) map[string]bool {
	out := map[string]bool{}
	for _, id := range must(d.e.rec.baseIDs()) {
		if b := must(d.e.rec.base(id)); b.Cleared && !live(d.v, id) {
			out[id] = true
		}
	}
	return out
}

// ---- looking at the result ----

// tree is every file in the vault folder (outside .ids) by path, with its text.
func tree(t *testing.T, root string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(root, func(p string, de fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel := must(filepath.Rel(root, p))
		if de.IsDir() {
			if rel == ".ids" || de.Name() == ".deleted" { // a notebook's deleted pages stay on the device
				return fs.SkipDir
			}
			return nil
		}
		if strings.HasPrefix(de.Name(), atomicfile.TmpPrefix) {
			return nil
		}
		out[filepath.ToSlash(rel)] = string(must(os.ReadFile(p)))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func fingerprint(t *testing.T, a *atrium, devs []*device) string {
	s := fmt.Sprint(tree(t, a.v.Root()))
	for _, d := range devs {
		s += fmt.Sprint(tree(t, d.root))
	}
	return s
}

// settle syncs every device, with no faults and everyone online, until a
// whole round changes nothing, and fails if that takes too long or any note is
// still waiting. Then every machine must hold the same files, except groups
// cleared from a device, which the atrium must still hold (live or trashed).
func settle(t *testing.T, a *atrium, devs ...*device) {
	t.Helper()
	for _, d := range devs {
		d.net.reset()
		d.net.down, d.net.rate = false, 0
	}
	prev := ""
	for round := 0; ; round++ {
		if round == 15 {
			t.Fatal("the devices did not settle")
		}
		for _, d := range devs {
			d.sync(t)
		}
		cur := fingerprint(t, a, devs)
		if cur == prev {
			break
		}
		prev = cur
	}
	for i, d := range devs {
		if w := d.e.Status().Waiting; len(w) > 0 {
			t.Fatalf("device %d still has notes waiting: %+v", i+1, w)
		}
	}
	want := tree(t, a.v.Root())
	for i, d := range devs {
		// A group cleared from a device is on the atrium only.
		dwant := maps.Clone(want)
		for id := range d.clearedHere(t) {
			g, err := a.v.Get(id)
			if err != nil {
				if _, terr := a.v.Trashed(id); terr != nil {
					t.Fatalf("device %d cleared %s, which the atrium does not hold", i+1, id)
				}
				continue
			}
			for _, f := range allFiles(g) {
				delete(dwant, f.Path)
			}
		}
		if got := tree(t, d.root); !equal(got, dwant) {
			t.Fatalf("device %d differs from the atrium:\n device: %v\n atrium: %v", i+1, got, dwant)
		}
	}
	for p := range want {
		if strings.Contains(p, "(moving") {
			t.Fatalf("a spare name was left behind: %s", p)
		}
	}
}

func equal(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if w, ok := b[k]; !ok || w != v {
			return false
		}
	}
	return true
}

// everything is all the text a user could still find: the notes on every
// machine, live or in the trash, and every history version on every machine.
func everything(t *testing.T, vs ...*vault.Vault) string {
	t.Helper()
	var b strings.Builder
	for _, v := range vs {
		var ids []string
		for _, g := range must(v.List()) {
			if g.Note != nil {
				b.Write(must(os.ReadFile(filepath.Join(v.Root(), g.Note.Path))))
			}
			ids = append(ids, g.ID)
		}
		for _, tg := range must(v.ListTrash()) {
			if tg.Group.Note != nil {
				b.Write(must(os.ReadFile(filepath.Join(v.Root(), ".ids", "trash", tg.Group.ID, "files", path.Base(tg.Group.Note.Path)))))
			}
			ids = append(ids, tg.Group.ID)
		}
		cs, err := v.ListCandidates()
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range cs {
			if c.Group.Note != nil {
				b.Write(must(os.ReadFile(filepath.Join(v.Root(), ".ids", "recovery", c.Key, "files", c.Group.Note.Version))))
			}
		}
		for _, id := range ids { // read from disk: the vault shows only live notes' history
			vers, _ := filepath.Glob(filepath.Join(v.Root(), ".ids", "history", id, "*.gz"))
			for _, ver := range vers {
				zr := must(gzip.NewReader(bytes.NewReader(must(os.ReadFile(ver)))))
				b.Write(must(io.ReadAll(zr)))
			}
		}
	}
	return b.String()
}

// ---- small helpers the tests share ----

// must is for setup steps that never fail in a working test.
func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

func text(t *testing.T, v *vault.Vault, id string) string {
	t.Helper()
	b, _, err := v.ReadNote(id)
	if err != nil {
		t.Fatalf("read %s: %v", id, err)
	}
	return string(b)
}

func write(t *testing.T, v *vault.Vault, id, s string) {
	t.Helper()
	_, ver, err := v.ReadNote(id)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := v.WriteNote(id, []byte(s), ver); err != nil {
		t.Fatal(err)
	}
}

// onDisk writes a note's file behind the vault's back: an edit no scan has
// seen yet.
func onDisk(t *testing.T, v *vault.Vault, id, s string) {
	t.Helper()
	g := must(v.Get(id))
	if err := os.WriteFile(filepath.Join(v.Root(), g.Note.Path), []byte(s), 0o600); err != nil {
		t.Fatal(err)
	}
}

func noWaiting(t *testing.T, s Status) {
	t.Helper()
	if len(s.Waiting) != 0 {
		t.Fatalf("waiting: %+v", s.Waiting)
	}
}

// everyPoint runs every fault point and more random seeds (make test-full). A
// plain test run takes a sample of the points: the first, one in the
// middle and the last.
var everyPoint = os.Getenv("STYLI_TEST_FULL") != ""

func points(n int) (out []int) {
	step := 1
	if !everyPoint {
		step = max(1, (n+1)/2)
	}
	for k := 1; k < n; k += step {
		out = append(out, k)
	}
	if n > 0 {
		out = append(out, n)
	}
	return out
}
