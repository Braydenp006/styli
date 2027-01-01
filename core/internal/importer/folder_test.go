package importer

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// writeTree makes files under root from rel path → content.
func writeTree(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for rel, body := range files {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// snapshot is every file under root with its content, to prove a source is untouched.
func snapshot(t *testing.T, root string) map[string]string {
	t.Helper()
	out := map[string]string{}
	filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			t.Fatal(err)
		}
		if d.Type().IsRegular() {
			b, _ := os.ReadFile(p)
			rel, _ := filepath.Rel(root, p)
			out[filepath.ToSlash(rel)] = string(b)
		}
		return nil
	})
	return out
}

func read(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func sampleVault(t *testing.T) string {
	src := filepath.Join(t.TempDir(), "My vault")
	writeTree(t, src, map[string]string{
		".obsidian/app.json":  "{}",
		".trash/old.md":       "gone",
		"Home.md":             "---\ntags: [a]\n---\nSee [[Ideas]], [[Ideas|my ideas]], [[Nowhere]] and ![[pic.png|200]].\n```\n[[Ideas]]\n```\n",
		"Projects/Ideas.md":   "Back to [[Home]]. Same name: [[Plan]].",
		"Projects/Plan.md":    "here",
		"Old/Plan.md":         "older",
		"attachments/pic.png": "PNGDATA",
	})
	return src
}

func TestDetectFindsVaultsNotInsideNotes(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		"Docs/Obs/.obsidian/x.json":    "{}",
		"Docs/Obs/a.md":                "a",
		"Docs/Obs/sub/b.md":            "b",
		"Docs/Seq/logseq/config.edn":   "{}",
		"Docs/Seq/pages/p.md":          "p",
		"Docs/Loose/1.md":              "1",
		"Docs/Loose/2.md":              "2",
		"Docs/Loose/3.md":              "3",
		"Docs/Readme/README.md":        "only one",
		"Docs/Code/.git/HEAD":          "x",
		"Docs/Code/1.md":               "1",
		"Docs/Code/2.md":               "2",
		"Docs/Code/3.md":               "3",
		"Down/lecture.note":            "x",
		"Down/book.goodnotes":          "x",
		"Down/old.cnote":               "x",
		"Notes/Styli/.obsidian/x.json": "{}", // inside the Styli notes: never offered
		"Notes/Styli/a.md":             "a",
	})
	found := Detect(map[string]int{root: 4}, filepath.Join(root, "Notes"))
	var got []string
	for _, f := range found {
		rel, _ := filepath.Rel(root, f.Path)
		got = append(got, filepath.ToSlash(rel)+" "+f.App)
		if f.App == AppCollaNote && (f.CanImport || f.Why == "") {
			t.Errorf("CollaNote offered as importable: %+v", f)
		}
		if f.App == AppGoodNotes && !f.CanImport {
			t.Errorf("GoodNotes not offered: %+v", f)
		}
		if f.App == AppObsidian && f.Notes != 2 {
			t.Errorf("Obsidian notes = %d, want 2", f.Notes)
		}
	}
	sort.Strings(got)
	want := []string{"Docs/Loose markdown", "Docs/Obs obsidian", "Docs/Seq logseq", "Down collanote", "Down goodnotes", "Down notability"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("found\n%v\nwant\n%v", got, want)
	}
}

func TestImportFolderCopiesAVaultWithLinks(t *testing.T) {
	src := sampleVault(t)
	before := snapshot(t, src)
	dest := filepath.Join(t.TempDir(), "Imported")

	final, rep, err := ImportFolder(src, dest, t.TempDir(), true)
	if err != nil {
		t.Fatal(err)
	}
	if got := snapshot(t, src); len(got) != len(before) {
		t.Fatal("the source changed")
	} else {
		for k, v := range before {
			if got[k] != v {
				t.Fatalf("source file %s changed", k)
			}
		}
	}
	if filepath.Base(final) != "My vault" || rep.Folder != "My vault" {
		t.Fatalf("folder %q", final)
	}
	home := read(t, filepath.Join(final, "Home.md"))
	for _, want := range []string{
		"---\ntags: [a]\n---\n", // frontmatter kept
		"[Ideas](Projects/Ideas.md)",
		"[my ideas](Projects/Ideas.md)",
		"[[Nowhere]]", // nothing by that name: kept as written
		"![pic.png](attachments/pic.png)",
		"```\n[[Ideas]]\n```", // code untouched
	} {
		if !strings.Contains(home, want) {
			t.Errorf("Home.md lacks %q:\n%s", want, home)
		}
	}
	ideas := read(t, filepath.Join(final, "Projects", "Ideas.md"))
	if !strings.Contains(ideas, "[Home](../Home.md)") || !strings.Contains(ideas, "[Plan](Plan.md)") {
		t.Errorf("Ideas.md: %s (the Plan beside it wins over Old/Plan)", ideas)
	}
	if read(t, filepath.Join(final, "attachments", "pic.png")) != "PNGDATA" {
		t.Error("picture not copied")
	}
	for _, gone := range []string{".obsidian", ".trash"} {
		if _, err := os.Stat(filepath.Join(final, gone)); err == nil {
			t.Errorf("%s was copied", gone)
		}
	}
	if rep.Notes != 4 || rep.Files != 1 || rep.LinksKept != 1 {
		t.Errorf("report %+v", rep)
	}
	ents, _ := os.ReadDir(dest)
	if len(ents) != 1 {
		t.Errorf("destination holds %d entries, want only the new folder (no temp folder left)", len(ents))
	}

	// A second import never replaces the first.
	final2, _, err := ImportFolder(src, dest, "", true)
	if err != nil || filepath.Base(final2) != "My vault 2" {
		t.Fatalf("second import: %q %v", final2, err)
	}
}

