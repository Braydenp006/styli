package syncsrv

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"styli/core/internal/devicekey"
	"styli/core/internal/devices"
	"styli/core/internal/pairing"
	"styli/core/internal/vault"
)

type adminEnv struct {
	*tlsEnv
	pair *pairing.Atrium
	addr string
	mu   sync.Mutex
	feed []string
}

func adminSetup(t *testing.T) *adminEnv {
	t.Helper()
	root := t.TempDir()
	v, _ := vault.Open(root)
	devs, err := devices.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	key, _ := devicekey.Load(t.TempDir())
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	e := &adminEnv{pair: pairing.NewAtrium(key.ID, devs), addr: ln.Addr().String()}
	e.pair.SetObserver(func(_, text string) { e.mu.Lock(); e.feed = append(e.feed, text); e.mu.Unlock() })
	s := NewServer(Deps{Vault: v, Logf: t.Logf, Version: "test", Pairing: e.pair}, key, devs)
	go s.Serve(ln)
	t.Cleanup(func() { s.Shutdown(context.Background()) })
	e.tlsEnv = &tlsEnv{v, devs, key, "https://" + e.addr}
	return e
}

// call asks one of the pairing paths, as a device's app would.
func call(t *testing.T, c *http.Client, method, url string) (int, pairing.Status) {
	t.Helper()
	req, _ := http.NewRequest(method, url, nil)
	res, err := c.Do(req)
	if err != nil {
		return 0, pairing.Status{}
	}
	defer res.Body.Close()
	var st pairing.Status
	json.NewDecoder(res.Body).Decode(&st)
	return res.StatusCode, st
}

// joinNew starts a new device pairing with the words; its result arrives on the channel.
func (e *adminEnv) joinNew(t *testing.T, words string) (*devicekey.Key, chan error) {
	k, _ := devicekey.Load(t.TempDir())
	done := make(chan error, 1)
	go func() {
		_, err := pairing.Join(context.Background(), e.addr, k, words, "Phone", func([]pairing.Symbol) bool { return true })
		done <- err
	}()
	return k, done
}

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for range 300 {
		if ok() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("timed out waiting for " + what)
}

func TestAdminDevicePairsANewOne(t *testing.T) {
	e := adminSetup(t)
	admin, c := e.device(t, true)
	if err := e.devs.SetAdmin(admin.ID, true); err != nil {
		t.Fatal(err)
	}
	code, st := call(t, c, "POST", e.url+"/sync/v1/pairing/open")
	if code != 200 || st.Phase != pairing.Waiting || st.Words == "" {
		t.Fatalf("open: %d %+v", code, st)
	}
	if _, again := call(t, c, "POST", e.url+"/sync/v1/pairing/open"); again.Words != st.Words {
		t.Fatal("a second open replaced the pairing under way")
	}
	dev, done := e.joinNew(t, st.Words)
	waitFor(t, "the emoji", func() bool { _, st = call(t, c, "GET", e.url+"/sync/v1/pairing"); return st.Phase == pairing.Comparing })
	if len(st.Emoji) != 6 || st.DeviceName != "Phone" || st.FirstDevice {
		t.Fatalf("comparing: %+v", st)
	}
	if code, st = call(t, c, "POST", e.url+"/sync/v1/pairing/approve"); code != 200 || !st.AtriumApproved {
		t.Fatalf("approve: %d %+v", code, st)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if !e.devs.Trusted(dev.ID) || e.devs.Admin(dev.ID) {
		t.Fatalf("trusted %v, admin %v: a device must never give the new one the switch", e.devs.Trusted(dev.ID), e.devs.Admin(dev.ID))
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if len(e.feed) != 1 || !strings.Contains(e.feed[0], "approved on “Test device”") {
		t.Fatalf("feed: %q", e.feed)
	}
}

func TestAdminPairingRefusals(t *testing.T) {
	e := adminSetup(t)
	_, plain := e.device(t, true) // paired, switch off
	if code, _ := call(t, plain, "POST", e.url+"/sync/v1/pairing/open"); code != http.StatusForbidden {
		t.Fatalf("a device without the switch: %d", code)
	}
	// While words wait, a stranger gets through the handshake, but only as far as /pair/v1/.
	e.pair.Open()
	_, stranger := e.device(t, false)
	for _, p := range []string{"", "/open", "/approve", "/cancel"} {
		method := "POST"
		if p == "" {
			method = "GET"
		}
		if code, _ := call(t, stranger, method, e.url+"/sync/v1/pairing"+p); code != http.StatusForbidden {
			t.Fatalf("a device not paired, %s: %d", p, code)
		}
	}
	if e.pair.Status().Phase != pairing.Waiting {
		t.Fatal("refused calls changed the pairing")
	}
}

// Revoking the device that opened a pairing cancels it, and the device is refused at once.
func TestRevokingTheAdminCancelsItsPairing(t *testing.T) {
	e := adminSetup(t)
	admin, c := e.device(t, true)
	e.devs.SetAdmin(admin.ID, true)
	if code, _ := call(t, c, "POST", e.url+"/sync/v1/pairing/open"); code != 200 {
		t.Fatal(code)
	}
	if err := e.devs.Revoke(admin.ID); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the cancel", func() bool { return e.pair.Status().Phase == pairing.Cancelled })
	if code, _ := call(t, c, "GET", e.url+"/sync/v1/pairing"); code == 200 {
		t.Fatal("a revoked device still reached the pairing")
	}
	// Restoring it doesn't give the switch back.
	e.devs.Unrevoke(admin.ID)
	if e.devs.Admin(admin.ID) {
		t.Fatal("the switch came back with the device")
	}
}

// The device that opened a pairing goes away; the atrium's own screen finishes it, and nothing waits on that device.
func TestAdminGoneTheAtriumFinishes(t *testing.T) {
	e := adminSetup(t)
	admin, c := e.device(t, true)
	e.devs.SetAdmin(admin.ID, true)
	_, st := call(t, c, "POST", e.url+"/sync/v1/pairing/open")
	c.CloseIdleConnections() // offline from here on
	dev, done := e.joinNew(t, st.Words)
	waitFor(t, "the emoji", func() bool { return e.pair.Status().Phase == pairing.Comparing })
	if _, err := e.pair.ApproveAtrium(true, ""); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if !e.devs.Admin(dev.ID) {
		t.Fatal("the atrium's own approval should be able to give the switch")
	}
}

// The first device ever paired gets the switch by itself, and the atrium's screen is told.
func TestFirstDeviceCanPairOthers(t *testing.T) {
	e := adminSetup(t)
	st := e.pair.Open()
	dev, done := e.joinNew(t, st.Words)
	waitFor(t, "the emoji", func() bool { st = e.pair.Status(); return st.Phase == pairing.Comparing })
	if !st.FirstDevice {
		t.Fatal("the screen wasn't told this is the first device")
	}
	e.pair.Approve("")
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if !e.devs.Admin(dev.ID) {
		t.Fatal("the first device didn't get the switch")
	}
}
