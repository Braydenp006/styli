//go:build darwin || freebsd

package vault

import (
	"os"
	"syscall"
)

// changeTime is when the file's content or details last changed, which no
// program can set back (0 where it can't be told).
func changeTime(fi os.FileInfo) int64 {
	if st, ok := fi.Sys().(*syscall.Stat_t); ok {
		return st.Ctimespec.Nano()
	}
	return 0
}
