// Command systest drives a built styli binary the way a home server uses it: an atrium with its web page on the
// network, a paired device, crashes, a full disk, a reader and an upgrade. Made-up notes only, in throwaway folders.
// It prints one PASS, FAIL or SKIP line per check and exits 1 if any failed.
//
//	systest all -styli BIN [-part "main disk swap older"] [-old BIN] [-new BIN] -dir DIR [-small DIR] [-reader URL -model NAME]
//	systest desktop -app BIN -styli BIN -dir DIR   (the desktop app; SHOT holds a command that takes a screenshot to {})
//	systest jail -phase pair|check|restored -dir JAILS      (FreeBSD: an atrium and a device in their own jails)
//	systest writer -styli BIN -dir DIR     (saves notes for ever, one "ACK file sha256" line per confirmed save)
//	systest verify -dir DIR < acks         (after a power cut: is every confirmed save still there?)
package main

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	mrand "math/rand/v2"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"google.golang.org/protobuf/encoding/protodelim"

	"styli/core/internal/background"
	"styli/core/internal/ink/inkpb"
	"styli/core/internal/settings"
)

const webName = "styli.test"

var failed int

func result(kind, name, detail string, a ...any) {
	if kind == "FAIL" {
		failed++
	}
	fmt.Printf("%s  %-34s %s\n", kind, name, fmt.Sprintf(detail, a...))
}

// check runs one check; a panic or an error fails it and the rest carry on.
func check(name string, f func() (string, error)) (ok bool) {
	defer func() {
		if p := recover(); p != nil {
			result("FAIL", name, "%v", p)
			ok = false
		}
	}()
	d, err := f()
	if errors.Is(err, errSkip) {
		result("SKIP", name, "%s", d)
		return true
	}
	if err != nil {
		result("FAIL", name, "%v", err)
		return false
	}
	result("PASS", name, "%s", d)
	return true
}

var errSkip = errors.New("skipped")

func must(err error) {
	if err != nil {
		panic(err)
	}
}

func sum(b []byte) string { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }

// freePort is below the ports systems hand out themselves, so nothing takes it before styli does.
func freePort() string {
	for {
		p := strconv.Itoa(20000 + mrand.IntN(10000))
		if l, err := net.Listen("tcp", ":"+p); err == nil {
			l.Close()
			return p
		}
	}
}

// proc is a running styli.
type proc struct {
	cmd  *exec.Cmd
	mu   sync.Mutex
	out  bytes.Buffer
	in   io.WriteCloser
	done chan struct{}
	err  error
}

func (p *proc) Write(b []byte) (int, error) { p.mu.Lock(); defer p.mu.Unlock(); return p.out.Write(b) }
func (p *proc) log() string                 { p.mu.Lock(); defer p.mu.Unlock(); return p.out.String() }

func start(bin string, args ...string) *proc {
	f := []string{bin}
	if strings.HasPrefix(bin, "jexec ") { // a program inside a jail
		f = strings.Fields(bin)
	}
	p := &proc{cmd: exec.Command(f[0], append(f[1:], args...)...), done: make(chan struct{})}
	p.cmd.Stdout, p.cmd.Stderr = p, p
	p.cmd.WaitDelay = 3 * time.Second // the web view's own processes can outlive a killed app and hold its output open
	p.in, _ = p.cmd.StdinPipe()
	must(p.cmd.Start())
	go func() { p.err = p.cmd.Wait(); close(p.done) }()
	return p
}

func (p *proc) wait(want string, d time.Duration) error {
	for end := time.Now().Add(d); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if strings.Contains(p.log(), want) {
			return nil
		}
		select {
		case <-p.done:
			if strings.Contains(p.log(), want) {
				return nil
			}
			return fmt.Errorf("ended (%v) before %q:\n%s", p.err, want, tail(p.log()))
		default:
		}
	}
	return fmt.Errorf("no %q within %s:\n%s", want, d, tail(p.log()))
}

func tail(s string) string {
	l := strings.Split(strings.TrimSpace(s), "\n")
	return strings.Join(l[max(0, len(l)-15):], "\n")
}

// stop asks it to end, as a service manager does; Windows has no such signal for a program without a console.
func (p *proc) stop() error {
	if runtime.GOOS == "windows" {
		return p.kill()
	}
	p.cmd.Process.Signal(syscall.SIGTERM)
	select {
	case <-p.done:
		return p.err
	case <-time.After(20 * time.Second):
		p.kill()
		return errors.New("did not stop within 20 s of SIGTERM")
	}
}

func (p *proc) kill() error { p.cmd.Process.Kill(); <-p.done; return nil }

// atrium is one atrium's folders, and the signed-in browser that uses it.
type atrium struct {
	bin, dir, vault  string
	webPort, syncPrt string
	announce         bool
	conf             string // the config folder, if not dir/config
	host             string // where it is, if not this machine
	p                *proc
	c                *http.Client
}

func newAtrium(bin, dir string) *atrium {
	a := &atrium{bin: bin, dir: dir, vault: filepath.Join(dir, "vault"), webPort: freePort(), syncPrt: freePort()}
	must(os.MkdirAll(a.vault, 0o700))
	jar, _ := cookiejar.New(nil)
	a.c = &http.Client{Jar: jar, Timeout: 60 * time.Second}
	return a
}

func (a *atrium) config() string {
	if a.conf != "" {
		return a.conf
	}
	return filepath.Join(a.dir, "config")
}

func (a *atrium) start(extra ...string) error {
	args := []string{"serve", "--vault", a.vault, "--config", a.config(), "--data", filepath.Join(a.dir, "data"),
		"--addr", "0.0.0.0:" + a.webPort, "--sync-addr", ":" + a.syncPrt, "--web-name", webName}
	if !a.announce {
		args = append(args, "--no-announce")
	}
	a.p = start(a.bin, append(args, extra...)...)
	return a.p.wait("Styli is running on", 60*time.Second)
}

// trust makes the browser reach the atrium by its name and trust only the atrium's own certificate authority.
func (a *atrium) trust() error {
	host := a.host
	if host == "" {
		host = "127.0.0.1"
	}
	dial := func(network, _ string) (net.Conn, error) { return net.Dial(network, net.JoinHostPort(host, a.webPort)) }
	first := &http.Client{Transport: &http.Transport{Dial: dial, TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}}
	r, err := first.Get("https://" + webName + ":" + a.webPort + "/ca.crt")
	if err != nil {
		return err
	}
	der, _ := io.ReadAll(r.Body)
	r.Body.Close()
	ca, err := x509.ParseCertificate(der)
	if err != nil {
		return err
	}
	pool := x509.NewCertPool()
	pool.AddCert(ca)
	a.c.Transport = &http.Transport{Dial: dial, TLSClientConfig: &tls.Config{RootCAs: pool}}
	return nil
}

