package pairing

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"styli/core/internal/atomicfile"
	"styli/core/internal/devices"
)

// Pairing from the atrium's own machine with no browser (`styli pair`): the running atrium listens on a Unix socket in
// a folder of its config folder that only its user can open. Being able to reach that socket is the proof, as having the
// machine is for `styli serve --clear-password`. It runs the atrium's side only (open, the words, the emoji, approve,
// cancel), the same calls as the Settings screen; the device still pairs over the sync port, with the words, one try and
// both approvals unchanged.

// LocalDir is the folder, inside the atrium's config folder, that holds the socket.
const LocalDir = "pair"

const localSock = "atrium.sock"

// pointerName is the note, in the user's Styli settings folder (beside the default per-vault folders), naming the config
// folder of the atrium last started by this user, so plain `styli pair` finds it. It holds only a folder name; whoever
// can change it can already change everything else of this user's.
const pointerName = "atrium-config"

func pointerPath() (string, error) {
	cfg, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(cfg, "styli", pointerName), nil
}

// FindLocal is the config folder of the atrium last started by this user on this machine, or ErrNoLocalAtrium.
func FindLocal() (string, error) {
	p, err := pointerPath()
	if err != nil {
		return "", err
	}
	b, err := os.ReadFile(p)
	if errors.Is(err, os.ErrNotExist) || (err == nil && strings.TrimSpace(string(b)) == "") {
		return "", ErrNoLocalAtrium
	}
	return strings.TrimSpace(string(b)), err
}

// ErrNoLocalAtrium is DialLocal's answer when no atrium is listening for this config folder.
var ErrNoLocalAtrium = errors.New("no atrium is running with this config folder")

// ServeLocal listens for `styli pair` until stop is called, and names configDir in the user's pointer note (FindLocal);
// stopping takes the note away unless another atrium has named itself since. A socket left by an atrium that did not
// stop cleanly is replaced (the vault lock keeps two atriums from running on one vault).
func ServeLocal(configDir string, a *Atrium) (stop func(), err error) {
	if configDir, err = filepath.Abs(configDir); err != nil {
		return nil, err
	}
	dir := filepath.Join(configDir, LocalDir)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	if err := os.Chmod(dir, 0o700); err != nil { // an older folder could be wider
		return nil, err
	}
	fi, err := os.Lstat(dir)
	if err != nil {
		return nil, err
	}
	// Windows keeps no Unix modes; there the folder is as private as the user's config folder.
	if !fi.IsDir() || (runtime.GOOS != "windows" && fi.Mode().Perm()&0o077 != 0) {
		return nil, fmt.Errorf("%s must be a folder only this user can open", dir)
	}
	path := filepath.Join(dir, localSock)
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	ln, err := net.Listen("unix", path)
	if err != nil {
		return nil, err
	}
	_ = os.Chmod(path, 0o600) // the folder already keeps others out

	mux := http.NewServeMux()
	reply := func(w http.ResponseWriter, st Status) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(st)
	}
	mux.HandleFunc("GET /status", func(w http.ResponseWriter, r *http.Request) { reply(w, a.Status()) })
	// Open shows a pairing already under way rather than replacing it, as File, Pair new device does.
	mux.HandleFunc("POST /open", func(w http.ResponseWriter, r *http.Request) {
		st := a.Status()
		switch st.Phase {
		case Waiting, Checking, Comparing, Vouching:
			reply(w, st)
		default:
			reply(w, a.Open())
		}
	})
	// ?admin=1 gives the new device "Can pair new devices".
	mux.HandleFunc("POST /approve", func(w http.ResponseWriter, r *http.Request) {
		st, _ := a.ApproveAtrium(r.URL.Query().Get("admin") == "1", "") // the status says what happened
		reply(w, st)
	})
	mux.HandleFunc("POST /cancel", func(w http.ResponseWriter, r *http.Request) {
		a.Cancel("")
		reply(w, a.Status())
	})
	// ?name= turns on "Can pair new devices" for the paired device called that (styli pair --allow).
	mux.HandleFunc("POST /allow", func(w http.ResponseWriter, r *http.Request) {
		name, err := allow(a, r.URL.Query().Get("name"))
		if err != nil {
			http.Error(w, err.Error(), http.StatusConflict)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"name": name})
	})
	srv := &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	go srv.Serve(ln)
	pointer, perr := pointerPath()
	if perr == nil {
		if perr = os.MkdirAll(filepath.Dir(pointer), 0o700); perr == nil {
			_, perr = atomicfile.Write(pointer, strings.NewReader(configDir+"\n"), true)
		}
	}
	if perr != nil { // `styli pair --config` still works
		pointer = ""
	}
	return func() {
		srv.Close()
		os.Remove(path)
		if pointer != "" {
			if b, err := os.ReadFile(pointer); err == nil && strings.TrimSpace(string(b)) == configDir {
				os.Remove(pointer)
			}
		}
	}, nil
}

