package syncdev

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// deviceFiles are this device's own records under <vault>/.ids/sync (see
// records). The rest of that folder (the counter, the epoch) is the vault's.
var deviceFiles = []string{"state", "cursor", "cached"}

// SetAside moves this device's own sync records into a folder beside them
// (<vault>/.ids/sync/set-aside-<time>), for a device folder that becomes an
// atrium (see recovery): they describe what it agreed with an atrium that is
// gone. Nothing is deleted. It returns the folder, or "" when there was
// nothing to move; running it again after a crash moves what is left.
func SetAside(vaultRoot string) (string, error) {
	dir := filepath.Join(vaultRoot, ".ids", "sync")
	var there []string
	for _, f := range deviceFiles {
		if _, err := os.Lstat(filepath.Join(dir, f)); err == nil {
			there = append(there, f)
		} else if !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}
	}
	if len(there) == 0 {
		return "", nil
	}
	aside := filepath.Join(dir, fmt.Sprintf("set-aside-%d", time.Now().UnixMilli()))
	if err := os.Mkdir(aside, 0o700); err != nil {
		return "", err
	}
	for _, f := range there {
		if err := os.Rename(filepath.Join(dir, f), filepath.Join(aside, f)); err != nil {
			return aside, err
		}
	}
	return aside, nil
}
