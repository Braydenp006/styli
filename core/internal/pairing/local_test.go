package pairing_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"styli/core/internal/devicekey"
	"styli/core/internal/pairing"
)

func serveLocal(t *testing.T, a *atrium) (string, *pairing.LocalClient) {
	t.Helper()
	dir := t.TempDir()
	stop, err := pairing.ServeLocal(dir, a.pair)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(stop)
	return dir, pairing.DialLocal(dir)
}

// A whole pairing with the atrium's side run over the socket, as `styli pair` does.
func TestLocalPairing(t *testing.T) {
	a := newAtrium(t)
	_, c := serveLocal(t, a)
	st, err := c.Open()
	if err != nil || st.Phase != pairing.Waiting || st.Words == "" {
		t.Fatalf("open: %+v %v", st, err)
	}
	dev, _ := devicekey.Load(t.TempDir())
	shown := make(chan []pairing.Symbol, 1)
	done := make(chan error, 1)
	go func() {
		_, err := pairing.Join(context.Background(), a.addr, dev, st.Words, "Phone", func(row []pairing.Symbol) bool { shown <- row; return true })
		done <- err
	}()
	row := <-shown
	for st.Phase != pairing.Comparing {
		time.Sleep(10 * time.Millisecond)
		if st, err = c.Status(); err != nil {
			t.Fatal(err)
		}
	}
	if !slices.Equal(st.Emoji, row) || st.DeviceName != "Phone" {
		t.Fatalf("the atrium's side shows %+v, the device %v", st, row)
	}
	if st, err = c.Approve(false); err != nil || !st.AtriumApproved {
		t.Fatalf("approve: %+v %v", st, err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if !a.devs.Trusted(dev.ID) {
		t.Fatal("the device was not saved")
	}
}

// Open shows the pairing already under way (File, Pair new device does the same); cancel ends it; a new open gets new words.
func TestLocalOpenKeepsAPairingUnderWay(t *testing.T) {
	a := newAtrium(t)
	_, c := serveLocal(t, a)
	first, _ := c.Open()
	again, _ := c.Open()
	if again.Words != first.Words {
		t.Fatal("a second open replaced the pairing under way")
	}
	if st, _ := c.Cancel(); st.Phase != pairing.Cancelled {
		t.Fatalf("cancel: %+v", st)
	}
	if next, _ := c.Open(); next.Phase != pairing.Waiting || next.Words == first.Words {
		t.Fatalf("open after cancel: %+v", next)
	}
	// Approving with nothing to compare changes nothing.
	if st, _ := c.Approve(false); st.Phase != pairing.Waiting || st.AtriumApproved {
		t.Fatalf("approve while waiting: %+v", st)
	}
}

// Only this user can reach the socket; a stale one is replaced, and stopping removes it.
func TestLocalSocketIsPrivate(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no Unix modes")
	}
	a := newAtrium(t)
	dir := t.TempDir()
	sock := filepath.Join(dir, pairing.LocalDir, "atrium.sock")
	os.MkdirAll(filepath.Dir(sock), 0o755) // as an older, wider folder
	os.WriteFile(sock, nil, 0o644)         // as left by an atrium that did not stop cleanly
	stop, err := pairing.ServeLocal(dir, a.pair)
	if err != nil {
		t.Fatal(err)
	}
	if fi, _ := os.Stat(filepath.Dir(sock)); fi.Mode().Perm() != 0o700 {
		t.Fatalf("folder mode %v", fi.Mode().Perm())
	}
	if fi, _ := os.Stat(sock); fi.Mode().Perm()&0o077 != 0 {
		t.Fatalf("socket mode %v", fi.Mode().Perm())
	}
	if _, err := pairing.DialLocal(dir).Status(); err != nil {
		t.Fatal(err)
	}
	stop()
	if _, err := os.Stat(sock); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("the socket was left behind")
	}
}

func TestLocalWithNoAtrium(t *testing.T) {
	if _, err := pairing.DialLocal(t.TempDir()).Open(); !errors.Is(err, pairing.ErrNoLocalAtrium) {
		t.Fatalf("got %v", err)
	}
}

// The atrium names its config folder for plain `styli pair`; stopping takes that away, unless a later atrium took over.
func TestFindLocal(t *testing.T) {
	if _, err := pairing.FindLocal(); !errors.Is(err, pairing.ErrNoLocalAtrium) {
		t.Fatalf("before any atrium: %v", err)
	}
	a := newAtrium(t)
	first, second := t.TempDir(), t.TempDir()
	stopFirst, err := pairing.ServeLocal(first, a.pair)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := pairing.FindLocal(); err != nil || got != first {
		t.Fatalf("got %q %v, want %q", got, err, first)
	}
	stopSecond, err := pairing.ServeLocal(second, a.pair)
	if err != nil {
		t.Fatal(err)
	}
	stopFirst() // must not take away the second's note
	if got, _ := pairing.FindLocal(); got != second {
		t.Fatalf("after the first stopped: %q, want %q", got, second)
	}
	stopSecond()
	if _, err := pairing.FindLocal(); !errors.Is(err, pairing.ErrNoLocalAtrium) {
		t.Fatalf("after both stopped: %v", err)
	}
}

// styli pair --allow: the switch goes on for the one device with that name (case ignored), and the feed says so; no
// device, several with the name, or a revoked one change nothing.
func TestLocalAllow(t *testing.T) {
	a := newAtrium(t)
	var feed []string
	a.pair.SetObserver(func(_, text string) { feed = append(feed, text) })
	_, c := serveLocal(t, a)
	tablet, phone, old1, old2 := strings.Repeat("a1", 32), strings.Repeat("b2", 32), strings.Repeat("c3", 32), strings.Repeat("d4", 32)
	for id, name := range map[string]string{tablet: "Tablet", phone: "Phone", old1: "Laptop", old2: "laptop"} {
		if err := a.devs.Add(id, name); err != nil {
			t.Fatal(err)
		}
	}
	if err := a.devs.Revoke(phone); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Watch", "Laptop", "Phone"} {
		if got, err := c.Allow(name); err == nil {
			t.Fatalf("%s: allowed %q", name, got)
		}
	}
	if got, err := c.Allow(" tablet"); err != nil || got != "Tablet" {
		t.Fatalf("tablet: %q %v", got, err)
	}
	if !a.devs.Admin(tablet) || a.devs.Admin(old1) || a.devs.Admin(old2) || a.devs.Admin(phone) {
		t.Fatalf("switches: %+v", a.devs.List())
	}
	if len(feed) != 1 || !strings.Contains(feed[0], "“Tablet” can now pair new devices") {
		t.Fatalf("feed: %q", feed)
	}
}
