package mobile

import (
	"context"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strings"
	"styli/core/internal/settings"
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
	stop func() // shuts the sync server down (a second call is harmless)
}

// atriumAI makes the AI queue of an atrium a test starts (nil: it has none).
var atriumAI func(v *vault.Vault) syncsrv.Converter

// atriumMore, if set, adds to the Deps of an atrium a test starts.
var atriumMore func(d *syncsrv.Deps, v *vault.Vault)

func startAtrium(t *testing.T) *atrium {
	t.Helper()
	root := t.TempDir()
	v, err := vault.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	devs, _ := devices.Open(root)
	key, _ := devicekey.Load(t.TempDir())
	v.SetNotebooks(notebooksOn)
	p := pairing.NewAtrium(key.ID, devs)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	set, err := settings.Open(root, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	deps := syncsrv.Deps{Vault: v, Logf: t.Logf, Pairing: p, Settings: set}
	if atriumAI != nil {
		deps.Converter = atriumAI(v)
	}
	if atriumMore != nil {
		atriumMore(&deps, v)
	}
	s := syncsrv.NewServer(deps, key, devs)
	go s.Serve(ln)
	stop := func() { s.Shutdown(context.Background()) }
	t.Cleanup(stop)
	return &atrium{v, p, devs, ln.Addr().String(), stop}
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

	c, err := Open(notes, cfg, "Tablet", logs{t}, nil)
	if err != nil {
		t.Fatal(err)
	}
	c.v.SetNotebooks(false) // an older build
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

	// Newly paired, the tablet starts on the default: the atrium's note stays there.
	if err := c.SyncNow(); err != nil {
		t.Fatal(err)
	}
	if js, err := c.NotHereJSON(); err != nil || !strings.Contains(js, `"path":"From atrium.md"`) {
		t.Fatalf("not here: %s %v", js, err)
	}
	stor, _ := c.StorageJSON()
	if !strings.Contains(stor, `"online_only":["markdown","ink","pdf"]`) {
		t.Fatalf("storage after pairing: %s", stor)
	}
	if err := c.SetStorage(`{"online_only":[],"cache_limit_mb":-1}`); err == nil {
		t.Fatal("a negative cache limit was saved")
	}
	// Full sync downloads it.
	if err := c.SetStorage(`{"online_only":[]}`); err != nil {
		t.Fatal(err)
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
	c, err := Open(t.TempDir(), t.TempDir(), "Tablet", logs{t}, nil)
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
	c, _ := Open(t.TempDir(), t.TempDir(), "Tablet", logs{t}, nil)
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
	if _, err := Open(notes, filepath.Join(notes, "cfg"), "T", nil, nil); err == nil {
		t.Fatal("settings inside the notes folder were accepted")
	}
}

// notebooksOn and keeper are what startAtrium and pairedTablet set up with.
var (
	notebooksOn bool
	keeper      NotebookKeeper
)

// pairedTablet makes a tablet core with the given files, paired with a fresh atrium and synced once.
func pairedTablet(t *testing.T, files map[string]string) (*atrium, *Core, string) {
	t.Helper()
	vault.Settle = 0
	a := startAtrium(t)
	notes, cfg := t.TempDir(), t.TempDir()
	for p, body := range files {
		write(t, notes, p, body)
	}
	c, err := Open(notes, cfg, "Tablet", logs{t}, keeper)
	if err != nil {
		t.Fatal(err)
	}
	c.v.SetNotebooks(notebooksOn)
	t.Cleanup(c.Close)
	c.Start()
	pair(t, a, c, "")
	if err := c.SyncNow(); err != nil {
		t.Fatal(err)
	}
	c.Stop() // no background syncing: each test decides when a pass runs
	return a, c, notes
}

func atriumHas(t *testing.T, a *atrium, rel string) bool {
	t.Helper()
	if _, _, err := a.v.Rescan(); err != nil {
		t.Fatal(err)
	}
	gs, _ := a.v.List()
	for _, g := range gs {
		if g.Note != nil && g.Note.Path == rel || g.Dir != "" && g.Dir == rel {
			return true
		}
	}
	return false
}

func exists(root, rel string) bool {
	_, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel)))
	return err == nil
}

