package syncdev

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"styli/core/internal/devicekey"
	"styli/core/internal/devices"
	"styli/core/internal/pairing"
	"styli/core/internal/recovery"
	"styli/core/internal/syncsrv"
	"styli/core/internal/vault"
)

// The atrium is gone and a new one replaces it (see recovery and "Recovery" in
// docs/ATRIUM-HANDOVER.md): it starts from a backup, a device's folder or
// nothing, with a new key; one device confirms it; the others follow after a
// yes. Nothing a device holds may be lost.

// recAtrium is a new atrium in recovery mode.
type recAtrium struct {
	*atrium
	state *recovery.State
	pair  *pairing.Atrium
}

// recoverFrom starts a new atrium from the folder dir, as styli serve
// --recover does (see app.prepareRecovery): a device's own records set aside,
// a new key, a new epoch, the devices' versions chosen, and recovery mode.
func recoverFrom(t *testing.T, dir string) *recAtrium {
	t.Helper()
	must(SetAside(dir))
	v := must(vault.Open(dir))
	must(0, v.NewEpoch())
	must(0, v.Choose(vault.KeepDevices))
	must(0, v.StartRanges())
	must(v.SetSeqMirror(filepath.Join(t.TempDir(), "seq"))) // a new machine has no copy
	v.SetNotebooks(notebooksOn)
	v.SetHistoryWindow(0)
	must2(v.Rescan())
	devs := must(devices.Open(dir))
	key := must(devicekey.Load(t.TempDir()))
	state := must(recovery.Open(t.TempDir()))
	must(state.Begin(""))
	pair := pairing.NewAtrium(key.ID, devs)
	pair.SetRecovery(state.Pending, v.Epoch, state.Accept(devs))
	ln := must(net.Listen("tcp", "127.0.0.1:0"))
	s := syncsrv.NewServer(syncsrv.Deps{Vault: v, Logf: t.Logf, Version: "test", Pairing: pair, Recovery: state}, key, devs)
	go s.Serve(ln)
	t.Cleanup(func() { s.Shutdown(context.Background()) })
	return &recAtrium{&atrium{v, devs, key, ln.Addr().String()}, state, pair}
}

