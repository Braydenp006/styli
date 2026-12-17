package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	"styli/core/internal/devicekey"
	"styli/core/internal/pairing"
)

// lockedBuffer is a bytes.Buffer the command writes while the test reads it.
type lockedBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lockedBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

// pairWith runs `styli pair` against a real atrium while a device joins with the words, answering answer at the emoji.
func pairWith(t *testing.T, answer string, plain bool) (code int, out, errOut string, joinErr error, trusted bool) {
	code, out, errOut, joinErr, trusted, _ = pairWithOthers(t, answer, plain, false)
	return
}

// pairWithOthers is pairWith on an atrium that, when others is set, already has a device, so the new one isn't the first.
func pairWithOthers(t *testing.T, answer string, plain, others bool) (code int, out, errOut string, joinErr error, trusted, admin bool) {
	t.Helper()
	pollEvery = 10 * time.Millisecond
	p, devs, _, addr := testAtrium(t)
	if others {
		if err := devs.Add(strings.Repeat("ab", 32), "Tablet"); err != nil {
			t.Fatal(err)
		}
	}
	dir := t.TempDir()
	stop, err := pairing.ServeLocal(dir, p)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	words := p.Open().Words // `styli pair` shows this pairing rather than replacing it
	dev, _ := devicekey.Load(t.TempDir())
	var o, e lockedBuffer
	args := []string{"--config", dir}
	if plain {
		args = nil // found through the atrium's pointer note
	}
	codes := make(chan int, 1)
	go func() { codes <- pairCmd(args, strings.NewReader(answer+"\n"), &o, &e) }()
	// The command shows the words before the device types them: wait for that so
	// the join cannot race its way straight to the emoji check.
	for start := time.Now(); !strings.Contains(o.String(), "Waiting for the device"); {
		select {
		case c := <-codes:
			t.Fatalf("the command ended before the device joined: code %d\n%s", c, o.String())
		default:
		}
		if time.Since(start) > 5*time.Second {
			t.Fatalf("the command never showed the words:\n%s", o.String())
		}
		time.Sleep(5 * time.Millisecond)
	}
	done := make(chan error, 1)
	go func() {
		_, err := pairing.Join(context.Background(), addr, dev, words, "Phone", func([]pairing.Symbol) bool { return true })
		done <- err
	}()
	code = <-codes
	joinErr = <-done
	return code, o.String(), e.String(), joinErr, devs.Trusted(dev.ID), devs.Admin(dev.ID)
}

func TestPairCommand(t *testing.T) {
	code, out, errOut, joinErr, trusted := pairWith(t, "y", false)
	if code != 0 || joinErr != nil || !trusted {
		t.Fatalf("code %d, join %v, trusted %v\n%s%s", code, joinErr, trusted, out, errOut)
	}
	for _, want := range []string{"Join my atrium", "six symbols", "“Phone”", "Paired."} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
}

func TestPairCommandNo(t *testing.T) {
	code, out, errOut, joinErr, trusted := pairWith(t, "n", false)
	if code != 1 || trusted || !errors.Is(joinErr, pairing.ErrCancelled) || !strings.Contains(errOut, "don't match") {
		t.Fatalf("code %d, join %v, trusted %v\n%s%s", code, joinErr, trusted, out, errOut)
	}
}

func TestPairCommandWithNoAtrium(t *testing.T) {
	var o, e bytes.Buffer
	if code := pairCmd([]string{"--config", t.TempDir()}, strings.NewReader(""), &o, &e); code != 1 || !strings.Contains(e.String(), "no atrium is running") {
		t.Fatalf("code %d: %s", code, e.String())
	}
	if code := pairCmd(nil, strings.NewReader(""), &o, &e); code != 1 || !strings.Contains(e.String(), "no atrium is running on this machine") {
		t.Fatalf("no flags: code %d: %s", code, e.String())
	}
}

