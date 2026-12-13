package syncdev

import (
	"context"
	"errors"
	"math/rand/v2"
	"strings"
	"sync"
	"testing"
	"time"

	"styli/core/internal/vault"
)

// try runs f, treating a panic (a file moved while it was being read) as "not yet".
func try(f func() bool) (ok bool) {
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	return f()
}

func waitFor(t *testing.T, what string, f func() bool) {
	t.Helper()
	for end := time.Now().Add(20 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if try(f) {
			return
		}
	}
	t.Fatalf("gave up waiting for %s", what)
}

// appendRetry appends to a note that the running engine may be rewriting.
func appendRetry(t *testing.T, v *vault.Vault, id, more string) {
	t.Helper()
	if err := appendNote(v, id, more); err != nil {
		t.Fatal(err)
	}
}

// appendNote is appendRetry for a goroutine other than the test's, where t.Fatal may not be called.
func appendNote(v *vault.Vault, id, more string) error {
	for i := 0; i < 20; i++ {
		_, ver, err := v.ReadNote(id)
		if err != nil {
			return err
		}
		b, _, _ := v.ReadNote(id)
		if _, err := v.WriteNote(id, append(b, more...), ver); !errors.Is(err, vault.ErrConflict) {
			return err
		}
	}
	return errors.New("could not edit the note")
}

// Run on its own, over a network that loses a quarter of its requests and
// replies, with edits made on both devices at once: no pass is called by hand.
func TestRunConvergesOverAFlakyNetwork(t *testing.T) {
	min, max, retry := MinBackoff, MaxBackoff, Retry
	MinBackoff, MaxBackoff, Retry = 5*time.Millisecond, 40*time.Millisecond, 40*time.Millisecond
	t.Cleanup(func() { MinBackoff, MaxBackoff, Retry = min, max, retry })
	deb := Debounce
	Debounce = 5 * time.Millisecond
	t.Cleanup(func() { Debounce = deb })

	w := newWorld(t)
	for i, d := range w.devices() {
		d.net.rate, d.net.rng = 0.25, rand.New(rand.NewPCG(uint64(i+1), 7))
	}
	ctx, cancel := context.WithCancel(context.Background())
	var wg sync.WaitGroup
	for _, d := range w.devices() {
		wg.Add(1)
		go func() { defer wg.Done(); d.e.Run(ctx) }()
	}
	stop := func() { cancel(); wg.Wait() }
	defer stop()

	g := must(w.d1.v.CreateNote("Live.md", []byte("one\n")))
	waitFor(t, "the note to reach the other device", func() bool { return tree(t, w.d2.root)["Live.md"] == "one\n" })

	appendRetry(t, w.d2.v, g.ID, "two\n")
	waitFor(t, "an edit to travel back", func() bool {
		return tree(t, w.d1.root)["Live.md"] == "one\ntwo\n" && tree(t, w.a.v.Root())["Live.md"] == "one\ntwo\n"
	})

	appendRetry(t, w.d1.v, g.ID, "from d1\n")
	appendRetry(t, w.d2.v, g.ID, "from d2\n")
	waitFor(t, "both devices' edits to meet", func() bool {
		a, d1, d2 := tree(t, w.a.v.Root()), tree(t, w.d1.root), tree(t, w.d2.root)
		return equal(a, d1) && equal(a, d2) && strings.Contains(a["Live.md"], "from d1") && strings.Contains(a["Live.md"], "from d2")
	})

	stop()
	settle(t, w.a, w.devices()...)
	all := everything(t, w.a.v, w.d1.v, w.d2.v)
	for _, s := range []string{"one\n", "two\n", "from d1\n", "from d2\n"} {
		if !strings.Contains(all, s) {
			t.Fatalf("lost %q", s)
		}
	}
}

// After an edit, a pass waits until typing stops, but not past MaxDebounce.
func TestPassWaitsForTypingToStop(t *testing.T) {
	deb, most := Debounce, MaxDebounce
	Debounce, MaxDebounce = 150*time.Millisecond, 2*time.Second
	t.Cleanup(func() { Debounce, MaxDebounce = deb, most })
	a := newAtrium(t)
	d := a.device(t)
	g := must(d.v.CreateNote("typing.md", []byte("a")))
	var mu sync.Mutex
	var saves []time.Time // when each save finished
	typing := func(every time.Duration, n int) chan struct{} {
		mu.Lock()
		saves = nil
		mu.Unlock()
		done := make(chan struct{})
		t.Cleanup(func() { <-done }) // never outlive the test (or its vaults)
		go func() {
			defer close(done)
			for i := 0; i < n; i++ {
				if err := appendNote(d.v, g.ID, "b"); err != nil {
					t.Error(err)
					return
				}
				mu.Lock()
				saves = append(saves, time.Now())
				mu.Unlock()
				time.Sleep(every)
			}
		}()
		return done
	}

	start := time.Now()
	done := typing(50*time.Millisecond, 6) // a save every 50ms for 300ms
	if !d.e.stillHere(context.Background(), closed()) {
		t.Fatal("ended early")
	}
	passed := time.Now()
	if took := passed.Sub(start); took < Debounce {
		t.Fatalf("passed after %v, before a quiet spell of %v", took, Debounce)
	}
	// The pass may go once no save has come for Debounce. A busy machine can
	// leave such a gap mid-typing, so judge by when the saves really landed,
	// not by how long the typing was meant to last.
	<-done
	mu.Lock()
	for _, s := range saves {
		if since := passed.Sub(s); since > 10*time.Millisecond && since < Debounce {
			t.Errorf("passed %v after a save, before a quiet spell of %v", since, Debounce)
		}
	}
	mu.Unlock()

	// Typing that never stops still gets a pass after MaxDebounce.
	MaxDebounce = 400 * time.Millisecond
	done = typing(20*time.Millisecond, 60)
	start = time.Now()
	d.e.stillHere(context.Background(), closed())
	if took := time.Since(start); took > time.Second {
		t.Fatalf("waited %v", took)
	}
	<-done

	// Woken by the atrium, not by an edit: no wait.
	start = time.Now()
	d.e.stillHere(context.Background(), make(chan struct{}))
	if took := time.Since(start); took > 50*time.Millisecond {
		t.Fatalf("waited %v with no edit", took)
	}
}

func closed() <-chan struct{} {
	c := make(chan struct{})
	close(c)
	return c
}