// confirmOn has d confirm n, the person at each end comparing the emoji, then
// follow it.
func (n *recAtrium) confirmOn(t *testing.T, d *device, name string) error {
	t.Helper()
	words := n.pair.Open().Words
	go func() {
		for range 200 {
			if n.pair.Status().Phase == pairing.Comparing {
				n.pair.Approve("")
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	id, err := pairing.ConfirmAtrium(ctx, n.addr, d.k, words, name, d.a.key.ID, d.known, func([]pairing.Symbol) bool { return true })
	if err != nil {
		return err
	}
	if id != n.key.ID {
		t.Fatal("confirmed another atrium")
	}
	d.follow(n)
	return nil
}

// follow points d's engine at n, as tapping Follow does.
func (d *device) follow(n *recAtrium) {
	d.e.Follow(syncsrv.ClientTLS(d.k, n.key.ID), n.addr, nil)
	d.a = n.atrium
	d.hook()
}

// offer is what d finds when it looks for a new atrium at n.
func (d *device) offer(n *recAtrium) (*recovery.Offer, error) {
	return recovery.Look(context.Background(), d.k, d.a.key.ID, []string{n.addr}, d.known, time.Time{})
}

// offline stops every device reaching the old atrium.
func offline(devs ...*device) {
	for _, d := range devs {
		d.net.down = true
	}
}

func online(devs ...*device) {
	for _, d := range devs {
		d.net.down = false
	}
}

// recWorld is two devices that have synced Plan.md with an atrium that lists
// its ranges, as every atrium now does.
func recWorld(t *testing.T) *world {
	t.Helper()
	w := newWorld(t)
	must(0, w.a.v.StartRanges())
	plan(w)
	settle(t, w.a, w.devices()...)
	if len(w.d1.known) != 2 || len(w.d2.known) != 2 {
		t.Fatalf("the devices did not get the device list: %v / %v", w.d1.known, w.d2.known)
	}
	return w
}

func TestRecoverFromABackup(t *testing.T) {
	w := recWorld(t)
	dir := w.a.backup(t)
	write(t, w.d1.v, w.id, "line one\nlost with the atrium\n")
	w.d1.sync(t) // only the atrium that dies has it, and d1

	offline(w.d1, w.d2)
	// Apart, each device goes on: the same note on both, and a new one.
	write(t, w.d1.v, w.id, "line one\nlost with the atrium\nmore on the tablet\n")
	write(t, w.d2.v, w.id, "line one\non the laptop\n")
	made := must(w.d2.v.CreateNote("Made apart.md", []byte("made while the atrium was gone"))).ID

	n := recoverFrom(t, dir)
	online(w.d1, w.d2)
	if err := n.confirmOn(t, w.d1, "Tablet"); err != nil {
		t.Fatal(err)
	}
	if n.state.Pending() {
		t.Fatal("still waiting to be confirmed")
	}
	w.d1.sync(t)

	// The laptop was away during all that. It finds the new atrium and the
	// tablet's word for it, and follows only now.
	o, err := w.d2.offer(n)
	if err != nil {
		t.Fatal(err)
	}
	if o.By != "Test device" || o.ByID != w.d1.k.ID || o.Atrium != n.key.ID {
		t.Fatalf("offer: %+v", o)
	}
	w.d2.follow(n)
	settle(t, n.atrium, w.d1, w.d2)

	all := everything(t, n.v, w.d1.v, w.d2.v)
	for _, s := range []string{"lost with the atrium", "more on the tablet", "on the laptop", "made while the atrium was gone"} {
		if !strings.Contains(all, s) {
			t.Fatalf("%q was lost", s)
		}
	}
	files := tree(t, n.v.Root())
	contains(t, files, "Plan.md", "more on the tablet", "on the laptop")
	// A note keeps its ID through it all (paths and links name it).
	if _, err := n.v.Get(w.id); err != nil {
		t.Fatalf("Plan.md has another ID on the new atrium: %v", err)
	}
	if _, err := n.v.Get(made); err != nil {
		t.Fatalf("the note made apart has another ID on the new atrium: %v", err)
	}
}

func TestRecoverFromNothing(t *testing.T) {
	w := recWorld(t)
	must(w.d1.v.CreateNote("Work/Kept.md", []byte("kept")))
	settle(t, w.a, w.devices()...)
	offline(w.d1, w.d2)
	write(t, w.d2.v, w.id, "line one\nwritten apart\n")

	n := recoverFrom(t, t.TempDir())
	online(w.d1, w.d2)
	if err := n.confirmOn(t, w.d2, "Laptop"); err != nil {
		t.Fatal(err)
	}
	if _, err := w.d1.offer(n); err != nil {
		t.Fatal(err)
	}
	w.d1.follow(n)
	settle(t, n.atrium, w.d1, w.d2)
	files := tree(t, n.v.Root())
	has(t, files, "Work/Kept.md", "kept")
	has(t, files, "Plan.md", "line one\nwritten apart\n")
	for _, g := range must(w.d1.v.List()) {
		if _, err := n.v.Get(g.ID); err != nil {
			t.Fatalf("%s came back with another ID", firstPath(g))
		}
	}
	if !n.devs.Trusted(w.d1.k.ID) || !n.devs.Trusted(w.d2.k.ID) {
		t.Fatal("the new atrium does not know both devices")
	}
}

func TestRecoverFromADevicesFolder(t *testing.T) {
	w := recWorld(t)
	write(t, w.d2.v, w.id, "line one\nfrom the laptop\n")
	offline(w.d1, w.d2)
	write(t, w.d1.v, w.id, "line one\nfrom the tablet\n")

	// The new atrium starts from a copy of the tablet's folder (on Full sync).
	dir := t.TempDir()
	must(0, os.CopyFS(dir, os.DirFS(w.d1.root)))
	n := recoverFrom(t, dir)
	if _, err := os.Stat(filepath.Join(dir, ".ids", "sync", "state")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("the device's own sync records were not set aside")
	}
	online(w.d1, w.d2)
	if err := n.confirmOn(t, w.d1, "Tablet"); err != nil {
		t.Fatal(err)
	}
	w.d2.follow(n) // after a yes; the offer is checked in the other tests
	settle(t, n.atrium, w.d1, w.d2)
	contains(t, tree(t, n.v.Root()), "Plan.md", "from the tablet", "from the laptop")
}

func TestRecoveryReportListsWhatNoDeviceHeld(t *testing.T) {
	w := recWorld(t)
	w.d2.e.OnlineOnly = map[string]bool{KindMarkdown: true}
	kept := must(w.d1.v.CreateNote("Kept.md", []byte("kept"))).ID
	lost := must(w.d1.v.CreateNote("Only there.md", []byte("only on the atrium"))).ID
	w.d1.sync(t)
	w.d2.sync(t)
	must(0, w.d1.e.Clear(context.Background(), kept)) // still in the tablet's trash
	must(0, w.d1.e.Clear(context.Background(), lost))
	must(0, w.d1.v.DeleteForever(lost)) // now only the atrium holds it
	w.d1.sync(t)
	if !cleared(t, w.d2, lost) || !cleared(t, w.d2, kept) {
		t.Fatal("the laptop holds them; it should only know of them")
	}
	offline(w.d1, w.d2)

	n := recoverFrom(t, t.TempDir())
	online(w.d1, w.d2)
	if err := n.confirmOn(t, w.d1, "Tablet"); err != nil {
		t.Fatal(err)
	}
	w.d2.follow(n)
	for range 3 {
		w.d1.sync(t)
		w.d2.sync(t)
	}
	holds := func(id string) bool { _, err := n.v.Get(id); return err == nil }
	r := n.state.Report(holds, recovery.FromDevices(n.devs.List()))
	if len(r.Devices) != 2 || len(r.Waiting) != 0 {
		t.Fatalf("reported: %+v, waiting: %+v", r.Devices, r.Waiting)
	}
	if len(r.Missing) != 1 || r.Missing[0].ID != lost || r.Missing[0].Path != "Only there.md" {
		t.Fatalf("missing: %+v", r.Missing)
	}
	if !holds(kept) {
		t.Fatal("the note in the tablet's trash did not come back")
	}
}

func TestForgedConfirmationIsNotFollowed(t *testing.T) {
	w := recWorld(t)
	offline(w.d1, w.d2)
	// Someone starts an atrium and confirms it with a device of their own.
	n := recoverFrom(t, t.TempDir())
	stranger := &device{t: t, a: w.a, root: t.TempDir(), k: must(devicekey.Load(t.TempDir())), net: &faultNet{}}
	stranger.build()
	if err := n.confirmOn(t, stranger, "Tablet"); err != nil {
		t.Fatal(err)
	}
	// The laptop cannot even fetch its statement (its key is unknown there),
	// and would not believe it.
	if o, err := w.d2.offer(n); !errors.Is(err, recovery.ErrNoneFound) {
		t.Fatalf("offered %+v (%v)", o, err)
	}
	// Even if that atrium let anyone in, the signer is no device it knows.
	must(0, n.devs.Add(w.d2.k.ID, "Laptop"))
	if o, err := w.d2.offer(n); !errors.Is(err, recovery.ErrUnknownSigner) {
		t.Fatalf("offered %+v (%v)", o, err)
	}
}

func TestRemovedDevicesConfirmationIsNotFollowed(t *testing.T) {
	w := recWorld(t)
	must(0, w.a.devs.Revoke(w.d1.k.ID)) // the tablet was stolen and removed
	w.d2.sync(t)                        // the laptop's list says so
	offline(w.d1, w.d2)

	n := recoverFrom(t, t.TempDir())
	online(w.d1, w.d2)
	// The stolen tablet's own list does not know it was removed, so it can
	// confirm an atrium of the thief's...
	if err := n.confirmOn(t, w.d1, "Tablet"); err != nil {
		t.Fatal(err)
	}
	// ...but the laptop does not follow it.
	if o, err := w.d2.offer(n); !errors.Is(err, recovery.ErrRevokedSigner) {
		t.Fatalf("offered %+v (%v)", o, err)
	}
	// And a device that knows it was removed cannot confirm at all.
	w.d1.known = w.d2.known
	m := recoverFrom(t, t.TempDir())
	if err := m.confirmOn(t, w.d1, "Tablet"); !errors.Is(err, pairing.ErrRevokedKey) {
		t.Fatalf("a removed device confirmed: %v", err)
	}
}