// The device says no while the terminal waits for an answer: `styli pair` stops with the reason instead of waiting on.
func TestPairCommandDeviceCancelsWhileAsking(t *testing.T) {
	pollEvery = 10 * time.Millisecond
	p, devs, _, addr := testAtrium(t)
	dir := t.TempDir()
	stop, _ := pairing.ServeLocal(dir, p)
	defer stop()
	words := p.Open().Words
	dev, _ := devicekey.Load(t.TempDir())
	go pairing.Join(context.Background(), addr, dev, words, "Phone", func([]pairing.Symbol) bool { time.Sleep(200 * time.Millisecond); return false })
	never, _ := io.Pipe() // nobody answers
	var o, e bytes.Buffer
	if code := pairCmd([]string{"--config", dir}, never, &o, &e); code != 1 || devs.Trusted(dev.ID) || !strings.Contains(e.String(), "cancelled on the device") {
		t.Fatalf("code %d\n%s%s", code, o.String(), e.String())
	}
}

// The atrium stops while waiting for a device.
func TestPairCommandAtriumStops(t *testing.T) {
	pollEvery = 10 * time.Millisecond
	p, _, _, _ := testAtrium(t)
	dir := t.TempDir()
	stop, _ := pairing.ServeLocal(dir, p)
	time.AfterFunc(100*time.Millisecond, stop)
	var o, e bytes.Buffer
	if code := pairCmd([]string{"--config", dir}, strings.NewReader(""), &o, &e); code != 1 || !strings.Contains(e.String(), "lost the atrium") {
		t.Fatalf("code %d\n%s%s", code, o.String(), e.String())
	}
}

// Plain `styli pair`, with no folder given, finds the running atrium.
func TestPairCommandFindsTheAtrium(t *testing.T) {
	code, out, errOut, joinErr, trusted := pairWith(t, "y", true)
	if code != 0 || joinErr != nil || !trusted {
		t.Fatalf("code %d, join %v, trusted %v\n%s%s", code, joinErr, trusted, out, errOut)
	}
}

// The first device gets "Can pair new devices" without being asked; later ones only when the answer is yes.
func TestPairCommandAsksAboutPairingOthers(t *testing.T) {
	_, out, _, _, _, admin := pairWithOthers(t, "y", false, false)
	if !admin || !strings.Contains(out, "first device") || strings.Contains(out, "pair new devices too?") {
		t.Fatalf("first device: admin %v\n%s", admin, out)
	}
	code, out, errOut, _, trusted, admin := pairWithOthers(t, "y\ny", false, true)
	if code != 0 || !trusted || !admin || !strings.Contains(out, "pair new devices too?") {
		t.Fatalf("yes: code %d, trusted %v, admin %v\n%s%s", code, trusted, admin, out, errOut)
	}
	code, out, errOut, _, trusted, admin = pairWithOthers(t, "y\n", false, true)
	if code != 0 || !trusted || admin {
		t.Fatalf("no: code %d, trusted %v, admin %v\n%s%s", code, trusted, admin, out, errOut)
	}
}

// styli pair --allow NAME turns the switch on without opening a pairing; an unknown name fails.
func TestPairCommandAllow(t *testing.T) {
	p, devs, _, _ := testAtrium(t)
	id := strings.Repeat("ab", 32)
	if err := devs.Add(id, "Tablet"); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	stop, err := pairing.ServeLocal(dir, p)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	var o, e bytes.Buffer
	if code := pairCmd([]string{"--config", dir, "--allow", "Watch"}, strings.NewReader(""), &o, &e); code != 1 || !strings.Contains(e.String(), "no device called “Watch”") {
		t.Fatalf("unknown: code %d: %s", code, e.String())
	}
	if code := pairCmd([]string{"--allow", "Tablet"}, strings.NewReader(""), &o, &e); code != 0 || !devs.Admin(id) || !strings.Contains(o.String(), "“Tablet” can now pair new devices") {
		t.Fatalf("code %d\n%s%s", code, o.String(), e.String())
	}
	if p.Underway() {
		t.Fatal("--allow opened a pairing")
	}
}
