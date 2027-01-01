package syncdev

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"styli/core/internal/devicekey"
	"styli/core/internal/devices"
	"styli/core/internal/handover"
	"styli/core/internal/recovery"
	"styli/core/internal/settings"
	"styli/core/internal/syncsrv"
	"styli/core/internal/vault"
)

// The atrium moves to another machine while it still works (see handover and
// "Handover" in docs/ATRIUM-HANDOVER.md): the person picks a paired device, the
// old atrium freezes, the device copies the vault and starts as the atrium,
// and every device follows by itself. Nothing may be lost.

// hoAtrium is an atrium that can move.
type hoAtrium struct {
	*atrium
	cfg   string // its config folder
	state *handover.State
	srv   *syncsrv.Server
}

func newHoAtrium(t *testing.T) *hoAtrium {
	t.Helper()
	root, cfg := t.TempDir(), t.TempDir()
	v := must(vault.Open(root))
	v.SetNotebooks(notebooksOn)
	v.SetHistoryWindow(0)
	must(0, v.StartRanges())
	must(v.SetSeqMirror(filepath.Join(cfg, "seq")))
	devs := must(devices.Open(root))
	key := must(devicekey.Load(t.TempDir()))
	return serveHo(t, &atrium{v: v, devs: devs, key: key}, cfg, must(net.Listen("tcp", "127.0.0.1:0")))
}

// serveHo serves a on ln with handover, its record in cfg.
func serveHo(t *testing.T, a *atrium, cfg string, ln net.Listener) *hoAtrium {
	t.Helper()
	state := must(handover.Open(cfg))
	src := &handover.Source{State: state, VaultRoot: a.v.Root(), Key: a.key, Epoch: a.v.Epoch, Seq: a.v.Seq,
		Name: func() string { return "Old atrium" },
		Extra: func() (map[string]string, error) {
			return map[string]string{handover.SeqFile: filepath.Join(cfg, "seq")}, nil
		}}
	s := syncsrv.NewServer(syncsrv.Deps{Vault: a.v, Logf: t.Logf, Version: "test", Handover: state, HandoverSource: src}, a.key, a.devs)
	go s.Serve(ln)
	t.Cleanup(func() { s.Shutdown(context.Background()) })
	a.addr = ln.Addr().String()
	return &hoAtrium{a, cfg, state, s}
}

// hoWorld is an atrium that can move, a laptop it moves to and a tablet.
type hoWorld struct {
	*world
	old    *hoAtrium
	ln     net.Listener // where the laptop will serve as the atrium
	cfg    string       // the laptop's config folder
	copier *handover.Copier
	moved  *hoAtrium // once it has
}

func newHoWorld(t *testing.T) *hoWorld {
	t.Helper()
	old := newHoAtrium(t)
	w := &hoWorld{world: &world{t: t, a: old.atrium}, old: old, cfg: t.TempDir(), ln: must(net.Listen("tcp", "127.0.0.1:0"))}
	t.Cleanup(func() { w.ln.Close() })
	w.d1 = old.deviceWith(t, nil)
	w.d2 = old.deviceWith(t, nil)
	for _, d := range w.devices() {
		w.wire(d)
	}
	w.d1.e.SetCanHost()
	plan(w.world)
	settle(t, w.a, w.devices()...)
	w.copier = &handover.Copier{Do: w.d1.e.Request, VaultRoot: w.d1.root, Dir: filepath.Join(w.cfg, "handover"), ID: w.d1.k.ID, Logf: t.Logf,
		Addrs: func() []string { return []string{w.ln.Addr().String()} }}
	return w
}

// wire has d follow a handover as the app does: the statement must be signed
// by the atrium d follows now.
func (w *hoWorld) wire(d *device) {
	d.e.ID = d.k.ID
	d.e.OnHandover = func(st recovery.Statement) (*tls.Config, string, []string, error) {
		link, err := recovery.HandoverLink(&settings.AtriumLink{ID: d.a.key.ID, Addr: d.a.addr}, st)
		if err != nil {
			return nil, "", nil, err
		}
		if w.moved != nil && link.ID == w.moved.key.ID {
			d.a = w.moved.atrium
		}
		return syncsrv.ClientTLS(d.k, link.ID), link.Addr, link.Addrs, nil
	}
}

