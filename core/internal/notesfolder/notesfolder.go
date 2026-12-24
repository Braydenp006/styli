// Package notesfolder remembers which folder of notes the desktop app opens when it is started without one, from a menu
// or by a double click. Nothing is made or written in a folder until the person has chosen it.
package notesfolder

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"styli/core/internal/atomicfile"
)

// Suggested is the folder offered to someone who has none. It is in the home folder and not in Documents: iCloud and
// OneDrive often sync that one, which would fight Styli's own sync, and macOS asks before an app may read it.
func Suggested() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "Styli"), nil
}

func file() (string, error) {
	cfg, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(cfg, "styli", "desktop-folder"), nil
}

// Remembered is the folder chosen before, or "". It may have gone since: a drive that isn't connected.
func Remembered() (string, error) {
	p, err := file()
	if err != nil {
		return "", err
	}
	b, err := os.ReadFile(p)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	return strings.TrimSuffix(string(b), "\n"), err
}

// Use checks dir, making it if it is the suggested one, and remembers it. Its errors are for the person to read.
func Use(dir string) error {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	if s, err := Suggested(); err == nil && dir == s {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return errors.New("Styli couldn't make that folder. Choose another one.")
		}
	}
	if err := check(dir); err != nil {
		return err
	}
	p, err := file()
	if err != nil {
		return err
	}
	_, err = atomicfile.Write(p, strings.NewReader(dir+"\n"), true)
	return err
}

// Forget has the next start ask again. The folder and what is in it stay as they are.
func Forget() error {
	p, err := file()
	if err != nil {
		return err
	}
	if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func check(dir string) error {
	if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
		return errors.New("That folder can't be opened. Choose another one.")
	}
	if home, err := os.UserHomeDir(); err == nil {
		if rel, err := filepath.Rel(real(dir), real(home)); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return errors.New("That folder holds everything on this computer, not only notes. Choose or make a folder inside it.")
		}
	}
	f, err := os.CreateTemp(dir, ".styli-*") // now, or every later start would end on an error page
	if err != nil {
		return errors.New("Styli can't save in that folder. Choose another one.")
	}
	f.Close()
	return os.Remove(f.Name())
}

func real(p string) string {
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	return p
}
