// Package background holds the desktop app's two opt-in choices, both off
// until the person turns them on in Settings:
//
//   - keep running with the window closed: closing the window hides it, and
//     the core inside goes on syncing (and, on an atrium, serving its devices)
//     until Quit Styli is chosen;
//   - open when the person signs in to the computer: an autostart entry starts
//     the app hidden, or shown if it does not keep running.
//
// The first is a small file in this computer's settings folder. The second is
// the autostart entry itself, so deleting that entry by hand turns it off.
// Only Linux has the second for now; Windows and macOS wait for phase 7.
package background

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"unicode"

	"styli/core/internal/atomicfile"
)

// prefsFile, in this computer's settings folder, keeps the choice to keep
// running with the window closed.
const prefsFile = "desktop-background.json"

// HiddenFlag is the argument the autostart entry adds: start without showing
// the window (if the app keeps running with it closed).
const HiddenFlag = "--hidden"

// ErrUnsupported says opening at sign-in is not built for this system yet.
var ErrUnsupported = errors.New("opening Styli when you sign in is not available on this system yet")

type prefs struct {
	KeepRunning bool `json:"keep_running"`
}

// loadPrefs reads the saved choice. A missing or damaged file is the default,
// off: the safe side, since the window then quits as it always has.
func loadPrefs(configDir string) prefs {
	var p prefs
	b, err := os.ReadFile(filepath.Join(configDir, prefsFile))
	if err != nil || json.Unmarshal(b, &p) != nil {
		return prefs{}
	}
	return p
}

func savePrefs(configDir string, p prefs) error {
	b, err := json.Marshal(p)
	if err != nil {
		return err
	}
	_, err = atomicfile.Write(filepath.Join(configDir, prefsFile), bytes.NewReader(append(b, '\n')), true)
	return err
}

// InstanceID names one vault's copy of the app, so two vaults on one computer
// (a device and a test atrium, say) each get their own autostart entry and
// their own "already running" check.
func InstanceID(vault string) string {
	if abs, err := filepath.Abs(vault); err == nil {
		vault = abs
	}
	sum := sha256.Sum256([]byte(filepath.Clean(vault)))
	return hex.EncodeToString(sum[:6])
}

// Autostart is the entry that opens the app when the person signs in.
type Autostart struct {
	Dir   string // the folder the desktop reads entries from (see LinuxAutostartDir)
	Exe   string // the program to start
	Vault string // its notes folder
}

