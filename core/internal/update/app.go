package update

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"styli/core/internal/atomicfile"
)

// FinishFlag starts the old program as the one that watches over the update (see Finish).
const FinishFlag = "finish-update"

// plan is an update under way, in a file, because three programs take part: the app that quits, the old program that
// waits and watches, and the new app. The new app moves the file to done once it has opened the notes.
type plan struct {
	Version string   `json:"version"`
	Swap    Swap     `json:"swap"`
	Exe     string   `json:"exe"`
	Args    []string `json:"args"`
}

func (u *Updater) pending() string { return filepath.Join(u.dir, "pending.json") }
func (u *Updater) done() string    { return filepath.Join(u.dir, "done.json") }

func readPlan(path string) (plan, error) {
	var p plan
	b, err := os.ReadFile(path)
	if err == nil {
		err = json.Unmarshal(b, &p)
	}
	return p, err
}

// App updates the desktop app.
type App struct {
	*Updater
	exe  string   // the program that runs
	args []string // what it was started with
	quit func()   // closes the app for real, with its work saved
	logf func(string, ...any)

	busy   sync.Mutex // one install at a time
	state  sync.Mutex
	phase  string // "", "downloading", "installing", "restarting"
	bytes  [2]int64
	failed string
	alive  io.Closer // held open until this program ends: the watcher waits for that
}

// NewApp is the desktop app's updater.
func NewApp(version, exe string, args []string, quit func(), logf func(string, ...any)) (*App, error) {
	u, err := New("desktop", version)
	if err != nil {
		return nil, err
	}
	return &App{Updater: u, exe: exe, args: args, quit: quit, logf: logf}, nil
}

// State is what the window shows.
type State struct {
	Supported bool       `json:"supported"`
	Auto      bool       `json:"auto"`
	Version   string     `json:"version"`
	Available string     `json:"available"`
	Offer     bool       `json:"offer"` // show the update page: once for each version
	Phase     string     `json:"phase"`
	Done      int64      `json:"done"`
	Size      int64      `json:"size"`
	Error     string     `json:"error"`
	Failed    string     `json:"failed"` // the version that didn't start and was taken back
	Checked   *time.Time `json:"checked"`
}

func (a *App) State() State {
	a.mu.Lock()
	st := State{Supported: a.Supported(), Auto: !a.kept.Off, Version: a.version, Failed: a.kept.Failed}
	if !a.kept.Checked.IsZero() {
		t := a.kept.Checked
		st.Checked = &t
	}
	if a.found != nil {
		st.Available = a.found.Version
		st.Offer = !a.kept.Off && a.kept.Offered != st.Available && a.kept.Failed != st.Available
	}
	a.mu.Unlock()
	a.state.Lock()
	defer a.state.Unlock()
	st.Phase, st.Done, st.Size, st.Error = a.phase, a.bytes[0], a.bytes[1], a.failed
	st.Offer = st.Offer && st.Phase == ""
	return st
}

// Found is the newer release, if there is one.
func (a *App) Found() *Release {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.found
}

// SetAuto turns the checks on or off.
func (a *App) SetAuto(on bool) error { return a.change(func(k *kept) { k.Off = !on }) }

// Offered says the update page was shown for the newer release.
func (a *App) Offered() error {
	if r := a.Found(); r != nil {
		return a.change(func(k *kept) { k.Offered = r.Version })
	}
	return nil
}

// Run looks for updates by itself until ctx ends.
func (a *App) Run(ctx context.Context) {
	wait := time.Minute // after the start, so opening Styli is never slower for it
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		wait = time.Hour
		a.cleanUp()
		if a.Due() {
			if _, err := a.Check(ctx); err != nil && ctx.Err() == nil {
				a.logf("update: %v", err)
			}
		}
	}
}

// Started says this version has opened the notes, so the update worked and the old version can go.
func (a *App) Started() {
	p, err := readPlan(a.pending())
	if err != nil || p.Version != a.version {
		return
	}
	if err := os.Rename(a.pending(), a.done()); err != nil {
		a.logf("update: %v", err)
	}
	if err := a.change(func(k *kept) { k.Failed = "" }); err != nil {
		a.logf("update: %v", err)
	}
}

