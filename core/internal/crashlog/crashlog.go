// Package crashlog keeps the report of a crash of the desktop app, so the next start can offer to send it. The report is
// Go's own (the error and where the program was). It stays in the settings folder until the person sends or dismisses it.
package crashlog

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"sync"
)

// Log is the crash report kept in one settings folder.
type Log struct {
	running, last string // this run's file, and the last crash's
	version       string
	once          sync.Once
	err           error
}

// New is the log in dir. Nothing is written until Start.
func New(dir, version string) *Log {
	return &Log{running: filepath.Join(dir, "desktop-crash.txt"), last: filepath.Join(dir, "desktop-crash-last.txt"), version: version}
}

// Start keeps what the last run left, if it crashed, and has Go write a crash of this run to the folder. Call it once
// this copy of the app holds the vault: a second copy would otherwise take the running one's file.
func (l *Log) Start() error {
	l.once.Do(func() { l.err = l.start() })
	return l.err
}

func (l *Log) start() error {
	if fi, err := os.Stat(l.running); err == nil && fi.Size() > 0 { // a clean run leaves it empty
		if err := os.Rename(l.running, l.last); err != nil {
			return err
		}
	}
	f, err := os.OpenFile(l.running, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer f.Close() // SetCrashOutput keeps its own copy of the file
	return debug.SetCrashOutput(f, debug.CrashOptions{})
}

// Report is the last run's crash, or "" if it did not crash.
func (l *Log) Report() (string, error) {
	b, err := os.ReadFile(l.last)
	if os.IsNotExist(err) || len(b) == 0 && err == nil {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("Styli %s on %s %s\n%s", l.version, runtime.GOOS, runtime.GOARCH, b[:min(len(b), 64<<10)]), nil
}

// Clear forgets the last crash.
func (l *Log) Clear() error {
	if err := os.Remove(l.last); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}
