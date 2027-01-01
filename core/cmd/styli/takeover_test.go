package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"styli/core/internal/app"
	"styli/core/internal/handover"
)

// On a computer with no window, styli take-over shows who started the move and takes the answer.
func TestTakeOver(t *testing.T) {
	dir := t.TempDir()
	run := func(in string) (int, string) {
		var o, e bytes.Buffer
		code := takeOver([]string{"--vault", t.TempDir(), "--config", dir}, strings.NewReader(in), &o, &e)
		return code, o.String() + e.String()
	}
	if code, out := run("y\n"); code != 1 || !strings.Contains(out, "no atrium is asking") {
		t.Fatalf("with no move: %d %s", code, out)
	}
	c := &handover.Copier{Dir: filepath.Join(dir, app.HandoverDir)}
	i := handover.Info{Phase: handover.Moving, Since: time.Now(), From: "Home server", By: "Work laptop"}
	c.Asked("a", i)
	if code, out := run("\n"); code != 1 || !strings.Contains(out, "Home server asks to move") || !strings.Contains(out, "Started from: Work laptop") || c.Asked("a", i) {
		t.Fatalf("no: %d %s", code, out)
	}
	i.Since = i.Since.Add(time.Minute)
	c.Asked("a", i)
	if code, out := run("y\n"); code != 0 || !c.Asked("a", i) {
		t.Fatalf("yes: %d %s", code, out)
	}
}
