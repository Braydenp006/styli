//go:build !windows

package main

import (
	"fmt"
	"io"
)

// isService reports whether this process was started by Windows as a service;
// only Windows has that distinction.
func isService() bool { return false }

// runService never runs here: isService is always false.
func runService(args []string) int { return 2 }

// restartService: only Windows has a service of Styli's own making (see service_windows.go).
func restartService() (bool, error) { return false, nil }

// serviceCmd explains the Windows service verbs elsewhere.
func serviceCmd(args []string, stdout, stderr io.Writer) int {
	fmt.Fprintln(stderr, `styli service: Windows only. On Linux run "styli serve" from a systemd unit.`)
	return 2
}
