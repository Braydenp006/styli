package update

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"
)

func newKey(t *testing.T) ssh.Signer {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	s, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// sign is what ssh-keygen -Y sign does. publish.sh, with the real one, is tried in the release rehearsal.
func sign(t *testing.T, k ssh.Signer, ns, text string) string {
	t.Helper()
	sum := sha512.Sum512([]byte(text))
	msg := append([]byte("SSHSIG"), ssh.Marshal(struct{ A, B, C, D string }{ns, "", "sha512", string(sum[:])})...)
	made, err := k.Sign(rand.Reader, msg)
	if err != nil {
		t.Fatal(err)
	}
	blob := append([]byte("SSHSIG"), ssh.Marshal(struct {
		V             uint32
		K, N, R, H, S string
	}{1, string(k.PublicKey().Marshal()), ns, "", "sha512", string(ssh.Marshal(made))})...)
	return string(pem.EncodeToMemory(&pem.Block{Type: "SSH SIGNATURE", Bytes: blob}))
}

func feed(text, sig string) []byte {
	b, _ := json.Marshal(signed{Release: text, Signature: sig})
	return b
}

func TestOnlyASignedReleaseIsRead(t *testing.T) {
	ours, spare, other := newKey(t), newKey(t), newKey(t)
	keys := []ssh.PublicKey{ours.PublicKey(), spare.PublicKey()}
	text := `{"version":"0.2.1","sync":2,"files":{"x":{"name":"styli-0.2.1","size":3,"sha256":"` + strings.Repeat("a", 64) + `"}}}`
	for name, c := range map[string]struct {
		feed []byte
		ok   bool
	}{
		"signed":                {feed(text, sign(t, ours, namespace, text)), true},
		"signed with the spare": {feed(text, sign(t, spare, namespace, text)), true},
		"another key":           {feed(text, sign(t, other, namespace, text)), false},
		"for another purpose":   {feed(text, sign(t, ours, "git", text)), false},
		"changed after":         {feed(strings.Replace(text, "0.2.1", "0.2.2", 1), sign(t, ours, namespace, text)), false},
		"no signature":          {feed(text, ""), false},
		"cut short":             {feed(text, sign(t, ours, namespace, text)[:80]), false},
		"not a feed":            {[]byte("<html>"), false},
		"a path for a name":     {feed(strings.Replace(text, "styli-0.2.1", "../styli", 1), sign(t, ours, namespace, strings.Replace(text, "styli-0.2.1", "../styli", 1))), false},
		"no version":            {feed(`{}`, sign(t, ours, namespace, `{}`)), false},
	} {
		if r, err := open(c.feed, keys); (err == nil) != c.ok || c.ok && r.Version != "0.2.1" {
			t.Errorf("%s: %+v, %v", name, r, err)
		}
	}
	if _, err := open(feed(text, sign(t, ours, namespace, text)), nil); err == nil {
		t.Error("read with no key built in")
	}
}

func TestVersions(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{{"0.2.1", "0.2", true}, {"0.2", "0.2.0", false}, {"0.2.0", "0.2", false}, {"0.10.0", "0.9.9", true}, {"1.0", "0.99.99", true}, {"0.2", "0.2.1", false}} {
		if Newer(c.a, c.b) != c.want {
			t.Errorf("Newer(%s, %s) is not %v", c.a, c.b, c.want)
		}
	}
	for _, v := range []string{"dev", "dev-1a2b3c4", "", "1", "0.2.x", "0.02", "v0.2.1", "0.2.1-beta", "-1.2"} {
		if IsRelease(v) {
			t.Errorf("%q passes for a release", v)
		}
	}
}

func TestBuiltInKeysAreGood(t *testing.T) {
	if _, err := parseKeys(builtInKeys); err != nil {
		t.Fatal(err)
	}
}

func TestCheckAndDownload(t *testing.T) {
	home := t.TempDir()
	for _, k := range []string{"HOME", "USERPROFILE", "XDG_CONFIG_HOME", "AppData"} {
		t.Setenv(k, home)
	}
	k := newKey(t)
	served := map[string][]byte{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, ok := served[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Write(b)
	}))
	defer srv.Close()
	oldFeed, oldFiles, oldKeys := Feed, Files, builtInKeys
	Feed, Files, builtInKeys = srv.URL+"/feed", srv.URL+"/", string(ssh.MarshalAuthorizedKey(k.PublicKey()))
	defer func() { Feed, Files, builtInKeys = oldFeed, oldFiles, oldKeys }()
	body := []byte("the new program")
	sum := sha256.Sum256(body)
	publish := func(v string) {
		b, _ := json.Marshal(Release{Version: v, Files: map[string]File{Kind("server"): {Name: "styli-" + v, Size: int64(len(body)), SHA256: hex.EncodeToString(sum[:])}}})
		served["/feed"] = feed(string(b), sign(t, k, namespace, string(b)))
	}
	updater := func(v string) *Updater {
		t.Helper()
		u, err := New("server", v)
		if err != nil {
			t.Fatal(err)
		}
		return u
	}
	ctx := context.Background()

	if u := updater("dev-123"); u.Supported() || u.Due() {
		t.Error("a build from the source looks for updates")
	}
	u := updater("0.2.1")
	if !u.Due() {
		t.Error("the first check isn't due")
	}
	if _, err := u.Check(ctx); err == nil {
		t.Error("no release, and no error")
	}
	publish("0.2.1")
	if r, err := u.Check(ctx); r != nil || err != nil {
		t.Fatalf("the same version: %v, %v", r, err)
	}
	if u.Due() || updater("0.2.1").Due() {
		t.Error("due again right after a check")
	}
	publish("0.2.2")
	r, err := u.Check(ctx)
	if r == nil || err != nil {
		t.Fatalf("a newer version: %v, %v", r, err)
	}
	served["/v0.2.2/styli-0.2.2"] = body
	p, err := u.Download(ctx, r, func(_, _ int64) {})
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(p); !bytes.Equal(got, body) {
		t.Fatalf("downloaded %q", got)
	}
	for _, bad := range []string{"the bad program", "the new program, and more", "short"} {
		served["/v0.2.2/styli-0.2.2"] = []byte(bad)
		if p, err := u.Download(ctx, r, func(_, _ int64) {}); err == nil {
			t.Errorf("%q was taken: %s", bad, p)
		}
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Errorf("%q was left behind", bad)
		}
	}
	publish("0.2.1") // an old list, signed and true, sent again
	if _, err := updater("0.2").Check(ctx); err == nil {
		t.Error("a release older than one already seen was taken")
	}
	u = updater("0.2.1") // the next start still knows of 0.2.2, without asking again
	if u.Due() || u.found == nil || u.found.Version != "0.2.2" {
		t.Errorf("after a restart: due %v, found %+v", u.Due(), u.found)
	}
	u.change(func(k *kept) { k.Feed = bytes.Replace(k.Feed, []byte("0.2.2"), []byte("0.2.3"), 1) })
	if u = updater("0.2.1"); u.found != nil {
		t.Error("a kept release that was changed on the disk was taken")
	}
}

