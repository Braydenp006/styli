package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"styli/core/internal/devicekey"
	"styli/core/internal/pairing"
	"styli/core/internal/recovery"
	"styli/core/internal/settings"
	"styli/core/internal/vaultlock"
)

// Replacing an atrium that is gone (see recovery): one paired device confirms
// the new atrium with the magic words and the emoji (join --confirm-atrium);
// every other device follows it after one yes (follow).

// look finds a confirmed new atrium; tests replace it.
var look = recovery.Look

// asker reads one answer per prompt from in.
func asker(in io.Reader, stdout io.Writer) func(string) string {
	r := bufio.NewReader(in)
	return func(prompt string) string {
		fmt.Fprint(stdout, prompt)
		line, _ := r.ReadString('\n')
		return strings.TrimSpace(line)
	}
}

// otherAtriums are the addresses to try for a new atrium: those given, or the
// atriums announced on this network that are not the one this device knows.
func otherAtriums(current string, given addrList, stdout, stderr io.Writer) ([]string, bool) {
	if len(given) > 0 {
		return []string(given), true
	}
	stopSpin := spin(stdout, "Looking for the new atrium on this network…")
	found, err := browse(context.Background(), 3*time.Second)
	stopSpin()
	var others []string
	var names []string
	for _, f := range found {
		if f.ID != current {
			others = append(others, f.Addrs...)
			names = append(names, fmt.Sprintf("    %s at %s", f.Name, strings.Join(f.Addrs, ", ")))
		}
	}
	switch {
	case len(names) == 0:
		fmt.Fprintln(stderr, "no new atrium was found on this network. Check that it is running (styli serve --recover) on the same network, or give its address with --atrium.")
		if err != nil {
			fmt.Fprintln(stderr, err)
		}
		return nil, false
	case len(names) > 1:
		fmt.Fprintln(stderr, "more than one new atrium was found; run again with --atrium and the address of yours:")
		for _, n := range names {
			fmt.Fprintln(stderr, n)
		}
		return nil, false
	}
	return others, true
}

// confirmAtrium confirms, from this paired device, the atrium that replaces
// the one it was paired with, and follows it.
func confirmAtrium(set *settings.Store, configDir, name string, given addrList, in io.Reader, stdout, stderr io.Writer) int {
	link := set.Device().Atrium
	if link == nil {
		fmt.Fprintln(stderr, "join: this device isn't paired with an atrium, so it can't confirm a new one. Pair it with styli join instead.")
		return 1
	}
	known, err := recovery.LoadKnown(configDir)
	if err != nil {
		fmt.Fprintln(stderr, "join:", err)
		return 1
	}
	if name == "" {
		name = set.Device().Name
	}
	if name == "" {
		name, _ = os.Hostname()
	}
	key, err := devicekey.Load(configDir)
	if err != nil {
		fmt.Fprintln(stderr, "join:", err)
		return 1
	}
	candidates, ok := otherAtriums(link.ID, given, stdout, stderr)
	if !ok {
		return 1
	}
	atrium := reachable(candidates)

	ask := asker(in, stdout)
	typed := ask("Type the magic words shown on the new atrium: ")
	words, err := pairing.NormalizeWords(typed)
	if err != nil {
		fmt.Fprintln(stderr, "join:", err)
		return 1
	}
	compare := func(row []pairing.Symbol) bool {
		fmt.Fprintln(stdout, "\nThe words matched. Check that the new atrium shows these six symbols, in this order:")
		var chars, names []string
		for _, s := range row {
			chars = append(chars, s.Char)
			names = append(names, s.Name)
		}
		fmt.Fprintf(stdout, "\n    %s\n    (%s)\n\n", strings.Join(chars, "  "), strings.Join(names, ", "))
		return strings.EqualFold(ask("Do they match? [y/N] "), "y")
	}

	ctx, stop := context.WithTimeout(context.Background(), 2*pairing.Window)
	defer stop()
	fmt.Fprintf(stdout, "Connecting to the new atrium at %s…\n", atrium)
	atriumID, err := pairing.ConfirmAtrium(ctx, atrium, key, words, name, link.ID, known, compare)
	switch {
	case err == nil:
	case errors.Is(err, pairing.ErrRevokedKey):
		fmt.Fprintln(stderr, "join: this device was removed from your atrium, so it can't confirm a new one. Use another of your devices.")
		return 1
	case errors.Is(err, pairing.ErrNotAdmin):
		fmt.Fprintln(stderr, "join: confirm the new atrium from a device that can pair new devices. Your other devices only follow one of those.")
		return 1
	case errors.Is(err, pairing.ErrSameAtrium):
		fmt.Fprintln(stderr, "join: that is the atrium this device already syncs with, not a new one.")
		return 1
	case errors.Is(err, pairing.ErrNotRecovering):
		fmt.Fprintln(stderr, "join: that atrium isn't waiting to be confirmed. Start the new atrium with styli serve --recover.")
		return 1
	case errors.Is(err, pairing.ErrWrongWords):
		fmt.Fprintln(stderr, "join: the words did not match. They are used up now: open a new pairing on the new atrium for new words.")
		return 1
	case errors.Is(err, pairing.ErrCancelled):
		fmt.Fprintln(stderr, "join: confirming was cancelled. Nothing was saved.")
		return 1
	case errors.Is(err, pairing.ErrNoPairing):
		fmt.Fprintln(stderr, "join: the new atrium has no pairing open. On it, open Settings, Devices, and choose Pair new device.")
		return 1
	default:
		fmt.Fprintln(stderr, "join:", err)
		return 1
	}
	next := recovery.FollowLink(link, recovery.Offer{Atrium: atriumID, Addr: atrium, Addrs: []string(given)})
	if err := set.SetAtrium(next); err != nil {
		fmt.Fprintln(stderr, "join: the new atrium is confirmed, but this device could not save it:", err)
		return 1
	}
	fmt.Fprintf(stdout, "Confirmed. This device now syncs with the new atrium at %s, and your other devices will offer to follow it.\n", atrium)
	return 0
}

