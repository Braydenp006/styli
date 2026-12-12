package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"slices"
	"strings"
	"time"

	"styli/core/internal/pairing"
	"styli/core/internal/settings"
)

// pollEvery is how often `styli pair` asks the atrium how the pairing is going; tests shorten it.
var pollEvery = 300 * time.Millisecond

// pairCmd runs the atrium's side of a pairing from a terminal on the atrium's machine (see pairing.ServeLocal): it
// shows the words, then the emoji to compare, and approves or cancels. Ctrl+C cancels the pairing.
func pairCmd(args []string, in io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("pair", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var vault, configDir, allowName string
	fs.StringVar(&vault, "vault", "", "the atrium's notes folder (default: the atrium last started on this machine)")
	fs.StringVar(&configDir, "config", "", "the atrium's settings folder, if it was started with --config (default: the atrium last started on this machine)")
	fs.StringVar(&allowName, "allow", "", "instead of pairing, let the paired device with this name pair new devices")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	var err error
	switch {
	case configDir != "":
	case vault != "":
		if configDir, err = settings.DeviceDir(vault); err != nil {
			fmt.Fprintln(stderr, "pair:", err)
			return 1
		}
	default:
		configDir, err = pairing.FindLocal()
		if errors.Is(err, pairing.ErrNoLocalAtrium) {
			fmt.Fprintln(stderr, "pair: no atrium is running on this machine for this user. Start it with styli serve, then run styli pair again.")
			return 1
		}
		if err != nil {
			fmt.Fprintln(stderr, "pair:", err)
			return 1
		}
	}
	c := pairing.DialLocal(configDir)
	if allowName != "" {
		name, err := c.Allow(allowName)
		if errors.Is(err, pairing.ErrNoLocalAtrium) {
			fmt.Fprintf(stderr, "pair: no atrium is running with the settings folder %s.\n", configDir)
			return 1
		}
		if err != nil {
			fmt.Fprintln(stderr, "pair:", err)
			return 1
		}
		fmt.Fprintf(stdout, "“%s” can now pair new devices: Settings, Sync, Pair new device. Turn it off in the atrium's device list.\n", name)
		return 0
	}
	st, err := c.Open()
	if errors.Is(err, pairing.ErrNoLocalAtrium) {
		fmt.Fprintf(stderr, "pair: no atrium is running with the settings folder %s. Check the folder, or run plain styli pair to use the atrium last started on this machine.\n", configDir)
		return 1
	}
	if err != nil {
		fmt.Fprintln(stderr, "pair:", err)
		return 1
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	lines := make(chan string)
	go func() {
		r := bufio.NewReader(in)
		for {
			l, err := r.ReadString('\n')
			if err != nil && l == "" {
				close(lines)
				return
			}
			lines <- strings.TrimSpace(l)
		}
	}()

	var shown pairing.Phase
	var turnedAway []string
	tick := time.NewTicker(pollEvery)
	defer tick.Stop()
	for {
		for _, addr := range st.TurnedAway {
			if !slices.Contains(turnedAway, addr) {
				turnedAway = append(turnedAway, addr)
				fmt.Fprintf(stdout, "Something at %s also tried to pair and was turned away. If that wasn't you, press Ctrl+C and start again.\n", addr)
			}
		}
		if st.Phase != shown {
			shown = st.Phase
			switch st.Phase {
			case pairing.Waiting:
				what := "On the new device, choose Join my atrium and type these magic words:"
				if st.Recovery {
					what = "On one of your devices, choose Confirm a new atrium (styli join --confirm-atrium) and type these magic words:"
				}
				fmt.Fprintf(stdout, "%s\n\n    %s\n\nThey work once, until %s. Waiting for the device… (Ctrl+C cancels)\n", what, st.Words, st.Expires.Local().Format("15:04"))
			case pairing.Checking:
				fmt.Fprintln(stdout, "A device typed the words. Checking…")
			case pairing.Comparing:
				if st.AtriumApproved {
					break // approved on the Settings screen
				}
				var chars, names []string
				for _, s := range st.Emoji {
					chars, names = append(chars, s.Char), append(names, s.Name)
				}
				fmt.Fprintf(stdout, "\nThe words matched. Check that “%s” shows these six symbols, in this order:\n\n    %s\n    (%s)\n\nDo they match? [y/N] ", st.DeviceName, strings.Join(chars, "  "), strings.Join(names, ", "))
				answer, ok := ask(ctx, c, lines, tick.C)
				switch {
				case !ok:
					// Ctrl+C, or the pairing ended while asking: the loop says which.
				case strings.EqualFold(answer, "y"):
					admin := false
					if st.FirstDevice {
						fmt.Fprintf(stdout, "“%s” is the first device paired with this atrium, so it can pair new devices too.\n", st.DeviceName)
					} else {
						fmt.Fprintf(stdout, "Can “%s” pair new devices too? It could then let any device in. [y/N] ", st.DeviceName)
						a, ok := ask(ctx, c, lines, tick.C)
						if !ok {
							break // Ctrl+C, or the pairing ended while asking: the loop says which
						}
						admin = strings.EqualFold(a, "y")
					}
					if st, err = c.Approve(admin); err != nil {
						fmt.Fprintln(stderr, "pair:", err)
						return 1
					}
					if st.Phase == pairing.Comparing {
						fmt.Fprintf(stdout, "Approved here. Waiting for “%s” to approve too…\n", st.DeviceName)
					}
					continue
				default:
					c.Cancel()
					fmt.Fprintln(stderr, "pair: the symbols don't match, so pairing was cancelled. Nothing was saved. If you didn't start this pairing, someone else on the network tried.")
					return 1
				}
			case pairing.Vouching:
				fmt.Fprintln(stdout, "Waiting for the device to confirm this atrium…")
			case pairing.Paired:
				fmt.Fprintf(stdout, "Paired. “%s” can now sync with this atrium.\n", st.DeviceName)
				return 0
			case pairing.Idle:
				fmt.Fprintln(stderr, "pair: no pairing is open.")
				return 1
			default: // failed, cancelled or expired
				fmt.Fprintln(stderr, "pair:", reason(st))
				return 1
			}
		}
		select {
		case <-ctx.Done():
			c.Cancel()
			fmt.Fprintln(stderr, "\npair: cancelled. Nothing was saved.")
			return 130
		case <-tick.C:
		}
		if st, err = c.Status(); err != nil {
			fmt.Fprintln(stderr, "pair: lost the atrium:", err)
			return 1
		}
	}
}

// ask waits for a yes or no while the emoji are up; input that ends reads as no. It gives up (false) on Ctrl+C, or when
// the pairing leaves Comparing meanwhile (cancelled on the device, or timed out); the caller's next status shows why.
func ask(ctx context.Context, c *pairing.LocalClient, lines <-chan string, tick <-chan time.Time) (string, bool) {
	for {
		select {
		case <-ctx.Done():
			return "", false
		case l := <-lines:
			return l, true
		case <-tick:
			if st, err := c.Status(); err != nil || st.Phase != pairing.Comparing {
				return "", false
			}
		}
	}
}

func reason(st pairing.Status) string {
	if st.Reason != "" {
		return st.Reason
	}
	switch st.Phase {
	case pairing.Expired:
		return "the pairing timed out. Run styli pair again for new words."
	case pairing.Cancelled:
		return "pairing was cancelled. Nothing was saved."
	}
	return "pairing failed. Nothing was saved."
}
