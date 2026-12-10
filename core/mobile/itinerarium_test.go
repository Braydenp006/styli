package mobile

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"styli/core/internal/aiqueue"
	"styli/core/internal/itinerarium"
	"styli/core/internal/settings"
	"styli/core/internal/syncsrv"
	"styli/core/internal/vault"
)

// An unpaired tablet with these files; sample notes only.
func itinTablet(t *testing.T, files map[string]string) (*Core, string) {
	t.Helper()
	vault.Settle = 0
	notes, cfg := t.TempDir(), t.TempDir()
	for p, body := range files {
		write(t, notes, p, body)
	}
	c, err := Open(notes, cfg, "Tablet", logs{t}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	return c, notes
}

func idOf(t *testing.T, c *Core, rel string) string {
	t.Helper()
	id, err := c.IDForPath(rel)
	if err != nil || id == "" {
		t.Fatalf("id of %s: %q %v", rel, id, err)
	}
	return id
}

func openPath(t *testing.T, c *Core, id string) itinerarium.Opened {
	t.Helper()
	js, err := c.ItinerariumJSON(id)
	var o itinerarium.Opened
	if err == nil {
		err = json.Unmarshal([]byte(js), &o)
	}
	if err != nil {
		t.Fatal(err)
	}
	return o
}

func read(t *testing.T, root, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func saveJS(title string, entries []itinerarium.Shown, base string) string {
	b, _ := json.Marshal(map[string]any{"title": title, "description": "", "entries": entries, "base": base})
	return string(b)
}

func TestTabletListsOnlyPaths(t *testing.T) {
	c, _ := itinTablet(t, map[string]string{
		"Itineraria/Walk.md": "\n" + itinMarker + "\n# A walk\n\n1. [A](../a.md)\n",
		"Untitled path.md":   itinMarker + "\n",
		"a.md":               "# Not a path\n" + itinMarker + "\n",
		"Ink.ink/page.md":    "plain",
	})
	js, err := c.ItinerariaJSON()
	var l []itinListed
	if err == nil {
		err = json.Unmarshal([]byte(js), &l)
	}
	if err != nil || len(l) != 2 || l[0].Title != "A walk" || l[0].Path != "Itineraria/Walk.md" || l[1].Title != "Untitled path" || l[0].Modified == "" {
		t.Fatalf("%s %v", js, err)
	}
}

func TestTabletOpensAPathAndFixesStaleLinksOnce(t *testing.T) {
	c, notes := itinTablet(t, map[string]string{"ideas/a.md": "# A", "ideas/b.md": "# B", "ideas/gone.md": "# Gone"})
	a, b, gone := idOf(t, c, "ideas/a.md"), idOf(t, c, "ideas/b.md"), idOf(t, c, "ideas/gone.md")
	write(t, notes, "paths/p.md", itinMarker+"\n# Path\n\nWhy.\n\n"+
		"1. [A](../ideas/a.md) <!-- styli:id="+a+" -->\n   moved later\n"+
		"1. [B](../ideas/b.md)\n"+ // no ID yet: found by its link
		"1. [Gone](../ideas/gone.md) <!-- styli:id="+gone+" -->\n"+
		"1. [Nowhere](../ideas/none.md) <!-- styli:id=zzzz -->\n")
	id := idOf(t, c, "paths/p.md")
	// The app moves A, the way it moves any file, and trashes Gone.
	os.MkdirAll(filepath.Join(notes, "archive"), 0o755)
	if err := os.Rename(filepath.Join(notes, "ideas/a.md"), filepath.Join(notes, "archive/a.md")); err != nil {
		t.Fatal(err)
	}
	if err := c.DeleteEverywhere(gone); err != nil {
		t.Fatal(err)
	}

	o := openPath(t, c, id)
	want := []struct{ path, id, state string }{
		{"../archive/a.md", a, itinerarium.Here},
		{"../ideas/b.md", b, itinerarium.Here},
		{"../ideas/gone.md", gone, itinerarium.Trash},
		{"../ideas/none.md", "zzzz", itinerarium.Gone},
	}
	if len(o.Entries) != len(want) || o.Description != "Why." || o.Entries[0].Comment != "moved later" {
		t.Fatalf("%+v", o)
	}
	for i, w := range want {
		if g := o.Entries[i]; g.Path != w.path || g.ID != w.id || g.State != w.state {
			t.Errorf("entry %d: %+v, want %+v", i, g, w)
		}
	}
	text := read(t, notes, "paths/p.md")
	for _, s := range []string{"(../archive/a.md)", "styli:id=" + b, "[Gone]", "[Nowhere]"} {
		if !strings.Contains(text, s) {
			t.Fatalf("file lacks %q:\n%s", s, text)
		}
	}
	if again := openPath(t, c, id); again.Version != o.Version {
		t.Fatal("a second open rewrote the file")
	}
	if _, err := c.ItinerariumJSON(b); err == nil {
		t.Fatal("a plain note opened as a path")
	}
}

func TestTabletSaveNeverOverwritesAnEdit(t *testing.T) {
	c, notes := itinTablet(t, map[string]string{"a.md": "# A"})
	a := idOf(t, c, "a.md")
	id, err := c.NewItinerarium("Walk")
	if err != nil {
		t.Fatal(err)
	}
	o := openPath(t, c, id)
	if o.Title != "Walk" || o.Path != "Itineraria/Walk.md" || len(o.Entries) != 0 || read(t, notes, "Itineraria/Walk.md") != itinMarker+"\n# Walk\n\n" {
		t.Fatalf("%+v", o)
	}
	if _, err := c.NewItinerarium("Walk"); err == nil {
		t.Fatal("a taken name was made again")
	}
	entries := []itinerarium.Shown{{Title: "A", Path: "../a.md", ID: a, Comment: "start here"}}
	ver, err := c.SaveItinerarium(id, saveJS("Walk", entries, o.Version))
	if err != nil || ver == o.Version {
		t.Fatalf("save: %q %v", ver, err)
	}
	// Edited in the app's editor and not scanned yet: a save against the old version is refused, the edit kept.
	edited := read(t, notes, "Itineraria/Walk.md") + "1. [Typed](../typed.md)\n"
	write(t, notes, "Itineraria/Walk.md", edited)
	if _, err := c.SaveItinerarium(id, saveJS("Walk", nil, ver)); err == nil || read(t, notes, "Itineraria/Walk.md") != edited {
		t.Fatalf("overwrote an edit: %v", err)
	}
	if _, err := c.SaveItinerarium(id, saveJS("Walk", []itinerarium.Shown{{Title: "x", Path: "", ID: ""}}, ver)); err == nil {
		t.Fatal("a bad entry was saved")
	}
}

func TestTabletLeavesAContestedPathAlone(t *testing.T) {
	c, notes := itinTablet(t, map[string]string{"ideas/a.md": "# A"})
	a := idOf(t, c, "ideas/a.md")
	src := itinMarker + "\n# Path\n\n1. [A](a.md) <!-- styli:id=" + a + " -->\n" // stale link
	write(t, notes, "p.md", src)
	id := idOf(t, c, "p.md")
	if err := c.v.SetConflict(id, true); err != nil {
		t.Fatal(err)
	}
	o := openPath(t, c, id)
	if !o.Conflict || o.Entries[0].Path != "ideas/a.md" || read(t, notes, "p.md") != src {
		t.Fatalf("fixed a contested path: %+v", o)
	}
	if _, err := c.SaveItinerarium(id, saveJS("Path", nil, o.Version)); err == nil || read(t, notes, "p.md") != src {
		t.Fatalf("saved a contested path: %v", err)
	}
}

// A note cleared from this tablet is still on the atrium: its entry is "not here", not "trash" or "missing".
func TestTabletPathEntryForANoteClearedHere(t *testing.T) {
	_, c, notes := pairedTablet(t, map[string]string{"ideas/a.md": "# A", "ideas/b.md": "# B"})
	a, b := idOf(t, c, "ideas/a.md"), idOf(t, c, "ideas/b.md")
	write(t, notes, "p.md", itinMarker+"\n# Path\n\n1. [A](ideas/a.md) <!-- styli:id="+a+" -->\n1. [B](ideas/b.md)\n")
	id := idOf(t, c, "p.md")
	if err := c.SyncNow(); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{a, b} {
		if err := c.eng().Clear(context.Background(), n); err != nil {
			t.Fatal(err)
		}
	}
	for i, e := range openPath(t, c, id).Entries {
		if e.State != itinerarium.NotHere {
			t.Fatalf("entry %d: %+v", i, e)
		}
	}
}

// A suggestion from the atrium is listed on the tablet, made here as a path (its notes still only on the atrium), and
// not offered again; Not now of an unknown one says so.
func TestTabletAcceptsASuggestedPath(t *testing.T) {
	var q *aiqueue.Queue
	atriumMore = func(d *syncsrv.Deps, v *vault.Vault) {
		set, err := settings.Open(v.Root(), t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		if q, err = aiqueue.Open(t.TempDir(), v, set, nil, aiqueue.Options{}); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { q.Close() })
		d.Suggester = q
	}
	t.Cleanup(func() { atriumMore = nil })
	a, c, notes := pairedTablet(t, nil)
	ga, _ := a.v.CreateNote("ideas/A.md", []byte("# A"))
	gb, _ := a.v.CreateNote("B.md", []byte("# B"))
	key, err := q.AddSuggestion(aiqueue.Suggestion{Title: "Cells", About: "How a cell works.",
		Steps: []aiqueue.SuggestedStep{{ID: gb.ID, Note: "Start here"}, {ID: ga.ID}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := c.SyncNow(); err != nil {
		t.Fatal(err)
	}
	js, err := c.SuggestedJSON()
	if err != nil || !strings.Contains(js, `"key":"`+key+`"`) || !strings.Contains(js, `"path":"ideas/A.md"`) {
		t.Fatalf("%s %v", js, err)
	}
	id, err := c.AcceptSuggested(key)
	if err != nil {
		t.Fatal(err)
	}
	text := read(t, notes, "Itineraria/Cells.md")
	for _, s := range []string{"# Cells", "How a cell works.", "1. [B](../B.md) <!-- styli:id=" + gb.ID + " -->", "   Start here", "(../ideas/A.md)"} {
		if !strings.Contains(text, s) {
			t.Fatalf("path lacks %q:\n%s", s, text)
		}
	}
	for i, e := range openPath(t, c, id).Entries {
		if e.State != itinerarium.NotHere {
			t.Fatalf("entry %d: %+v", i, e)
		}
	}
	if js, err := c.ItinerariaJSON(); err != nil || !strings.Contains(js, id) {
		t.Fatalf("the new path is not listed: %s %v", js, err)
	}
	if js, _ := c.SuggestedJSON(); strings.Contains(js, key) {
		t.Fatalf("still offered: %s", js)
	}
	if err := c.DismissSuggested("nope"); err == nil {
		t.Fatal("an unknown suggestion was put off")
	}
}

// The tablet reads the atrium's PDF presets; an atrium with none set offers none.
func TestTabletReadsThePDFPresets(t *testing.T) {
	atriumMore = func(d *syncsrv.Deps, v *vault.Vault) {
		d.Presets = func() ([]settings.PDFPreset, string) { return settings.PresetTemplates, "textbook" }
	}
	t.Cleanup(func() { atriumMore = nil })
	_, c, _ := pairedTablet(t, nil)
	js, err := c.PDFPresetsJSON()
	if err != nil || !strings.Contains(js, `{"id":"slides","name":"Lecture slides","kind":"slides"}`) || !strings.Contains(js, `"default":"textbook"`) {
		t.Fatalf("%s %v", js, err)
	}
	atriumMore = nil
	_, c, _ = pairedTablet(t, nil)
	if _, err := c.PDFPresetsJSON(); err == nil {
		t.Fatal("an atrium without presets gave some")
	}
}
