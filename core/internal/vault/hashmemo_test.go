package vault

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// A remembered hash is only used for a file that was still when hashed, and
// never once the file changes, even to the same size.
func TestHashMemoNeverHidesAChange(t *testing.T) {
	var m hashMemo
	p := filepath.Join(t.TempDir(), "doc.pdf")
	write := func(s string, at time.Time) {
		if err := os.WriteFile(p, []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, at, at); err != nil {
			t.Fatal(err)
		}
	}
	check := func(want string) {
		t.Helper()
		if got, err := m.hash(p); err != nil || got != hashBytes([]byte(want)) {
			t.Fatalf("hash of %q: %s %v", want, got, err)
		}
	}
	// Just written: hashed, not remembered.
	write("aaaa", time.Now())
	check("aaaa")
	if len(m.m) != 0 {
		t.Fatal("a file that just changed was remembered")
	}
	// Still for a while: remembered.
	old := time.Now().Add(-time.Hour)
	write("bbbb", old)
	check("bbbb")
	if len(m.m) != 1 {
		t.Fatal("a still file was not remembered")
	}
	// Changed to the same size, even with the same time put back: the file
	// written anew is noticed.
	write("cccc", time.Now())
	check("cccc")
	write("dddd", old.Add(time.Second))
	check("dddd")
	if changeTime(must(os.Stat(p))) != 0 { // where the change time can be told, even a time put back exactly
		write("eeee", time.Now().Add(-time.Hour))
		check("eeee")
		write("ffff", time.Now().Add(-time.Hour))
		m.m[p] = memoEntry{must(os.Stat(p)), "stale"}
		time.Sleep(20 * time.Millisecond) // the change time moves in ticks, up to 10 ms apart on some kernels
		os.WriteFile(p, []byte("gggg"), 0o600)
		fi := m.m[p].fi
		os.Chtimes(p, fi.ModTime(), fi.ModTime())
		check("gggg")
	}
}

// A trash after a PDF was changed outside the app is still refused.
func TestVerifyStillSeesAnEditAfterWarming(t *testing.T) {
	v, root := open(t)
	g := must(v.CreateNote("a.md", []byte("note")))
	g = must(v.AddFile(g.ID, "doc.pdf", bytes.NewReader(make([]byte, warmFrom))))
	p := filepath.Join(root, "doc.pdf")
	old := time.Now().Add(-time.Hour)
	os.Chtimes(p, old, old)
	v.warmID(g.ID)
	b := make([]byte, warmFrom)
	b[0] = 1
	os.WriteFile(p, b, 0o600)
	if _, err := v.Verify(g.ID); err != ErrConflict {
		t.Fatalf("edited PDF: %v", err)
	}
}
