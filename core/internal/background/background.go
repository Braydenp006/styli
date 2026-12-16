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
// the autostart entry itself, so deleting that entry by hand turns it off:
// a desktop entry on Linux, a LaunchAgent on macOS, a Run value in the
// registry on Windows.
package background

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"path/filepath"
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

// starter opens the app when the person signs in, in this system's own way.
type starter interface {
	Enabled() bool
	Enable() error
	Disable() error
}

// Autostart is the entry file that opens the app when the person signs in:
// a desktop entry on Linux, a LaunchAgent on macOS.
type Autostart struct {
	Dir   string // the folder the system reads entries from (see LinuxAutostartDir)
	Exe   string // the program to start
	Vault string // its notes folder
	Mac   bool   // a LaunchAgent in ~/Library/LaunchAgents, not a desktop entry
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
	if a.Mac {
		return filepath.Join(a.Dir, launchLabel(a.Vault)+".plist")
	}
	return filepath.Join(a.Dir, "styli-"+InstanceID(a.Vault)+".desktop")
}

// Enabled says whether the entry is there.
func (a *Autostart) Enabled() bool {
	_, err := os.Stat(a.Path())
	return err == nil
}

// Enable writes the entry.
func (a *Autostart) Enable() error {
	entry := Entry
	if a.Mac {
		entry = LaunchAgent
	}
	text, err := entry(a.Exe, a.Vault)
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

// checkPaths refuses what an entry must never hold: a relative path, or a
// control character that could end a line of it.
func checkPaths(exe, vault string) error {
	for _, p := range []string{exe, vault} {
		if p == "" || !filepath.IsAbs(p) {
			return fmt.Errorf("background: %q is not a full path", p)
		}
		if strings.IndexFunc(p, unicode.IsControl) >= 0 {
			return fmt.Errorf("background: %q holds a control character", p)
		}
	}
	return nil
}

// Entry is the text of a desktop entry that starts exe on vault, hidden.
// Paths are quoted by the Desktop Entry rules, so a space, a quote or a dollar
// sign in a folder name cannot split the command or run anything else.
func Entry(exe, vault string) (string, error) {
	if err := checkPaths(exe, vault); err != nil {
		return "", err
	}
	return "[Desktop Entry]\n" +
		"Type=Application\n" +
		"Name=Styli\n" +
		"Comment=Keeps your notes in sync\n" +
		"Exec=" + execArg(exe) + " --vault " + execArg(vault) + " " + HiddenFlag + "\n" +
		"Terminal=false\n" +
		"X-GNOME-Autostart-enabled=true\n", nil
}

// launchLabel names one vault's LaunchAgent.
func launchLabel(vault string) string { return "app.styli.desktop." + InstanceID(vault) }

// LaunchAgent is the text of a macOS LaunchAgent that starts exe on vault,
// hidden, when the person signs in. Each argument is its own string, escaped
// as XML, so no shell ever reads it.
func LaunchAgent(exe, vault string) (string, error) {
	if err := checkPaths(exe, vault); err != nil {
		return "", err
	}
	var b strings.Builder
	b.WriteString(xml.Header + `<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">` + "\n")
	b.WriteString("<plist version=\"1.0\">\n<dict>\n\t<key>Label</key>\n\t<string>" + launchLabel(vault) + "</string>\n")
	b.WriteString("\t<key>ProgramArguments</key>\n\t<array>\n")
	for _, arg := range []string{exe, "--vault", vault, HiddenFlag} {
		b.WriteString("\t\t<string>")
		if err := xml.EscapeText(&b, []byte(arg)); err != nil {
			return "", err
		}
		b.WriteString("</string>\n")
	}
	b.WriteString("\t</array>\n\t<key>RunAtLoad</key>\n\t<true/>\n\t<key>ProcessType</key>\n\t<string>Interactive</string>\n</dict>\n</plist>\n")
	return b.String(), nil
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
	autostart starter // nil where opening at sign-in is not built
	quit      func()

	mu   sync.Mutex
	keep bool
}

// NewController loads the saved choice. autostart is a plain nil (not a nil *Autostart) on a system without
// opening at sign-in; quit closes the app for real.
func NewController(configDir string, autostart starter, quit func()) *Controller {
	return &Controller{configDir: configDir, autostart: autostart, quit: quit, keep: loadPrefs(configDir).KeepRunning}
}

// ForThisSystem returns the controller for this system, with its own way of
// opening at sign-in (systemStarter), or none where that is not built.
func ForThisSystem(configDir, exe, vault string, quit func()) *Controller {
	return NewController(configDir, systemStarter(exe, vault), quit)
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
