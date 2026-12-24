package update

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"

	"styli/core/internal/atomicfile"
)

// Every is the time between two checks, as in the phone apps.
const Every = 12 * time.Hour

// kept is what is remembered between runs, in this computer's own settings folder.
type kept struct {
	Off     bool      `json:"off,omitempty"` // the person turned the checks off
	Checked time.Time `json:"checked"`
	Seen    string    `json:"seen,omitempty"`    // the latest version ever offered: an older release file is refused
	Offered string    `json:"offered,omitempty"` // the version whose page was shown: it comes up once
	Failed  string    `json:"failed,omitempty"`  // the version that didn't start and was taken back
	Feed    []byte    `json:"feed,omitempty"`    // the last feed, as it came: its signature is checked again when it is read
}

// Updater checks for and downloads releases of one program.
type Updater struct {
	dir     string // its own folder, never the notes folder: a synced file must not be able to take a download's place
	version string
	kind    string
	keys    []ssh.PublicKey
	http    *http.Client

	mu    sync.Mutex
	kept  kept
	found *Release // newer than this version, with a file for this system
}

// New is the updater of what ("desktop" or "server") at version.
func New(what, version string) (*Updater, error) {
	cfg, err := os.UserConfigDir()
	if err != nil {
		return nil, err
	}
	keys, err := parseKeys(builtInKeys)
	if err != nil {
		return nil, err
	}
	u := &Updater{dir: filepath.Join(cfg, "styli", "update"), version: version, kind: Kind(what), keys: keys, http: &http.Client{CheckRedirect: stayPrivate}}
	if b, err := os.ReadFile(u.keptFile()); err == nil {
		json.Unmarshal(b, &u.kept) // a damaged file only costs what it remembered
	}
	if r, err := open(u.kept.Feed, keys); err == nil && u.Supported() {
		u.take(r) // found before this start, so there is no need to ask again
	}
	return u, nil
}

// Supported says whether this build takes updates: it is a release, and it has the key they are signed with.
func (u *Updater) Supported() bool { return len(u.keys) > 0 && IsRelease(u.version) }

func (u *Updater) keptFile() string { return filepath.Join(u.dir, u.kind+".json") }

// save keeps u.kept; u.mu is held.
func (u *Updater) save() error {
	b, err := json.Marshal(u.kept)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(u.dir, 0o700); err != nil {
		return err
	}
	_, err = atomicfile.Write(u.keptFile(), bytes.NewReader(b), true)
	return err
}

// take keeps r as the newer release, if it is one with a file for this system. u.mu is held.
func (u *Updater) take(r Release) {
	u.found = nil
	if _, ok := r.Files[u.kind]; ok && Newer(r.Version, u.version) {
		u.found = &r
	}
}

func (u *Updater) change(f func(*kept)) error {
	u.mu.Lock()
	defer u.mu.Unlock()
	f(&u.kept)
	return u.save()
}

// Due says whether it is time to look for an update by itself.
func (u *Updater) Due() bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	age := time.Since(u.kept.Checked)
	return u.Supported() && !u.kept.Off && (age >= Every || age < 0) // a clock set back must not stop the checks
}

// Check asks for the newest release. It gives nil when this version is the newest.
func (u *Updater) Check(ctx context.Context) (*Release, error) {
	if !u.Supported() {
		return nil, errors.New("this build of Styli doesn't update itself")
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	body, err := u.get(ctx, Feed)
	if err != nil {
		return nil, err
	}
	defer body.Close()
	b, err := io.ReadAll(io.LimitReader(body, 1<<20))
	if err != nil {
		return nil, err
	}
	r, err := open(b, u.keys)
	if err != nil {
		return nil, err
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.kept.Seen != "" && Newer(u.kept.Seen, r.Version) {
		return nil, fmt.Errorf("the release offered (%s) is older than one already seen (%s), so it was refused", r.Version, u.kept.Seen)
	}
	u.take(r)
	u.kept.Seen, u.kept.Checked, u.kept.Feed = r.Version, time.Now(), b
	return u.found, u.save()
}

// Download fetches r's file for this system into the updater's own folder, and gives its path only if it is the file
// that was signed. progress is told the bytes so far.
func (u *Updater) Download(ctx context.Context, r *Release, progress func(done, size int64)) (string, error) {
	f, ok := r.Files[u.kind]
	if !ok {
		return "", errors.New("this release has no file for this system")
	}
	body, err := u.get(ctx, Files+"v"+r.Version+"/"+f.Name)
	if err != nil {
		return "", err
	}
	defer body.Close()
	if err := os.MkdirAll(u.dir, 0o700); err != nil {
		return "", err
	}
	path := filepath.Join(u.dir, f.Name)
	out, err := os.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	var n int64
	_, err = io.Copy(io.MultiWriter(out, h, counter(func(m int) { n += int64(m); progress(n, f.Size) })), io.LimitReader(body, f.Size+1))
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err == nil && (n != f.Size || hex.EncodeToString(h.Sum(nil)) != f.SHA256) {
		err = errors.New("the download is not the file that was signed, so it was thrown away")
	}
	if err != nil {
		os.Remove(path)
		return "", err
	}
	return path, nil
}

type counter func(n int)

func (c counter) Write(b []byte) (int, error) { c(len(b)); return len(b), nil }

func (u *Updater) get(ctx context.Context, addr string) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, addr, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Styli") // not the version or the system: the file is public and the same for everyone
	resp, err := u.http.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		if resp.StatusCode == http.StatusNotFound {
			return nil, errors.New("no release has been published yet")
		}
		return nil, fmt.Errorf("the download answered %s", resp.Status)
	}
	return resp.Body, nil
}

// stayPrivate follows a redirect (GitHub sends each download on to its storage) only from HTTPS to HTTPS.
func stayPrivate(req *http.Request, via []*http.Request) error {
	if len(via) > 5 {
		return errors.New("too many redirects")
	}
	if from, err := url.Parse(Feed); err != nil || req.URL.Scheme != from.Scheme && !strings.EqualFold(req.URL.Scheme, "https") {
		return errors.New("the download was sent on to an address that isn't private")
	}
	return nil
}
