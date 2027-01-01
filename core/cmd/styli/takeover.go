package main

import (
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"styli/core/internal/app"
	"styli/core/internal/handover"
	"styli/core/internal/settings"
)

// takeOver answers, on a computer with no Styli window, whether the atrium may move to it (see handover.Ask). Styli
// runs on meanwhile: it waits for the answer and then copies the notes.
func takeOver(args []string, in io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("take-over", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var vault, configDir string
	fs.StringVar(&vault, "vault", "", "this device's notes folder")
	fs.StringVar(&configDir, "config", "", "this device's settings folder (default: user config folder)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if vault == "" {
		fmt.Fprintln(stderr, "take-over: --vault is required")
		return 2
	}
	if configDir == "" {
		var err error
		if configDir, err = settings.DeviceDir(vault); err != nil {
			fmt.Fprintln(stderr, "take-over:", err)
			return 1
		}
	}
	dir := filepath.Join(configDir, app.HandoverDir)
	a := handover.ReadAsk(dir)
	if a == nil {
		fmt.Fprintln(stderr, "take-over: no atrium is asking to move to this computer. Start the move on your atrium (Settings, Atrium, Change atrium), with styli serve running here.")
		return 1
	}
	from, by := a.From, a.By
	if from == "" {
		from = "Your atrium"
	}
	if by == "" {
		by = "the Styli window on the atrium"
	}
	fmt.Fprintf(stdout, "%s asks to move to this computer.\nStarted from: %s\nAt: %s\nThis computer would copy every note and become your atrium. Say yes only if you started this.\n", from, by, a.Since.Local().Format("January 2, 2006 at 15:04"))
	yes := strings.EqualFold(asker(in, stdout)("Move the atrium here? [y/N] "), "y")
	if err := handover.Answer(dir, *a, yes); err != nil {
		fmt.Fprintln(stderr, "take-over:", err)
		return 1
	}
	if !yes {
		fmt.Fprintln(stdout, "Not moved. Nothing was copied, and your atrium is told.")
		return 1
	}
	fmt.Fprintln(stdout, "Confirmed. Styli copies the notes now and then runs here as your atrium.")
	return 0
}