// begin moves the atrium to the laptop, as the person does on its page.
func (w *hoWorld) begin() {
	w.t.Helper()
	must(0, w.old.state.Begin(w.d1.k.ID, "Laptop", "Home server", "Work laptop"))
	w.allow(true)
}

// allow answers on the laptop the question whether the atrium may move to it.
func (w *hoWorld) allow(yes bool) {
	w.t.Helper()
	w.copier.Asked(w.old.key.ID, w.old.state.Info())
	q, _ := w.copier.Question()
	if q == nil {
		w.t.Fatal("the laptop asks nothing")
	}
	must(0, handover.Answer(w.copier.Dir, *q, yes))
}

// copyAll is the laptop copying the vault, up to the signed statement.
func (w *hoWorld) copyAll() recovery.Statement {
	w.t.Helper()
	return must(w.copier.Run(context.Background()))
}

// takeOver is the laptop starting again as the atrium, as app.Run does after
// a handover: its sync records aside, the copy put in place, the statement
// kept to show devices that find it first.
func (w *hoWorld) takeOver() *hoAtrium {
	t := w.t
	t.Helper()
	must(SetAside(w.d1.root))
	st := must(handover.Finish(w.copier.Dir, w.d1.root, w.cfg))
	if st == nil {
		t.Fatal("no copy was ready")
	}
	v := must(vault.Open(w.d1.root))
	v.SetNotebooks(notebooksOn)
	v.SetHistoryWindow(0)
	if restored := must(v.SetSeqMirror(filepath.Join(w.cfg, "seq"))); restored {
		t.Fatal("the new atrium's change counter looked restored from a backup")
	}
	must2(v.Rescan())
	devs := must(devices.Open(w.d1.root))
	n := serveHo(t, &atrium{v: v, devs: devs, key: w.d1.k}, w.cfg, w.ln)
	must(0, n.state.SetArrived(*st))
	must(0, handover.Clear(w.copier.Dir))
	w.moved = n
	return n
}

func TestHandover(t *testing.T) {
	w := newHoWorld(t)
	if _, ok := w.old.state.Hosts()[w.d1.k.ID]; !ok {
		t.Fatal("the laptop did not say it can be the atrium")
	}
	if _, ok := w.old.state.Hosts()[w.d2.k.ID]; ok {
		t.Fatal("the tablet was offered as an atrium")
	}
	w.begin()

	// The tablet's changes wait while the atrium moves; nothing is lost.
	write(t, w.d2.v, w.id, "line one\nfrom the tablet while it moved\n")
	if err := w.d2.e.Sync(context.Background()); !errors.Is(err, ErrMoving) {
		t.Fatalf("the tablet synced while the atrium moved: %v", err)
	}
	if h := w.d2.e.Status().Handover; h == nil || h.Phase != handover.Moving || h.ToName != "Laptop" {
		t.Fatalf("the tablet's status: %+v", h)
	}
	// The laptop sends its own changes before it copies.
	other := must(w.d1.v.CreateNote("Laptop.md", []byte("written on the laptop\n"))).ID
	w.d1.sync(t)
	if text(t, w.old.v, other) != "written on the laptop\n" {
		t.Fatal("the laptop's change did not reach the old atrium")
	}

	st := w.copyAll()
	if _, err := recovery.VerifyHandover(st, w.old.key.ID, w.d1.k.ID, time.Time{}); err != nil {
		t.Fatalf("the statement: %v", err)
	}
	if w.old.state.Info().Phase != handover.Moved {
		t.Fatal("the old atrium does not say it moved")
	}
	// The old atrium now answers only where it went.
	if _, err := w.d2.e.Request(context.Background(), http.MethodGet, "/sync/v1/changes?since=0", nil, 0); code(err) != "moved" {
		t.Fatalf("the old atrium still answers: %v", err)
	}

	n := w.takeOver()
	// The tablet follows by itself, and sends what it wrote meanwhile.
	s := w.d2.sync(t)
	if s.Atrium != n.addr || w.d2.a != n.atrium {
		t.Fatalf("the tablet syncs with %s, not the new atrium at %s", s.Atrium, n.addr)
	}
	noWaiting(t, s)
	if got := text(t, n.v, w.id); got != "line one\nfrom the tablet while it moved\n" {
		t.Fatalf("the new atrium holds %q", got)
	}
	if text(t, n.v, other) != "written on the laptop\n" {
		t.Fatal("the laptop's note is not on the new atrium")
	}
	if n.v.Epoch() != w.old.v.Epoch() {
		t.Fatal("the epoch changed: every device would do a full check")
	}
	if _, ok := w.old.state.Followers()[w.d2.k.ID]; !ok {
		t.Fatal("the old atrium does not list the tablet as followed")
	}
	// The tablet's devices list still holds both, and it can pair no stranger.
	if len(w.d2.known) != 2 {
		t.Fatalf("the tablet's device list: %v", w.d2.known)
	}
}

