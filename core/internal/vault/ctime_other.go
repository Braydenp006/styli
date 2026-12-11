//go:build !linux && !darwin && !freebsd

package vault

import "os"

func changeTime(os.FileInfo) int64 { return 0 }
