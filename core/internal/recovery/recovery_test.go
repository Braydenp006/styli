package recovery

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"styli/core/internal/devicekey"
	"styli/core/internal/devices"
	"styli/core/internal/settings"
)

func newKey(t *testing.T) *devicekey.Key {
	t.Helper()
	k, err := devicekey.Load(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func body(atrium string) Body {
	return Body{Kind: KindRecovery, Atrium: atrium, Addrs: []string{"192.168.2.10:7879"}, Epoch: "abc", ByName: "Tablet", At: time.Now()}
}

func TestStatementChecks(t *testing.T) {
	tablet, laptop, stranger, atrium := newKey(t), newKey(t), newKey(t), newKey(t)
	known := []KnownDevice{{ID: tablet.ID, Name: "Tablet"}, {ID: laptop.ID, Name: "Laptop", Revoked: true}}

	st, err := Sign(tablet, body(atrium.ID))
	if err != nil {
		t.Fatal(err)
	}
	b, err := Verify(st, atrium.ID, known, time.Time{})
	if err != nil {
		t.Fatalf("a statement from a known device: %v", err)
	}
	if b.By != tablet.ID || b.ByName != "Tablet" {
		t.Fatalf("signed by %q (%q)", b.By, b.ByName)
	}

	// It survives being sent as JSON.
	js, _ := json.Marshal(st)
	var back Statement
	if err := json.Unmarshal(js, &back); err != nil {
		t.Fatal(err)
	}
	if _, err := Verify(back, atrium.ID, known, time.Time{}); err != nil {
		t.Fatalf("after JSON: %v", err)
	}

	if _, err := Verify(st, newKey(t).ID, known, time.Time{}); !errors.Is(err, ErrOtherAtrium) {
		t.Fatalf("a statement about another atrium: %v", err)
	}
	if _, err := Verify(st, atrium.ID, nil, time.Time{}); !errors.Is(err, ErrUnknownSigner) {
		t.Fatalf("with no device list: %v", err)
	}

	fromStranger, _ := Sign(stranger, body(atrium.ID))
	if _, err := Verify(fromStranger, atrium.ID, known, time.Time{}); !errors.Is(err, ErrUnknownSigner) {
		t.Fatalf("a statement from an unknown device: %v", err)
	}

	fromRevoked, _ := Sign(laptop, body(atrium.ID))
	if _, err := Verify(fromRevoked, atrium.ID, known, time.Time{}); !errors.Is(err, ErrRevokedSigner) {
		t.Fatalf("a statement from a revoked device: %v", err)
	}
}

func TestForgedStatements(t *testing.T) {
	tablet, stranger, atrium := newKey(t), newKey(t), newKey(t)
	known := []KnownDevice{{ID: tablet.ID, Name: "Tablet"}}
	st, _ := Sign(tablet, body(atrium.ID))

	// The body changed after signing: another atrium put in.
	other := newKey(t)
	var b Body
	json.Unmarshal(st.Body, &b)
	b.Atrium = other.ID
	changed := st
	changed.Body, _ = json.Marshal(b)
	if _, err := Verify(changed, other.ID, known, time.Time{}); !errors.Is(err, ErrBadSignature) {
		t.Fatalf("a changed body: %v", err)
	}

	// A stranger signs, claiming to be the tablet.
	forged, _ := Sign(stranger, body(atrium.ID))
	var fb Body
	json.Unmarshal(forged.Body, &fb)
	fb.By = tablet.ID
	forged.Body, _ = json.Marshal(fb)
	if _, err := Verify(forged, atrium.ID, known, time.Time{}); !errors.Is(err, ErrBadStatement) {
		t.Fatalf("a stranger's key claiming a known ID: %v", err)
	}
	// ...or puts the tablet's key beside its own signature.
	withKey, _ := Sign(stranger, body(atrium.ID))
	withKey.Key = st.Key
	var wb Body
	json.Unmarshal(withKey.Body, &wb)
	wb.By = tablet.ID
	withKey.Body, _ = json.Marshal(wb)
	if _, err := Verify(withKey, atrium.ID, known, time.Time{}); !errors.Is(err, ErrBadSignature) {
		t.Fatalf("a known key with a stranger's signature: %v", err)
	}

	// Damaged or incomplete.
	for name, s := range map[string]Statement{
		"no signature": {Body: st.Body, Key: st.Key},
		"no key":       {Body: st.Body, Sig: st.Sig},
		"not JSON":     {Body: []byte("hello"), Key: st.Key, Sig: st.Sig},
		"garbage key":  {Body: st.Body, Key: []byte("nope"), Sig: st.Sig},
	} {
		if _, err := Verify(s, atrium.ID, known, time.Time{}); err == nil {
			t.Errorf("%s: believed", name)
		}
	}
	var kb Body
	json.Unmarshal(st.Body, &kb)
	kb.Kind = "handover"
	wrongKind, _ := Sign(tablet, kb)
	if _, err := Verify(wrongKind, atrium.ID, known, time.Time{}); !errors.Is(err, ErrBadStatement) {
		t.Fatalf("another kind of statement: %v", err)
	}
}

func TestKnownList(t *testing.T) {
	dir := t.TempDir()
	if l, err := LoadKnown(dir); err != nil || l != nil {
		t.Fatalf("no list yet: %v %v", l, err)
	}
	a, b := newKey(t), newKey(t)
	list := []KnownDevice{{ID: a.ID, Name: "Tablet"}, {ID: b.ID, Name: "Laptop", Revoked: true}}
	if err := SaveKnown(dir, list); err != nil {
		t.Fatal(err)
	}
	got, err := LoadKnown(dir)
	if err != nil || len(got) != 2 || !Revoked(got, b.ID) || Revoked(got, a.ID) {
		t.Fatalf("read back: %+v %v", got, err)
	}
	if err := SaveKnown(dir, []KnownDevice{{ID: "not an id", Name: "x"}}); err == nil {
		t.Fatal("a bad ID was saved")
	}
	os.WriteFile(filepath.Join(dir, KnownFile), []byte("{"), 0o600)
	if _, err := LoadKnown(dir); err == nil {
		t.Fatal("a damaged list read as fine")
	}
}

func TestRecoveryStateAndReport(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if s.Started() || s.Pending() {
		t.Fatal("a new atrium is not recovering")
	}
	if err := s.Confirm(Statement{}); !errors.Is(err, ErrNotRecovering) {
		t.Fatalf("confirmed without recovering: %v", err)
	}
	if ok, err := s.Begin("former"); !ok || err != nil {
		t.Fatalf("begin: %v %v", ok, err)
	}
	if ok, _ := s.Begin("other"); ok || s.Former() != "former" {
		t.Fatal("a second begin changed something")
	}
	if err := s.AddReport(newKey(t).ID, "Tablet", nil); !errors.Is(err, ErrNotRecovering) {
		t.Fatalf("a report before the atrium is confirmed: %v", err)
	}

	tablet, laptop, atrium := newKey(t), newKey(t), newKey(t)
	st, _ := Sign(tablet, body(atrium.ID))
	if err := s.Confirm(st); err != nil {
		t.Fatal(err)
	}
	// It comes back the same after a restart.
	s, err = Open(dir)
	if err != nil || s.Pending() || !s.Started() || s.Statement() == nil {
		t.Fatalf("after reopening: %v", err)
	}

	n1 := KnownNote{ID: "aaaaaaaaaaaaaaaaaaaaaaaaaa", Path: "b/Lost.md"}
	n2 := KnownNote{ID: "bbbbbbbbbbbbbbbbbbbbbbbbbb", Path: "a/Here.md"}
	if err := s.AddReport(tablet.ID, "Tablet", []KnownNote{n1, n2}); err != nil {
		t.Fatal(err)
	}
	paired := []KnownDevice{{ID: tablet.ID, Name: "Tablet"}, {ID: laptop.ID, Name: "Laptop"}}
	has := func(id string) bool { return id == n2.ID }
	r := s.Report(has, paired)
	if !r.Open || r.By != "Tablet" || len(r.Devices) != 1 || len(r.Waiting) != 1 || r.Waiting[0].ID != laptop.ID {
		t.Fatalf("report: %+v", r)
	}
	if len(r.Missing) != 1 || r.Missing[0] != n1 {
		t.Fatalf("missing: %+v", r.Missing)
	}
	// The note turns up (another device sent it): no longer missing.
	if r := s.Report(func(string) bool { return true }, paired); len(r.Missing) != 0 {
		t.Fatalf("missing once there: %+v", r.Missing)
	}
	if err := s.CloseReport(); err != nil {
		t.Fatal(err)
	}
	if err := s.AddReport(laptop.ID, "Laptop", nil); !errors.Is(err, ErrReportClosed) {
		t.Fatalf("a report after closing: %v", err)
	}
	if r := s.Report(has, paired); r.Open || r.Closed == nil || len(r.Missing) != 1 {
		t.Fatalf("closed report: %+v", r)
	}
}

func TestAcceptTakesTheDeviceList(t *testing.T) {
	root := t.TempDir()
	devs, err := devices.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	former, kept, gone, tablet, atrium := newKey(t), newKey(t), newKey(t), newKey(t), newKey(t)
	// A backup that still lists this machine's old key as a device.
	if err := devs.Add(former.ID, "Old desktop"); err != nil {
		t.Fatal(err)
	}
	s, _ := Open(t.TempDir())
	s.Begin(former.ID)
	st, _ := Sign(tablet, body(atrium.ID))
	list := []KnownDevice{{ID: kept.ID, Name: "Phone"}, {ID: gone.ID, Name: "Lost laptop", Revoked: true}, {ID: tablet.ID, Name: "Tablet"}}
	if err := s.Accept(devs)(tablet.ID, "Tablet", st, list); err != nil {
		t.Fatal(err)
	}
	if !devs.Trusted(tablet.ID) || !devs.Trusted(kept.ID) {
		t.Fatal("the devices in the kept list are not trusted")
	}
	if devs.Trusted(gone.ID) {
		t.Fatal("a device revoked in the kept list is trusted")
	}
	if devs.Trusted(former.ID) {
		t.Fatal("this machine's old device key is still trusted")
	}
	if s.Pending() {
		t.Fatal("still waiting to be confirmed")
	}
}

func TestFollowLink(t *testing.T) {
	old := &settings.AtriumLink{ID: "old", Addr: "10.0.0.1:7879", Addrs: []string{"home.example:7879"}, PairedAt: time.Unix(100, 0)}
	o := Offer{Atrium: "new", Addr: "10.0.0.2:7879", Addrs: []string{"10.0.0.2:7879", "bad address", "vpn.example:7879"}}
	got := FollowLink(old, o)
	if got.ID != "new" || got.Addr != "10.0.0.2:7879" || !got.PairedAt.Equal(old.PairedAt) {
		t.Fatalf("link: %+v", got)
	}
	want := map[string]bool{"home.example:7879": true, "10.0.0.2:7879": true, "vpn.example:7879": true}
	if len(got.Addrs) != len(want) {
		t.Fatalf("addrs: %v", got.Addrs)
	}
	for _, a := range got.Addrs {
		if !want[a] {
			t.Fatalf("addrs: %v", got.Addrs)
		}
	}
	if old.ID != "old" || len(old.Addrs) != 1 {
		t.Fatal("the old link was changed in place")
	}
}
