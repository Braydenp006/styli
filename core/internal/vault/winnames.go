package vault

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"
)

// Windows cannot hold some names that Linux, FreeBSD and Android can (docs/WINDOWS-NAMES.md): device names such as CON
// or LPT1 (or CONIN$) with any extension, the characters < > : " / \ | ? * and control characters, and a name that ends in a dot or
// a space. On Windows, writing CON.md can open the console and report success, so a note would be "saved" and gone.
// The vault refuses such a name wherever it makes one, on every OS, so no machine makes a vault that cannot move to
// Windows; the atrium renames any it already holds at start (RenameUnportable); and on Windows, abs refuses them
// even for reading.

// CONIN$ and CONOUT$ are the console's input and output, as Go's own path rules (internal/filepathlite) count them.
var winDevices = map[string]bool{"CON": true, "PRN": true, "AUX": true, "NUL": true, "CONIN$": true, "CONOUT$": true}

func init() {
	for _, p := range []string{"COM", "LPT"} {
		for _, d := range []string{"0", "1", "2", "3", "4", "5", "6", "7", "8", "9", "¹", "²", "³"} {
			winDevices[p+d] = true
		}
	}
}

// portableName says whether one name (no slashes) is safe on Windows.
func portableName(name string) bool {
	if name == "" || !utf8.ValidString(name) || strings.HasSuffix(name, ".") || strings.HasSuffix(name, " ") {
		return false
	}
	for _, r := range name {
		if r < 0x20 || r == 0x7f || strings.ContainsRune(`<>:"/\|?*`, r) {
			return false
		}
	}
	stem, _, _ := strings.Cut(name, ".") // CON.md and NUL.tar.gz are the device too
	return !winDevices[strings.ToUpper(strings.TrimRight(stem, " "))]
}

// portablePath says whether every name in a vault-relative path is safe on Windows.
func portablePath(rel string) bool {
	if rel == "." {
		return true
	}
	for _, part := range strings.Split(rel, "/") {
		if !portableName(part) {
			return false
		}
	}
	return true
}

// PortablePath is portablePath for other packages: paths and the AI's filer check a name they make with it.
func PortablePath(rel string) bool { return portablePath(rel) }

// ErrNotPortable is a name Windows can't use. It is an ErrBadPath, so callers that handle that need no change.
var ErrNotPortable = fmt.Errorf("%w: Windows can't use this name", ErrBadPath)

// portableName fixed: a device name gets "-1" on its stem, bad characters become "-", a trailing dot or space goes.
// The result may still clash with another name; the caller numbers it.
func portableFix(name string) string {
	var b strings.Builder
	for _, r := range name {
		if r < 0x20 || r == 0x7f || strings.ContainsRune(`<>:"/\|?*`, r) || r == utf8.RuneError {
			b.WriteByte('-')
		} else {
			b.WriteRune(r)
		}
	}
	s := strings.TrimRight(b.String(), ". ")
	if s == "" {
		s = "-"
	}
	stem, rest, dot := strings.Cut(s, ".")
	if winDevices[strings.ToUpper(strings.TrimRight(stem, " "))] {
		s = strings.TrimRight(stem, " ") + "-1"
		if dot {
			s += "." + rest
		}
	}
	return s
}

// portableAbs is ErrNotPortable if a disk path inside the vault has a name Windows can't use.
func (v *Vault) portableAbs(abs string) error {
	rel, err := filepath.Rel(v.root, abs)
	if err != nil || !portablePath(filepath.ToSlash(rel)) {
		return ErrNotPortable
	}
	return nil
}

// RenameUnportable renames the notes and notebooks whose paths hold a name Windows can't use, as RenameTwins does
// for twins: each bad name in the path is fixed (portableFix), and a final name that is then taken gets "-1", "-2"...
// A folder's fixed name is the same for every note in it, so they stay together. Each rename is an Apply, which devices
// pull as a rename. Only the atrium runs it, at start, after RenameTwins.
func (v *Vault) RenameUnportable() ([]Twin, error) {
	gs, err := v.List()
	if err != nil {
		return nil, err
	}
	taken := map[string]bool{}
	for _, g := range gs {
		if g.Dir != "" {
			taken[strings.ToLower(g.Dir)] = true
		}
		for _, f := range g.all() {
			taken[strings.ToLower(f.Path)] = true
		}
	}
	fixPath := func(p string) string {
		parts := strings.Split(p, "/")
		for i, part := range parts {
			if !portableName(part) {
				parts[i] = portableFix(part)
			}
		}
		return strings.Join(parts, "/")
	}
	var done []Twin
	var failed error
	for _, g := range gs {
		var from []string
		if g.Dir != "" {
			if !portablePath(g.Dir) {
				from = append(from, g.Dir)
			}
		} else {
			for _, f := range g.all() {
				if !portablePath(f.Path) {
					from = append(from, f.Path)
				}
			}
		}
		for _, old := range from {
			to := fixPath(old)
			if isMD(to) != isMD(old) { // "Draft.md " is a file, not a note: it stays one
				to += "-1"
			}
			if taken[strings.ToLower(to)] {
				if to, err = v.freeTwinName(to, taken); err != nil {
					return done, err
				}
			} else if abs, err := v.abs(to); err != nil {
				return done, err
			} else if _, err := os.Lstat(abs); err == nil {
				if to, err = v.freeTwinName(to, taken); err != nil {
					return done, err
				}
			}
			var want Group
			if g.Dir != "" {
				want = g.InDir(to)
			} else {
				want = g
				want.Files = slices.Clone(g.Files)
				if g.Note != nil {
					n := *g.Note
					want.Note = &n
				}
				for _, f := range want.all() {
					if f.Path == old {
						f.Path = to
					}
				}
			}
			saved, err := v.Apply(g.ID, g.Rev, want)
			if err != nil { // the others are still renamed; this one is tried again at the next start
				failed = errors.Join(failed, fmt.Errorf("renaming %s to %s: %w", old, to, err))
				break
			}
			taken[strings.ToLower(to)] = true
			g = saved
			done = append(done, Twin{g.ID, old, to})
		}
	}
	return done, failed
}

// ActAsWindows makes this vault refuse names Windows can't use even to read, as it does on Windows. Only tests call
// it, to try a Windows device or atrium on another OS.
func (v *Vault) ActAsWindows() { v.windows = true }