func (a *atrium) call(method, path string, body any) (int, map[string]any, error) {
	return a.callAs(a.c, method, path, body)
}

func (a *atrium) callAs(c *http.Client, method, path string, body any) (int, map[string]any, error) {
	var r io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		r = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, "https://"+webName+":"+a.webPort+path, r)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	m := map[string]any{}
	json.Unmarshal(b, &m)
	return resp.StatusCode, m, err
}

// ok is call, and any other answer than want is an error.
func (a *atrium) ok(want int, method, path string, body any) map[string]any {
	code, m, err := a.call(method, path, body)
	must(err)
	if code != want {
		panic(fmt.Sprintf("%s %s: %d %v", method, path, code, m))
	}
	return m
}

func (a *atrium) signIn() error {
	b, err := os.ReadFile(filepath.Join(a.config(), "signin-link.txt"))
	if err != nil {
		return err
	}
	m := regexp.MustCompile(`#/join/(\S+)`).FindSubmatch(b)
	if m == nil {
		return errors.New("no link in signin-link.txt")
	}
	code, out, err := a.call("POST", "/api/join", map[string]string{"token": string(m[1]), "name": "Test browser"})
	if err != nil || code != 201 {
		return fmt.Errorf("join: %d %v %v", code, out, err)
	}
	return nil
}

func (a *atrium) create(path, text string) string {
	return a.ok(201, "POST", "/api/notes", map[string]string{"path": path, "text": text})["id"].(string)
}

// device is a paired machine that only syncs.
type device struct {
	bin, dir, vault string
	conf            string // the config folder, if not dir/config
	p               *proc
}

func newDevice(bin, dir string) *device {
	d := &device{bin: bin, dir: dir, vault: filepath.Join(dir, "vault")}
	must(os.MkdirAll(d.vault, 0o700))
	return d
}

func (d *device) config() string {
	if d.conf != "" {
		return d.conf
	}
	return filepath.Join(d.dir, "config")
}

func (d *device) start() error {
	d.p = start(d.bin, "serve", "--vault", d.vault, "--config", d.config(), "--data", filepath.Join(d.dir, "data"))
	return d.p.wait("Styli is running", 60*time.Second)
}

// keepAll sets Full sync, as Settings, Storage does: a new device starts with every note on the atrium only.
func (d *device) keepAll() error {
	p := filepath.Join(d.config(), "device.json")
	b, err := os.ReadFile(p)
	if err != nil {
		return err
	}
	var f map[string]any
	must(json.Unmarshal(b, &f))
	delete(f["device"].(map[string]any), "online_only")
	b, _ = json.Marshal(f)
	return os.WriteFile(p, b, 0o600)
}

// pair pairs d with a through the two commands a person runs. With find, the device looks for the atrium itself.
func pair(a *atrium, d *device, name string, find bool) error {
	args := []string{"--vault", d.vault, "--config", d.config(), "--name", name}
	if !find {
		args = append(args, "--atrium", "127.0.0.1:"+a.syncPrt)
	}
	return pairWith(start(a.bin, "pair", "--config", a.config()), func() *proc { return start(d.bin, append([]string{"join"}, args...)...) })
}

func pairWith(at *proc, join func() *proc) error {
	defer at.kill()
	if err := at.wait("Waiting for the device", 15*time.Second); err != nil {
		return err
	}
	var words string
	for _, l := range strings.Split(at.log(), "\n") {
		if strings.HasPrefix(l, "    ") {
			words = strings.TrimSpace(l)
		}
	}
	dev := join()
	defer dev.kill()
	if err := dev.wait("Type the magic words", 20*time.Second); err != nil {
		return err
	}
	fmt.Fprintln(dev.in, words)
	if err := dev.wait("Do they match?", 20*time.Second); err != nil {
		return err
	}
	if err := at.wait("Do they match?", 20*time.Second); err != nil {
		return err
	}
	emoji := regexp.MustCompile(`(?m)^    \((.*)\)$`)
	x, y := emoji.FindStringSubmatch(at.log()), emoji.FindStringSubmatch(dev.log())
	if x == nil || y == nil || x[1] != y[1] {
		return fmt.Errorf("the symbols differ: %v and %v", x, y)
	}
	fmt.Fprintln(dev.in, "y")
	fmt.Fprintln(at.in, "y")
	if at.wait("pair new devices too?", 2*time.Second) == nil {
		fmt.Fprintln(at.in, "n")
	}
	if err := dev.wait("Paired.", 20*time.Second); err != nil {
		return err
	}
	return at.wait("Paired.", 20*time.Second)
}

// until waits for a file to hold want, and says how long that took.
func until(p, want string, d time.Duration) (time.Duration, error) {
	t := time.Now()
	var got []byte
	for time.Since(t) < d {
		if got, _ = os.ReadFile(p); string(got) == want {
			return time.Since(t).Round(10 * time.Millisecond), nil
		}
		time.Sleep(50 * time.Millisecond)
	}
	return 0, fmt.Errorf("%s: want %.60q within %s, has %.200q", p, want, d, got)
}

// holds says whether some file under root (history and trash included) contains text.
func holds(root, text string) bool {
	found := false
	filepath.WalkDir(root, func(p string, e fs.DirEntry, err error) error {
		if err == nil && !e.IsDir() && !found {
			b, _ := os.ReadFile(p)
			found = bytes.Contains(b, []byte(text))
		}
		return nil
	})
	return found
}

