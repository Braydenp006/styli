package aiqueue

import (
	"context"
	"errors"
	"os"
)

// Pausing, while the atrium moves to another machine (see handover): the queue
// stops between steps, a reading under way is stopped as at shutdown (its
// page is read again later), and nothing is written until Resume.

// Pause stops the queue. It returns at once; Snapshot waits for the step under
// way to end.
func (q *Queue) Pause() {
	q.paused.Store(true)
	q.mu.Lock()
	stop := q.stopStep
	q.mu.Unlock()
	if stop != nil {
		stop()
	}
}

// Resume starts the queue again after Pause.
func (q *Queue) Resume() {
	q.paused.Store(false)
	q.poke()
}

// Paused says whether the queue is paused.
func (q *Queue) Paused() bool { return q.paused.Load() }

// Snapshot writes a copy of the queue's database to dst, for the machine the
// atrium moves to. The queue must be paused.
func (q *Queue) Snapshot(dst string) error {
	if !q.paused.Load() {
		return errors.New("AI queue: pause it before copying its database")
	}
	q.stepMu.Lock() // the step under way, if any, ends first
	defer q.stepMu.Unlock()
	if err := os.Remove(dst); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	_, err := q.db.Exec(`VACUUM INTO ?`, dst)
	return err
}

// stepCtx is the context for one round of the Run loop: Pause cancels it.
func (q *Queue) stepCtx(ctx context.Context) (context.Context, context.CancelFunc) {
	c, cancel := context.WithCancel(ctx)
	q.mu.Lock()
	q.stopStep = cancel
	q.mu.Unlock()
	return c, cancel
}
