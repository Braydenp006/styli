package handover

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"styli/core/internal/atomicfile"
	"styli/core/internal/recovery"
)

// The new machine's side. Everything is copied into a folder of its own
// (Copier.Dir, in its config folder) while the app runs on; nothing in the
// vault changes until Finish, at the next start, puts it in place.
const (
	copyDir       = "copy"          // the files, under their manifest paths
	manifestFile  = "manifest.json" // the manifest they were checked against
	statementFile = "statement.json"
	readyFile     = "ready" // written last: Finish has work to do
)

// Progress is how far a copy has got, for the person watching.
type Progress struct {
	Phase string `json:"phase"` // starting, copying, signing, ready, failed
	Files int    `json:"files"` // in the manifest
	Done  int    `json:"done"`  // copied and checked
	Bytes int64  `json:"bytes"` // of all the files
	Error string `json:"error,omitempty"`
}

// Copier copies the old atrium's files to this machine.
type Copier struct {
	// Do sends a request to the old atrium (the device's sync connection). A
	// refusal is an error whose ErrCode method says why.
	Do func(ctx context.Context, method, path string, body io.Reader, size int64) (*http.Response, error)
	// VaultRoot is this device's own vault: a file there with the right hash
	// is copied from it rather than fetched (a vault copied by hand, or one
	// this device synced, needs little more).
	VaultRoot string
	Dir       string          // where the copy goes: the handover folder in this device's config folder
	Addrs     func() []string // where devices will reach this machine as the atrium
	Logf      func(string, ...any)
	// ID is this machine's key ID: the atrium moves here when it names it.
	ID string

	h   hasher
	mu  sync.Mutex
	p   Progress
	ask *Ask // the move to this machine the atrium announced (see ask.go)
}

// ErrCoder is an error the old atrium answered, with its code.
type ErrCoder interface{ ErrCode() string }

func code(err error) string {
	var c ErrCoder
	if errors.As(err, &c) {
		return c.ErrCode()
	}
	return ""
}

// Progress is the copy as it stands.
func (c *Copier) Progress() Progress {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.p
}

func (c *Copier) set(f func(*Progress)) {
	c.mu.Lock()
	f(&c.p)
	c.mu.Unlock()
}

// Ready says whether a copy is finished and waits for Finish.
func Ready(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, readyFile))
	return err == nil
}

// Run copies everything and gets the statement. It can be run again after it
// stops halfway: what was copied and checked is kept. Nothing is copied until
// the person at this machine agreed (see ask.go).
func (c *Copier) Run(ctx context.Context) (st recovery.Statement, err error) {
	defer func() {
		if err != nil {
			c.set(func(p *Progress) { p.Phase, p.Error = "failed", err.Error() })
		}
	}()
	if Ready(c.Dir) {
		b, err := os.ReadFile(filepath.Join(c.Dir, statementFile))
		if err == nil && json.Unmarshal(b, &st) == nil {
			c.set(func(p *Progress) { p.Phase = "ready" })
			return st, nil
		}
	}
	if !c.allowed() {
		return st, ErrNotAllowed
	}
	c.set(func(p *Progress) { *p = Progress{Phase: "starting"} })
	res, err := c.Do(ctx, http.MethodPost, StartPath, nil, 0)
	if err != nil {
		return st, fmt.Errorf("starting the copy: %w", err)
	}
	res.Body.Close()
	for round := 0; ; round++ {
		m, err := c.manifest(ctx)
		if err != nil {
			return st, err
		}
		if err := c.copyAll(ctx, m); err != nil {
			return st, err
		}
		b, _ := json.Marshal(m)
		if _, err := atomicfile.Write(filepath.Join(c.Dir, manifestFile), bytes.NewReader(b), true); err != nil {
			return st, err
		}
		c.set(func(p *Progress) { p.Phase = "signing" })
		st, err = c.done(ctx, m)
		if code(err) == "changed" && round < 4 {
			c.logf("handover: files changed on the atrium while they were copied; copying those again")
			continue
		}
		if err != nil {
			return st, fmt.Errorf("asking the atrium to sign the handover: %w", err)
		}
		break
	}
	b, _ := json.Marshal(st)
	if _, err := atomicfile.Write(filepath.Join(c.Dir, statementFile), bytes.NewReader(b), true); err != nil {
		return st, err
	}
	if _, err := atomicfile.Write(filepath.Join(c.Dir, readyFile), strings.NewReader("ready\n"), true); err != nil {
		return st, err
	}
	c.set(func(p *Progress) { p.Phase = "ready" })
	return st, nil
}