func randText(n int) string { b := make([]byte, n/2); rand.Read(b); return hex.EncodeToString(b) }

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: systest all|writer|verify ...")
		os.Exit(2)
	}
	fl := flag.NewFlagSet(os.Args[1], flag.ExitOnError)
	bin := fl.String("styli", "", "the styli binary to test")
	old := fl.String("old", "", "an older styli binary, whose folders the tested one takes over")
	next := fl.String("new", "", "another build, put in the tested one's place")
	dir := fl.String("dir", "", "a throwaway folder")
	small := fl.String("small", "", "a folder on a disk of about 1 GB, to fill up")
	part := fl.String("part", "main disk swap older", "which parts of all to run")
	readerURL := fl.String("reader", "", "a real local model server, such as http://127.0.0.1:8080/v1")
	model := fl.String("model", "", "its model")
	appBin := fl.String("app", "", "the desktop app to test")
	phase := fl.String("phase", "", "which part of the jail checks to run")
	fl.Parse(os.Args[2:])
	must(os.MkdirAll(*dir, 0o700))
	switch os.Args[1] {
	case "writer":
		writer(*bin, *dir)
	case "verify":
		verify(*dir)
	case "desktop":
		desktop(*appBin, *bin, *dir)
	case "jail":
		jails(*dir, *phase)
	case "all":
		if strings.Contains(*part, "main") {
			all(*bin, *dir, *readerURL, *model)
		}
		if strings.Contains(*part, "disk") {
			check("full disk", func() (string, error) {
				if *small == "" {
					return "no small disk here", errSkip
				}
				return fullDisk(*bin, *small, filepath.Join(*dir, "filldev"))
			})
		}
		if strings.Contains(*part, "swap") && *next != "" {
			check("replace the program in place", func() (string, error) { return upgrade(*bin, *next, filepath.Join(*dir, "swap")) })
		}
		if strings.Contains(*part, "older") && *old != "" && runtime.GOOS != "windows" { // 0.1.0 could not open its index on Windows
			check("take over an older version", func() (string, error) { return upgrade(*old, *bin, filepath.Join(*dir, "older")) })
		}
	}
	if failed > 0 {
		fmt.Printf("%d checks failed\n", failed)
		os.Exit(1)
	}
}

func all(bin, dir, readerURL, model string) {
	a := newAtrium(bin, filepath.Join(dir, "atrium"))
	a.announce = true
	if !check("start the atrium", func() (string, error) {
		t := time.Now()
		err := a.start()
		return fmt.Sprintf("web and sync listening in %s", time.Since(t).Round(time.Millisecond)), err
	}) {
		return
	}
	defer func() { a.p.kill() }()
	check("web page over HTTPS", func() (string, error) {
		if err := a.trust(); err != nil {
			return "", err
		}
		r, err := a.c.Get("https://" + webName + ":" + a.webPort + "/")
		if err != nil {
			return "", err
		}
		defer r.Body.Close()
		b, _ := io.ReadAll(r.Body)
		if r.StatusCode != 200 || !bytes.Contains(bytes.ToLower(b), []byte("<html")) {
			return "", fmt.Errorf("%d, %d bytes", r.StatusCode, len(b))
		}
		return "served, and its certificate verifies against the atrium's own authority", nil
	})
	check("notes need a sign-in", func() (string, error) {
		if code, _, err := a.call("GET", "/api/notes", nil); err != nil || code != 401 {
			return "", fmt.Errorf("%d %v", code, err)
		}
		return "401 without one", nil
	})
	check("sign-in link", func() (string, error) {
		fi, err := os.Stat(filepath.Join(a.config(), "signin-link.txt"))
		if err != nil {
			return "", err
		}
		if runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
			return "", fmt.Errorf("the link file is %v", fi.Mode())
		}
		return "works from the saved file", a.signIn()
	})
	check("web password", func() (string, error) {
		pw := map[string]string{"password": "correct horse"}
		a.ok(200, "POST", "/api/password", map[string]string{"new": "correct horse"})
		a.ok(200, "POST", "/api/signout", nil)
		if code, _, _ := a.call("GET", "/api/notes", nil); code != 401 {
			return "", fmt.Errorf("signed out, but notes answer %d", code)
		}
		a.ok(400, "POST", "/api/signin", map[string]string{"password": "wrong horse"})
		a.ok(200, "POST", "/api/signin", pw)
		a.ok(200, "GET", "/api/notes", nil)
		return "set; a wrong one is refused, the right one signs back in", nil
	})
	check("reverse proxy on 443", func() (string, error) { return proxied(a) })
	check("write, search, history", func() (string, error) {
		id := a.create("Lectures/Cells.md", "# Cells\n\nThe mitochondrion is the powerhouse.\n")
		v := a.ok(200, "GET", "/api/notes/"+id, nil)["version"]
		a.ok(200, "PUT", "/api/notes/"+id, map[string]any{"text": "# Cells\n\nThe ribosome builds proteins.\n", "base": v, "keep_old": true})
		a.ok(409, "PUT", "/api/notes/"+id, map[string]any{"text": "stale", "base": v})
		if n := a.ok(200, "GET", "/api/notes?q=ribosome", nil)["notes"].([]any); len(n) != 1 {
			return "", fmt.Errorf("search found %d", len(n))
		}
		if n := a.ok(200, "GET", "/api/notes/"+id+"/history", nil)["versions"].([]any); len(n) == 0 {
			return "", errors.New("no version kept")
		}
		return "saved, found by search, old version kept, a stale save refused", nil
	})
	check("outside edit is noticed", func() (string, error) {
		must(os.WriteFile(filepath.Join(a.vault, "Dropped in.md"), []byte("# Dropped in\n\nzanzibar\n"), 0o644))
		t := time.Now()
		for time.Since(t) < 90*time.Second {
			if n := a.ok(200, "GET", "/api/notes?q=zanzibar", nil)["notes"].([]any); len(n) == 1 {
				return "a file put in the folder shows after " + time.Since(t).Round(100*time.Millisecond).String(), nil
			}
			time.Sleep(200 * time.Millisecond)
		}
		return "", errors.New("not seen in 90 s")
	})
	check("second copy is refused", func() (string, error) {
		p := start(bin, "serve", "--vault", a.vault, "--config", a.config(), "--data", filepath.Join(dir, "data2"), "--addr", "127.0.0.1:"+freePort(), "--sync-addr", "")
		defer p.kill()
		return "one writer per vault", p.wait("another copy of Styli", 15*time.Second)
	})

	d := newDevice(bin, filepath.Join(dir, "device"))
	check("found on the network, and paired", func() (string, error) {
		err := pair(a, d, "Laptop", true)
		if err != nil && runtime.GOOS == "darwin" && strings.Contains(err.Error(), "no route to host") {
			return "macOS keeps this program off the local network here", errSkip
		}
		return "the device found the atrium by itself (mDNS)", err
	})
	if _, err := os.Stat(filepath.Join(d.config(), "device.json")); err != nil || !paired(d) {
		if !check("paired by address", func() (string, error) { return "", pair(a, d, "Laptop", false) }) {
			return
		}
	}
	check("new device keeps notes?", func() (string, error) {
		b, _ := os.ReadFile(filepath.Join(d.config(), "device.json"))
		if bytes.Contains(b, []byte("online_only")) {
			return "no: it starts with other machines' notes on the atrium only, until Full sync is chosen", d.keepAll()
		}
		return "yes", nil
	})
	if check("start the device", func() (string, error) { return "", d.start() }) {
		defer func() { d.p.kill() }()
		syncChecks(a, d)
	}
	check("reads handwriting (stand-in)", func() (string, error) { return reads(a, "", "") })
	if readerURL != "" {
		check("reads a page (real model)", func() (string, error) { return reads(a, readerURL, model) })
	}
	check("clean restart", func() (string, error) {
		if err := a.p.stop(); err != nil {
			return "", err
		}
		if err := a.start(); err != nil {
			return "", err
		}
		a.ok(200, "GET", "/api/session", nil)
		if n := a.ok(200, "GET", "/api/notes?q=ribosome", nil)["notes"].([]any); len(n) != 1 {
			return "", errors.New("a note is gone")
		}
		a.create("After restart.md", "after restart\n")
		took, err := until(filepath.Join(d.vault, "After restart.md"), "after restart\n", 90*time.Second)
		return fmt.Sprintf("still signed in, notes there, the device was back in step after %s", took), err
	})
	check("killed while saving, 15 times", func() (string, error) { return crashes(a) })
}

