package handover

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"styli/core/internal/atomicfile"
)

// A manifest lists every file the new machine copies, with its hash. Paths are
// slash-separated and start with the place the file belongs:
//
//	vault/...    the vault folder, .ids/ included
//	config/seq   the atrium's copy of the change counter (outside the vault, so
//	             a restored vault is noticed; without it the new atrium would
//	             take itself for a restored one and every device would do a full check)
//	config/ai.db the AI queue, which holds the AI's output
const (
	VaultPrefix  = "vault/"
	ConfigPrefix = "config/"
	SeqFile      = ConfigPrefix + "seq"
	AIFile       = ConfigPrefix + "ai.db"
)

// File is one file in a manifest.
type File struct {
	Path string `json:"path"`
	Size int64  `json:"size"`
	Hash string `json:"hash"` // hex SHA-256
}

// Manifest is the list of files at one moment, with the counter they belong to.
type Manifest struct {
	Epoch string `json:"epoch"`
	Seq   uint64 `json:"seq"`
	Files []File `json:"files"` // sorted by Path
}

// Digest is one hash over the whole manifest: the new machine sends the digest
// of what it copied and checked, and the old atrium signs only if its own is
// the same, so nothing that changed after the check is left behind.
func (m Manifest) Digest() string {
	b, _ := json.Marshal(m)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// skip says whether a vault file stays behind: the lock that says the vault is
// open, temp files, and what was set aside before. The atrium's own sync
// records (its counter and epoch, in .ids/sync) go with the vault, so devices
// carry on with no full check.
func skip(rel string) bool {
	base := path.Base(rel)
	return rel == ".ids/lock" || strings.HasPrefix(base, atomicfile.TmpPrefix) ||
		// what a device folder set aside when it became an atrium, and what
		// an earlier handover set aside: they stay on that machine
		(path.Dir(rel) == ".ids/sync" && strings.HasPrefix(base, "set-aside-")) ||
		rel == AsideDir || strings.HasPrefix(rel, AsideDir+"/")
}

// ValidPath says whether p is a path a manifest may hold: inside its place,
// with nothing that climbs out.
func ValidPath(p string) bool {
	if p == SeqFile || p == AIFile {
		return true
	}
	rel, ok := strings.CutPrefix(p, VaultPrefix)
	if !ok || rel == "" || !fs.ValidPath(rel) || strings.Contains(rel, "\\") || strings.ContainsRune(rel, 0) {
		return false
	}
	return !skip(rel)
}

// hasher hashes files, remembering the hash of a file whose size and time have
// not changed, so a manifest made again need not read everything again.
type hasher struct {
	mu   sync.Mutex
	seen map[string]seenFile
}

type seenFile struct {
	size int64
	mod  time.Time
	hash string
}

func (h *hasher) hash(full string, fi fs.FileInfo) (string, error) {
	h.mu.Lock()
	s, ok := h.seen[full]
	h.mu.Unlock()
	if ok && s.size == fi.Size() && s.mod.Equal(fi.ModTime()) {
		return s.hash, nil
	}
	sum, err := HashFile(full)
	if err != nil {
		return "", err
	}
	h.mu.Lock()
	if h.seen == nil {
		h.seen = map[string]seenFile{}
	}
	h.seen[full] = seenFile{fi.Size(), fi.ModTime(), sum}
	h.mu.Unlock()
	return sum, nil
}

// HashFile is the hex SHA-256 of the file at p.
func HashFile(p string) (string, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// makeManifest lists the vault at root and the extra files (manifest path →
// file on disk; one that does not exist is left out).
func (h *hasher) makeManifest(root string, extra map[string]string, epoch string, seq uint64) (Manifest, error) {
	m := Manifest{Epoch: epoch, Seq: seq, Files: []File{}}
	err := filepath.WalkDir(root, func(full string, d fs.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) && full != root {
				return nil // gone while listing; the check that follows the copy catches it
			}
			return err
		}
		rel, err := filepath.Rel(root, full)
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
		if !d.Type().IsRegular() {
			return nil // folders are made as files land; links are not followed
		}
		fi, err := d.Info()
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		sum, err := h.hash(full, fi)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		m.Files = append(m.Files, File{Path: VaultPrefix + rel, Size: fi.Size(), Hash: sum})
		return nil
	})
	if err != nil {
		return Manifest{}, err
	}
	for p, full := range extra {
		fi, err := os.Stat(full)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return Manifest{}, err
		}
		sum, err := h.hash(full, fi)
		if err != nil {
			return Manifest{}, err
		}
		m.Files = append(m.Files, File{Path: p, Size: fi.Size(), Hash: sum})
	}
	slices.SortFunc(m.Files, func(a, b File) int { return strings.Compare(a.Path, b.Path) })
	return m, nil
}