func TestDeleteEverywhereReachesTheAtriumAndRestoreBringsItBack(t *testing.T) {
	a, c, notes := pairedTablet(t, map[string]string{"Gone.md": "to delete", "Stays.md": "keep"})
	id, err := c.IDForPath("Gone.md")
	if err != nil || id == "" {
		t.Fatalf("id: %q %v", id, err)
	}
	if id2, _ := c.IDForPath("Nope.md"); id2 != "" {
		t.Fatalf("a file the core never saw has an id: %q", id2)
	}
	var all map[string]string
	if js, err := c.NoteIDsJSON(); err != nil || json.Unmarshal([]byte(js), &all) != nil || all["Gone.md"] != id || all["Stays.md"] == "" || all["Nope.md"] != "" {
		t.Fatalf("NoteIDsJSON: %v %v", all, err)
	}
	if err := c.DeleteEverywhere(id); err != nil {
		t.Fatal(err)
	}
	if exists(notes, "Gone.md") {
		t.Fatal("the file is still in the folder")
	}
	if err := c.SyncNow(); err != nil {
		t.Fatal(err)
	}
	if atriumHas(t, a, "Gone.md") || !atriumHas(t, a, "Stays.md") {
		t.Fatal("the delete did not reach the atrium, or took the wrong note")
	}
	var list []trashedJS
	js, _ := c.TrashJSON()
	if err := json.Unmarshal([]byte(js), &list); err != nil || len(list) != 1 || list[0].ID != id || list[0].LocalOnly || list[0].Name != "Gone.md" {
		t.Fatalf("trash: %s %v", js, err)
	}
	// Restoring puts it back here, and the next sync makes it live on the atrium again.
	restoreOK(t, c, id)
	if b, _ := os.ReadFile(filepath.Join(notes, "Gone.md")); string(b) != "to delete" {
		t.Fatalf("restored: %q", b)
	}
	if err := c.SyncNow(); err != nil {
		t.Fatal(err)
	}
	if !atriumHas(t, a, "Gone.md") {
		t.Fatal("the restored note did not come back on the atrium")
	}
}

func TestClearHereOnlyWhenTheAtriumHoldsThatExactVersion(t *testing.T) {
	a, c, notes := pairedTablet(t, map[string]string{"A.md": "one", "B.md": "two"})
	idA, _ := c.IDForPath("A.md")
	idB, _ := c.IDForPath("B.md")

	// An edit the atrium has not got: refused, the file stays.
	write(t, notes, "A.md", "one, edited here")
	if err := c.ClearHere(idA); err == nil || !exists(notes, "A.md") {
		t.Fatalf("cleared a note with an unsynced edit: %v", err)
	}
	if err := c.SyncNow(); err != nil { // now the atrium has it
		t.Fatal(err)
	}

	// A newer version on the atrium that this device has not pulled: refused.
	write(t, a.v.Root(), "B.md", "two, edited on the atrium")
	if _, _, err := a.v.Rescan(); err != nil {
		t.Fatal(err)
	}
	if err := c.ClearHere(idB); err == nil || !exists(notes, "B.md") {
		t.Fatalf("cleared a note the atrium holds a newer version of: %v", err)
	}

	// Confirmed: the file leaves this device and stays on the atrium, marked as such in the trash.
	if err := c.ClearHere(idA); err != nil {
		t.Fatal(err)
	}
	if exists(notes, "A.md") || !atriumHas(t, a, "A.md") {
		t.Fatal("clearing should remove it here only")
	}
	if err := c.SyncNow(); err != nil {
		t.Fatal(err)
	}
	if !atriumHas(t, a, "A.md") {
		t.Fatal("a sync after clearing sent a delete")
	}
	var list []trashedJS
	js, _ := c.TrashJSON()
	if err := json.Unmarshal([]byte(js), &list); err != nil || len(list) != 1 || !list[0].LocalOnly {
		t.Fatalf("trash: %s %v", js, err)
	}
	// It can be brought back here and syncs again.
	restoreOK(t, c, idA)
	if err := c.SyncNow(); err != nil {
		t.Fatal(err)
	}
	if !exists(notes, "A.md") || !atriumHas(t, a, "A.md") {
		t.Fatal("restored copy lost")
	}
}

func TestClearHereRefusesWhenTheAtriumCannotBeReached(t *testing.T) {
	a, c, notes := pairedTablet(t, map[string]string{"A.md": "one"})
	id, _ := c.IDForPath("A.md")
	a.stop()
	if err := c.ClearHere(id); err == nil || !exists(notes, "A.md") {
		t.Fatalf("cleared while offline: %v", err)
	}
	// Delete everywhere still works offline: it is only sent at the next sync.
	if err := c.DeleteEverywhere(id); err != nil || exists(notes, "A.md") {
		t.Fatalf("delete everywhere offline: %v", err)
	}
}

