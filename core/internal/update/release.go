// Package update brings the desktop app and the styli server up to date from signed releases (docs/RELEASING.md).
//
// A release is a signed list of files. The list is signed on the developer's own computer with a key that is never on
// GitHub, so whoever takes over the place the files are downloaded from still cannot get anything run here: the
// signature is checked first, then each file's size and SHA-256, before anything is opened. Nothing about the person,
// their notes or their devices is sent; the check is a plain download of one public file.
package update

import (
	"crypto/sha512"
	_ "embed"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"regexp"
	"runtime"
	"strconv"
	"strings"

	"golang.org/x/crypto/ssh"
)

// Feed and Files are where releases are. The feed has a release of its own, not GitHub's "latest" one, because the
// Android app reads that as news of its own. Only a test build sets them (-ldflags -X).
var (
	Feed  = "https://github.com/Braydenp006/styli/releases/download/desktop/release.json"
	Files = "https://github.com/Braydenp006/styli/releases/download/"
)

//go:embed release-keys.txt
var builtInKeys string

// namespace keeps a signature made for anything else from passing for a release's (ssh-keygen -n).
const namespace = "styli-release"

// Release is what a release holds.
type Release struct {
	Version string          `json:"version"`
	Sync    int             `json:"sync"`  // the sync protocol it speaks: a device must not get ahead of its atrium
	Files   map[string]File `json:"files"` // by Kind: "desktop-linux-amd64", "server-freebsd-amd64"
}

type File struct {
	Name   string `json:"name"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

// Kind names a file for this system: what is "desktop" or "server".
func Kind(what string) string { return what + "-" + runtime.GOOS + "-" + runtime.GOARCH }

// signed is the feed's one file: the release's text and the signature over exactly that text.
type signed struct {
	Release   string `json:"release"`
	Signature string `json:"signature"` // as ssh-keygen -Y sign writes it
}

var (
	errSignature = errors.New("the release isn't signed by Styli's developer")
	namePattern  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,120}$`)
	sumPattern   = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// open reads the feed's file, and gives a release only if one of the keys signed it.
func open(feed []byte, keys []ssh.PublicKey) (Release, error) {
	var s signed
	var r Release
	if err := json.Unmarshal(feed, &s); err != nil {
		return r, fmt.Errorf("the release file is damaged: %w", err)
	}
	if err := verify([]byte(s.Release), []byte(s.Signature), keys); err != nil {
		return r, err
	}
	if err := json.Unmarshal([]byte(s.Release), &r); err != nil {
		return Release{}, fmt.Errorf("the release file is damaged: %w", err)
	}
	if !IsRelease(r.Version) {
		return Release{}, fmt.Errorf("the release has no proper version: %q", r.Version)
	}
	for kind, f := range r.Files {
		if !namePattern.MatchString(f.Name) || !sumPattern.MatchString(f.SHA256) || f.Size <= 0 {
			return Release{}, fmt.Errorf("the release's file for %s is not described properly", kind)
		}
	}
	return r, nil
}

// verify checks an SSH signature (PROTOCOL.sshsig) over text: made by one of keys, for a Styli release.
func verify(text, armored []byte, keys []ssh.PublicKey) error {
	const magic = "SSHSIG"
	block, _ := pem.Decode(armored)
	if block == nil || block.Type != "SSH SIGNATURE" || !strings.HasPrefix(string(block.Bytes), magic) {
		return errSignature
	}
	var sig struct {
		Version                                                  uint32
		PublicKey, Namespace, Reserved, HashAlgorithm, Signature string
	}
	if err := ssh.Unmarshal(block.Bytes[len(magic):], &sig); err != nil || sig.Version != 1 || sig.Namespace != namespace || sig.HashAlgorithm != "sha512" {
		return errSignature
	}
	var made ssh.Signature
	if err := ssh.Unmarshal([]byte(sig.Signature), &made); err != nil {
		return errSignature
	}
	sum := sha512.Sum512(text)
	message := append([]byte(magic), ssh.Marshal(struct{ Namespace, Reserved, HashAlgorithm, Hash string }{sig.Namespace, sig.Reserved, sig.HashAlgorithm, string(sum[:])})...)
	for _, k := range keys {
		if string(k.Marshal()) == sig.PublicKey && k.Verify(message, &made) == nil {
			return nil
		}
	}
	return errSignature
}

// parseKeys reads release-keys.txt. Only Ed25519 keys count, in a file or on a security key.
func parseKeys(text string) ([]ssh.PublicKey, error) {
	var keys []ssh.PublicKey
	for line := range strings.Lines(text) {
		if line = strings.TrimSpace(line); line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, _, _, _, err := ssh.ParseAuthorizedKey([]byte(line))
		if err != nil {
			return nil, fmt.Errorf("release-keys.txt: %w", err)
		}
		if t := k.Type(); t != ssh.KeyAlgoED25519 && t != ssh.KeyAlgoSKED25519 {
			return nil, fmt.Errorf("release-keys.txt: %s is not an Ed25519 key", t)
		}
		keys = append(keys, k)
	}
	return keys, nil
}

// IsRelease says whether v is a release's version, such as 0.2.1, and not a build from the source.
func IsRelease(v string) bool { return numbers(v) != nil }

// Newer says whether a is a later version than b. 0.2 and 0.2.0 are the same version.
func Newer(a, b string) bool {
	x, y := numbers(a), numbers(b)
	for i := range max(len(x), len(y)) {
		var m, n int
		if i < len(x) {
			m = x[i]
		}
		if i < len(y) {
			n = y[i]
		}
		if m != n {
			return m > n
		}
	}
	return false
}

func numbers(v string) []int {
	parts := strings.Split(v, ".")
	if len(parts) < 2 || len(parts) > 4 {
		return nil
	}
	out := make([]int, len(parts))
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 || len(p) > 6 || p != strconv.Itoa(n) {
			return nil
		}
		out[i] = n
	}
	return out
}
