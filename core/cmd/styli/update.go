package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"

	"styli/core/internal/update"
)

// updateCmd is `styli update`: only when it is run, never by itself. The new program must be able to say its version
// before it is kept, and where Styli runs as its Windows service that is started again on it.
func updateCmd(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("update", flag.ContinueOnError)
	fs.SetOutput(stderr)
	check := fs.Bool("check", false, "only say whether there is a newer version")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	stop := func(err error) int {
		fmt.Fprintln(stderr, "update:", err)
		return 1
	}
	u, err := update.New("server", Version)
	if err != nil {
		return stop(err)
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	r, err := u.Check(ctx)
	if err != nil {
		return stop(err)
	}
	if r == nil {
		fmt.Fprintf(stdout, "styli %s is the newest version.\n", Version)
		return 0
	}
	if *check {
		fmt.Fprintf(stdout, "styli %s is out; this is %s. Run styli update to install it.\n", r.Version, Version)
		return 0
	}
	exe, err := os.Executable()
	if err == nil {
		exe, err = filepath.EvalSymlinks(exe)
	}
	if err != nil {
		return stop(err)
	}
	fmt.Fprintf(stdout, "Downloading styli %s…\n", r.Version)
	swap, err := u.InstallProgram(ctx, r, exe)
	if err != nil {
		return stop(err)
	}
	restarted, err := restartService()
	if err != nil {
		if back := swap.Undo(); back != nil {
			return stop(fmt.Errorf("%w, and the old version could not be put back: %v. It is %s", err, back, update.Old(exe)))
		}
		restartService()
		return stop(fmt.Errorf("%w, so styli %s is back in place", err, Version))
	}
	fmt.Fprintf(stdout, "styli %s is installed. The old version is kept as %s until the next update.\n", r.Version, update.Old(exe))
	if !restarted {
		fmt.Fprintln(stdout, "If styli is running, restart it now to use the new version.")
	}
	return 0
}