// LinuxAutostartDir is where a Linux desktop looks for programs to start at
// sign-in: $XDG_CONFIG_HOME/autostart, or ~/.config/autostart.
func LinuxAutostartDir() (string, error) {
	if d := os.Getenv("XDG_CONFIG_HOME"); filepath.IsAbs(d) {
		return filepath.Join(d, "autostart"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "autostart"), nil
}

// Path is the entry's file.
func (a *Autostart) Path() string {
	return filepath.Join(a.Dir, "styli-"+InstanceID(a.Vault)+".desktop")
}

// Enabled says whether the entry is there.
func (a *Autostart) Enabled() bool {
	_, err := os.Stat(a.Path())
	return err == nil
}

// Enable writes the entry.
func (a *Autostart) Enable() error {
	text, err := Entry(a.Exe, a.Vault)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(a.Dir, 0o700); err != nil {
		return err
	}
	_, err = atomicfile.Write(a.Path(), strings.NewReader(text), true)
	return err
}

// Disable removes the entry; one already gone is fine.
func (a *Autostart) Disable() error {
	if err := os.Remove(a.Path()); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// Entry is the text of a desktop entry that starts exe on vault, hidden.
// Paths are quoted by the Desktop Entry rules, so a space, a quote or a dollar
// sign in a folder name cannot split the command or run anything else.
func Entry(exe, vault string) (string, error) {
	for _, p := range []string{exe, vault} {
		if p == "" || !filepath.IsAbs(p) {
			return "", fmt.Errorf("background: %q is not a full path", p)
		}
		if strings.IndexFunc(p, unicode.IsControl) >= 0 {
			return "", fmt.Errorf("background: %q holds a control character", p)
		}
	}
	return "[Desktop Entry]\n" +
		"Type=Application\n" +
		"Name=Styli\n" +
		"Comment=Keeps your notes in sync\n" +
		"Exec=" + execArg(exe) + " --vault " + execArg(vault) + " " + HiddenFlag + "\n" +
		"Terminal=false\n" +
		"X-GNOME-Autostart-enabled=true\n", nil
}

// execArg quotes one argument of an Exec line: inside double quotes, the
// characters " ` $ and \ get a backslash; then, as for every string value in
// the file, each backslash is doubled; and % (a field code) is doubled too.
func execArg(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch r {
		case '"', '`', '$', '\\':
			b.WriteRune('\\')
		}
		b.WriteRune(r)
	}
	q := `"` + b.String() + `"`
	q = strings.ReplaceAll(q, `\`, `\\`)
	return strings.ReplaceAll(q, "%", "%%")
}

// State is what Settings shows.
type State struct {
	KeepRunning          bool `json:"keep_running"`
	OpenAtLogin          bool `json:"open_at_login"`
	OpenAtLoginSupported bool `json:"open_at_login_supported"`
}

// Controller is what the window's Settings and its Quit Styli reach.
type Controller struct {
	configDir string
	autostart *Autostart // nil where opening at sign-in is not built
	quit      func()

	mu   sync.Mutex
	keep bool
}

// NewController loads the saved choice. autostart is nil on a system without
// opening at sign-in; quit closes the app for real.
func NewController(configDir string, autostart *Autostart, quit func()) *Controller {
	return &Controller{configDir: configDir, autostart: autostart, quit: quit, keep: loadPrefs(configDir).KeepRunning}
}

// ForThisSystem returns the controller for this system: the Linux entry on Linux,
// none elsewhere.
func ForThisSystem(configDir, exe, vault string, quit func()) *Controller {
	var a *Autostart
	if runtime.GOOS == "linux" {
		if dir, err := LinuxAutostartDir(); err == nil {
			a = &Autostart{Dir: dir, Exe: exe, Vault: vault}
		}
	}
	return NewController(configDir, a, quit)
}

// KeepRunning says whether closing the window only hides it.
func (c *Controller) KeepRunning() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.keep
}

// State is both choices as they are now.
func (c *Controller) State() State {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.state()
}

func (c *Controller) state() State {
	s := State{KeepRunning: c.keep, OpenAtLoginSupported: c.autostart != nil}
	if c.autostart != nil {
		s.OpenAtLogin = c.autostart.Enabled()
	}
	return s
}

// Set changes the choices given (nil leaves one as it is) and returns them as
// they now are. Nothing is changed if a choice cannot be saved.
func (c *Controller) Set(keepRunning, openAtLogin *bool) (State, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if openAtLogin != nil && c.autostart == nil && *openAtLogin {
		return c.state(), ErrUnsupported
	}
	if keepRunning != nil && *keepRunning != c.keep {
		if err := savePrefs(c.configDir, prefs{KeepRunning: *keepRunning}); err != nil {
			return c.state(), err
		}
		c.keep = *keepRunning
	}
	if openAtLogin != nil && c.autostart != nil {
		var err error
		if *openAtLogin {
			err = c.autostart.Enable()
		} else {
			err = c.autostart.Disable()
		}
		if err != nil {
			return c.state(), err
		}
	}
	return c.state(), nil
}

// Quit closes the app for real, window and core.
func (c *Controller) Quit() {
	if c.quit != nil {
		c.quit()
	}
}

// StartHidden says whether a start with the hidden flag keeps the window
// hidden: only while the app keeps running with its window closed. Otherwise
// the window shows, as closing it would quit the app.
func (c *Controller) StartHidden(args []string) bool {
	for _, a := range args {
		if a == HiddenFlag {
			return c.KeepRunning()
		}
	}
	return false
}