func TestImportFolderRefusesTheNotesFolder(t *testing.T) {
	notes := t.TempDir()
	writeTree(t, notes, map[string]string{"a.md": "a", "sub/b.md": "b"})
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(notes, link); err != nil {
		t.Fatal(err)
	}
	for _, src := range []string{notes, filepath.Join(notes, "sub"), filepath.Dir(notes), link} {
		if _, _, err := ImportFolder(src, t.TempDir(), notes, true); !errors.Is(err, ErrInsideNotes) {
			t.Errorf("%s: err %v, want ErrInsideNotes", src, err)
		}
	}
}

func TestImportFolderLeavesOutLinksAndFixesNames(t *testing.T) {
	outside := t.TempDir()
	writeTree(t, outside, map[string]string{"secret.txt": "SECRET"})
	src := t.TempDir()
	writeTree(t, src, map[string]string{"a.md": "x", "A.md": "y", "CON.md": "z", "ok.md": "[[CON]]"})
	if err := os.Symlink(filepath.Join(outside, "secret.txt"), filepath.Join(src, "link.txt")); err != nil {
		t.Skip("no symlinks here")
	}
	if err := os.Symlink(outside, filepath.Join(src, "linkdir")); err != nil {
		t.Fatal(err)
	}
	final, rep, err := ImportFolder(src, t.TempDir(), "", true)
	if err != nil {
		t.Fatal(err)
	}
	got := snapshot(t, final)
	for name, body := range got {
		if strings.Contains(body, "SECRET") {
			t.Fatalf("followed a link: %s", name)
		}
	}
	if _, ok := got["CON.md"]; ok {
		t.Error("CON.md kept: Windows can't hold it")
	}
	var names []string
	for k := range got {
		names = append(names, k)
	}
	sort.Strings(names)
	lower := map[string]bool{}
	for _, n := range names {
		if lower[strings.ToLower(n)] {
			t.Errorf("two names differ only in case: %v", names)
		}
		lower[strings.ToLower(n)] = true
	}
	files, renamed := 4, 2
	if _, err := os.Stat(filepath.Join(src, "OK.md")); err == nil { // a.md and A.md were one file on this disk
		files, renamed = 3, 1
	}
	if len(got) != files || rep.Renamed != renamed || rep.Skipped["link or special file"] != 2 {
		t.Errorf("files %v, report %+v", names, rep)
	}
	if ok := got["ok.md"]; !strings.Contains(ok, "](_CON.md)") && !strings.Contains(ok, "](CON") {
		t.Errorf("link to the renamed note: %q (names %v)", ok, names)
	}
}

func TestImportLogseqFindsNamespacedPages(t *testing.T) {
	src := t.TempDir()
	writeTree(t, src, map[string]string{
		"logseq/config.edn":        "{}",
		"pages/maths___algebra.md": "x",
		"journals/2026_12_14.md":   "Read [[maths/algebra]].",
	})
	final, _, err := ImportFolder(src, t.TempDir(), "", true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(final, "logseq")); err == nil {
		t.Error("Logseq's own folder was copied")
	}
	j := read(t, filepath.Join(final, "journals", "2026_12_14.md"))
	if !strings.Contains(j, "(../pages/maths___algebra.md)") {
		t.Errorf("journal: %s", j)
	}
}

func TestImportFolderMakesNotebooksFromNoteFiles(t *testing.T) {
	sd, err := os.ReadFile("testdata/samsung-text.sdocx")
	if err != nil {
		t.Fatal(err)
	}
	src := t.TempDir()
	writeTree(t, src, map[string]string{"Week 1/lecture.sdocx": string(sd), "Week 1/x.cnote": "?", "a.md": "a"})
	final, rep, err := ImportFolder(src, t.TempDir(), "", true)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Notebooks != 1 || rep.Skipped["CollaNote file"] != 1 {
		t.Fatalf("report %+v", rep)
	}
	ents, _ := os.ReadDir(filepath.Join(final, "Week 1"))
	if len(ents) != 1 || !strings.HasSuffix(ents[0].Name(), ".ink") {
		t.Fatalf("Week 1 holds %v", ents)
	}
}

