package systemlock

import (
	"context"
	"time"
)

// pollEvery is how often Windows and macOS are asked whether the session is locked.
const pollEvery = 2 * time.Second

// watchPolled calls onLock each time locked turns from false to true, asking
// every interval until ctx ends. It fails only if the first ask fails; a later
// failed ask is skipped, so it neither locks nor forgets the last answer.
// Already locked at the start is not a new lock.
func watchPolled(ctx context.Context, every time.Duration, locked func() (bool, error), onLock func()) error {
	was, err := locked()
	if err != nil {
		return err
	}
	go func() {
		t := time.NewTicker(every)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				now, err := locked()
				if err != nil {
					continue
				}
				if now && !was {
					onLock()
				}
				was = now
			}
		}
	}()
	return nil
}
