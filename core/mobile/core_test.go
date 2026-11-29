package mobile

import (
	"context"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"styli/core/internal/devicekey"
	"styli/core/internal/devices"
	"styli/core/internal/pairing"
	"styli/core/internal/syncsrv"
	"styli/core/internal/vault"
)

type atrium struct {
	v    *vault.Vault
	p    *pairing.Atrium
	devs *devices.List
	addr string
}

func startAtrium(t *testing.T) *atrium {
	t.Helper()
	root := t.TempDir()
	v, err := vault.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	devs, _ := devices.Open(root)
	key, _ := devicekey.Load(t.TempDir())
	p := pairing.NewAtrium(key.ID, devs)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s := syncsrv.NewServer(syncsrv.Deps{Vault: v, Logf: t.Logf, Pairing: p}, key, devs)
	go s.Serve(ln)
	t.Cleanup(func() { s.Shutdown(context.Background()) })
	return &atrium{v, p, devs, ln.Addr().String()}
}

type listener struct {
	emoji chan string
	done  chan [2]string
}

func newListener() *listener                        { return &listener{make(chan string, 1), make(chan [2]string, 1)} }
func (l *listener) OnEmoji(chars, names string)     { l.emoji <- chars + "|" + names }
func (l *listener) OnFinished(code, message string) { l.done <- [2]string{code, message} }

type changeCounter struct{ n chan struct{} }

func (c changeCounter) OnChanged() {
	select {
	case c.n <- struct{}{}:
	default:
	}
}

type logs struct{ t *testing.T }

func (l logs) Log(s string) { l.t.Log(s) }

