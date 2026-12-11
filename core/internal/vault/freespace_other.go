//go:build !linux && !darwin && !freebsd && !windows

package vault

func freeSpace(string) (int64, bool) { return 0, false }