func paired(d *device) bool {
	b, _ := os.ReadFile(filepath.Join(d.config(), "device.json"))
	return bytes.Contains(b, []byte(`"atrium"`))
}

// proxied asks as nginx in front would, on the usual HTTPS port: the browser's Host has no port in it.
func proxied(a *atrium) (string, error) {
	try := func(host, origin string) int {
		req, _ := http.NewRequest("POST", "https://"+webName+":"+a.webPort+"/api/render", strings.NewReader(`{"text":"x"}`))
		req.Host = host
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", origin)
		r, err := a.c.Do(req)
		must(err)
		r.Body.Close()
		return r.StatusCode
	}
	// docs/FREEBSD-SERVER.md, section 6: the proxy adds the port to Host, and to the Origin of Styli's own page only.
	own := webName + ":" + a.webPort
	if c := try(own, "https://"+own); c != 200 {
		return "", fmt.Errorf("set up as in the guide, it answers %d", c)
	}
	if c := try(own, "https://evil.example"); c != 403 {
		return "", fmt.Errorf("another site's request through the proxy answers %d", c)
	}
	return fmt.Sprintf("works as the guide sets it up, and another site is refused (Host and Origin as they come: %d)", try(webName, "https://"+webName)), nil
}

func syncChecks(a *atrium, d *device) {
	const lim = 90 * time.Second
	check("sync atrium to device", func() (string, error) {
		a.create("From atrium.md", "hello from the atrium\n")
		t, err := until(filepath.Join(d.vault, "From atrium.md"), "hello from the atrium\n", lim)
		return "in " + t.String(), err
	})
	check("sync device to atrium", func() (string, error) {
		must(os.WriteFile(filepath.Join(d.vault, "From device.md"), []byte("hello from the device\n"), 0o644))
		t, err := until(filepath.Join(a.vault, "From device.md"), "hello from the device\n", lim)
		return "in " + t.String(), err
	})
	check("200 notes, odd names, 40 MB file", func() (string, error) {
		want := map[string]string{}
		for i := range 200 {
			n := fmt.Sprintf("Bulk/%02d/Note %03d é 日本 🐸.md", i%7, i)
			want[n] = fmt.Sprintf("# Note %d\n\n%s\n", i, randText(2000))
			p := filepath.Join(d.vault, filepath.FromSlash(n))
			must(os.MkdirAll(filepath.Dir(p), 0o755))
			must(os.WriteFile(p, []byte(want[n]), 0o644))
		}
		big := []byte("%PDF-1.4\n" + randText(40<<20))
		must(os.WriteFile(filepath.Join(d.vault, "Bulk", "Big.pdf"), big, 0o644))
		t := time.Now()
		for n, text := range want {
			if _, err := until(filepath.Join(a.vault, filepath.FromSlash(n)), text, 3*time.Minute); err != nil {
				return "", err
			}
		}
		for {
			if m, _ := filepath.Glob(filepath.Join(a.vault, "Bulk", "Big*")); len(m) > 0 && holds(m[0], string(big[len(big)-4096:])) {
				return "all there byte for byte after " + time.Since(t).Round(time.Second).String(), nil
			}
			if time.Since(t) > 5*time.Minute {
				return "", errors.New("the 40 MB file did not arrive")
			}
			time.Sleep(200 * time.Millisecond)
		}
	})
	check("both edited while apart", func() (string, error) {
		body := "# Apart\n\nfirst line\n\nmiddle line\n\nlast line\n"
		idA, idB := a.create("Apart.md", body), a.create("Clash.md", body)
		fa, fb := filepath.Join(d.vault, "Apart.md"), filepath.Join(d.vault, "Clash.md")
		if _, err := until(fa, body, lim); err != nil {
			return "", err
		}
		if _, err := until(fb, body, lim); err != nil {
			return "", err
		}
		time.Sleep(3 * time.Second)
		d.p.stop()
		edit := func(id, was, is string) {
			n := a.ok(200, "GET", "/api/notes/"+id, nil)
			a.ok(200, "PUT", "/api/notes/"+id, map[string]any{"text": strings.Replace(n["text"].(string), was, is, 1), "base": n["version"]})
		}
		edit(idA, "first line", "first line, atrium-edit")
		edit(idB, "middle line", "atrium-side words")
		must(os.WriteFile(fa, []byte(strings.Replace(body, "last line", "last line, device-edit", 1)), 0o644))
		must(os.WriteFile(fb, []byte(strings.Replace(body, "middle line", "device-side words", 1)), 0o644))
		if err := d.start(); err != nil {
			return "", err
		}
		merged := strings.Replace(strings.Replace(body, "first line", "first line, atrium-edit", 1), "last line", "last line, device-edit", 1)
		if _, err := until(filepath.Join(a.vault, "Apart.md"), merged, lim); err != nil {
			return "", err
		}
		if _, err := until(fa, merged, lim); err != nil {
			return "", err
		}
		for t := time.Now(); ; time.Sleep(200 * time.Millisecond) {
			b, _ := os.ReadFile(filepath.Join(a.vault, "Clash.md"))
			c, _ := os.ReadFile(fb)
			if bytes.Equal(b, c) && bytes.Contains(b, []byte("atrium-side words")) && bytes.Contains(b, []byte("device-side words")) {
				return "different lines merged; the same line kept both sides, marked, on both machines", nil
			}
			if time.Since(t) > lim {
				return "", fmt.Errorf("the clash did not settle: atrium %q, device %q", b, c)
			}
		}
	})
	check("delete and restore", func() (string, error) {
		id := a.create("Goes away.md", "still wanted\n")
		p := filepath.Join(d.vault, "Goes away.md")
		if _, err := until(p, "still wanted\n", lim); err != nil {
			return "", err
		}
		if code, m, err := a.call("POST", "/api/notes/"+id+"/trash", nil); err != nil || code >= 300 {
			return "", fmt.Errorf("trash: %d %v %v", code, m, err)
		}
		for t := time.Now(); ; time.Sleep(100 * time.Millisecond) {
			if _, err := os.Stat(p); errors.Is(err, fs.ErrNotExist) {
				break
			}
			if time.Since(t) > lim {
				return "", errors.New("the device still has it")
			}
		}
		l := a.ok(200, "GET", "/api/trash", nil)
		var tid string
		for _, k := range []string{"trash", "items", "notes"} {
			if v, ok := l[k].([]any); ok {
				for _, x := range v {
					m := x.(map[string]any)
					if b, _ := json.Marshal(m); bytes.Contains(b, []byte("Goes away")) {
						tid, _ = m["id"].(string)
					}
				}
			}
		}
		if tid == "" {
			return "", fmt.Errorf("not in the trash: %v", l)
		}
		if code, m, err := a.call("POST", "/api/trash/"+tid+"/restore", nil); err != nil || code >= 300 {
			return "", fmt.Errorf("restore: %d %v %v", code, m, err)
		}
		_, err := until(p, "still wanted\n", lim)
		return "gone from both, in the trash, and back on both", err
	})
	check("atrium killed during a sync", func() (string, error) {
		want := map[string]string{}
		for i := range 60 {
			n := fmt.Sprintf("Midway %02d.md", i)
			want[n] = randText(200_000)
			must(os.WriteFile(filepath.Join(d.vault, n), []byte(want[n]), 0o644))
		}
		for i := range 4 {
			time.Sleep(time.Duration(1500+700*i) * time.Millisecond)
			a.p.kill()
			if err := a.start(); err != nil {
				return "", err
			}
		}
		t := time.Now()
		for n, text := range want {
			if _, err := until(filepath.Join(a.vault, n), text, 3*time.Minute); err != nil {
				return "", err
			}
			if b, _ := os.ReadFile(filepath.Join(d.vault, n)); string(b) != text {
				return "", fmt.Errorf("the device's %s changed", n)
			}
		}
		return "killed 4 times; all 60 notes whole on both sides, " + time.Since(t).Round(time.Second).String() + " after the last start", nil
	})
}