// follow checks for a new atrium that one of this device's fellow devices
// confirmed, and follows it after the person says yes. Nothing is sent to it
// before that.
func follow(args []string, in io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("follow", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var vault, configDir string
	var given addrList
	fs.StringVar(&vault, "vault", "", "this device's notes folder")
	fs.StringVar(&configDir, "config", "", "this device's settings folder (default: user config folder)")
	fs.Var(&given, "atrium", "the new atrium's address, host or host:port (port "+DefaultSyncPort+" if left out). Left out, it is looked for on this network and at the addresses this device knows")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if vault == "" {
		fmt.Fprintln(stderr, "follow: --vault is required")
		return 2
	}
	var err error
	if configDir == "" {
		if configDir, err = settings.DeviceDir(vault); err != nil {
			fmt.Fprintln(stderr, "follow:", err)
			return 1
		}
	}
	// Styli running on this vault would go on with the old atrium.
	lock, err := vaultlock.Acquire(vault, func(string, ...any) {})
	if err != nil {
		fmt.Fprintln(stderr, "follow: Styli is running on this folder. Stop it first, or follow from the app.")
		return 1
	}
	defer lock.Release()
	set, err := settings.Open(vault, configDir)
	if err != nil {
		fmt.Fprintln(stderr, "follow:", err)
		return 1
	}
	link := set.Device().Atrium
	if link == nil {
		fmt.Fprintln(stderr, "follow: this device isn't paired with an atrium.")
		return 1
	}
	known, err := recovery.LoadKnown(configDir)
	if err != nil {
		fmt.Fprintln(stderr, "follow:", err)
		return 1
	}
	if len(known) == 0 {
		fmt.Fprintln(stderr, "follow: this device has no list of your devices yet (it gets one at each sync), so it can't check who confirmed a new atrium. Pair it with the new atrium instead.")
		return 1
	}
	key, err := devicekey.Load(configDir)
	if err != nil {
		fmt.Fprintln(stderr, "follow:", err)
		return 1
	}
	addrs := []string(given)
	if len(addrs) == 0 {
		if found, err := browse(context.Background(), 3*time.Second); err == nil {
			for _, f := range found {
				if f.ID != link.ID {
					addrs = append(addrs, f.Addrs...)
				}
			}
		}
		addrs = append(addrs, link.Addr)
		addrs = append(addrs, link.Addrs...)
	}
	ctx, stop := context.WithTimeout(context.Background(), time.Minute)
	defer stop()
	seen, _ := recovery.LastSeen(configDir) // read with known just above: a damaged file was refused there
	o, err := look(ctx, key, link.ID, addrs, known, seen)
	if err != nil {
		if errors.Is(err, recovery.ErrNoneFound) {
			fmt.Fprintln(stderr, "follow: no new atrium confirmed by one of your devices was found. Confirm it first on one device (styli join --confirm-atrium), or give its address with --atrium.")
		} else {
			fmt.Fprintln(stderr, "follow:", err)
		}
		return 1
	}
	ask := asker(in, stdout)
	q := fmt.Sprintf("Your atrium moved to %s at %s, confirmed by %s on %s. Follow it? [y/N] ", o.Name, o.Addr, o.By, o.At.Local().Format("January 2, 2006 at 15:04"))
	if !strings.EqualFold(ask(q), "y") {
		fmt.Fprintln(stdout, "Not followed. Nothing was sent to it.")
		return 1
	}
	if err := set.SetAtrium(recovery.FollowLink(link, *o)); err != nil {
		fmt.Fprintln(stderr, "follow:", err)
		return 1
	}
	fmt.Fprintf(stdout, "Followed. This device syncs with %s from now on; its notes stay, and anything the new atrium lacks is sent at the next sync.\n", o.Name)
	return 0
}