func TestClearHereBeforePairingSaysSo(t *testing.T) {
	c, err := Open(t.TempDir(), t.TempDir(), "Tablet", logs{t}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if err := c.ClearHere("x"); err == nil {
		t.Fatal("expected an error")
	}
}

func restoreOK(t *testing.T, c *Core, id string) {
	t.Helper()
	p, err := c.RestoreTrashed(id)
	if err != nil || !strings.HasSuffix(p, ".md") {
		t.Fatalf("restore: %q %v", p, err)
	}
}

// An edit made a moment ago is too fresh for a scan to read. What goes to the trash must still be recorded as it is on disk.
func TestDeleteEverywhereRecordsAnEditMadeAMomentAgo(t *testing.T) {
	_, c, notes := pairedTablet(t, map[string]string{"A.md": "old"})
	id, _ := c.IDForPath("A.md")
	vault.Settle = 300 * time.Millisecond
	defer func() { vault.Settle = 0 }()
	write(t, notes, "A.md", "new text, just typed")
	before, err := c.v.Get(id)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.DeleteEverywhere(id); err != nil {
		t.Fatal(err)
	}
	tr, err := c.v.Trashed(id)
	if err != nil {
		t.Fatal(err)
	}
	if tr.Group.Note.Version == before.Note.Version {
		t.Fatal("the trash records the old text, but holds the new")
	}
	if b, _ := c.v.TrashedText(id, 100); string(b) != "new text, just typed" {
		t.Fatalf("trash holds %q", b)
	}
}

func TestFullSyncLeftUnfinishedIsReportedAndContinues(t *testing.T) {
	a, c, notes := pairedTablet(t, nil)
	if _, err := a.v.CreateNote("From atrium.md", []byte("hello")); err != nil {
		t.Fatal(err)
	}
	if err := c.SyncNow(); err != nil {
		t.Fatal(err)
	}
	// The app stopped after saving the switch to Full sync and before the downloads were queued.
	d := c.set.Device()
	d.OnlineOnly, d.FullSyncPending = nil, true
	if err := c.set.SetDevice(d); err != nil {
		t.Fatal(err)
	}
	c.eng().SetOnlineOnly(nil)
	if err := c.SyncNow(); err != nil {
		t.Fatal(err)
	}
	if js, _ := c.StorageJSON(); !strings.Contains(js, `"full_sync_pending":true`) || exists(notes, "From atrium.md") {
		t.Fatalf("storage: %s", js)
	}
	if err := c.ContinueFullSync(); err != nil {
		t.Fatal(err)
	}
	if err := c.SyncNow(); err != nil {
		t.Fatal(err)
	}
	if js, _ := c.StorageJSON(); !strings.Contains(js, `"full_sync_pending":false`) || !exists(notes, "From atrium.md") {
		t.Fatalf("not continued: %s", js)
	}
}

func TestMissingNoteComesBackOrIsDeletedEverywhere(t *testing.T) {
	a, c, notes := pairedTablet(t, map[string]string{"Back.md": "one", "Bin.md": "two", "Here.md": "three"})
	back, _ := c.IDForPath("Back.md")
	bin, _ := c.IDForPath("Bin.md")
	for _, p := range []string{"Back.md", "Bin.md"} {
		if err := os.Remove(filepath.Join(notes, p)); err != nil {
			t.Fatal(err)
		}
	}
	js, err := c.MissingJSON()
	if err != nil || !strings.Contains(js, back) || !strings.Contains(js, bin) || strings.Contains(js, "Here.md") {
		t.Fatalf("missing: %s %v", js, err)
	}
	if err := c.GetBack(back); err != nil {
		t.Fatal(err)
	}
	if err := c.DeleteMissing(bin); err != nil {
		t.Fatal(err)
	}
	if err := c.SyncNow(); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(notes, "Back.md")); err != nil || string(b) != "one" {
		t.Fatalf("not back: %q %v", b, err)
	}
	if atriumHas(t, a, "Bin.md") || !atriumHas(t, a, "Back.md") {
		t.Fatal("the delete did not reach the atrium, or the note brought back went")
	}
	if js, _ := c.MissingJSON(); js != "[]" {
		t.Fatalf("still missing: %s", js)
	}
}

func TestReadWordsIsJSONTheTabletCanRead(t *testing.T) {
	var r struct {
		Words   []string `json:"words"`
		Ready   bool     `json:"ready"`
		Problem string   `json:"problem"`
		Suggest []string `json:"suggest"`
	}
	if err := json.Unmarshal([]byte(ReadWords("amb anch anv app")), &r); err != nil || !r.Ready || r.Words[3] != "apple" {
		t.Fatalf("%+v %v", r, err)
	}
	if err := json.Unmarshal([]byte(ReadWords("")), &r); err != nil || r.Ready || r.Words == nil || r.Suggest == nil {
		t.Fatalf("empty: %+v %v", r, err)
	}
}