// reads sets a reader, gives the atrium a handwritten notebook page and waits for its Markdown.
func reads(a *atrium, url, model string) (string, error) {
	stand := url == ""
	var sawPNG bool
	if stand {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			b, _ := io.ReadAll(r.Body)
			sawPNG = sawPNG || bytes.Contains(b, []byte("data:image/png;base64,iVBOR"))
			io.WriteString(w, `{"choices":[{"finish_reason":"stop","message":{"content":"The stand-in reader read this page."}}]}`)
		}))
		defer s.Close()
		url, model = s.URL+"/v1", "stand-in"
	}
	if code, m, err := a.call("POST", "/api/confirm", map[string]string{"password": "correct horse"}); err != nil || code >= 300 {
		return "", fmt.Errorf("confirm: %d %v %v", code, m, err)
	}
	a.ok(200, "PUT", "/api/settings/hub", map[string]any{"ai": map[string]any{"conversion": map[string]string{"server": url, "model": model}}})
	name := "Ink " + model
	name = regexp.MustCompile(`[^A-Za-z0-9 ]`).ReplaceAllString(name, "")
	dir := filepath.Join(a.vault, "Written", name+".ink")
	must(os.MkdirAll(dir, 0o755))
	var b bytes.Buffer
	rec := func(r *inkpb.Record) { protodelim.MarshalTo(&b, r) }
	rec(&inkpb.Record{Body: &inkpb.Record_Header{Header: &inkpb.Header{Version: 1}}})
	rec(&inkpb.Record{Body: &inkpb.Record_Event{Event: &inkpb.Event{Device: "t", Seq: 1, Kind: &inkpb.Event_PageSet{PageSet: &inkpb.PageSet{Width: 21000, Height: 29700}}}}})
	rec(&inkpb.Record{Body: &inkpb.Record_Event{Event: &inkpb.Event{Device: "t", Seq: 2, Id: []byte("a"),
		Kind: &inkpb.Event_TextBoxSet{TextBoxSet: &inkpb.TextBoxSet{X: 1500, Y: 2000, Width: 17000, FontSize: 1500, Text: "Rome was founded in 753 BC"}}}}})
	must(os.WriteFile(filepath.Join(dir, "page-001.stylog"), b.Bytes(), 0o644))
	must(os.WriteFile(filepath.Join(dir, "note.json"), []byte(`{"title":"`+name+`","kind":"ink","made":1}`), 0o644))
	var id string
	for t := time.Now(); id == ""; time.Sleep(300 * time.Millisecond) {
		for _, x := range a.ok(200, "GET", "/api/notes?limit=1000", nil)["notes"].([]any) {
			if m := x.(map[string]any); strings.Contains(fmt.Sprint(m), name) {
				id = m["id"].(string)
			}
		}
		if time.Since(t) > 90*time.Second {
			return "", errors.New("the notebook was not noticed")
		}
	}
	a.ok(200, "POST", "/api/notes/"+id+"/convert", nil)
	t, lim := time.Now(), 60*time.Second
	if !stand {
		lim = 20 * time.Minute
	}
	for time.Since(t) < lim {
		m := a.ok(200, "GET", "/api/notes/"+id+"/markdown", nil)
		if s, _ := m["text"].(string); s != "" {
			if stand && (!strings.Contains(s, "stand-in reader read") || !sawPNG) {
				return "", fmt.Errorf("wrote %q, page picture sent: %v", s, sawPNG)
			}
			return fmt.Sprintf("after %s it wrote %.120q", time.Since(t).Round(time.Second), s), nil
		}
		time.Sleep(500 * time.Millisecond)
	}
	return "", fmt.Errorf("nothing written in %s: %v\n%s", lim, a.ok(200, "GET", "/api/notes/"+id+"/convert", nil), tail(a.p.log()))
}

