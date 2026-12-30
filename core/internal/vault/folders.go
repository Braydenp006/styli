package vault

import (
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

// Folders and empty folders: the places notes go. A folder is an ordinary directory of the notes folder, and the
// library lists it whether or not a note is in it yet. Folders are not groups: nothing about them syncs, so an empty
// folder is this device's until a note is moved into it.

// Folders lists every folder in the vault at every depth ("Maths", "Maths/2026"), empty ones included, by name.
// Hidden folders (.ids and anything else starting with a dot) and handwritten notebooks (folders named *.ink) are
// left out, with what is inside them: those are not places a note is put.
func (v *Vault) Folders() ([]string, error) {
	out := []string{}
	err := filepath.WalkDir(v.root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if p != v.root && os.IsNotExist(err) {
				return nil // vanished while we walked
			}
			return err
		}
		if p == v.root || !d.IsDir() {
			return nil
		}
		if strings.HasPrefix(d.Name(), ".") || strings.EqualFold(path.Ext(d.Name()), ".ink") {
			return fs.SkipDir
		}
		rel, err := filepath.Rel(v.root, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		out = append(out, rel)
		if strings.Count(rel, "/") >= 8 { // deep enough for anyone; stops a link loop
			return fs.SkipDir
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i]) < strings.ToLower(out[j]) })
	return out, nil
}

// CreateFolder makes an empty folder at p, with any folders above it, and answers its path. ErrBadPath if p can't be
// a folder's path (a name starting with a dot, a colon, a notebook's *.ink), ErrExists if that folder, or one spelled
// with other capitals, is there already.
func (v *Vault) CreateFolder(p string) (string, error) {
	p = path.Clean(strings.TrimSpace(strings.ReplaceAll(p, "\\", "/")))
	if p == "" || p == "." || p == ".." || strings.HasPrefix(p, "../") || strings.HasPrefix(p, "/") {
		return "", ErrBadPath
	}
	for _, part := range strings.Split(p, "/") {
		if !folderName(part) {
			return "", ErrBadPath
		}
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	abs, err := v.abs(p)
	if err != nil {
		return "", err
	}
	if v.strays(p) {
		return "", ErrBadPath // inside a notebook: its files are the app's
	}
	if _, err := os.Lstat(abs); err == nil {
		return "", ErrExists
	} else if !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	if err := noTwin(abs, ""); err != nil {
		return "", err // a folder spelled with other capitals: one folder on Windows, macOS and Android
	}
	if err := v.mkdirs(abs); err != nil {
		return "", err
	}
	return p, nil
}

// folderName says whether a typed name can be one part of a folder's path: no slashes, colons, < > " | ? * or
// control characters, no dot or space at either end (hidden, or dropped by Windows), and not ending in .ink (that is a
// notebook's folder).
func folderName(name string) bool {
	if name == "" || name == "." || name == ".." || len(name) > 120 {
		return false
	}
	if strings.HasPrefix(name, ".") || strings.HasSuffix(name, ".") || strings.HasSuffix(name, " ") ||
		strings.ContainsAny(name, "/\\:<>\"|?*") || strings.EqualFold(path.Ext(name), ".ink") {
		return false
	}
	for _, r := range name {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	return true
}
