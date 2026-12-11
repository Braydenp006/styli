package vault

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// hashMemo remembers the hash of files that have been still for a while, so
// a check made under the vault's lock need not read a large PDF again: it is
// hashed first, outside the lock (warm), and the check finds it here.
//
// A remembered hash is used only while the file's identity, size and
// modification and change times are unchanged, and only for a file that had not changed
// for quietFor when it was hashed: a write after that always moves the
// modification time on, even on a file system whose clock is coarse.
type hashMemo struct {
	mu sync.Mutex
	m  map[string]memoEntry
}

type memoEntry struct {
	fi   os.FileInfo
	hash string
}

const (
	quietFor     = 2 * time.Second
	memoMaxFiles = 100000  // forgotten all at once beyond this
	warmFrom     = 1 << 20 // smaller files are quick to hash under the lock
)

func same(a, b os.FileInfo) bool {
	return os.SameFile(a, b) && a.Size() == b.Size() && a.ModTime().Equal(b.ModTime()) && changeTime(a) == changeTime(b)
}

// hash returns the hash of the file at p, from memory when it can.
func (h *hashMemo) hash(p string) (string, error) {
	fi, err := os.Stat(p)
	if err != nil {
		return "", err
	}
	h.mu.Lock()
	e, ok := h.m[p]
	h.mu.Unlock()
	if ok && same(e.fi, fi) {
		return e.hash, nil
	}
	sum, err := hashFile(p)
	if err != nil {
		return "", err
	}
	after, err := os.Stat(p)
	if err == nil && same(fi, after) && time.Since(fi.ModTime()) > quietFor {
		h.mu.Lock()
		if h.m == nil || len(h.m) >= memoMaxFiles {
			h.m = map[string]memoEntry{}
		}
		h.m[p] = memoEntry{fi, sum}
		h.mu.Unlock()
	}
	return sum, nil
}

// warm hashes the files of g ahead, outside the vault's lock, so the checks
// done under it are quick. Best effort: whatever it misses is hashed later.
func (v *Vault) warm(g Group) {
	for _, f := range g.all() {
		p, err := v.absOf(&g, f.Path)
		if err != nil {
			continue
		}
		if fi, err := os.Stat(p); err == nil && fi.Size() >= warmFrom {
			v.hashes.hash(p)
		}
	}
}

// warmID is warm for the group id as the vault has it now.
func (v *Vault) warmID(id string) {
	if !idRe.MatchString(id) {
		return
	}
	v.mu.Lock()
	g, err := v.load(id)
	v.mu.Unlock()
	if err == nil {
		v.warm(g)
	}
}

// WarmScan hashes, outside the vault's lock, the files a Rescan would have to
// read (new, or changed in size or time since the last scan), so the Rescan
// that follows finds most of them remembered and holds the lock briefly.
// Best effort; it changes nothing.
func (v *Vault) WarmScan() {
	v.mu.Lock()
	known := make(map[string]cached, len(v.seen))
	for k, c := range v.seen {
		known[k] = c
	}
	v.mu.Unlock()
	filepath.WalkDir(v.root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || p == v.root {
			return nil
		}
		if d.IsDir() {
			if strings.HasPrefix(d.Name(), ".") {
				return fs.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() || ignored(d.Name()) {
			return nil
		}
		fi, err := d.Info()
		if err != nil || time.Since(fi.ModTime()) <= quietFor {
			return nil // too fresh to remember: the scan reads it, or waits for it
		}
		rel, err := filepath.Rel(v.root, p)
		if err != nil {
			return nil
		}
		if c, ok := known[filepath.ToSlash(rel)]; ok && c.size == fi.Size() && c.mod.Equal(fi.ModTime()) {
			return nil
		}
		v.hashes.hash(p)
		return nil
	})
}