// crashes kills the atrium at any moment while notes are being saved: what it said it saved must be there.
func crashes(a *atrium) (string, error) {
	id := a.create("Crash.md", "0")
	acked, tried, saves := "0", "0", 0
	for round := range 15 {
		var mu sync.Mutex
		stop := make(chan struct{})
		go func() {
			defer close(stop)
			for i := 0; ; i++ {
				text := fmt.Sprintf("round %d save %d %s", round, i, randText(20_000))
				code, n, err := a.call("GET", "/api/notes/"+id, nil)
				if err != nil || code != 200 {
					return
				}
				mu.Lock()
				tried = text
				mu.Unlock()
				if code, _, err := a.call("PUT", "/api/notes/"+id, map[string]any{"text": text, "base": n["version"]}); err != nil || code != 200 {
					return
				}
				mu.Lock()
				acked = text
				saves++
				mu.Unlock()
			}
		}()
		time.Sleep(time.Duration(200+37*round) * time.Millisecond)
		a.p.kill()
		<-stop
		if err := a.start(); err != nil {
			return "", fmt.Errorf("round %d: %w", round, err)
		}
		got, _ := a.ok(200, "GET", "/api/notes/"+id, nil)["text"].(string)
		if got != acked && got != tried {
			return "", fmt.Errorf("round %d: the last confirmed save is gone: has %.60q, confirmed %.60q", round, got, acked)
		}
		acked = got
	}
	left := 0
	filepath.WalkDir(a.vault, func(p string, e fs.DirEntry, err error) error {
		if err == nil && strings.HasPrefix(e.Name(), ".styli-tmp-") {
			left++
		}
		return nil
	})
	return fmt.Sprintf("%d confirmed saves, none lost or half written (%d unfinished temp files left)", saves, left), nil
}

// fullDisk runs an atrium on a small disk, fills it, and looks at what is said and kept.
func fullDisk(bin, small, devDir string) (string, error) {
	a := newAtrium(bin, filepath.Join(small, "atrium"))
	if err := a.start(); err != nil {
		return "", err
	}
	defer func() { a.p.kill() }()
	must(a.trust())
	must(a.signIn())
	d := newDevice(bin, devDir)
	must(pair(a, d, "Laptop", false))
	must(d.start())
	defer func() { d.p.kill() }()
	keep := "keep me " + randText(5000)
	id := a.create("Keep.md", keep)
	fill, err := os.Create(filepath.Join(small, "filler"))
	must(err)
	buf := []byte(randText(1 << 20))
	for err == nil {
		_, err = fill.Write(buf)
	}
	for n := 64 << 10; n > 0; n /= 2 { // the last few KB
		for err = nil; err == nil; {
			_, err = fill.Write(buf[:n])
		}
	}
	fill.Close()
	saved, refused, last := 0, 0, keep
	var said any
	for i := range 400 {
		v := a.ok(200, "GET", "/api/notes/"+id, nil)["version"]
		text := fmt.Sprintf("full %d %s", i, randText(300_000))
		code, m, err := a.call("PUT", "/api/notes/"+id, map[string]any{"text": text, "base": v})
		must(err)
		if code == 200 {
			saved++
			last = text
			continue
		}
		refused++
		said = m["error"]
		if refused == 3 {
			break
		}
	}
	if refused == 0 {
		return "", errors.New("the disk never filled")
	}
	if got := a.ok(200, "GET", "/api/notes/"+id, nil)["text"]; got != last {
		return "", fmt.Errorf("the note changed after a refused save: %.60q", got)
	}
	push := "pushed while full " + randText(400_000)
	must(os.WriteFile(filepath.Join(d.vault, "Pushed.md"), []byte(push), 0o644))
	time.Sleep(12 * time.Second)
	a.p.kill() // and a crash on top of it
	if err := a.start(); err != nil {
		fmt.Printf("      note: with the disk full it does not start again: %.400v\n", err)
	}
	must(os.Remove(filepath.Join(small, "filler")))
	time.Sleep(6 * time.Second) // ZFS gives the space back a moment later
	select {
	case <-a.p.done:
		if err := a.start(); err != nil {
			return "", fmt.Errorf("with room again: %w", err)
		}
	default:
	}
	n := a.ok(200, "GET", "/api/notes/"+id, nil)
	if n["text"] != last {
		return "", fmt.Errorf("the note is not the last saved text: %.60q", n["text"])
	}
	a.ok(200, "PUT", "/api/notes/"+id, map[string]any{"text": "room again", "base": n["version"]})
	if _, err := until(filepath.Join(a.vault, "Pushed.md"), push, 12*time.Minute); err != nil {
		return "", err
	}
	return fmt.Sprintf("%d saves refused with %q, nothing lost, a device's note arrived once there was room", refused, said), nil
}

// upgrade runs from, then puts to in its place over the same folders, with a paired device.
func upgrade(from, to, dir string) (string, error) {
	must(os.MkdirAll(dir, 0o700))
	prog := filepath.Join(dir, "styli")
	if runtime.GOOS == "windows" {
		prog += ".exe"
	}
	install := func(src string) {
		b, err := os.ReadFile(src)
		must(err)
		must(os.WriteFile(prog+".new", b, 0o755))
		err = os.Rename(prog+".new", prog)
		for i := 0; err != nil && runtime.GOOS == "windows" && i < 50; i++ { // Windows can hold a program for a moment after it ends
			time.Sleep(100 * time.Millisecond)
			err = os.Rename(prog+".new", prog)
		}
		must(err)
	}
	install(from)
	a, d := newAtrium(prog, filepath.Join(dir, "atrium")), newDevice(from, filepath.Join(dir, "device"))
	must(a.start())
	defer func() { a.p.kill() }()
	must(a.trust())
	must(a.signIn())
	must(pair(a, d, "Laptop", false))
	d.keepAll()
	must(d.start())
	defer func() { d.p.kill() }()
	ver := func() string { return a.ok(200, "GET", "/api/status", nil)["hub"].(map[string]any)["version"].(string) }
	before := ver()
	id := a.create("Before.md", "from before\n")
	must2(until(filepath.Join(d.vault, "Before.md"), "from before\n", 90*time.Second))
	if runtime.GOOS != "windows" { // Windows cannot replace a running program
		install(to)
	}
	a.p.stop()
	if runtime.GOOS == "windows" {
		install(to)
	}
	if err := a.start(); err != nil {
		return "", err
	}
	if a.ok(200, "GET", "/api/notes/"+id, nil)["text"] != "from before\n" {
		return "", errors.New("the note is gone")
	}
	a.create("After.md", "from after\n")
	if _, err := until(filepath.Join(d.vault, "After.md"), "from after\n", 90*time.Second); err != nil {
		return "", fmt.Errorf("a device still on %s: %w", before, err)
	}
	must(os.WriteFile(filepath.Join(d.vault, "Old device.md"), []byte("from the old device\n"), 0o644))
	if _, err := until(filepath.Join(a.vault, "Old device.md"), "from the old device\n", 90*time.Second); err != nil {
		return "", err
	}
	return fmt.Sprintf("%s to %s: notes, sign-in and pairing kept; a device still on the old one syncs both ways", before, ver()), nil
}