// A device that was off for the whole move finds only the new atrium: the old
// one is gone by then. It checks the statement there and follows by itself.
func TestHandoverDeviceOfflineThroughout(t *testing.T) {
	w := newHoWorld(t)
	offline(w.d2)
	write(t, w.d2.v, w.id, "line one\nwritten offline\n")
	w.begin()
	w.d1.sync(t)
	w.copyAll()
	w.old.srv.Shutdown(context.Background()) // the old machine is switched off
	n := w.takeOver()

	online(w.d2)
	if err := w.d2.e.Sync(context.Background()); err == nil {
		t.Fatal("synced with an atrium that is gone")
	}
	o, err := recovery.Look(context.Background(), w.d2.k, w.old.key.ID, []string{n.addr}, w.d2.known, time.Time{})
	if err != nil || !o.Handover || o.Atrium != n.key.ID {
		t.Fatalf("found %+v (%v)", o, err)
	}
	link := recovery.FollowLink(&settings.AtriumLink{ID: w.old.key.ID, Addr: w.old.addr}, *o)
	w.d2.e.Follow(syncsrv.ClientTLS(w.d2.k, link.ID), link.Addr, link.Addrs)
	w.d2.a = n.atrium
	noWaiting(t, w.d2.sync(t))
	if got := text(t, n.v, w.id); got != "line one\nwritten offline\n" {
		t.Fatalf("the new atrium holds %q", got)
	}
}

// A copy cut off halfway goes on from where it stopped: what was copied and
// checked is not fetched again.
func TestHandoverCopyCutHalfway(t *testing.T) {
	w := newHoWorld(t)
	for i := range 5 {
		must(w.old.v.CreateNote("Extra "+string(rune('a'+i))+".md", []byte(strings.Repeat("only on the atrium\n", 50))))
	}
	w.begin()
	w.d1.sync(t)
	var mu sync.Mutex
	var fetched []string
	cut := 3
	w.copier.Do = func(ctx context.Context, method, path string, body io.Reader, size int64) (*http.Response, error) {
		if strings.HasPrefix(path, handover.FilePath) {
			mu.Lock()
			fetched = append(fetched, path)
			n := len(fetched)
			mu.Unlock()
			if n == cut {
				return nil, errDropped
			}
		}
		return w.d1.e.Request(ctx, method, path, body, size)
	}
	if _, err := w.copier.Run(context.Background()); err == nil {
		t.Fatal("the copy went through a cut connection")
	}
	first := append([]string(nil), fetched[:cut-1]...)
	fetched = nil
	cut = -1
	w.copyAll()
	for _, p := range first {
		for _, q := range fetched {
			if p == q {
				t.Fatalf("%s was fetched again", p)
			}
		}
	}
	n := w.takeOver()
	for _, g := range must(w.old.v.List()) {
		if text(t, n.v, g.ID) != text(t, w.old.v, g.ID) {
			t.Fatalf("%s differs on the new atrium", g.ID)
		}
	}
}

