// Command manifest writes the list of a release's files, for the release workflow (docs/RELEASING.md):
//
//	go run ./internal/update/manifest VERSION DIR
//
// It fails if a file for one of the systems is missing, or a file is there that it doesn't know.
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"

	"styli/core/internal/syncsrv"
	"styli/core/internal/update"
)

func main() {
	log.SetFlags(0)
	if len(os.Args) != 3 || !update.IsRelease(os.Args[1]) {
		log.Fatal("usage: manifest VERSION DIR (a version such as 0.2.1)")
	}
	v, dir := os.Args[1], os.Args[2]
	names := map[string]string{
		"desktop-linux-amd64":   "styli-desktop-" + v + "-linux-amd64.tar.gz",
		"desktop-darwin-arm64":  "styli-desktop-" + v + "-macos-arm64.zip",
		"desktop-darwin-amd64":  "styli-desktop-" + v + "-macos-amd64.zip",
		"desktop-windows-amd64": "styli-desktop-" + v + "-windows-amd64.zip",
	}
	for _, t := range []string{"linux-amd64", "linux-arm64", "darwin-arm64", "darwin-amd64", "windows-amd64", "freebsd-amd64"} {
		names["server-"+t] = "styli-" + v + "-" + t
	}
	names["server-windows-amd64"] += ".exe"
	r := update.Release{Version: v, Sync: syncsrv.Protocol, Files: map[string]update.File{}}
	for kind, name := range names {
		f, err := describe(filepath.Join(dir, name))
		if err != nil {
			log.Fatal(err)
		}
		f.Name = name
		r.Files[kind] = f
	}
	if there, err := os.ReadDir(dir); err != nil || len(there) != len(names) {
		log.Fatalf("%s holds %d files, not the %d of a release (%v)", dir, len(there), len(names), err)
	}
	b, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(string(b))
}

func describe(path string) (update.File, error) {
	f, err := os.Open(path)
	if err != nil {
		return update.File{}, err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	return update.File{Size: n, SHA256: hex.EncodeToString(h.Sum(nil))}, err
}