// cleanUp removes what an update that worked left: on Windows the watcher can't remove itself.
func (u *Updater) cleanUp() {
	p, err := readPlan(u.done())
	if err != nil {
		return
	}
	p.Swap.Clean()
	for _, at := range p.Swap.At {
		if _, err := os.Lstat(Old(at)); err == nil {
			return // still in use: the next look tries again
		}
	}
	os.Remove(u.done())
}

func (a *App) set(phase string) {
	a.state.Lock()
	defer a.state.Unlock()
	a.phase = phase
}

// Install downloads the newer release, puts it in place and closes the app; the watcher opens the new one. inUse is
// asked again right before anything changes: a recording must never be cut off. What fails is in State's Error, and the
// app goes on as it was.
func (a *App) Install(ctx context.Context, inUse func() error) {
	if !a.busy.TryLock() {
		return
	}
	defer a.busy.Unlock()
	a.state.Lock()
	a.phase, a.bytes, a.failed = "downloading", [2]int64{}, ""
	a.state.Unlock()
	err := a.install(ctx, inUse)
	if err != nil {
		a.logf("update: %v", err)
		a.state.Lock()
		a.phase, a.failed = "", err.Error()
		a.state.Unlock()
		return
	}
	a.set("restarting")
	a.quit()
}

func (a *App) install(ctx context.Context, inUse func() error) error {
	r := a.Found()
	if r == nil {
		return errors.New("there is no newer version")
	}
	place, err := findPlace(a.exe)
	if err != nil {
		return err
	}
	archive, err := a.Download(ctx, r, func(done, size int64) {
		a.state.Lock()
		a.bytes = [2]int64{done, size}
		a.state.Unlock()
	})
	if err != nil {
		return err
	}
	defer os.Remove(archive)
	a.set("installing")
	dir := filepath.Join(a.dir, "unpacked")
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	if err := unpack(archive, dir); err != nil {
		return err
	}
	from, at, err := place.pairs(dir)
	if err != nil {
		return err
	}
	if err := inUse(); err != nil {
		return err
	}
	s, err := swap(from, at)
	if err != nil {
		if errors.Is(err, fs.ErrPermission) {
			return errors.New("Styli can't change the folder it is in, " + filepath.Dir(at[0]) + ". Download the new version and put it there yourself.")
		}
		return err
	}
	if err := a.watch(plan{Version: r.Version, Swap: s, Exe: a.exe, Args: a.args}, place.old(a.exe)); err != nil {
		os.Remove(a.pending())
		return errors.Join(err, s.Undo())
	}
	return nil
}

// watch starts the old program as the watcher.
func (a *App) watch(p plan, old string) error {
	b, err := json.Marshal(p)
	if err != nil {
		return err
	}
	if _, err := atomicfile.Write(a.pending(), bytes.NewReader(b), true); err != nil {
		return err
	}
	cmd := exec.Command(old, "--"+FinishFlag)
	cmd.Dir = a.dir // not the app's folder: Windows doesn't let one in use be changed
	in, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	a.alive = in
	return nil
}

// place is where the app is installed: a folder of files, or a macOS app.
type place struct{ dir, bundle, exe string }

func findPlace(exe string) (place, error) {
	if os.Getenv("APPIMAGE") != "" {
		return place{}, errors.New("this copy of Styli can't replace itself. Download the new version instead.")
	}
	if runtime.GOOS != "darwin" {
		return place{dir: filepath.Dir(exe), exe: exe}, nil
	}
	bundle := filepath.Dir(filepath.Dir(filepath.Dir(exe)))
	if !strings.HasSuffix(bundle, ".app") {
		return place{}, errors.New("this copy of Styli isn't an app that can be replaced. Download the new version instead.")
	}
	if strings.Contains(bundle, "/AppTranslocation/") { // macOS runs a freshly downloaded app from a hidden, read-only copy
		return place{}, errors.New("Move Styli to your Applications folder, open it from there, and update again.")
	}
	return place{dir: filepath.Dir(bundle), bundle: bundle, exe: exe}, nil
}

