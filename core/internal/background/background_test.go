package background

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func newTestController(t *testing.T) (*Controller, *Autostart, *int) {
	t.Helper()
	cfg := t.TempDir()
	a := &Autostart{Dir: filepath.Join(t.TempDir(), "autostart"), Exe: "/opt/styli/styli-desktop", Vault: "/home/b/notes"}
	quits := 0
	return NewController(cfg, a, func() { quits++ }), a, &quits
}

func ptr(b bool) *bool { return &b }

func TestOffByDefault(t *testing.T) {
	c, a, _ := newTestController(t)
	if s := c.State(); s.KeepRunning || s.OpenAtLogin || !s.OpenAtLoginSupported {
		t.Fatalf("fresh state = %+v, want both off and sign-in supported", s)
	}
	if c.KeepRunning() || a.Enabled() {
		t.Fatal("a fresh install keeps running or opens at sign-in")
	}
}

func TestKeepRunningIsSavedAndReloaded(t *testing.T) {
	cfg := t.TempDir()
	c := NewController(cfg, nil, nil)
	if _, err := c.Set(ptr(true), nil); err != nil {
		t.Fatal(err)
	}
	if !NewController(cfg, nil, nil).KeepRunning() {
		t.Fatal("keep running was not kept across a restart")
	}
	if _, err := c.Set(ptr(false), nil); err != nil {
		t.Fatal(err)
	}
	if NewController(cfg, nil, nil).KeepRunning() {
		t.Fatal("turning keep running off was not kept")
	}
}

func TestDamagedPrefsFileIsOff(t *testing.T) {
	cfg := t.TempDir()
	if err := os.WriteFile(filepath.Join(cfg, prefsFile), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if NewController(cfg, nil, nil).KeepRunning() {
		t.Fatal("a damaged file turned keep running on")
	}
}

func TestOpenAtLoginWritesAndRemovesEntry(t *testing.T) {
	c, a, _ := newTestController(t)
	s, err := c.Set(nil, ptr(true))
	if err != nil {
		t.Fatal(err)
	}
	if !s.OpenAtLogin || !a.Enabled() {
		t.Fatalf("state %+v, entry there %v: want on", s, a.Enabled())
	}
	b, err := os.ReadFile(a.Path())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `Exec="/opt/styli/styli-desktop" --vault "/home/b/notes" --hidden`) {
		t.Fatalf("entry does not start the app hidden on this vault:\n%s", b)
	}
	if s.KeepRunning {
		t.Fatal("opening at sign-in turned keep running on as well")
	}
	if s, err = c.Set(nil, ptr(false)); err != nil || s.OpenAtLogin || a.Enabled() {
		t.Fatalf("after turning off: state %+v, err %v, entry there %v", s, err, a.Enabled())
	}
	if _, err = c.Set(nil, ptr(false)); err != nil {
		t.Fatalf("turning off an entry already gone: %v", err)
	}
}

func TestEntryDeletedByHandReadsOff(t *testing.T) {
	c, a, _ := newTestController(t)
	if _, err := c.Set(nil, ptr(true)); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(a.Path()); err != nil {
		t.Fatal(err)
	}
	if c.State().OpenAtLogin {
		t.Fatal("an entry deleted by hand still reads as on")
	}
}

func TestUnsupportedSystem(t *testing.T) {
	c := NewController(t.TempDir(), nil, nil)
	s, err := c.Set(ptr(true), ptr(true))
	if err != ErrUnsupported {
		t.Fatalf("err = %v, want ErrUnsupported", err)
	}
	if s.OpenAtLoginSupported || s.OpenAtLogin || s.KeepRunning {
		t.Fatalf("a refused change still changed something: %+v", s)
	}
	if _, err := c.Set(ptr(true), ptr(false)); err != nil {
		t.Fatalf("turning sign-in off where it does not exist should be fine: %v", err)
	}
	if !c.KeepRunning() {
		t.Fatal("keep running should work on every system")
	}
}

