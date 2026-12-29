// Package atomicfile writes files so a crash leaves the old file or the new
// one, never half of one.
package atomicfile

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sync/atomic"
)

// TmpPrefix starts the name of every temp file this package leaves while
// writing. Code that scans folders skips names starting with ".".
const TmpPrefix = ".styli-tmp-"

// ErrExists means dst exists and overwrite was not allowed.
var ErrExists = errors.New("already exists")

// ErrOffset means Append found dst a different length than the caller expected.
var ErrOffset = errors.New("the file is not the length expected")

var beforeWrite atomic.Pointer[func(dst string)]

// SetBeforeWrite sets f (nil clears it) to be called with the destination
// before every Write. It exists for tests that simulate a crash by panicking
// in f: nothing has been written yet when it runs.
func SetBeforeWrite(f func(dst string)) {
	if f == nil {
		beforeWrite.Store(nil)
		return
	}
	beforeWrite.Store(&f)
}

var beforeChange atomic.Pointer[func(p string)]

// SetBeforeChange sets f (nil clears it) to be called by BeforeChange. It is
// SetBeforeWrite for the vault's moves and removals.
func SetBeforeChange(f func(p string)) {
	if f == nil {
		beforeChange.Store(nil)
		return
	}
	beforeChange.Store(&f)
}

// BeforeChange is called with the path about to be moved or removed.
func BeforeChange(p string) {
	if f := beforeChange.Load(); f != nil {
		(*f)(p)
	}
}

// Append adds r to the end of dst, which must be exactly offset bytes long
// (offset 0 starts it afresh), and returns its length afterwards. Unlike Write
// it is not atomic: a copy that fails part way keeps what arrived, so dst is
// always a prefix of what was being written, for the caller to continue from
// (or throw away; it never holds anything else).
func Append(dst string, offset int64, r io.Reader) (int64, error) {
	if f := beforeWrite.Load(); f != nil {
		(*f)(dst)
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return 0, err
	}
	flag := os.O_CREATE | os.O_WRONLY | os.O_APPEND
	if offset == 0 {
		flag |= os.O_TRUNC
	}
	f, err := os.OpenFile(dst, flag, 0o600)
	if err != nil {
		return 0, err
	}
	fi, err := f.Stat()
	if err != nil || fi.Size() != offset {
		f.Close()
		return 0, errors.Join(ErrOffset, err)
	}
	n, err := io.Copy(f, r)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return offset + n, err
}

// Write writes r to dst via a temp file in the same folder, then renames it
// into place, creating folders as needed. It returns the hex sha256 of what it
// wrote. Without overwrite it fails with ErrExists if dst exists.
// shortcut: the exists check and the rename are not one atomic step, so two
// processes writing the same new file at once could both succeed.
func Write(dst string, r io.Reader, overwrite bool) (string, error) {
	return WriteIf(dst, r, overwrite, nil)
}

// WriteIf is Write, but ok (if not nil) is called with the sha256 of what was
// read before the file is put in place: an error from it leaves dst as it was
// and is returned. So content that turns out wrong never replaces a good copy.
func WriteIf(dst string, r io.Reader, overwrite bool, ok func(sum string) error) (string, error) {
	if f := beforeWrite.Load(); f != nil {
		(*f)(dst)
	}
	dir := filepath.Dir(dst)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	if !overwrite {
		if _, err := os.Lstat(dst); err == nil {
			return "", ErrExists
		}
	}
	f, err := os.CreateTemp(dir, TmpPrefix+"*")
	if err != nil {
		return "", err
	}
	h := sha256.New()
	_, err = io.Copy(io.MultiWriter(f, h), r)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	sum := hex.EncodeToString(h.Sum(nil))
	if err == nil && ok != nil {
		err = ok(sum)
	}
	if err == nil {
		err = os.Rename(f.Name(), dst)
	}
	if err != nil {
		os.Remove(f.Name())
		return "", err
	}
	if d, err := os.Open(dir); err == nil { // make the rename durable; fails harmlessly on Windows
		d.Sync()
		d.Close()
	}
	return sum, nil
}

// WriteRootIf is WriteIf for dst, a path inside root: every step goes through root, so nothing outside it is read,
// written or replaced, even if a folder on the way is swapped for a symlink while it runs.
func WriteRootIf(root *os.Root, dst string, r io.Reader, overwrite bool, ok func(sum string) error) (string, error) {
	if f := beforeWrite.Load(); f != nil {
		(*f)(filepath.Join(root.Name(), dst))
	}
	dir := filepath.Dir(dst)
	if dir != "." {
		if err := root.MkdirAll(dir, 0o755); err != nil {
			return "", err
		}
	}
	if !overwrite {
		if _, err := root.Lstat(dst); err == nil {
			return "", ErrExists
		}
	}
	var f *os.File
	var tmp string
	for range 100 {
		tmp = filepath.Join(dir, TmpPrefix+randName())
		var err error
		f, err = root.OpenFile(tmp, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o600)
		if err == nil {
			break
		}
		if !errors.Is(err, fs.ErrExist) {
			return "", err
		}
	}
	if f == nil {
		return "", &os.PathError{Op: "createtemp", Path: dir, Err: fs.ErrExist}
	}
	h := sha256.New()
	_, err := io.Copy(io.MultiWriter(f, h), r)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	sum := hex.EncodeToString(h.Sum(nil))
	if err == nil && ok != nil {
		err = ok(sum)
	}
	if err == nil {
		err = root.Rename(tmp, dst)
	}
	if err != nil {
		root.Remove(tmp)
		return "", err
	}
	if d, err := root.Open(dir); err == nil { // make the rename durable; fails harmlessly on Windows
		d.Sync()
		d.Close()
	}
	return sum, nil
}

func randName() string {
	var b [8]byte
	rand.Read(b[:])
	return hex.EncodeToString(b[:])
}
