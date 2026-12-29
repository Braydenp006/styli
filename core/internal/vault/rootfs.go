package vault

import (
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"styli/core/internal/atomicfile"
)

// Every file the vault opens, writes, moves or removes inside its folder goes through an os.Root held on that folder.
// abs refuses symlinks, but it checks before the file is used; a program swapping a folder for a symlink in between
// could otherwise send a read or a write outside the vault. Through the root, nothing leaves the folder.
// Paths outside the folder (the counter's copy in the config folder) use the os package as before.

// openRoot opens the vault folder as an os.Root, closed when the vault is no longer used.
func (v *Vault) openRoot() error {
	r, err := os.OpenRoot(v.root)
	if err != nil {
		return err
	}
	v.dir = r
	runtime.AddCleanup(v, func(r *os.Root) { r.Close() }, r)
	return nil
}

// inRoot is p's path inside the vault folder, or false if p is outside it.
func (v *Vault) inRoot(p string) (string, bool) {
	if v.dir == nil {
		return "", false
	}
	rel, err := filepath.Rel(v.root, p)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", false
	}
	return rel, true
}

func (v *Vault) fsOpen(p string) (*os.File, error) {
	if rel, ok := v.inRoot(p); ok {
		return v.dir.Open(rel)
	}
	return os.Open(p)
}

func (v *Vault) fsOpenFile(p string, flag int, perm fs.FileMode) (*os.File, error) {
	if rel, ok := v.inRoot(p); ok {
		return v.dir.OpenFile(rel, flag, perm)
	}
	return os.OpenFile(p, flag, perm)
}

func (v *Vault) fsReadFile(p string) ([]byte, error) {
	if rel, ok := v.inRoot(p); ok {
		return v.dir.ReadFile(rel)
	}
	return os.ReadFile(p)
}

// fsReadDir is os.ReadDir: the entries sorted by name.
func (v *Vault) fsReadDir(p string) ([]os.DirEntry, error) {
	rel, ok := v.inRoot(p)
	if !ok {
		return os.ReadDir(p)
	}
	f, err := v.dir.Open(rel)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	es, err := f.ReadDir(-1)
	slices.SortFunc(es, func(a, b os.DirEntry) int { return strings.Compare(a.Name(), b.Name()) })
	return es, err
}

func (v *Vault) fsRemove(p string) error {
	atomicfile.BeforeChange(p)
	if rel, ok := v.inRoot(p); ok {
		return v.dir.Remove(rel)
	}
	return os.Remove(p)
}

func (v *Vault) fsRemoveAll(p string) error {
	atomicfile.BeforeChange(p)
	if rel, ok := v.inRoot(p); ok {
		if rel == "." {
			return &os.PathError{Op: "removeall", Path: p, Err: fs.ErrInvalid}
		}
		return v.dir.RemoveAll(rel)
	}
	return os.RemoveAll(p)
}

func (v *Vault) fsMkdirAll(p string, perm fs.FileMode) error {
	if rel, ok := v.inRoot(p); ok {
		if rel == "." {
			return nil
		}
		return v.dir.MkdirAll(rel, perm)
	}
	return os.MkdirAll(p, perm)
}

// fsRename moves within the vault folder through the root; a move with either end outside it uses os.Rename.
func (v *Vault) fsRename(from, to string) error {
	atomicfile.BeforeChange(from)
	a, ok1 := v.inRoot(from)
	b, ok2 := v.inRoot(to)
	if ok1 && ok2 {
		return v.dir.Rename(a, b)
	}
	return os.Rename(from, to)
}

func (v *Vault) fsLink(from, to string) error {
	a, ok1 := v.inRoot(from)
	b, ok2 := v.inRoot(to)
	if ok1 && ok2 {
		return v.dir.Link(a, b)
	}
	return os.Link(from, to)
}

// writeAtomic is atomicfile.Write, through the root for paths in the vault folder.
func (v *Vault) writeAtomic(dst string, r io.Reader, overwrite bool) (string, error) {
	return v.writeIf(dst, r, overwrite, nil)
}

func (v *Vault) writeIf(dst string, r io.Reader, overwrite bool, ok func(string) error) (string, error) {
	if rel, in := v.inRoot(dst); in {
		return atomicfile.WriteRootIf(v.dir, rel, r, overwrite, ok)
	}
	return atomicfile.WriteIf(dst, r, overwrite, ok)
}

// readCapped reads a note, refusing one over MaxNoteSize.
func (v *Vault) readCapped(path string) ([]byte, error) {
	f, err := v.fsOpen(path)
	if err != nil {
		return nil, err
	}
	return readCappedFile(f)
}