func write(t *testing.T, root, rel, content string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// pair walks through the words and the emoji check the way the app's screen does.
func pair(t *testing.T, a *atrium, c *Core, typed string) {
	t.Helper()
	words := a.p.Open().Words
	if typed != "" {
		words = typed
	}
	l := newListener()
	if err := c.Pair(a.addr, words, true, l); err != nil {
		t.Fatal(err)
	}
	select {
	case e := <-l.emoji:
		if parts := strings.Split(e, "|"); len(parts) != 2 || len(strings.Fields(parts[0])) != 6 {
			t.Fatalf("emoji row: %q", e)
		}
		c.ConfirmEmoji(true)
	case r := <-l.done:
		t.Fatalf("finished early: %v", r)
	case <-time.After(10 * time.Second):
		t.Fatal("no emoji")
	}
	for range 200 { // the person at the atrium approves
		if a.p.Status().Phase == pairing.Comparing {
			a.p.Approve("")
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	select {
	case r := <-l.done:
		if r[0] != "" {
			t.Fatalf("pairing failed: %v", r)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("pairing did not finish")
	}
}

func TestTabletPairsAndSyncsMarkdownBothWaysAndLeavesInkAlone(t *testing.T) {
	vault.Settle = 0
	a := startAtrium(t)
	if _, err := a.v.CreateNote("From atrium.md", []byte("hello from the atrium")); err != nil {
		t.Fatal(err)
	}

	notes, cfg := t.TempDir(), t.TempDir()
	// The app's own files are already in the folder: a Markdown file, an ink notebook, a hidden info file.
	write(t, notes, "Tablet note.md", "written on the tablet")
	write(t, notes, "Maths/Algebra.ink/page-001.stylog", "ink log")
	write(t, notes, "Maths/Algebra.ink/file.json", "{}")
	write(t, notes, "Maths/.folder.json", "{}")

	c, err := Open(notes, cfg, "Tablet", logs{t})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	heard := changeCounter{make(chan struct{}, 1)}
	c.SetChangeListener(heard)
	c.Start()
	if c.Paired() {
		t.Fatal("paired before pairing")
	}
	if err := c.SyncNow(); err == nil {
		t.Fatal("sync before pairing should say so")
	}
	pair(t, a, c, "")
	if !c.Paired() || len(a.devs.List()) != 1 || a.devs.List()[0].Name != "Tablet" {
		t.Fatalf("not paired: %v", a.devs.List())
	}

	if err := c.SyncNow(); err != nil {
		t.Fatal(err)
	}
	select { // the app is told that notes changed on their own, so it looks at the folder again
	case <-heard.n:
	case <-time.After(5 * time.Second):
		t.Fatal("the app was not told about the change")
	}
	// Down: the atrium's note is now a file in the tablet's folder.
	if b, err := os.ReadFile(filepath.Join(notes, "From atrium.md")); err != nil || string(b) != "hello from the atrium" {
		t.Fatalf("pulled note: %q %v", b, err)
	}
	// Up: the tablet's Markdown file reached the atrium, and the ink notebook did not become notes.
	if _, _, err := a.v.Rescan(); err != nil {
		t.Fatal(err)
	}
	gs, _ := a.v.List()
	var paths []string
	for _, g := range gs {
		if g.Note != nil {
			paths = append(paths, g.Note.Path)
		}
		for _, f := range g.Files {
			paths = append(paths, f.Path)
		}
	}
	has := func(p string) bool {
		for _, x := range paths {
			if x == p {
				return true
			}
		}
		return false
	}
	if !has("Tablet note.md") || !has("From atrium.md") {
		t.Fatalf("atrium has %v", paths)
	}
	for _, p := range paths {
		if strings.Contains(p, ".ink") || strings.Contains(p, ".folder.json") {
			t.Fatalf("the app's own files were synced: %v", paths)
		}
	}

	// An edit on the tablet goes up, found by Rescan the way the app asks for it.
	write(t, notes, "Tablet note.md", "edited on the tablet")
	c.Rescan()
	time.Sleep(50 * time.Millisecond)
	if err := c.SyncNow(); err != nil {
		t.Fatal(err)
	}
	a.v.Rescan()
	var id string
	for _, g := range mustList(t, a.v) {
		if g.Note != nil && g.Note.Path == "Tablet note.md" {
			id = g.ID
		}
	}
	if b, _, err := a.v.ReadNote(id); err != nil || string(b) != "edited on the tablet" {
		t.Fatalf("atrium's copy: %q %v", b, err)
	}

	var st struct {
		Paired   bool
		Device   string
		LastSync string `json:"last_sync"`
	}
	if err := json.Unmarshal([]byte(c.Status()), &st); err != nil || !st.Paired || st.Device != "Tablet" || st.LastSync == "" {
		t.Fatalf("status: %s %v", c.Status(), err)
	}
}

func mustList(t *testing.T, v *vault.Vault) []vault.Group {
	t.Helper()
	gs, err := v.List()
	if err != nil {
		t.Fatal(err)
	}
	return gs
}

func TestPairingWithWrongWordsFailsAndSavesNothing(t *testing.T) {
	a := startAtrium(t)
	a.p.Open()
	c, err := Open(t.TempDir(), t.TempDir(), "Tablet", logs{t})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	l := newListener()
	if err := c.Pair(a.addr, "amphora legion stylus fig", true, l); err != nil {
		t.Fatal(err)
	}
	select {
	case r := <-l.done:
		if r[0] != "wrong_words" {
			t.Fatalf("got %v", r)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("no result")
	}
	if c.Paired() || len(a.devs.List()) != 0 {
		t.Fatal("a failed pairing saved something")
	}
}

func TestCheckWordsAndTheEmojiNoAnswerCancels(t *testing.T) {
	if CheckWords("copper otter") == "" {
		t.Fatal("two words are not four")
	}
	a := startAtrium(t)
	c, _ := Open(t.TempDir(), t.TempDir(), "Tablet", logs{t})
	defer c.Close()
	words := a.p.Open().Words
	if CheckWords(words) != "" {
		t.Fatal("real words rejected")
	}
	l := newListener()
	c.Pair(a.addr, words, false, l)
	<-l.emoji
	c.ConfirmEmoji(false) // they did not match
	r := <-l.done
	if r[0] != "cancelled" || c.Paired() {
		t.Fatalf("got %v paired=%v", r, c.Paired())
	}
}

func TestConfigFolderMustBeOutsideTheNotes(t *testing.T) {
	notes := t.TempDir()
	if _, err := Open(notes, filepath.Join(notes, "cfg"), "T", nil); err == nil {
		t.Fatal("settings inside the notes folder were accepted")
	}
}