func TestImportZipTreeStaysInside(t *testing.T) {
	zipOf := func(files map[string]string) []byte {
		var buf bytes.Buffer
		zw := zip.NewWriter(&buf)
		for n, b := range files {
			w, _ := zw.Create(n)
			w.Write([]byte(b))
		}
		zw.Close()
		return buf.Bytes()
	}
	good := zipOf(map[string]string{"Vault/a.md": "[[b]]", "Vault/b.md": "b"})
	if !IsMarkdownZip(good) {
		t.Fatal("not seen as Markdown")
	}
	dest := filepath.Join(t.TempDir(), "Imported")
	final, rep, err := ImportZipTree("Vault.zip", good, dest, true)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(final) != "Vault" || rep.Notes != 2 || !strings.Contains(read(t, filepath.Join(final, "a.md")), "[b](b.md)") {
		t.Fatalf("%s %+v", final, rep)
	}

	evil := zipOf(map[string]string{"a.md": "a", "../../escape.md": "x"})
	parent := filepath.Dir(dest)
	ImportZipTree("evil.zip", evil, dest, true) // refused or the bad member left out; never written outside
	if _, err := os.Stat(filepath.Join(parent, "escape.md")); err == nil {
		t.Fatal("a zip member escaped the destination")
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(parent), "escape.md")); err == nil {
		t.Fatal("a zip member escaped the destination")
	}
}

// TestDetectOffersTheFolderThatHoldsThemTogether: note files spread over
// subfolders are offered as their parent, so their layout comes in whole;
// one folder alone is offered as itself, and a scan root never.
func TestDetectOffersTheFolderThatHoldsThemTogether(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		"School/Maths/a.goodnotes":  "x",
		"School/Maths/b.goodnotes":  "x",
		"School/Physics/c.note":     "x",
		"School/Physics/Old/d.enex": "x",
		"Work/Plans/e.goodnotes":    "x",
		"top.goodnotes":             "x",
		"Loose/f.cnote":             "x",
	})
	var got []string
	for _, f := range Detect(map[string]int{root: 4}, "") {
		rel, _ := filepath.Rel(root, f.Path)
		got = append(got, fmt.Sprintf("%s %s %d", filepath.ToSlash(rel), f.App, f.Notes))
	}
	sort.Strings(got)
	want := []string{". goodnotes 1", "Loose collanote 1", "School goodnotes 4", "Work/Plans goodnotes 1"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("found\n%v\nwant\n%v", got, want)
	}
}

// TestImportFolderKeepsLayoutAndConvertsEvernote: an Evernote export in a
// folder becomes a folder of Markdown notes where it was, beside the rest.
func TestImportFolderKeepsLayoutAndConvertsEvernote(t *testing.T) {
	src := filepath.Join(t.TempDir(), "School")
	enex := `<en-export><note><title>Week: 1</title><content><![CDATA[<en-note><div>cells</div></en-note>]]></content></note></en-export>`
	writeTree(t, src, map[string]string{
		"Biology/Lectures.enex": enex,
		"Biology/Lectures/x.md": "a folder already named like the export",
		"Maths/sum.md":          "1+1",
	})
	final, rep, err := ImportFolder(src, filepath.Join(t.TempDir(), "Imported"), t.TempDir(), true)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"Maths/sum.md", "Biology/Lectures/x.md", "Biology/Lectures 2/Week 1.md"} {
		if _, err := os.Stat(filepath.Join(final, filepath.FromSlash(p))); err != nil {
			t.Errorf("%s: %v", p, err)
		}
	}
	if rep.Notes != 3 {
		t.Errorf("%d notes, want 3", rep.Notes)
	}
	// A zip of exports comes in the same way.
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, _ := zw.Create("Home.enex")
	w.Write([]byte(enex))
	zw.Close()
	if !IsMarkdownZip(buf.Bytes()) {
		t.Fatal("a zip of .enex files is not taken as a folder of notes")
	}
	final, _, err = ImportZipTree("Exports.zip", buf.Bytes(), filepath.Join(t.TempDir(), "Imported"), true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(final, "Home", "Week 1.md")); err != nil {
		t.Error(err)
	}
}

func TestImportFolderLeavesOutWindowsShortcuts(t *testing.T) {
	src := t.TempDir()
	writeTree(t, src, map[string]string{"a.md": "x", "Site.URL": "y", "sub/app.lnk": "z", "sub/desktop.ini": "w", "sub/b.md": "v"})
	final, rep, err := ImportFolder(src, t.TempDir(), "", true)
	if err != nil {
		t.Fatal(err)
	}
	if got := snapshot(t, final); len(got) != 2 || rep.Skipped["Windows shortcut file"] != 3 {
		t.Fatalf("%v, %v", got, rep.SkippedLines())
	}
}
