package vaultlock

import (
	"errors"
	"os"
	"os/exec"
	"testing"
	"time"
)

func TestASecondCopyIsRefusedUntilTheFirstLetsGo(t *testing.T) {
	root := t.TempDir()
	a, err := Acquire(root, t.Logf)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Acquire(root, t.Logf); !errors.Is(err, ErrHeld) {
		t.Fatalf("second Acquire: %v, want ErrHeld", err)
	}
	if err := a.Release(); err != nil {
		t.Fatal(err)
	}
	b, err := Acquire(root, t.Logf)
	if err != nil {
		t.Fatalf("after Release: %v", err)
	}
	b.Release()
}

// A process that dies holding the lock (a crash, a kill) does not keep the
// vault locked.
func TestALockDiesWithItsProcess(t *testing.T) {
	if root := os.Getenv("VAULTLOCK_HOLD"); root != "" {
		if _, err := Acquire(root, nil); err != nil {
			os.Exit(3)
		}
		os.Stdout.WriteString("held\n")
		time.Sleep(time.Minute) // killed long before
		return
	}
	root := t.TempDir()
	cmd := exec.Command(os.Args[0], "-test.run=^TestALockDiesWithItsProcess$")
	cmd.Env = append(os.Environ(), "VAULTLOCK_HOLD="+root)
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 5)
	if _, err := out.Read(buf); err != nil || string(buf) != "held\n" {
		t.Fatalf("child: %q %v", buf, err)
	}
	if _, err := Acquire(root, nil); !errors.Is(err, ErrHeld) {
		t.Fatalf("while the child holds it: %v, want ErrHeld", err)
	}
	cmd.Process.Kill()
	cmd.Wait()
	l, err := Acquire(root, nil)
	if err != nil {
		t.Fatalf("after the child died: %v", err)
	}
	l.Release()
}