func TestRedirectsStayPrivate(t *testing.T) {
	for addr, ok := range map[string]bool{"https://objects.example/x": true, "http://objects.example/x": false, "file:///etc/passwd": false} {
		r, _ := http.NewRequest("GET", addr, nil)
		if err := stayPrivate(r, nil); (err == nil) != ok {
			t.Errorf("%s: %v", addr, err)
		}
	}
}

func write(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, text := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(text), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func holds(t *testing.T, dir string, want map[string]string) {
	t.Helper()
	got := map[string]string{}
	filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			b, _ := os.ReadFile(p)
			rel, _ := filepath.Rel(dir, p)
			got[filepath.ToSlash(rel)] = string(b)
		}
		return err
	})
	a, _ := json.Marshal(got)
	b, _ := json.Marshal(want)
	if string(a) != string(b) {
		t.Fatalf("the folder holds %s, not %s", a, b)
	}
}

func TestSwapAndBack(t *testing.T) {
	before := map[string]string{"app": "old", "Some.app/in/side": "old", "keep": "theirs"}
	dir, fresh := write(t, before), write(t, map[string]string{"app": "new", "lib": "new", "Some.app/in/other": "new"})
	var from, at []string
	for _, n := range []string{"Some.app", "app", "lib"} {
		from, at = append(from, filepath.Join(fresh, n)), append(at, filepath.Join(dir, n))
	}
	s, err := swap(from, at)
	if err != nil {
		t.Fatal(err)
	}
	after := map[string]string{"app": "new", "lib": "new", "Some.app/in/other": "new", "keep": "theirs", ".styli-old-app": "old", ".styli-old-Some.app/in/side": "old"}
	holds(t, dir, after)
	if err := s.Undo(); err != nil {
		t.Fatal(err)
	}
	holds(t, dir, before)
	if err := s.Undo(); err != nil { // tried again: what is back must stay
		t.Fatal(err)
	}
	holds(t, dir, before)
	if s, err = swap(from, at); err != nil {
		t.Fatal(err)
	}
	s.Clean()
	delete(after, ".styli-old-app")
	delete(after, ".styli-old-Some.app/in/side")
	holds(t, dir, after)
}