func must2(_ time.Duration, err error) { must(err) }

// writer saves notes for ever and prints each confirmed save, for a power cut from outside.
func writer(bin, dir string) {
	a := newAtrium(bin, dir)
	must(a.start())
	must(a.trust())
	must(a.signIn())
	ids := make([]string, 5)
	for i := range ids {
		ids[i] = a.create(fmt.Sprintf("Power %d.md", i), "start")
	}
	for n := 0; ; n++ {
		i := n % len(ids)
		text := fmt.Sprintf("save %d %s", n, randText(8000))
		v := a.ok(200, "GET", "/api/notes/"+ids[i], nil)["version"]
		fmt.Printf("TRY Power %d.md|%s\n", i, sum([]byte(text)))
		a.ok(200, "PUT", "/api/notes/"+ids[i], map[string]any{"text": text, "base": v})
		fmt.Printf("ACK Power %d.md|%s\n", i, sum([]byte(text)))
	}
}

// verify reads writer's lines and compares each note with its last confirmed (or last tried) save.
func verify(dir string) {
	ack, try := map[string]string{}, map[string]string{}
	n := 0
	for s := bufio.NewScanner(os.Stdin); s.Scan(); {
		f, h, ok := strings.Cut(strings.TrimSpace(s.Text()), "|")
		if !ok || len(h) != 64 {
			continue // the cut fell in the middle of this line
		}
		if name, is := strings.CutPrefix(f, "ACK "); is {
			ack[name], n = h, n+1
		} else if name, is := strings.CutPrefix(f, "TRY "); is {
			try[name] = h
		}
	}
	check("power cut while saving", func() (string, error) {
		if n == 0 {
			return "", errors.New("no confirmed saves to check")
		}
		for f, h := range ack {
			b, err := os.ReadFile(filepath.Join(dir, "vault", f))
			if err != nil {
				return "", err
			}
			if got := sum(b); got != h && got != try[f] {
				return "", fmt.Errorf("%s is not its last confirmed save (%d bytes, starts %.30q)", f, len(b), b)
			}
		}
		return fmt.Sprintf("%d confirmed saves, every note is its last one", n), nil
	})
}

// jails checks an atrium in one jail and a device in another, both started by their rc.d script, from the host.
func jails(root, phase string) {
	const base = "/var/db/styli"
	a := &atrium{vault: root + "/styli" + base + "/vault", conf: root + "/styli" + base + "/config", webPort: "7878", host: "10.77.0.2"}
	jar, _ := cookiejar.New(nil)
	a.c = &http.Client{Jar: jar, Timeout: 30 * time.Second}
	d := &device{vault: root + "/laptop" + base + "/vault", conf: root + "/laptop" + base + "/config"}
	up := func() (string, error) {
		t := time.Now()
		for {
			err := a.trust()
			if err == nil {
				return "its web page answers from outside the jail", nil
			}
			if time.Since(t) > 2*time.Minute {
				return "", err
			}
			time.Sleep(time.Second)
		}
	}
	service := func(jail, verb string) {
		out, err := exec.Command("service", "-j", jail, "styli", verb).CombinedOutput()
		if err != nil {
			panic(fmt.Sprintf("service styli %s in %s: %v %s", verb, jail, err, out))
		}
	}
	name := "Both ways " + phase
	if phase == "pair" {
		check("atrium in a jail", up)
		check("sign-in from outside the jail", func() (string, error) { return "", a.signIn() })
		for _, p := range []string{d.vault, d.conf} { // what the start-up script makes on its first start
			must(os.MkdirAll(p, 0o700))
			must(os.Chown(p, 7777, 7777))
		}
		check("pair two jails by mDNS", func() (string, error) {
			return "the device found the atrium across the bridge", pairWith(start("jexec styli /usr/local/bin/styli", "pair", "--config", base+"/config"),
				func() *proc {
					return start("jexec -U styli laptop /usr/local/bin/styli", "join", "--vault", base+"/vault", "--config", base+"/config", "--name", "Laptop")
				})
		})
		must(d.keepAll())
		service("laptop", "enable")
		service("laptop", "start")
	} else {
		check("atrium up by itself", up)
		check("its notes are still there", func() (string, error) {
			_, err := until(filepath.Join(a.vault, "Both ways pair a.md"), "from the atrium pair\n", 5*time.Second)
			return "", err
		})
	}
	check("sync between the jails", func() (string, error) {
		put := func(p, text string) {
			must(os.WriteFile(p, []byte(text), 0o644))
			must(os.Chown(p, 7777, 7777)) // styli's user in both jails
		}
		put(filepath.Join(a.vault, name+" a.md"), "from the atrium "+phase+"\n")
		put(filepath.Join(d.vault, name+" d.md"), "from the device "+phase+"\n")
		t1, err := until(filepath.Join(d.vault, name+" a.md"), "from the atrium "+phase+"\n", 2*time.Minute)
		if err != nil {
			return "", err
		}
		t2, err := until(filepath.Join(a.vault, name+" d.md"), "from the device "+phase+"\n", 2*time.Minute)
		return fmt.Sprintf("both ways, %s and %s", t1, t2), err
	})
}

func shot(name string) {
	c := strings.Fields(strings.ReplaceAll(os.Getenv("SHOT"), "{}", name))
	if len(c) == 0 {
		return
	}
	time.Sleep(2 * time.Second)
	if out, err := exec.Command(c[0], c[1:]...).CombinedOutput(); err != nil {
		fmt.Printf("      note: no screenshot %s: %v %s\n", name, err, out)
	}
}