func (c *Copier) logf(f string, a ...any) {
	if c.Logf != nil {
		c.Logf(f, a...)
	}
}

// maxManifest is the longest list of files taken from an atrium: room for over a million of them.
var maxManifest int64 = 512 << 20

func (c *Copier) manifest(ctx context.Context) (Manifest, error) {
	res, err := c.Do(ctx, http.MethodGet, ManifestPath, nil, 0)
	if err != nil {
		return Manifest{}, fmt.Errorf("listing the atrium's files: %w", err)
	}
	defer res.Body.Close()
	var m Manifest
	lr := &io.LimitedReader{R: res.Body, N: maxManifest}
	if err := json.NewDecoder(lr).Decode(&m); err != nil {
		if lr.N <= 0 {
			err = fmt.Errorf("the list is over %d MB", maxManifest>>20)
		}
		return Manifest{}, fmt.Errorf("listing the atrium's files: %w", err)
	}
	for _, f := range m.Files {
		if !ValidPath(f.Path) || len(f.Hash) != 64 || f.Size < 0 {
			return Manifest{}, fmt.Errorf("the atrium listed a file that cannot be handed over: %q", f.Path)
		}
	}
	return m, nil
}

func (c *Copier) done(ctx context.Context, m Manifest) (recovery.Statement, error) {
	var addrs []string
	if c.Addrs != nil {
		addrs = c.Addrs()
	}
	b, _ := json.Marshal(map[string]any{"digest": m.Digest(), "addrs": addrs})
	res, err := c.Do(ctx, http.MethodPost, DonePath, bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return recovery.Statement{}, err
	}
	defer res.Body.Close()
	var st recovery.Statement
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<16)).Decode(&st); err != nil {
		return st, err
	}
	return st, nil
}

// staged is where a manifest path goes in the copy.
func (c *Copier) staged(p string) string {
	return filepath.Join(c.Dir, copyDir, filepath.FromSlash(p))
}

func (c *Copier) copyAll(ctx context.Context, m Manifest) error {
	var total int64
	for _, f := range m.Files {
		total += f.Size
	}
	c.set(func(p *Progress) { *p = Progress{Phase: "copying", Files: len(m.Files), Bytes: total} })
	want := map[string]bool{}
	for _, f := range m.Files {
		if err := ctx.Err(); err != nil {
			return err
		}
		dst := c.staged(f.Path)
		want[dst] = true
		if c.matches(dst, f.Hash) {
			c.set(func(p *Progress) { p.Done++ })
			continue
		}
		if err := c.copyOne(ctx, f, dst); err != nil {
			return err
		}
		c.set(func(p *Progress) { p.Done++ })
	}
	// What an earlier round copied that is no longer there goes.
	root := filepath.Join(c.Dir, copyDir)
	return filepath.WalkDir(root, func(full string, d fs.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			return err
		}
		if !d.IsDir() && !want[full] {
			return os.Remove(full)
		}
		return nil
	})
}

func (c *Copier) matches(full, hash string) bool {
	fi, err := os.Stat(full)
	if err != nil || !fi.Mode().IsRegular() {
		return false
	}
	sum, err := c.h.hash(full, fi)
	return err == nil && sum == hash
}

func (c *Copier) copyOne(ctx context.Context, f File, dst string) error {
	check := func(sum string) error {
		if sum != f.Hash {
			return fmt.Errorf("%s did not arrive as the atrium listed it", f.Path)
		}
		return nil
	}
	if rel, ok := strings.CutPrefix(f.Path, VaultPrefix); ok && c.VaultRoot != "" {
		local := filepath.Join(c.VaultRoot, filepath.FromSlash(rel))
		if c.matches(local, f.Hash) {
			if in, err := os.Open(local); err == nil {
				_, err = atomicfile.WriteIf(dst, in, true, check)
				in.Close()
				if err == nil {
					return nil
				}
			}
		}
	}
	res, err := c.Do(ctx, http.MethodGet, FilePath+"?path="+url.QueryEscape(f.Path), nil, 0)
	if err != nil {
		return fmt.Errorf("copying %s: %w", f.Path, err)
	}
	defer res.Body.Close()
	if _, err := atomicfile.WriteIf(dst, io.LimitReader(res.Body, f.Size+1), true, check); err != nil {
		return fmt.Errorf("copying %s: %w", f.Path, err)
	}
	return nil
}
