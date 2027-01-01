package handover

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"styli/core/internal/atomicfile"
	"styli/core/internal/recovery"
)

// AsideDir is where Finish moves this machine's own files that the atrium did
// not have, inside the vault: nothing is deleted.
const AsideDir = ".ids/handover"

// Finish puts a finished copy in place, at the start of the app and before the
// vault is opened: the vault at vaultRoot becomes the old atrium's, and the
// files from outside the vault go to configDir. A file of this machine's that
// the atrium did not have, or had otherwise, is moved to AsideDir, never
// deleted. It returns the statement, or nil if no copy was waiting. It can be
// run again after a crash: what is in place already is left.
//
// The caller has set this device's own sync records aside first, and after it
// clears the copy with Clear, once the app's records say it is the atrium.
func Finish(dir, vaultRoot, configDir string) (*recovery.Statement, error) {
	if !Ready(dir) {
		return nil, nil
	}
	var m Manifest
	if err := readJSON(filepath.Join(dir, manifestFile), &m); err != nil {
		return nil, err
	}
	var st recovery.Statement
	if err := readJSON(filepath.Join(dir, statementFile), &st); err != nil {
		return nil, err
	}
	want := map[string]File{}
	for _, f := range m.Files {
		if !ValidPath(f.Path) {
			return nil, fmt.Errorf("handover: the copy lists a file that cannot be handed over: %q", f.Path)
		}
		want[f.Path] = f
	}
	var h hasher
	aside := filepath.Join(vaultRoot, filepath.FromSlash(AsideDir), "set-aside-"+strconv.FormatInt(time.Now().UnixMilli(), 10))
	moveAside := func(rel string) error {
		dst := filepath.Join(aside, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		return os.Rename(filepath.Join(vaultRoot, filepath.FromSlash(rel)), dst)
	}

	// What is here and the atrium did not have goes aside; what is here as the
	// atrium has it stays.
	inPlace := map[string]bool{}
	err := filepath.WalkDir(vaultRoot, func(full string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(vaultRoot, full)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if rel == "." {
			return nil
		}
		if skip(rel) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() || !d.Type().IsRegular() {
			return nil
		}
		f, ok := want[VaultPrefix+rel]
		if ok {
			fi, err := d.Info()
			if err != nil {
				return err
			}
			if sum, err := h.hash(full, fi); err == nil && sum == f.Hash {
				inPlace[f.Path] = true
				return nil
			}
		}
		return moveAside(rel)
	})
	if err != nil {
		return nil, fmt.Errorf("handover: setting this machine's own files aside: %w", err)
	}

	for _, f := range m.Files {
		if inPlace[f.Path] {
			continue
		}
		src := filepath.Join(dir, copyDir, filepath.FromSlash(f.Path))
		var dst string
		switch {
		case strings.HasPrefix(f.Path, VaultPrefix):
			dst = filepath.Join(vaultRoot, filepath.FromSlash(strings.TrimPrefix(f.Path, VaultPrefix)))
		case f.Path == SeqFile:
			dst = filepath.Join(configDir, "seq")
		case f.Path == AIFile:
			dst = filepath.Join(configDir, "ai", "ai.db")
			if err := setAsideAI(configDir, src); err != nil {
				return nil, err
			}
		}
		if err := place(src, dst, f.Hash); err != nil {
			return nil, fmt.Errorf("handover: putting %s in place: %w", f.Path, err)
		}
	}
	return &st, nil
}

// setAsideAI moves this machine's own AI queue folder aside, once, before the
// atrium's database goes in (a device has none, as a rule).
func setAsideAI(configDir, src string) error {
	ai := filepath.Join(configDir, "ai")
	if _, err := os.Stat(src); err != nil {
		return nil // placed already, on a run that stopped later
	}
	if _, err := os.Stat(ai); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return os.Rename(ai, filepath.Join(configDir, "ai-set-aside-"+strconv.FormatInt(time.Now().UnixMilli(), 10)))
}

// place moves the copied file src to dst, checking its hash. src may be on
// another disk than dst, so it is copied when it cannot be renamed.
func place(src, dst, hash string) error {
	if sum, err := HashFile(dst); err == nil && sum == hash {
		os.Remove(src)
		return nil // in place already
	}
	if sum, err := HashFile(src); err != nil {
		return err
	} else if sum != hash {
		return fmt.Errorf("the copy of it is not as the atrium listed it")
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	_, err = atomicfile.WriteIf(dst, in, true, func(sum string) error {
		if sum != hash {
			return errors.New("the copy of it changed while it was moved")
		}
		return nil
	})
	in.Close()
	if err != nil {
		return err
	}
	return os.Remove(src)
}

// Clear removes a finished copy, once Finish has put it in place and the app's
// records say this machine is the atrium.
func Clear(dir string) error {
	if err := os.Remove(filepath.Join(dir, readyFile)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	for _, n := range []string{copyDir, manifestFile, statementFile, askFile, answerFile} {
		if err := os.RemoveAll(filepath.Join(dir, n)); err != nil {
			return err
		}
	}
	return nil
}

func readJSON(p string, v any) error {
	f, err := os.Open(p)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := json.NewDecoder(io.LimitReader(f, 1<<30)).Decode(v); err != nil {
		return fmt.Errorf("handover: %s: %w", p, err)
	}
	return nil
}
