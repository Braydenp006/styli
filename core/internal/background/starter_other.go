//go:build !linux && !darwin && !windows

package background

// systemStarter: opening at sign-in is not built for this system.
func systemStarter(exe, vault string) starter { return nil }