// A file that changes on the atrium while it is copied (edited on its disk)
// is copied again before the statement is signed.
func TestHandoverFileChangedDuringCopy(t *testing.T) {
	w := newHoWorld(t)
	w.begin()
	w.d1.sync(t)
	once := sync.Once{}
	w.copier.Do = func(ctx context.Context, method, path string, body io.Reader, size int64) (*http.Response, error) {
		res, err := w.d1.e.Request(ctx, method, path, body, size)
		if path == handover.ManifestPath {
			once.Do(func() { onDisk(t, w.old.v, w.id, "line one\nedited on the atrium's disk\n") })
		}
		return res, err
	}
	w.copyAll()
	n := w.takeOver()
	if got := text(t, n.v, w.id); got != "line one\nedited on the atrium's disk\n" {
		t.Fatalf("the new atrium holds %q", got)
	}
}

// Only the atrium a device follows can sign it over: a statement signed by
// any other key is not followed, and the device stays where it is.
func TestForgedHandoverIsNotFollowed(t *testing.T) {
	w := newHoWorld(t)
	stranger := must(devicekey.Load(t.TempDir()))
	forged := must(recovery.Sign(stranger, recovery.Body{Kind: recovery.KindHandover, Atrium: stranger.ID, Addrs: []string{"127.0.0.1:1"}}))
	w.begin()
	must(0, w.old.state.StartCopy(w.d1.k.ID))
	must(0, w.old.state.Done(w.d1.k.ID, forged))
	if err := w.d2.e.Sync(context.Background()); !errors.Is(err, ErrMoving) {
		t.Fatalf("sync: %v", err)
	}
	if s := w.d2.e.Status(); s.Atrium != w.old.addr {
		t.Fatalf("followed a forged handover to %s", s.Atrium)
	}
	// Nor is a statement of the right kind by a device of the atrium.
	byDevice := must(recovery.Sign(w.d1.k, recovery.Body{Kind: recovery.KindHandover, Atrium: stranger.ID, Addrs: []string{"127.0.0.1:1"}, At: time.Now()}))
	if _, err := recovery.HandoverLink(&settings.AtriumLink{ID: w.old.key.ID}, byDevice); !errors.Is(err, recovery.ErrNotFromMyAtrium) {
		t.Fatalf("a device signed the atrium over: %v", err)
	}
}

// Stopping a move before the statement is signed leaves the atrium as it was:
// the tablet sends what waited.
func TestHandoverCancelled(t *testing.T) {
	w := newHoWorld(t)
	w.begin()
	write(t, w.d2.v, w.id, "line one\nwaited for the move\n")
	if err := w.d2.e.Sync(context.Background()); !errors.Is(err, ErrMoving) {
		t.Fatalf("sync: %v", err)
	}
	must(0, w.old.state.Cancel())
	noWaiting(t, w.d2.sync(t))
	if got := text(t, w.old.v, w.id); got != "line one\nwaited for the move\n" {
		t.Fatalf("the atrium holds %q", got)
	}
	if w.d2.e.Status().Handover != nil {
		t.Fatal("the tablet still says the atrium is moving")
	}
	if _, err := os.Stat(filepath.Join(w.copier.Dir, "ready")); err == nil {
		t.Fatal("a copy is waiting")
	}
}

// code is the atrium's error code in err, if it refused.
func code(err error) string {
	var e *apiError
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

// The laptop's person says no: nothing is copied, and the atrium takes changes again.
func TestHandoverDeclined(t *testing.T) {
	w := newHoWorld(t)
	must(0, w.old.state.Begin(w.d1.k.ID, "Laptop", "Home server", ""))
	if _, err := w.copier.Run(context.Background()); !errors.Is(err, handover.ErrNotAllowed) {
		t.Fatalf("copied before anyone agreed: %v", err)
	}
	// Another device can't answer for it.
	other := &handover.Copier{Do: w.d2.e.Request}
	if err := other.Declined(context.Background()); err == nil || w.old.state.Info().Phase != handover.Moving {
		t.Fatalf("the tablet stopped the laptop's move: %v", err)
	}
	w.allow(false)
	if _, err := w.copier.Run(context.Background()); !errors.Is(err, handover.ErrNotAllowed) {
		t.Fatalf("copied after a no: %v", err)
	}
	must(0, w.copier.Declined(context.Background()))
	if w.old.state.Frozen() {
		t.Fatal("the atrium is still frozen after a no")
	}
	write(t, w.d2.v, w.id, "line one\nafter the no\n")
	w.d2.sync(t)
}
