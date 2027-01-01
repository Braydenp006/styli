// Command styli is the single Styli binary.
//
//	styli serve --vault DIR [--addr 127.0.0.1:7878] [--sync-addr :7879] [--no-announce] [--new-browser-link] [--clear-password] [--tls-cert F --tls-key F] [--web-name N] [--new-ca] [--data DIR] [--config DIR]
//	styli join --vault DIR --atrium HOST[:PORT] [--name NAME] [--config DIR]
//	styli pair --vault DIR [--config DIR]   (on the atrium's machine: pair a new device, no browser needed)
//	styli pair --allow NAME                 (let a paired device pair new devices too)
//	styli take-over --vault DIR             (agree that the atrium moves to this computer)
//	styli ink dump FILE
//	styli update [--check]                  (bring this program up to date from a signed release)
//	styli version
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"syscall"

	"styli/core/internal/app"
	"styli/core/internal/ink"
	"styli/core/internal/pdftext"
)

// Version is the build version; the Makefile can override it with -ldflags.
var Version = "dev"

func main() {
	pdftext.Main()
	// Windows starts a service without a terminal and expects it to report in
	// before it serves anything.
	if isService() {
		os.Exit(runService(os.Args[1:]))
	}
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "usage: styli serve --vault DIR | styli pair --vault DIR | styli join --vault DIR --atrium HOST | styli follow --vault DIR | styli take-over --vault DIR | styli service install --vault DIR | styli update [--check] | styli version")
		return 2
	}
	switch args[0] {
	case "version":
		fmt.Fprintln(stdout, "styli", Version)
		return 0
	case "serve":
		return serve(args[1:], stdout, stderr)
	case "join":
		return join(args[1:], stdin, stdout, stderr)
	case "pair":
		return pairCmd(args[1:], stdin, stdout, stderr)
	case "follow":
		return follow(args[1:], stdin, stdout, stderr)
	case "take-over":
		return takeOver(args[1:], stdin, stdout, stderr)
	case "ink":
		return inkCmd(args[1:], stdout, stderr)
	case "service":
		return serviceCmd(args[1:], stdout, stderr)
	case "update":
		return updateCmd(args[1:], stdout, stderr)
	}
	fmt.Fprintf(stderr, "unknown command %q\nusage: styli serve --vault DIR | styli pair --vault DIR | styli join --vault DIR --atrium HOST | styli follow --vault DIR | styli take-over --vault DIR | styli service install --vault DIR | styli update [--check] | styli version\n", args[0])
	return 2
}

func serve(args []string, stdout, stderr io.Writer) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return serveCtx(ctx, args, stdout, stderr)
}

func serveCtx(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	fs.SetOutput(stderr)
	cfg := app.Config{}
	fs.StringVar(&cfg.Vault, "vault", "", "the notes folder (must exist)")
	fs.StringVar(&cfg.Addr, "addr", app.DefaultAddr, "web UI address: 127.0.0.1 for this machine only, or 0.0.0.0 (atrium only, with HTTPS) for the network")
	fs.StringVar(&cfg.TLSCert, "tls-cert", "", "atrium only: your own HTTPS certificate (PEM), instead of the atrium's own certificate authority")
	fs.StringVar(&cfg.TLSKey, "tls-key", "", "atrium only: the key for --tls-cert (PEM)")
	fs.Func("web-name", "atrium only: another name phones reach the atrium by, such as a VPN name; can be given more than once, and the first is used in sign-in links", func(v string) error {
		cfg.WebNames = append(cfg.WebNames, v)
		return nil
	})
	fs.BoolVar(&cfg.NewCA, "new-ca", false, "atrium only: replace the atrium's certificate authority (every phone and laptop must install the new one)")
	fs.BoolVar(&cfg.ClearPassword, "clear-password", false, "atrium only: remove the web password, for when it is forgotten")
	fs.BoolVar(&cfg.NewBrowserLink, "new-browser-link", false, "atrium only: make a one-time link to sign a browser in, even if one is already trusted (for when every trusted browser is lost); printed on a terminal, otherwise saved to signin-link.txt in the config folder")
	fs.BoolVar(&cfg.NoAnnounce, "no-announce", false, "atrium only: do not announce this atrium on the local network (devices then need its address)")
	fs.BoolVar(&cfg.Recover, "recover", false, "atrium only: start as the atrium that replaces one that is gone, from whatever this folder holds (a backup, a device's folder, or nothing). It gets a new key; confirm it once on one of your devices (styli join --confirm-atrium)")
	fs.StringVar(&cfg.SyncAddr, "sync-addr", app.DefaultSyncAddr, "atrium only: where paired devices sync (mutual TLS); empty turns sync off")
	fs.StringVar(&cfg.DataDir, "data", "", "search index folder (default: user cache folder)")
	fs.StringVar(&cfg.ConfigDir, "config", "", "this device's settings folder (default: user config folder)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if cfg.Vault == "" {
		fmt.Fprintln(stderr, "serve: --vault is required")
		return 2
	}
	logger := log.New(stderr, "", log.LstdFlags)
	if f, ok := stderr.(*os.File); ok {
		if st, err := f.Stat(); err == nil && st.Mode()&os.ModeCharDevice != 0 {
			cfg.LinkTerminal = stderr // a person is watching: print the sign-in link there, never in a log
		}
	}
	cfg.Logf = logger.Printf
	cfg.Version = Version
	cfg.Ready = func(addr string) {
		if addr == "" { // a device: it has no web page
			fmt.Fprintln(stdout, "Styli is running")
			return
		}
		fmt.Fprintf(stdout, "Styli is running on %s\n", addr)
	}

	err := app.Run(ctx, cfg)
	for errors.Is(err, app.ErrBecameAtrium) {
		// The atrium moved to this machine: it runs as the atrium now, on the
		// sync port devices were told (DefaultSyncAddr unless one was given).
		fmt.Fprintln(stderr, "serve:", err)
		if cfg.SyncAddr == "" {
			cfg.SyncAddr = app.DefaultSyncAddr
		}
		err = app.Run(ctx, cfg)
	}
	if err != nil {
		fmt.Fprintln(stderr, "serve:", err)
		return 1
	}
	return 0
}

// inkCmd is the debug tool: `styli ink dump FILE` prints a page's stroke log as text.
func inkCmd(args []string, stdout, stderr io.Writer) int {
	if len(args) != 2 || args[0] != "dump" {
		fmt.Fprintln(stderr, "usage: styli ink dump FILE")
		return 2
	}
	l, err := ink.Read(args[1])
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	ink.Dump(stdout, l)
	return 0
}
