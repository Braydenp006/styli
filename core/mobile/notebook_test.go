package mobile

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"styli/core/internal/vault"
)

// openApp is the app's side of the lock: the folders it has open.
type openApp struct {
	mu   sync.Mutex
	open map[string]bool
	told []string
}

func (a *openApp) Free(dir string) bool { a.mu.Lock(); defer a.mu.Unlock(); return !a.open[dir] }
func (a *openApp) Hold(dir string) bool { return a.Free(dir) }
func (a *openApp) Release(from, to string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.told = append(a.told, from+">"+to)
}

const nbDir = "Maths/N.ink"

func notebookTablet(t *testing.T) (*atrium, *Core, string, *openApp, string) {
	t.Helper()
	app := &openApp{open: map[string]bool{}}
	notebooksOn, keeper = true, app
	t.Cleanup(func() { notebooksOn, keeper = false, nil })
	a, c, notes := pairedTablet(t, map[string]string{
		nbDir + "/page-001.stylog":          "a page, long enough to be one",
		nbDir + "/note.json":                `{"title":"N","kind":"ink","made":1}`,
		nbDir + "/file.json":                `{"opened":5}`,
		nbDir + "/.deleted/page-002.stylog": "a deleted page",
		nbDir + "/pictures/aa.png":          "a picture",
		"Stays.ink/page-001.stylog":         "another notebook altogether",
	})
	id, err := c.IDForPath(nbDir)
	if err != nil || id == "" || !atriumHas(t, a, nbDir) {
		t.Fatalf("not synced: %q %v", id, err)
	}
	return a, c, notes, app, id
}

func syncs(t *testing.T, c *Core) {
	t.Helper()
	if err := c.SyncNow(); err != nil {
		t.Fatal(err)
	}
}

func trashOf(t *testing.T, c *Core) []trashedJS {
	t.Helper()
	var list []trashedJS
	js, err := c.TrashJSON()
	if err == nil {
		err = json.Unmarshal([]byte(js), &list)
	}
	if err != nil {
		t.Fatal(err)
	}
	return list
}

func TestNotebookDeletedEverywhereAndRestored(t *testing.T) {
	a, c, notes, app, id := notebookTablet(t)
	if err := c.DeleteEverywhere(id); err != nil {
		t.Fatal(err)
	}
	if exists(notes, nbDir) || len(app.told) == 0 {
		t.Fatal("still there, or the app was not told", app.told)
	}
	syncs(t, c)
	if atriumHas(t, a, nbDir) || !atriumHas(t, a, "Stays.ink") {
		t.Fatal("the delete did not reach the atrium, or took the wrong notebook")
	}
	l := trashOf(t, c)
	if len(l) != 1 || l[0].ID != id || l[0].LocalOnly || l[0].Name != "N.ink" || l[0].Folder != "Maths" {
		t.Fatalf("trash: %+v", l)
	}
	for _, f := range []string{"page-001.stylog", "note.json", "file.json", ".deleted/page-002.stylog", "pictures/aa.png"} {
		if !exists(notes, l[0].Dir+"/"+f) {
			t.Errorf("%s is not where the app is told to look (%s)", f, l[0].Dir)
		}
	}
	if p, err := c.RestoreTrashed(id); err != nil || p != nbDir {
		t.Fatalf("restore: %q %v", p, err)
	}
	syncs(t, c)
	if !atriumHas(t, a, nbDir) || !exists(notes, nbDir+"/.deleted/page-002.stylog") || len(trashOf(t, c)) != 0 {
		t.Fatal("not wholly back")
	}
}

func TestNotebookClearedOnlyWhenTheAtriumHasIt(t *testing.T) {
	a, c, notes, _, id := notebookTablet(t)
	page := nbDir + "/page-001.stylog"
	write(t, notes, page, "a page, long enough to be one, and more")
	if err := c.ClearHere(id); err == nil || !exists(notes, page) {
		t.Fatalf("cleared with strokes the atrium has not got: %v", err)
	}
	syncs(t, c)
	write(t, notes, nbDir+"/page-003.stylog", "a new page, long enough to be one")
	if err := c.ClearHere(id); err == nil || !exists(notes, page) {
		t.Fatalf("cleared with a page the atrium has not got: %v", err)
	}
	syncs(t, c)
	write(t, a.v.Root(), page, "a page, long enough to be one, and more from elsewhere")
	if _, _, err := a.v.Rescan(); err != nil {
		t.Fatal(err)
	}
	if err := c.ClearHere(id); err == nil || !exists(notes, page) {
		t.Fatalf("cleared with the atrium changed since: %v", err)
	}
	syncs(t, c)
	if err := c.ClearHere(id); err != nil {
		t.Fatal(err)
	}
	syncs(t, c)
	if exists(notes, nbDir) || !atriumHas(t, a, nbDir) || len(trashOf(t, c)) != 1 || !trashOf(t, c)[0].LocalOnly {
		t.Fatal("clearing should remove it here only")
	}
	if _, err := c.RestoreTrashed(id); err != nil {
		t.Fatal(err)
	}
	syncs(t, c)
	if !exists(notes, page) || !atriumHas(t, a, nbDir) {
		t.Fatal("restored copy lost")
	}
}

