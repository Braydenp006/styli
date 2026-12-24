package update

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

// Prefixes of what a swap puts beside the program while it changes: the new files before, the old ones after. The name
// after the prefix stays whole, because Windows starts a program by its .exe and macOS an app by its .app.
const (
	newPrefix = ".styli-new-"
	oldPrefix = ".styli-old-"
)

// maxUnpacked is far above what Styli needs: a stop for an archive that would fill the disk.
const maxUnpacked = 2 << 30

// unpack takes a .tar.gz or .zip apart into dir, which must not be there yet. Links and paths that lead out are refused.
func unpack(archive, dir string) error {
	if err := os.Mkdir(dir, 0o700); err != nil {
		return err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	left := int64(maxUnpacked)
	put := func(name string, mode fs.FileMode, r io.Reader) error {
		name = strings.TrimSuffix(name, "/")
		if !filepath.IsLocal(filepath.FromSlash(name)) {
			return fmt.Errorf("the archive holds a path that leads out of it: %q", name)
		}
		if mode.IsDir() {
			return root.MkdirAll(filepath.FromSlash(name), 0o755)
		}
		if !mode.IsRegular() {
			return fmt.Errorf("the archive holds something that isn't a file: %q", name)
		}
		if err := root.MkdirAll(filepath.Dir(filepath.FromSlash(name)), 0o755); err != nil {
			return err
		}
		perm := fs.FileMode(0o644)
		if mode&0o111 != 0 {
			perm = 0o755
		}
		f, err := root.OpenFile(filepath.FromSlash(name), os.O_CREATE|os.O_EXCL|os.O_WRONLY, perm)
		if err != nil {
			return err
		}
		n, err := io.Copy(f, io.LimitReader(r, left+1))
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if left -= n; err == nil && left < 0 {
			err = errors.New("the archive is too big")
		}
		return err
	}
	if strings.HasSuffix(archive, ".zip") {
		z, err := zip.OpenReader(archive)
		if err != nil {
			return err
		}
		defer z.Close()
		for _, f := range z.File {
			if strings.HasPrefix(f.Name, "__MACOSX/") { // what macOS adds about the files, not a file of the app
				continue
			}
			r, err := f.Open()
			if err != nil {
				return err
			}
			err = put(f.Name, f.Mode(), r)
			r.Close()
			if err != nil {
				return err
			}
		}
		return nil
	}
	f, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	t := tar.NewReader(gz)
	for {
		h, err := t.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if err := put(h.Name, h.FileInfo().Mode(), t); err != nil {
			return err
		}
	}
}

// Swap is a change of files that can be taken back: each path in At gets a new file or folder, and what was there is
// kept beside it.
type Swap struct {
	At []string `json:"at"`
	// Fresh are the ones of At that had nothing there before: taking back means removing them.
	Fresh []string `json:"fresh,omitempty"`
}

func beside(prefix, at string) string {
	return filepath.Join(filepath.Dir(at), prefix+filepath.Base(at))
}

// Old is where what was at a path is kept.
func Old(at string) string { return beside(oldPrefix, at) }

// swap puts each from[i] at at[i]. The copies are made and flushed first, so what can fail (a full disk, a folder that
// can't be written) fails before anything has changed; and what fails later puts everything back.
func swap(from, at []string) (Swap, error) {
	var s Swap
	defer func() {
		for _, p := range at {
			os.RemoveAll(beside(newPrefix, p))
		}
	}()
	for i, p := range at {
		os.RemoveAll(beside(newPrefix, p))
		if err := copyAll(from[i], beside(newPrefix, p)); err != nil {
			return s, err
		}
	}
	for _, p := range at {
		if err := replace(p, &s); err != nil {
			return s, errors.Join(err, s.Undo())
		}
	}
	return s, nil
}

func replace(p string, s *Swap) error {
	if err := os.RemoveAll(Old(p)); err != nil {
		return err
	}
	fi, err := os.Lstat(p)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		s.Fresh = append(s.Fresh, p)
	case err != nil:
		return err
	case fi.Mode().IsRegular() && runtime.GOOS != "windows" && os.Link(p, Old(p)) == nil:
		// The old file has a second name now, and the rename below takes its place in one step: a power cut never
		// leaves the program missing. Windows can't replace a running program, and a folder has no second name.
	default:
		if err := os.Rename(p, Old(p)); err != nil {
			return err
		}
	}
	s.At = append(s.At, p) // from here on there is something to take back
	return os.Rename(beside(newPrefix, p), p)
}

// Undo puts back what was there. It can be called again after it failed part way.
func (s Swap) Undo() error {
	var errs []error
	for _, p := range s.At {
		if slices.Contains(s.Fresh, p) {
			errs = append(errs, os.RemoveAll(p))
			continue
		}
		if _, err := os.Lstat(Old(p)); errors.Is(err, fs.ErrNotExist) {
			continue // this one is back already: what is at p is the old version, not to be removed
		}
		err := os.RemoveAll(p)
		if err == nil {
			err = os.Rename(Old(p), p)
		}
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

// Clean removes what was kept. A program that still runs can't be removed on Windows: the next start tries again.
func (s Swap) Clean() {
	for _, p := range s.At {
		os.RemoveAll(Old(p))
	}
}

func copyAll(from, to string) error {
	return filepath.WalkDir(from, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(from, p)
		if err != nil {
			return err
		}
		dst := filepath.Join(to, rel)
		if d.IsDir() {
			return os.Mkdir(dst, 0o755)
		}
		fi, err := d.Info()
		if err != nil {
			return err
		}
		in, err := os.Open(p)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, fi.Mode().Perm())
		if err != nil {
			return err
		}
		_, err = io.Copy(out, in)
		if err == nil {
			err = out.Sync()
		}
		if cerr := out.Close(); err == nil {
			err = cerr
		}
		return err
	})
}
