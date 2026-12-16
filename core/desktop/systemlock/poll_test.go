package systemlock

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

func TestPolledLocksOnlyWhenTheComputerTurnsLocked(t *testing.T) {
	// The answers in order: locked at start (not a lock), unlocked, a failed ask,
	// locked (a lock), still locked, unlocked, locked (a lock).
	type ans struct {
		locked bool
		err    error
	}
	answers := []ans{{true, nil}, {false, nil}, {false, errors.New("busy")}, {true, nil}, {true, nil}, {false, nil}, {true, nil}}
	var mu sync.Mutex
	i, locks := 0, 0
	done := make(chan struct{})
	ask := func() (bool, error) {
		mu.Lock()
		defer mu.Unlock()
		if i >= len(answers) {
			if i == len(answers) {
				close(done)
				i++
			}
			return true, nil
		}
		a := answers[i]
		i++
		return a.locked, a.err
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := watchPolled(ctx, time.Millisecond, ask, func() { mu.Lock(); locks++; mu.Unlock() }); err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the watcher stopped asking")
	}
	cancel()
	mu.Lock()
	defer mu.Unlock()
	if locks != 2 {
		t.Fatalf("locks = %d, want 2", locks)
	}
}

func TestPolledFailsWhenItCannotAsk(t *testing.T) {
	err := watchPolled(context.Background(), time.Hour, func() (bool, error) { return false, errors.New("no session") }, func() {})
	if err == nil {
		t.Fatal("a watcher that cannot ask started anyway")
	}
}
