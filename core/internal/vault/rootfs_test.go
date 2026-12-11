package vault

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// A folder swapped for a symlink after abs checked the path still can't send a read, a write, a move or a delete
// outside the vault: they all go through the root.
func TestSwappedFolderCannotLeadOutside(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need extra rights on Windows")
	}
	v, root := open(t)
	outside := t.TempDir()
	os.WriteFile(filepath.Join(outside, "n.md"), []byte("secret"), 0o644)
	if err := os.Symlink(outside, filepath.Join(root, "a")); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(root, "a", "n.md")
	if b, err := v.fsReadFile(p); err == nil {
		t.Fatalf("read outside: %q", b)
	}
	if _, err := v.readCapped(p); err == nil {
		t.Fatal("read a note outside")
	}
	if _, err := v.writeAtomic(p, strings.NewReader("overwritten"), true); err == nil {
		t.Fatal("wrote outside")
	}
	if err := v.fsRemove(p); err == nil {
		t.Fatal("removed outside")
	}
	if err := v.fsRename(p, filepath.Join(root, "got.md")); err == nil {
		t.Fatal("moved a file in from outside")
	}
	if b, _ := os.ReadFile(filepath.Join(outside, "n.md")); string(b) != "secret" {
		t.Fatalf("the outside file changed: %q", b)
	}
	es, _ := os.ReadDir(outside)
	if len(es) != 1 {
		t.Fatalf("files left outside: %v", es)
	}
	// Paths inside work as before, and the counter's copy outside the folder still uses the plain path.
	if _, err := v.writeAtomic(filepath.Join(root, "b", "ok.md"), strings.NewReader("ok"), false); err != nil {
		t.Fatal(err)
	}
	if b, err := v.fsReadFile(filepath.Join(root, "b", "ok.md")); err != nil || string(b) != "ok" {
		t.Fatal(string(b), err)
	}
	if _, ok := v.inRoot(filepath.Join(outside, "x")); ok {
		t.Fatal("a path outside counted as inside")
	}
}