// LocalClient is `styli pair`'s side of the socket.
type LocalClient struct{ http *http.Client }

// DialLocal makes a client for the atrium using configDir. It connects on each call.
func DialLocal(configDir string) *LocalClient {
	path := filepath.Join(configDir, LocalDir, localSock)
	return &LocalClient{http: &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer
			c, err := d.DialContext(ctx, "unix", path)
			if err != nil {
				return nil, fmt.Errorf("%w (%v)", ErrNoLocalAtrium, err)
			}
			return c, nil
		},
	}}}
}

func (c *LocalClient) call(method, what string) (Status, error) {
	req, err := http.NewRequest(method, "http://atrium/"+what, nil)
	if err != nil {
		return Status{}, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return Status{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Status{}, fmt.Errorf("the atrium answered %s", resp.Status)
	}
	var st Status
	return st, json.NewDecoder(resp.Body).Decode(&st)
}

// Status is the pairing as the atrium's screen shows it, words included.
func (c *LocalClient) Status() (Status, error) { return c.call(http.MethodGet, "status") }

// Open starts a pairing, or returns the one already under way.
func (c *LocalClient) Open() (Status, error) { return c.call(http.MethodPost, "open") }

// Approve says the emoji match, on the atrium's side; admin gives the new device "Can pair new devices".
func (c *LocalClient) Approve(admin bool) (Status, error) {
	if admin {
		return c.call(http.MethodPost, "approve?admin=1")
	}
	return c.call(http.MethodPost, "approve")
}

// Cancel ends the pairing on the atrium's side.
func (c *LocalClient) Cancel() (Status, error) { return c.call(http.MethodPost, "cancel") }

// allow turns on "Can pair new devices" for the one device called name (case ignored) and says so in the feed. It returns
// the name as saved, or a sentence for the person when no device or several have that name.
func allow(a *Atrium, name string) (string, error) {
	var found []devices.Device
	for _, d := range a.devs.List() {
		if strings.EqualFold(d.Name, strings.TrimSpace(name)) {
			found = append(found, d)
		}
	}
	switch {
	case len(found) == 0:
		return "", fmt.Errorf("no device called “%s” is paired with this atrium", name)
	case len(found) > 1:
		return "", fmt.Errorf("%d devices are called “%s”. Rename one, or turn the switch on in the atrium's device list", len(found), name)
	case found[0].Admin:
		return found[0].Name, nil
	}
	d := found[0]
	if err := a.devs.SetAdmin(d.ID, true); errors.Is(err, devices.ErrRevoked) {
		return "", fmt.Errorf("“%s” was revoked. Restore it in the atrium's device list first", d.Name)
	} else if err != nil {
		return "", err
	}
	if a.observe != nil {
		a.observe("device", "“"+d.Name+"” can now pair new devices")
	}
	return d.Name, nil
}

// Allow turns on "Can pair new devices" for the paired device called name, and returns its name as saved.
func (c *LocalClient) Allow(name string) (string, error) {
	resp, err := c.http.Post("http://atrium/allow?name="+url.QueryEscape(name), "", nil)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<10))
		return "", errors.New(strings.TrimSpace(string(msg)))
	}
	var got struct{ Name string }
	return got.Name, json.NewDecoder(resp.Body).Decode(&got)
}
