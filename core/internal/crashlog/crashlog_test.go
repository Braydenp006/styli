package crashlog

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

// A program that crashes leaves its report for the next start; one that ends normally leaves none.
func TestACrashIsReportedAtTheNextStart(t *testing.T) {
	if dir := os.Getenv("STYLI_CRASH_DIR"); dir != "" {
		if err := New(dir, "9.9").Start(); err != nil {
			t.Fatal(err)
		}
		if os.Getenv("STYLI_CRASH") == "1" {
			go panic("the inkpot fell over")
			select {}
		}
		return
	}
	run := func(dir, crash string) {
		c := exec.Command(os.Args[0], "-test.run=^TestACrashIsReportedAtTheNextStart$")
		c.Env = append(os.Environ(), "STYLI_CRASH_DIR="+dir, "STYLI_CRASH="+crash)
		if err := c.Run(); (err != nil) != (crash == "1") {
			t.Fatalf("crash=%s: %v", crash, err)
		}
	}
	dir := t.TempDir()
	report := func() string {
		s, err := New(dir, "9.9").Report()
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	run(dir, "0")
	run(dir, "0")
	if got := report(); got != "" {
		t.Fatalf("after clean runs: %q", got)
	}
	run(dir, "1")
	run(dir, "0") // the next start finds it
	if got := report(); !strings.HasPrefix(got, "Styli 9.9 on ") || !strings.Contains(got, "the inkpot fell over") {
		t.Fatalf("after a crash: %q", got)
	}
	run(dir, "0") // still there until it is answered
	if report() == "" {
		t.Fatal("the report went before it was answered")
	}
	if err := New(dir, "9.9").Clear(); err != nil || report() != "" {
		t.Fatalf("after Clear: %v", err)
	}
}
