package handover

import (
	"context"
	"errors"
	"testing"
	"time"
)

// The atrium may move to a machine only after the person there agreed to that very move.
func TestTheNewMachineAsksFirst(t *testing.T) {
	dir := t.TempDir()
	c := &Copier{Dir: dir}
	i := Info{Phase: Moving, To: "b", Since: time.Now().UTC(), From: "Home\u202e server\n", By: "Work laptop"}
	if c.Asked("a", i) {
		t.Fatal("agreed before anyone was asked")
	}
	if _, err := c.Run(context.Background()); !errors.Is(err, ErrNotAllowed) { // c.Do is nil: nothing may be sent either
		t.Fatalf("copying without a yes: %v", err)
	}
	q, declined := c.Question()
	if q == nil || declined || q.From != "Home server" || q.By != "Work laptop" {
		t.Fatalf("the question: %+v %v", q, declined)
	}
	if a := ReadAsk(dir); a == nil || *a != *q {
		t.Fatalf("styli take-over sees %+v", a)
	}

	if err := Answer(dir, *q, true); err != nil {
		t.Fatal(err)
	}
	if !c.Asked("a", i) {
		t.Fatal("a yes did not count")
	}
	if a := ReadAsk(dir); a != nil {
		t.Fatal("still asking after the answer")
	}
	// It holds over a restart, so a copy cut short goes on.
	if !(&Copier{Dir: dir}).Asked("a", i) {
		t.Fatal("the yes was lost on a restart")
	}
	// It is for that move alone: not a later one, nor another atrium's.
	later := i
	later.Since = i.Since.Add(time.Minute)
	if (&Copier{Dir: dir}).Asked("a", later) || (&Copier{Dir: dir}).Asked("other", i) {
		t.Fatal("one yes counted for another move")
	}

	c.NotAsked() // the move was stopped
	if c.Asked("a", i) {
		t.Fatal("the yes outlived the move")
	}
	q, _ = c.Question()
	if err := Answer(dir, *q, false); err != nil {
		t.Fatal(err)
	}
	if q, declined := c.Question(); q != nil || !declined || c.Asked("a", i) {
		t.Fatal("a no did not count")
	}
}
