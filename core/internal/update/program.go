package update

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

// InstallProgram downloads r and puts it in place of the styli server program at exe. The new program has to run and say
// its version, or the old one is put back. The caller restarts what runs it, and can still take the swap back.
func (u *Updater) InstallProgram(ctx context.Context, r *Release, exe string) (Swap, error) {
	file, err := u.Download(ctx, r, func(_, _ int64) {})
	if err != nil {
		return Swap{}, err
	}
	defer os.Remove(file)
	if err := os.Chmod(file, 0o755); err != nil {
		return Swap{}, err
	}
	s, err := swap([]string{file}, []string{exe})
	if err != nil {
		return Swap{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, exe, "version").Output()
	if err != nil || strings.TrimSpace(string(out)) != "styli "+r.Version {
		if back := s.Undo(); back != nil {
			return Swap{}, fmt.Errorf("the new version doesn't run here, and the old one could not be put back: %w. It is %s", back, Old(exe))
		}
		return Swap{}, fmt.Errorf("the new version doesn't run here (%v), so the old one is back in place", err)
	}
	return s, nil
}