// pairs says which unpacked file or folder goes where. An archive has one folder: the app, or the folder of its files.
func (p place) pairs(unpacked string) (from, at []string, err error) {
	tops, err := os.ReadDir(unpacked)
	if err != nil {
		return nil, nil, err
	}
	if len(tops) != 1 || !tops[0].IsDir() || strings.HasSuffix(tops[0].Name(), ".app") != (p.bundle != "") {
		return nil, nil, errors.New("the download isn't laid out as a Styli release is")
	}
	top := filepath.Join(unpacked, tops[0].Name())
	if p.bundle != "" {
		return []string{top}, []string{p.bundle}, nil
	}
	files, err := os.ReadDir(top)
	if err != nil {
		return nil, nil, err
	}
	program := false
	for _, f := range files {
		to := filepath.Join(p.dir, f.Name())
		if strings.TrimSuffix(f.Name(), ".exe") == "styli-desktop" {
			to, program = p.exe, true // the person may have renamed it
		}
		from, at = append(from, filepath.Join(top, f.Name())), append(at, to)
	}
	if !program {
		return nil, nil, errors.New("the download holds no Styli app")
	}
	return from, at, nil
}

// old is where the program that runs now is after the swap.
func (p place) old(exe string) string {
	if p.bundle == "" {
		return Old(exe)
	}
	rel, _ := filepath.Rel(p.bundle, exe) // exe is inside the app
	return filepath.Join(Old(p.bundle), rel)
}

// How long the watcher gives the old app to close with its work saved, and the new one to open the notes.
var closeTime, openTime = 5 * time.Minute, 2 * time.Minute

// Finish is the watcher: the old program, started with FinishFlag. It waits until the app has closed (its end of stdin
// closes with it), opens the new version, and if that ends or hasn't opened the notes in time, puts the old version back
// and opens that.
func Finish(stdin io.Reader, logf func(string, ...any)) error {
	u, err := New("desktop", "")
	if err != nil {
		return err
	}
	p, err := readPlan(u.pending())
	if err != nil {
		return err
	}
	closed := make(chan struct{})
	go func() { io.Copy(io.Discard, stdin); close(closed) }()
	select {
	case <-closed:
	case <-time.After(closeTime):
		os.Remove(u.pending())
		return errors.Join(errors.New("the app didn't close, so it was not updated"), p.Swap.Undo())
	}
	stop, ended, err := launch(p)
	if err == nil {
		over := time.After(openTime)
	wait:
		for {
			select {
			case <-ended:
				break wait
			case <-over:
				break wait
			case <-time.After(200 * time.Millisecond):
			}
			if _, err := os.Stat(u.pending()); errors.Is(err, fs.ErrNotExist) {
				break
			}
		}
		if _, err := os.Stat(u.pending()); errors.Is(err, fs.ErrNotExist) {
			p.Swap.Clean() // it opened the notes
			return nil
		}
		stop()
	}
	logf("update: %s didn't open the notes, so the version before it is put back", p.Version)
	for range 20 { // Windows lets go of a stopped program's file only after a moment
		if err = p.Swap.Undo(); err == nil {
			break
		}
		time.Sleep(500 * time.Millisecond)
	}
	if err != nil {
		return err
	}
	if err := u.change(func(k *kept) { k.Failed = p.Version }); err != nil {
		logf("update: %v", err)
	}
	os.Remove(u.pending())
	_, _, err = launch(p)
	return err
}

// launch opens the app of p. stop ends it, and ended is closed when it has ended.
func launch(p plan) (stop func(), ended <-chan struct{}, err error) {
	cmd := exec.Command(p.Exe, p.Args...)
	stop = func() { cmd.Process.Kill() }
	if runtime.GOOS == "darwin" { // as the Finder opens it, so macOS sees the app and not something this program started
		bundle := filepath.Dir(filepath.Dir(filepath.Dir(p.Exe)))
		cmd = exec.Command("open", append([]string{"-n", "-W", bundle, "--args"}, p.Args...)...)
		stop = func() { exec.Command("pkill", "-f", p.Exe).Run() }
	}
	if err := cmd.Start(); err != nil {
		return nil, nil, err
	}
	done := make(chan struct{})
	go func() { cmd.Wait(); close(done) }()
	return stop, done, nil
}
