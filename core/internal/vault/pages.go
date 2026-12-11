package vault

import (
	"bufio"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Deleted pages of a notebook. The app deletes a page by moving its log to the
// notebook's .deleted folder, under the same name, and that is the only thing
// that counts as deleting it: a page that is just not there is missing, and no
// device is ever told to delete it. A page deleted elsewhere is moved to
// .deleted here too, so its log is never erased, and a page whose log is back
// in the notebook's folder is not deleted any more.
const deletedDir = ".deleted"

const Cover = "cover.stylog" // taking it off moves it to .deleted/cover-<time>.stylog

// Deletable says whether a file of a notebook can be deleted from it: a log
// directly in its folder.
func Deletable(name string) bool { return isPage(name) && !strings.Contains(name, "/") }

// deletedPages finds which of the group's pages were deleted, in the folder dir
// as scanned: not there, and in .deleted as the record has them or with more
// added since. Any other log there is an older one, and proves nothing. fresh
// is true if a log was too fresh to tell.
func (v *Vault) deletedPages(g *Group, dir string, s scanned, now time.Time) (gone map[string]string, fresh bool, err error) {
	gone = map[string]string{}
	for _, f := range g.Files {
		name := g.name(f)
		if s.on[name] || !Deletable(name) {
			continue
		}
		in, err := v.abs(dir + "/" + deletedDir)
		if err != nil {
			return nil, false, err
		}
		logs := []string{filepath.Join(in, name)}
		if name == Cover {
			// Not filepath.Glob: the folder's own name may hold a "[".
			ents, err := v.fsReadDir(in)
			if err != nil && !errors.Is(err, fs.ErrNotExist) {
				return nil, false, err
			}
			for _, e := range ents {
				if strings.HasPrefix(e.Name(), "cover-") && isPage(e.Name()) {
					logs = append(logs, filepath.Join(in, e.Name()))
				}
			}
		}
		for _, p := range logs {
			fi, err := os.Lstat(p)
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			if err != nil {
				return nil, false, err
			}
			if !fi.Mode().IsRegular() {
				continue
			}
			if d := now.Sub(fi.ModTime()); d >= 0 && d < Settle {
				fresh = true
				continue
			}
			h, start, err := grewFrom(p, f.Version)
			if err != nil && !errors.Is(err, fs.ErrNotExist) {
				return nil, false, err
			}
			if start >= 0 {
				gone[name] = h
				break
			}
		}
		if gone[name] != "" {
			// Looked at once more: an undo may have put it back while we read.
			if p, err := v.abs(dir + "/" + name); err != nil {
				return nil, false, err
			} else if _, err := os.Lstat(p); !errors.Is(err, fs.ErrNotExist) {
				delete(gone, name)
				fresh = true
			}
		}
	}
	return gone, fresh, nil
}

// grewFrom returns the hash of the log p, and how long its start that is the
// version ver is: all of it, or up to the end of some record; -1 if ver is neither.
func grewFrom(p, ver string) (string, int64, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", -1, err
	}
	defer f.Close()
	h := sha256.New()
	r := bufio.NewReader(f)
	start, at := int64(-1), int64(0)
	for {
		n, err := binary.ReadUvarint(r) // each record is its length, then itself
		if err != nil || n > 1<<40 {
			break
		}
		head := binary.AppendUvarint(nil, n)
		h.Write(head)
		at += int64(len(head)) + int64(n)
		if _, err := io.CopyN(h, r, int64(n)); err != nil {
			break
		}
		if hex.EncodeToString(h.Sum(nil)) == ver { // Sum leaves h as it is
			start = at
			break
		}
	}
	// A cut record at the end stops the walk, so the whole file is hashed apart.
	whole, err := hashFile(p)
	if whole == ver {
		if fi, serr := f.Stat(); serr == nil {
			start = fi.Size()
		}
	}
	return whole, start, err
}

func deletedPath(page string) string {
	return filepath.Join(filepath.Dir(page), deletedDir, filepath.Base(page))
}

// setPageAside moves a page's log, if it is still the version was, to .deleted.
// A page that is not there has been moved already, or is missing.
func (v *Vault) setPageAside(page, was string) error {
	h, err := hashFile(page)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if h != was {
		return ErrConflict
	}
	to := deletedPath(page)
	if fi, err := os.Lstat(filepath.Dir(to)); err == nil && !fi.IsDir() {
		return ErrBadPath // a link, perhaps: never moved out of the vault
	}
	if err := v.mkdirs(filepath.Dir(to)); err != nil {
		return err
	}
	if err := makeRoom(to); err != nil {
		return err
	}
	return v.fsRename(page, to)
}

// bringPageBack moves the page's log back from .deleted if it is the version
// ver there, and says whether it was. Any other log of that name is kept under
// another, so the page does not look deleted if its file goes missing later.
func (v *Vault) bringPageBack(page, ver string) (bool, error) {
	from := deletedPath(page)
	if fi, err := os.Lstat(filepath.Dir(from)); err == nil && !fi.IsDir() {
		return false, ErrBadPath
	}
	h, err := hashFile(from)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return false, err
	}
	if h == ver {
		return true, v.fsRename(from, page)
	}
	return false, makeRoom(from)
}

// makeRoom renames the file p, if there is one, to a free name.
func makeRoom(p string) error {
	if _, err := os.Lstat(p); errors.Is(err, fs.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	// One look at the folder finds the highest number used, rather than
	// trying each name in turn.
	ents, err := os.ReadDir(filepath.Dir(p))
	if err != nil {
		return err
	}
	prefix, top := filepath.Base(p)+".", 0
	for _, e := range ents {
		if s, ok := strings.CutPrefix(e.Name(), prefix); ok {
			if n, err := strconv.Atoi(s); err == nil && n > top && strconv.Itoa(n) == s {
				top = n
			}
		}
	}
	for n := top + 1; ; n++ { // more than one only if names differ just in case
		to := fmt.Sprintf("%s.%d", p, n)
		if _, err := os.Lstat(to); errors.Is(err, fs.ErrNotExist) {
			return os.Rename(p, to)
		} else if err != nil {
			return err
		}
	}
}