// desktop drives the desktop app as a person's computer runs it.
func desktop(bin, cli, dir string) {
	bin, _ = filepath.Abs(bin)
	cli, _ = filepath.Abs(cli)
	dir, _ = filepath.Abs(dir)
	alive := func(p *proc, d time.Duration) bool {
		select {
		case <-p.done:
			return false
		case <-time.After(d):
			return true
		}
	}
	vaultAt := func(name string) (string, string) {
		v := filepath.Join(dir, name)
		must(os.MkdirAll(v, 0o700))
		c, err := settings.DeviceDir(v)
		must(err)
		return v, c
	}
	check("app opened by a double-click", func() (string, error) {
		p := start(bin)
		defer p.kill()
		if !alive(p, 8*time.Second) {
			return "", fmt.Errorf("it closes at once (%v), saying only: %s", p.err, tail(p.log()))
		}
		shot("double-click.png")
		return "a window stays open", nil
	})
	check("app setup window", func() (string, error) {
		v, _ := vaultAt("Setup")
		p := start(bin, "--vault", v)
		defer p.kill()
		if !alive(p, 12*time.Second) {
			return "", fmt.Errorf("it closed (%v): %s", p.err, tail(p.log()))
		}
		shot("setup.png")
		return "open and running; see the picture", nil
	})
	v, conf := vaultAt("Atrium notes")
	a := &atrium{bin: cli, vault: v, conf: conf, syncPrt: "7879"}
	must(os.MkdirAll(conf, 0o700))
	must(os.WriteFile(filepath.Join(conf, "desktop-atrium"), []byte("atrium\n"), 0o600))
	must(os.WriteFile(filepath.Join(v, "Welcome.md"), []byte("# Welcome\n\nA sample note.\n"), 0o644))
	run := func() (*proc, error) {
		p := start(bin, "--vault", v)
		return p, p.wait("sync is listening on", 60*time.Second)
	}
	d := newDevice(cli, filepath.Join(dir, "device"))
	check("app as the atrium", func() (string, error) {
		p, err := run()
		defer func() { p.kill() }()
		if err != nil {
			return "", err
		}
		if err := pair(a, d, "Laptop", false); err != nil {
			return "", err
		}
		must(d.keepAll())
		must(d.start())
		defer func() { d.p.kill() }()
		must(os.WriteFile(filepath.Join(d.vault, "From laptop.md"), []byte("from the laptop\n"), 0o644))
		if _, err := until(filepath.Join(v, "From laptop.md"), "from the laptop\n", 90*time.Second); err != nil {
			return "", err
		}
		if _, err := until(filepath.Join(d.vault, "Welcome.md"), "# Welcome\n\nA sample note.\n", 90*time.Second); err != nil {
			return "", err
		}
		time.Sleep(3 * time.Second)
		shot("atrium.png")
		p.kill()
		if p, err = run(); err != nil {
			return "", fmt.Errorf("after a crash: %w", err)
		}
		must(os.WriteFile(filepath.Join(v, "After crash.md"), []byte("after\n"), 0o644))
		if _, err := until(filepath.Join(d.vault, "After crash.md"), "after\n", 90*time.Second); err != nil {
			return "", err
		}
		if err := p.stop(); err != nil && runtime.GOOS != "windows" {
			return "", fmt.Errorf("asked to stop: %w\n%s", err, tail(p.log()))
		}
		return "paired, synced both ways, killed, opened again and still in step", nil
	})
	check("app as a paired device", func() (string, error) {
		s := newAtrium(cli, filepath.Join(dir, "server"))
		must(s.start())
		defer func() { s.p.kill() }()
		must(s.trust())
		must(s.signIn())
		dv, dc := vaultAt("Device notes")
		dd := &device{bin: cli, vault: dv, conf: dc}
		must(pair(s, dd, "Desktop", false))
		must(dd.keepAll())
		p := start(bin, "--vault", dv)
		defer p.kill()
		s.create("From server.md", "from the server\n")
		if _, err := until(filepath.Join(dv, "From server.md"), "from the server\n", 90*time.Second); err != nil {
			return "", fmt.Errorf("%w\n%s", err, tail(p.log()))
		}
		must(os.WriteFile(filepath.Join(dv, "From desktop.md"), []byte("from the desktop\n"), 0o644))
		if _, err := until(filepath.Join(s.vault, "From desktop.md"), "from the desktop\n", 90*time.Second); err != nil {
			return "", err
		}
		time.Sleep(3 * time.Second)
		shot("device.png")
		return "syncs both ways with a server", nil
	})
	check("app opens at sign-in", func() (string, error) {
		on, off := true, false
		c := background.ForThisSystem(conf, bin, v, nil)
		if _, err := c.Set(&on, &on); err != nil {
			return "", err
		}
		defer c.Set(&off, &off)
		var cmd *exec.Cmd // what the system does with the entry at sign-in
		switch runtime.GOOS {
		case "darwin":
			m, _ := filepath.Glob(filepath.Join(os.Getenv("HOME"), "Library", "LaunchAgents", "app.styli.desktop.*.plist"))
			if len(m) != 1 {
				return "", fmt.Errorf("the entry: %v", m)
			}
			cmd = exec.Command("launchctl", "bootstrap", fmt.Sprintf("gui/%d", os.Getuid()), m[0])
		case "windows":
			cmd = exec.Command("powershell", "-NoProfile", "-Command", `$k = Get-Item 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Run'; $n = $k.GetValueNames() | Where-Object { $_ -like 'Styli-*' }; $l = $k.GetValue($n); $l; (New-Object -ComObject WScript.Shell).Run($l)`)
		default:
			m, _ := filepath.Glob(filepath.Join(os.Getenv("HOME"), ".config", "autostart", "styli-*.desktop"))
			if len(m) != 1 {
				return "", fmt.Errorf("the entry: %v", m)
			}
			cmd = exec.Command("gio", "launch", m[0])
		}
		cmd.WaitDelay = 5 * time.Second // the app it starts keeps the output open
		out, err := cmd.CombinedOutput()
		if err != nil && !errors.Is(err, exec.ErrWaitDelay) {
			return "", fmt.Errorf("%v: %s", err, out)
		}
		for t := time.Now(); time.Since(t) < 40*time.Second; time.Sleep(500 * time.Millisecond) {
			if n, err := net.DialTimeout("tcp", "127.0.0.1:7879", time.Second); err == nil {
				n.Close()
				if runtime.GOOS == "windows" {
					exec.Command("taskkill", "/f", "/im", filepath.Base(bin)).Run()
				} else {
					exec.Command("pkill", "-f", "--", "--hidden").Run()
				}
				return "its entry starts the atrium: the sync port answers", nil
			}
		}
		return "", fmt.Errorf("the entry ran but no atrium answered: %s", out)
	})
}
