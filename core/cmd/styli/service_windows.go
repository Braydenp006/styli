//go:build windows

package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)

// isService reports whether this process was started by the Windows service
// manager, in which case it must talk to it before doing anything else.
func isService() bool {
	ok, err := svc.IsWindowsService()
	if err != nil {
		return false
	}
	return ok
}

// serviceCmd runs the `styli service` verbs, which manage the service this
// binary is installed as.
func serviceCmd(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "usage: styli service install --vault DIR [serve options] | uninstall | start | stop")
		return 2
	}
	switch args[0] {
	case "install":
		return serviceInstall(args[1:], stdout, stderr)
	case "uninstall":
		return serviceUninstall(stdout, stderr)
	case "start":
		return serviceStart(stderr)
	case "stop":
		return serviceStop(stderr)
	}
	fmt.Fprintln(stderr, "usage: styli service install --vault DIR [serve options] | uninstall | start | stop")
	return 2
}

func serviceInstall(args []string, stdout, stderr io.Writer) int {
	programData := os.Getenv("ProgramData")
	// The service starts in System32: a relative vault path would point there.
	args = append([]string(nil), args...)
	for i, a := range args {
		if a == "--vault" && i+1 < len(args) {
			if abs, err := filepath.Abs(args[i+1]); err == nil {
				args[i+1] = abs
			}
		} else if v, ok := strings.CutPrefix(a, "--vault="); ok {
			if abs, err := filepath.Abs(v); err == nil {
				args[i] = "--vault=" + abs
			}
		}
	}
	serviceRunArgs, err := serviceArgs(programData, args)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	exe, err := os.Executable()
	if err != nil {
		return serviceFail("install", err, stderr)
	}
	m, err := mgr.Connect()
	if err != nil {
		return serviceFail("install", err, stderr)
	}
	defer m.Disconnect()
	s, err := m.CreateService(serviceName, exe, mgr.Config{
		DisplayName: serviceDisplay,
		Description: "Styli's atrium: keeps your devices' notes in sync.",
		StartType:   mgr.StartAutomatic,
	}, serviceRunArgs...)
	if err != nil {
		return serviceFail("install", err, stderr)
	}
	defer s.Close()
	err = s.SetRecoveryActions([]mgr.RecoveryAction{
		{Type: mgr.ServiceRestart, Delay: 5 * time.Second},
		{Type: mgr.ServiceRestart, Delay: 5 * time.Second},
		{Type: mgr.ServiceRestart, Delay: 30 * time.Second},
	}, 86400)
	if err != nil {
		return serviceFail("install", err, stderr)
	}
	// Restart after serve stops with an error too, not only after a crash.
	if err := s.SetRecoveryActionsOnNonCrashFailures(true); err != nil {
		return serviceFail("install", err, stderr)
	}
	configDir := filepath.Join(programData, "Styli", "config")
	for _, dir := range []string{configDir, filepath.Join(programData, "Styli", "data")} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return serviceFail("install", err, stderr)
		}
	}
	if err := lockDown(filepath.Join(programData, "Styli")); err != nil {
		return serviceFail("install", err, stderr)
	}
	if err := s.Start(); err != nil {
		return serviceFail("install", err, stderr)
	}
	fmt.Fprintf(stdout, "Styli is installed as a Windows service and starting. Its sign-in link is saved to signin-link.txt in %s.\n", configDir)
	return 0
}

func serviceUninstall(stdout, stderr io.Writer) int {
	m, err := mgr.Connect()
	if err != nil {
		return serviceFail("uninstall", err, stderr)
	}
	defer m.Disconnect()
	s, err := m.OpenService(serviceName)
	if err != nil {
		return serviceFail("uninstall", err, stderr)
	}
	defer s.Close()
	if st, err := s.Query(); err == nil && st.State != svc.Stopped {
		if _, err := s.Control(svc.Stop); err != nil {
			return serviceFail("uninstall", err, stderr)
		}
		deadline := time.Now().Add(10 * time.Second)
		for time.Now().Before(deadline) {
			st, err := s.Query()
			if err != nil {
				return serviceFail("uninstall", err, stderr)
			}
			if st.State == svc.Stopped {
				break
			}
			time.Sleep(200 * time.Millisecond)
		}
	}
	if err := s.Delete(); err != nil {
		return serviceFail("uninstall", err, stderr)
	}
	fmt.Fprintln(stdout, "Styli's service is removed. Your notes and settings are kept.")
	return 0
}

