package background

import (
	"errors"
	"syscall"

	"golang.org/x/sys/windows/registry"
)

// runKey is the person's own list of programs Windows starts at sign-in.
const runKey = `Software\Microsoft\Windows\CurrentVersion\Run`

// runValue is one vault's entry in the Run key: its name is the instance, its
// data the command line.
type runValue struct{ exe, vault string }

// systemStarter is a value in HKCU\...\Run.
func systemStarter(exe, vault string) starter { return &runValue{exe, vault} }

func (r *runValue) name() string { return "Styli-" + InstanceID(r.vault) }

// RunCommand is the command line Windows runs: each argument quoted by the
// rules programs use to split their command line, so a space or a quote in a
// folder name cannot split it.
func RunCommand(exe, vault string) (string, error) {
	if err := checkPaths(exe, vault); err != nil {
		return "", err
	}
	return syscall.EscapeArg(exe) + " --vault " + syscall.EscapeArg(vault) + " " + HiddenFlag, nil
}

func (r *runValue) Enabled() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	_, _, err = k.GetStringValue(r.name())
	return err == nil
}

func (r *runValue) Enable() error {
	cmd, err := RunCommand(r.exe, r.vault)
	if err != nil {
		return err
	}
	k, _, err := registry.CreateKey(registry.CURRENT_USER, runKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	return k.SetStringValue(r.name(), cmd)
}

// Disable removes the value; one already gone is fine.
func (r *runValue) Disable() error {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.SET_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer k.Close()
	if err := k.DeleteValue(r.name()); err != nil && !errors.Is(err, registry.ErrNotExist) {
		return err
	}
	return nil
}