func TestNotebookInUseIsNotDeletedOrRestored(t *testing.T) {
	_, c, notes, app, id := notebookTablet(t)
	app.open[nbDir] = true
	said := func(err error) {
		t.Helper()
		if err == nil || strings.Contains(err.Error(), "vault:") || !strings.Contains(err.Error(), "try again") {
			t.Fatalf("said %v", err)
		}
	}
	said(c.DeleteEverywhere(id))
	said(c.ClearHere(id))
	if !exists(notes, nbDir+"/page-001.stylog") || len(trashOf(t, c)) != 0 {
		t.Fatal("something changed")
	}
	app.open = map[string]bool{}
	if err := c.DeleteEverywhere(id); err != nil {
		t.Fatal(err)
	}
	app.open[nbDir] = true // a note with that name was just made
	_, err := c.RestoreTrashed(id)
	said(err)
	if len(trashOf(t, c)) != 1 {
		t.Fatal("it left the trash")
	}
}

func TestNotebookRestoreNeverOverwrites(t *testing.T) {
	_, c, notes, _, id := notebookTablet(t)
	if err := c.DeleteEverywhere(id); err != nil {
		t.Fatal(err)
	}
	write(t, notes, nbDir+"/page-001.stylog", "another, with the same name")
	if _, err := c.RestoreTrashed(id); !errors.Is(err, vault.ErrExists) {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(notes, nbDir, "page-001.stylog")); string(b) != "another, with the same name" || len(trashOf(t, c)) != 1 {
		t.Fatal("it was written over, or left the trash")
	}
}

// Deleted here while written on at the atrium: the delete stands and the other version is kept for review.
func TestNotebookDeletedWhileChangedIsKept(t *testing.T) {
	a, c, _, _, id := notebookTablet(t)
	if err := c.DeleteEverywhere(id); err != nil {
		t.Fatal(err)
	}
	write(t, a.v.Root(), nbDir+"/page-001.stylog", "a page, long enough to be one, and elsewhere more")
	if _, _, err := a.v.Rescan(); err != nil {
		t.Fatal(err)
	}
	syncs(t, c)
	if cs, _ := a.v.ListCandidates(); len(cs) != 1 || cs[0].Group.ID != id || atriumHas(t, a, nbDir) {
		t.Fatalf("candidates: %+v", cs)
	}
}

func TestNotebookDeletedForGood(t *testing.T) {
	a, c, notes, _, id := notebookTablet(t)
	if err := c.DeleteEverywhere(id); err != nil {
		t.Fatal(err)
	}
	syncs(t, c)
	dir := trashOf(t, c)[0].Dir
	if err := c.DeleteForever(id); err != nil {
		t.Fatal(err)
	}
	if exists(notes, dir) || len(trashOf(t, c)) != 0 {
		t.Fatal("still in the trash")
	}
	syncs(t, c)
	if exists(notes, nbDir) {
		t.Fatal("it came back")
	}
	if ts, _ := a.v.ListTrash(); len(ts) != 1 {
		t.Fatal("the atrium keeps its own copy in its trash")
	}
}

// With notebooks off the app is told of none, so it goes on using its own trash for them.
func TestNotebooksOffHaveNoID(t *testing.T) {
	_, c, _ := pairedTablet(t, map[string]string{nbDir + "/page-001.stylog": "a page, long enough to be one"})
	if id, err := c.IDForPath(nbDir); id != "" || err != nil {
		t.Fatal(id, err)
	}
	if !strings.Contains(c.Status(), `"notebooks":false`) {
		t.Fatal(c.Status())
	}
}