func TestSwapThatCantFinishChangesNothing(t *testing.T) {
	before := map[string]string{"app": "old"}
	dir, fresh := write(t, before), write(t, map[string]string{"app": "new"})
	if _, err := swap([]string{filepath.Join(fresh, "app"), filepath.Join(fresh, "gone")}, []string{filepath.Join(dir, "app"), filepath.Join(dir, "gone")}); err == nil {
		t.Fatal("a missing file, and no error")
	}
	holds(t, dir, before)
}

func TestUnpack(t *testing.T) {
	dir := t.TempDir()
	tgz := func(headers ...tar.Header) string {
		p := filepath.Join(dir, "a.tar.gz")
		f, _ := os.Create(p)
		gz := gzip.NewWriter(f)
		w := tar.NewWriter(gz)
		for _, h := range headers {
			w.WriteHeader(&h)
			w.Write(bytes.Repeat([]byte("x"), int(h.Size)))
		}
		w.Close()
		gz.Close()
		f.Close()
		return p
	}
	out := func() string { d, _ := os.MkdirTemp(dir, "out"); return filepath.Join(d, "in") }
	to := out()
	if err := unpack(tgz(tar.Header{Name: "styli/", Typeflag: tar.TypeDir, Mode: 0o755}, tar.Header{Name: "styli/styli-desktop", Mode: 0o755, Size: 2}), to); err != nil {
		t.Fatal(err)
	}
	holds(t, to, map[string]string{"styli/styli-desktop": "xx"})
	if fi, _ := os.Stat(filepath.Join(to, "styli", "styli-desktop")); runtime.GOOS != "windows" && fi.Mode().Perm()&0o111 == 0 {
		t.Error("the program can't be run")
	}
	for _, h := range []tar.Header{{Name: "../out", Size: 1}, {Name: "/etc/out", Size: 1}, {Name: "styli/../../out", Size: 1}, {Name: "link", Typeflag: tar.TypeSymlink, Linkname: "/etc"}} {
		if err := unpack(tgz(h), out()); err == nil {
			t.Errorf("%s was unpacked", h.Name)
		}
	}
	p := filepath.Join(dir, "a.zip")
	f, _ := os.Create(p)
	z := zip.NewWriter(f)
	z.Create("__MACOSX/Styli.app/._x")
	w, _ := z.Create("Styli.app/Contents/MacOS/styli-desktop")
	w.Write([]byte("y"))
	z.Close()
	f.Close()
	to = out()
	if err := unpack(p, to); err != nil {
		t.Fatal(err)
	}
	holds(t, to, map[string]string{"Styli.app/Contents/MacOS/styli-desktop": "y"})
}

func TestWhereTheNewFilesGo(t *testing.T) {
	dir := t.TempDir()
	files := write(t, map[string]string{"styli-desktop-0.2.1-linux-amd64/styli-desktop": "", "styli-desktop-0.2.1-linux-amd64/icon.png": ""})
	p := place{dir: dir, exe: filepath.Join(dir, "Styli notes")} // renamed by the person
	_, at, err := p.pairs(files)
	if err != nil || strings.Join(at, "|") != filepath.Join(dir, "icon.png")+"|"+p.exe {
		t.Fatalf("%v, %v", at, err)
	}
	bundle := place{dir: dir, bundle: filepath.Join(dir, "Styli 2.app"), exe: filepath.Join(dir, "Styli 2.app", "Contents", "MacOS", "styli-desktop")}
	if _, _, err := bundle.pairs(files); err == nil {
		t.Error("a folder of files took the place of a macOS app")
	}
	_, at, err = bundle.pairs(write(t, map[string]string{"Styli.app/Contents/x": ""}))
	if err != nil || len(at) != 1 || at[0] != bundle.bundle {
		t.Fatalf("%v, %v", at, err)
	}
	if got := bundle.old(bundle.exe); got != filepath.Join(dir, ".styli-old-Styli 2.app", "Contents", "MacOS", "styli-desktop") {
		t.Fatal(got)
	}
}
