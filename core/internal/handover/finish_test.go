package handover

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"styli/core/internal/recovery"
)

func sum(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

func write(t *testing.T, p, s string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// stage writes a finished copy of files (manifest path to contents) into dir.
func stage(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	var m Manifest
	for p, s := range files {
		m.Files = append(m.Files, File{Path: p, Size: int64(len(s)), Hash: sum(s)})
		write(t, filepath.Join(dir, copyDir, filepath.FromSlash(p)), s)
	}
	b, _ := json.Marshal(m)
	write(t, filepath.Join(dir, manifestFile), string(b))
	b, _ = json.Marshal(recovery.Statement{Body: []byte(`{"kind":"handover"}`)})
	write(t, filepath.Join(dir, statementFile), string(b))
	write(t, filepath.Join(dir, readyFile), "ready\n")
}

// Finish puts the atrium's files in place and moves this machine's own aside,
// so no note is lost on either side.
func TestFinish(t *testing.T) {
	root := t.TempDir()
	dir, vault, config := filepath.Join(root, "handover"), filepath.Join(root, "vault"), filepath.Join(root, "config")

	write(t, filepath.Join(vault, "Same.md"), "the same on both")
	write(t, filepath.Join(vault, "Differs.md"), "this machine's version")
	write(t, filepath.Join(vault, "Only here.md"), "only on this machine")
	write(t, filepath.Join(vault, ".ids", "lock"), "open")
	write(t, filepath.Join(config, "ai", "ai.db"), "this machine's queue")
	stage(t, dir, map[string]string{
		"vault/Same.md":          "the same on both",
		"vault/Differs.md":       "the atrium's version",
		"vault/Folder/Atrium.md": "only on the atrium",
		SeqFile:                  "42",
		AIFile:                   "the atrium's queue",
	})

	st, err := Finish(dir, vault, config)
	if err != nil || st == nil {
		t.Fatalf("finish: %v, %v", st, err)
	}
	for p, want := range map[string]string{
		filepath.Join(vault, "Same.md"):             "the same on both",
		filepath.Join(vault, "Differs.md"):          "the atrium's version",
		filepath.Join(vault, "Folder", "Atrium.md"): "only on the atrium",
		filepath.Join(vault, ".ids", "lock"):        "open",
		filepath.Join(config, "seq"):                "42",
		filepath.Join(config, "ai", "ai.db"):        "the atrium's queue",
	} {
		if got := read(t, p); got != want {
			t.Errorf("%s: %q, want %q", p, got, want)
		}
	}

	asides, _ := filepath.Glob(filepath.Join(vault, ".ids", "handover", "set-aside-*"))
	if len(asides) != 1 {
		t.Fatalf("set aside: %v", asides)
	}
	if got := read(t, filepath.Join(asides[0], "Differs.md")); got != "this machine's version" {
		t.Errorf("this machine's version of a note was lost: %q", got)
	}
	if got := read(t, filepath.Join(asides[0], "Only here.md")); got != "only on this machine" {
		t.Errorf("a note only on this machine was lost: %q", got)
	}
	if _, err := os.Stat(filepath.Join(asides[0], "Same.md")); err == nil {
		t.Error("a note the atrium had too was set aside")
	}
	ai, _ := filepath.Glob(filepath.Join(config, "ai-set-aside-*", "ai.db"))
	if len(ai) != 1 || read(t, ai[0]) != "this machine's queue" {
		t.Errorf("this machine's AI queue: %v", ai)
	}

	// After a crash before Clear, a second run changes nothing.
	if st, err := Finish(dir, vault, config); err != nil || st == nil {
		t.Fatalf("second finish: %v, %v", st, err)
	}
	if got := read(t, filepath.Join(vault, "Differs.md")); got != "the atrium's version" {
		t.Errorf("second run: %q", got)
	}
	if err := Clear(dir); err != nil {
		t.Fatal(err)
	}
	if Ready(dir) {
		t.Error("still ready after Clear")
	}
	if st, err := Finish(dir, vault, config); st != nil || err != nil {
		t.Errorf("finish with nothing waiting: %v, %v", st, err)
	}
}

// A copy that does not match its manifest is not put in place.
func TestFinishRefusesABadCopy(t *testing.T) {
	root := t.TempDir()
	dir, vault, config := filepath.Join(root, "handover"), filepath.Join(root, "vault"), filepath.Join(root, "config")
	stage(t, dir, map[string]string{"vault/Note.md": "as listed"})
	write(t, filepath.Join(dir, copyDir, "vault", "Note.md"), "changed after the check")
	if _, err := Finish(dir, vault, config); err == nil {
		t.Fatal("a copy that is not as listed was put in place")
	}
	if _, err := os.Stat(filepath.Join(vault, "Note.md")); err == nil {
		t.Error("the bad copy is in the vault")
	}
}

func TestFinishRefusesAPathOutOfTheVault(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "handover")
	stage(t, dir, map[string]string{"vault/Note.md": "x"})
	b, _ := json.Marshal(Manifest{Files: []File{{Path: "vault/../../outside", Hash: sum("x")}}})
	write(t, filepath.Join(dir, manifestFile), string(b))
	_, err := Finish(dir, filepath.Join(root, "vault"), filepath.Join(root, "config"))
	if err == nil || !strings.Contains(err.Error(), "cannot be handed over") {
		t.Fatalf("got %v", err)
	}
}

func TestValidPathAndSkip(t *testing.T) {
	for p, want := range map[string]bool{
		"vault/Note.md": true, "vault/.ids/devices": true, SeqFile: true, AIFile: true,
		"vault/": false, "vault/../x": false, "/etc/passwd": false, "config/other": false,
		"vault/a\\b": false, "Note.md": false,
	} {
		if got := ValidPath(p); got != want {
			t.Errorf("ValidPath(%q) = %v", p, got)
		}
	}
	for rel, want := range map[string]bool{
		".ids/lock": true, ".ids/sync/set-aside-1/state": false, ".ids/sync/set-aside-1": true,
		".ids/handover": true, ".ids/handover/set-aside-1/Note.md": true,
		".ids/sync/seq": false, "Note.md": false,
	} {
		if got := skip(rel); got != want {
			t.Errorf("skip(%q) = %v", rel, got)
		}
	}
}