func TestEachVaultGetsItsOwnEntry(t *testing.T) {
	dir := t.TempDir()
	a := &Autostart{Dir: dir, Exe: "/x/styli", Vault: "/home/b/notes"}
	b := &Autostart{Dir: dir, Exe: "/x/styli", Vault: "/home/b/test-atrium"}
	if a.Path() == b.Path() {
		t.Fatal("two vaults share an autostart entry")
	}
	if InstanceID("/home/b/notes") != InstanceID("/home/b/notes/") {
		t.Fatal("a trailing slash changed the instance")
	}
}

func TestExecQuoting(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"/home/b/my notes", `"/home/b/my notes"`},
		{`/a/"q"`, `"/a/\\"q\\""`},
		{"/a/$HOME", `"/a/\\$HOME"`},
		{"/a/`id`", "\"/a/\\\\`id\\\\`\""},
		{`/a/back\slash`, `"/a/back\\\\slash"`},
		{"/a/100%", `"/a/100%%"`},
	} {
		if got := execArg(tc.in); got != tc.want {
			t.Errorf("execArg(%q) = %s, want %s", tc.in, got, tc.want)
		}
	}
}

func TestEntryRefusesBadPaths(t *testing.T) {
	for _, tc := range [][2]string{
		{"relative/styli", "/v"},
		{"/x/styli", "notes"},
		{"/x/styli", "/v\nExec=/bin/sh"},
		{"", "/v"},
	} {
		if _, err := Entry(tc[0], tc[1]); err == nil {
			t.Errorf("Entry(%q, %q) was accepted", tc[0], tc[1])
		}
	}
}

func TestStartHidden(t *testing.T) {
	c, _, _ := newTestController(t)
	if c.StartHidden([]string{"--vault", "/v", HiddenFlag}) {
		t.Fatal("started hidden while closing the window would quit")
	}
	if _, err := c.Set(ptr(true), nil); err != nil {
		t.Fatal(err)
	}
	if !c.StartHidden([]string{"--vault", "/v", HiddenFlag}) {
		t.Fatal("the autostart flag did not start hidden")
	}
	if c.StartHidden([]string{"--vault", "/v"}) {
		t.Fatal("an ordinary start was hidden")
	}
}

func TestQuit(t *testing.T) {
	c, _, quits := newTestController(t)
	c.Quit()
	if *quits != 1 {
		t.Fatalf("quit ran %d times", *quits)
	}
	NewController(t.TempDir(), nil, nil).Quit() // no quit func: nothing happens
}

func TestLaunchAgentStartsHiddenOnThisVault(t *testing.T) {
	c := NewController(t.TempDir(), &Autostart{Dir: t.TempDir(), Exe: "/Applications/Styli.app/Contents/MacOS/styli-desktop", Vault: "/Users/b/My <notes> & more", Mac: true}, nil)
	if _, err := c.Set(nil, ptr(true)); err != nil {
		t.Fatal(err)
	}
	a := c.autostart.(*Autostart)
	if !strings.HasSuffix(a.Path(), ".plist") || !strings.HasPrefix(filepath.Base(a.Path()), "app.styli.desktop.") {
		t.Fatalf("path %s", a.Path())
	}
	b, err := os.ReadFile(a.Path())
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"<string>/Applications/Styli.app/Contents/MacOS/styli-desktop</string>",
		"<string>--vault</string>",
		"<string>/Users/b/My &lt;notes&gt; &amp; more</string>",
		"<string>--hidden</string>",
		"<key>RunAtLoad</key>\n\t<true/>",
	} {
		if !strings.Contains(string(b), want) {
			t.Fatalf("missing %q in\n%s", want, b)
		}
	}
	if _, err := LaunchAgent("styli", "/notes"); err == nil {
		t.Fatal("a relative program path was accepted")
	}
}