// restartService starts the installed service again, on the program that is in place now, and says whether there is one
// that was running. It is an error if the service doesn't stay up.
func restartService() (bool, error) {
	m, err := mgr.Connect()
	if err != nil {
		return false, err
	}
	defer m.Disconnect()
	s, err := m.OpenService(serviceName)
	if errors.Is(err, windows.ERROR_SERVICE_DOES_NOT_EXIST) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer s.Close()
	st, err := s.Query()
	if err != nil {
		return true, err
	}
	if st.State == svc.Stopped {
		return false, nil // the person stopped it: it starts on the new program when they start it
	}
	if _, err := s.Control(svc.Stop); err != nil {
		return true, err
	}
	for deadline := time.Now().Add(time.Minute); ; time.Sleep(200 * time.Millisecond) {
		if st, err = s.Query(); err != nil {
			return true, err
		}
		if st.State == svc.Stopped {
			break
		}
		if time.Now().After(deadline) {
			return true, errors.New("the service didn't stop")
		}
	}
	if err := s.Start(); err != nil {
		return true, err
	}
	time.Sleep(10 * time.Second) // long enough for a start that fails
	if st, err = s.Query(); err != nil {
		return true, err
	}
	if st.State != svc.Running {
		return true, errors.New("the service didn't stay up")
	}
	return true, nil
}

func serviceStart(stderr io.Writer) int {
	m, err := mgr.Connect()
	if err != nil {
		return serviceFail("start", err, stderr)
	}
	defer m.Disconnect()
	s, err := m.OpenService(serviceName)
	if err != nil {
		return serviceFail("start", err, stderr)
	}
	defer s.Close()
	if err := s.Start(); err != nil {
		return serviceFail("start", err, stderr)
	}
	return 0
}

func serviceStop(stderr io.Writer) int {
	m, err := mgr.Connect()
	if err != nil {
		return serviceFail("stop", err, stderr)
	}
	defer m.Disconnect()
	s, err := m.OpenService(serviceName)
	if err != nil {
		return serviceFail("stop", err, stderr)
	}
	defer s.Close()
	if _, err := s.Control(svc.Stop); err != nil {
		return serviceFail("stop", err, stderr)
	}
	return 0
}

// lockDown lets only SYSTEM and Administrators into dir and everything under it. ProgramData lets every user read by
// default, and the config folder holds this atrium's device key and certificate authority.
func lockDown(dir string) error {
	sd, err := windows.SecurityDescriptorFromString("D:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)")
	if err != nil {
		return err
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		return err
	}
	return windows.SetNamedSecurityInfo(dir, windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, dacl, nil)
}

// serviceFail reports a verb's error, pointing at the usual cause when Windows
// refused the change for want of an administrator.
func serviceFail(verb string, err error, stderr io.Writer) int {
	if errors.Is(err, windows.ERROR_ACCESS_DENIED) {
		fmt.Fprintf(stderr, "service %s: %v (run this from an administrator prompt)\n", verb, err)
	} else {
		fmt.Fprintf(stderr, "service %s: %v\n", verb, err)
	}
	return 1
}

// runService runs inside the service: it sends serve's output to a log file,
// because a service has no terminal, and serves until Windows stops it.
func runService(args []string) int {
	logPath := serviceLogPath(os.Getenv("ProgramData"))
	if err := os.MkdirAll(filepath.Dir(logPath), 0o755); err != nil {
		return 1
	}
	f, err := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return 1
	}
	defer f.Close()
	if err := svc.Run(serviceName, &serviceHandler{args: args, out: f}); err != nil {
		return 1
	}
	return 0
}

type serviceHandler struct {
	args []string // what the service was installed to run: `serve` and its options
	out  io.Writer
}

func (h *serviceHandler) Execute(_ []string, r <-chan svc.ChangeRequest, changes chan<- svc.Status) (bool, uint32) {
	changes <- svc.Status{State: svc.StartPending}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	args := h.args
	if len(args) > 0 && args[0] == "serve" {
		args = args[1:]
	}
	done := make(chan int, 1)
	go func() { done <- serveCtx(ctx, args, h.out, h.out) }()
	changes <- svc.Status{State: svc.Running, Accepts: svc.AcceptStop | svc.AcceptShutdown}
	for {
		select {
		case code := <-done: // serve stopped by itself: report it, so Windows's recovery actions restart it
			return code != 0, uint32(code)
		case req := <-r:
			switch req.Cmd {
			case svc.Interrogate:
				changes <- req.CurrentStatus
			case svc.Stop, svc.Shutdown:
				changes <- svc.Status{State: svc.StopPending}
				cancel()
				code := <-done
				return code != 0, uint32(code)
			}
		}
	}
}
