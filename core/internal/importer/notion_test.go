package importer

import (
	"archive/zip"
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

// Notion ids are 32 lower-case hex digits after one space.
const (
	notionID1 = "11111111111111111111111111111111"
	notionID2 = "22222222222222222222222222222222"
	notionID3 = "33333333333333333333333333333333"
	notionID4 = "44444444444444444444444444444444"
	notionID5 = "55555555555555555555555555555555"
)

func notionFiles(t *testing.T, fsys fs.FS) []string {
	t.Helper()
	var out []string
	err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p != "." {
			out = append(out, p)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk: %v", err)
	}
	return out
}

func notionText(t *testing.T, fsys fs.FS, name string) string {
	t.Helper()
	b, err := fs.ReadFile(fsys, name)
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}
	return string(b)
}

func notionSame(t *testing.T, got, want []string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("files = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("files = %v, want %v", got, want)
		}
	}
}

func TestIsNotionExport(t *testing.T) {
	yes := fstest.MapFS{
		"My Page " + notionID1 + ".md": {Data: []byte("# My Page\n")},
		"pic.png":                      {Data: []byte("x")},
	}
	if !IsNotionExport(yes) {
		t.Error("a Notion page was not recognised")
	}
	if !IsNotionExport(fstest.MapFS{"Tasks " + notionID3 + "_all.csv": {Data: []byte("Name\n")}}) {
		t.Error("a Notion database was not recognised")
	}
	no := fstest.MapFS{
		"notes.md":  {Data: []byte("# notes\n")},
		"image.png": {Data: []byte("x")},
	}
	if IsNotionExport(no) {
		t.Error("a plain folder of notes was taken for a Notion export")
	}
}

func TestNotionTreePage(t *testing.T) {
	src := fstest.MapFS{
		"My Page " + notionID1 + ".md": {Data: []byte("# My Page\n\nA [sub page](My%20Page%20" + notionID1 +
			"/Sub%20Page%20" + notionID2 + ".md#top) and a picture:\n\n![shot](My%20Page%20" + notionID1 +
			"/shot%20one.png)\n")},
		"My Page " + notionID1 + "/Sub Page " + notionID2 + ".md": {Data: []byte("# Sub Page\n\nBack to [My Page](../My%20Page%20" + notionID1 + ".md)\n")},
		"My Page " + notionID1 + "/shot one.png":                  {Data: []byte("PNG-BYTES")},
	}

	tree, skips, err := notionTree(src)
	if err != nil {
		t.Fatalf("notionTree: %v", err)
	}
	notionSame(t, notionFiles(t, tree), []string{
		"My Page",
		"My Page/Sub Page.md",
		"My Page/shot one.png",
		"My Page.md",
	})

	want := "# My Page\n\nA [sub page](My%20Page/Sub%20Page.md#top) and a picture:\n\n![shot](My%20Page/shot%20one.png)\n"
	if got := notionText(t, tree, "My Page.md"); got != want {
		t.Errorf("page = %q, want %q", got, want)
	}
	want = "# Sub Page\n\nBack to [My Page](../My%20Page.md)\n"
	if got := notionText(t, tree, "My Page/Sub Page.md"); got != want {
		t.Errorf("sub page = %q, want %q", got, want)
	}
	if got := notionText(t, tree, "My Page/shot one.png"); got != "PNG-BYTES" {
		t.Errorf("picture = %q, want its own bytes", got)
	}
	if len(skips) != 0 {
		t.Errorf("skips = %v, want none", skips)
	}
}

func TestNotionTreeDuplicateNames(t *testing.T) {
	src := fstest.MapFS{
		"Notes " + notionID1 + ".md":                       {Data: []byte("# Notes\n")},
		"Notes " + notionID1 + "/One " + notionID2 + ".md": {Data: []byte("# One\n")},
		"Notes " + notionID3 + ".md":                       {Data: []byte("# Notes two\n")},
		"Notes " + notionID3 + "/Two " + notionID4 + ".md": {Data: []byte("# Two\n")},
	}

	tree, _, err := notionTree(src)
	if err != nil {
		t.Fatalf("notionTree: %v", err)
	}
	notionSame(t, notionFiles(t, tree), []string{
		"Notes",
		"Notes/One.md",
		"Notes 2",
		"Notes 2/Two.md",
		"Notes 2.md",
		"Notes.md",
	})
	if got := notionText(t, tree, "Notes/One.md"); got != "# One\n" {
		t.Errorf("first page's folder holds %q", got)
	}
	if got := notionText(t, tree, "Notes 2/Two.md"); got != "# Two\n" {
		t.Errorf("second page's folder holds %q", got)
	}
}

func TestNotionTreeLostLinkAndAnchor(t *testing.T) {
	src := fstest.MapFS{
		"Notes " + notionID1 + ".md": {Data: []byte("# Notes\n\n[Gone](Missing%20" + notionID2 +
			".md) and [top](#top) and [web](https://example.com/x)\n")},
	}

	tree, skips, err := notionTree(src)
	if err != nil {
		t.Fatalf("notionTree: %v", err)
	}
	want := "# Notes\n\nGone and [top](#top) and [web](https://example.com/x)\n"
	if got := notionText(t, tree, "Notes.md"); got != want {
		t.Errorf("note = %q, want %q", got, want)
	}
	if skips[notionLostLink] != 1 {
		t.Errorf("skips = %v, want one %q", skips, notionLostLink)
	}
}

func TestNotionTreeDatabase(t *testing.T) {
	src := fstest.MapFS{
		"Tasks " + notionID3 + ".csv":                           {Data: []byte("\xef\xbb\xbfName,Status\nBuy milk,Done\n")},
		"Tasks " + notionID3 + "_all.csv":                       {Data: []byte("Name,Status\nBuy milk,Done\nOdd | row,Todo\n")},
		"Tasks " + notionID3 + "/Buy milk " + notionID4 + ".md": {Data: []byte("# Buy milk\n")},
	}

	tree, _, err := notionTree(src)
	if err != nil {
		t.Fatalf("notionTree: %v", err)
	}
	notionSame(t, notionFiles(t, tree), []string{
		"Tasks",
		"Tasks/Buy milk.md",
		"Tasks.md",
	})

	want := "# Tasks\n\n| Name | Status |\n| --- | --- |\n| [Buy milk](Tasks/Buy%20milk.md) | Done |\n| Odd \\| row | Todo |\n"
	if got := notionText(t, tree, "Tasks.md"); got != want {
		t.Errorf("database = %q, want %q", got, want)
	}
}

func TestNotionTreeRowProperties(t *testing.T) {
	src := fstest.MapFS{
		"Tasks " + notionID3 + ".csv": {Data: []byte("Name,Status,Notes,Prize\n")},
		"Tasks " + notionID3 + "/Buy milk " + notionID4 + ".md": {Data: []byte(
			"# Buy milk\n\nName: Buy milk\nStatus: >3\nNotes: he said: yes\nPrize: 5 # 1\n\nBody line\n")},
	}

	tree, _, err := notionTree(src)
	if err != nil {
		t.Fatalf("notionTree: %v", err)
	}
	want := "---\nName: Buy milk\nStatus: \">3\"\nNotes: \"he said: yes\"\nPrize: \"5 # 1\"\n---\n\n" +
		"# Buy milk\n\nBody line\n"
	if got := notionText(t, tree, "Tasks/Buy milk.md"); got != want {
		t.Errorf("row page = %q, want %q", got, want)
	}
}

func TestNotionTreeCodeFence(t *testing.T) {
	link := "[Gone](Missing%20" + notionID2 + ".md)"
	src := fstest.MapFS{
		"Code " + notionID1 + ".md": {Data: []byte("# Code\n\n```\n" + link + "\n```\n\nthen `" + link + "` follows\n")},
	}

	tree, skips, err := notionTree(src)
	if err != nil {
		t.Fatalf("notionTree: %v", err)
	}
	want := "# Code\n\n```\n" + link + "\n```\n\nthen `" + link + "` follows\n"
	if got := notionText(t, tree, "Code.md"); got != want {
		t.Errorf("note = %q, want %q", got, want)
	}
	if len(skips) != 0 {
		t.Errorf("skips = %v, want none: code is not a link", skips)
	}
}

func TestNotionTreeKeepsOtherFiles(t *testing.T) {
	src := fstest.MapFS{
		"Picture " + notionID1 + ".png": {Data: []byte("PNG")},
		"readme.txt":                    {Data: []byte("hello")},
	}

	tree, _, err := notionTree(src)
	if err != nil {
		t.Fatalf("notionTree: %v", err)
	}
	notionSame(t, notionFiles(t, tree), []string{"Picture.png", "readme.txt"})
	if got := notionText(t, tree, "Picture.png"); got != "PNG" {
		t.Errorf("picture = %q, want the source bytes", got)
	}
	if got := notionText(t, tree, "readme.txt"); got != "hello" {
		t.Errorf("text file = %q, want the source bytes", got)
	}
}

// A page alone and a same-named page with a folder never share a file.
func TestNotionTreeLonePageAndPairedPage(t *testing.T) {
	src := fstest.MapFS{
		"Notes " + notionID1 + ".md":                       {Data: []byte("# Alone\n")},
		"Notes " + notionID3 + ".md":                       {Data: []byte("# Paired\n")},
		"Notes " + notionID3 + "/Two " + notionID4 + ".md": {Data: []byte("# Two\n")},
		"Notes.png": {Data: []byte("png")},
	}
	tree, _, err := notionTree(src)
	if err != nil {
		t.Fatal(err)
	}
	notionSame(t, notionFiles(t, tree), []string{"Notes 2", "Notes 2/Two.md", "Notes 2.md", "Notes.md", "Notes.png"})
	if got := notionText(t, tree, "Notes.md"); got != "# Alone\n" {
		t.Errorf("Notes.md holds %q", got)
	}
	if got := notionText(t, tree, "Notes 2.md"); got != "# Paired\n" {
		t.Errorf("Notes 2.md holds %q", got)
	}
}

// TestImportNotionZipInParts: Notion splits a large export into Part zips
// inside one zip; they come in as one folder, ids gone, links working.
func TestImportNotionZipInParts(t *testing.T) {
	part := func(files map[string]string) []byte {
		var buf bytes.Buffer
		zw := zip.NewWriter(&buf)
		for n, d := range files {
			w, _ := zw.Create(n)
			w.Write([]byte(d))
		}
		zw.Close()
		return buf.Bytes()
	}
	p1 := part(map[string]string{"Home " + notionID1 + ".md": "# Home\n\n[Tasks](Home%20" + notionID1 + "/Tasks%20" + notionID2 + ".csv)\n"})
	p2 := part(map[string]string{
		"Home " + notionID1 + "/Tasks " + notionID2 + "_all.csv":                   "Name,Status\nShip,Done\n",
		"Home " + notionID1 + "/Tasks " + notionID2 + "/Ship " + notionID3 + ".md": "# Ship\n\nStatus: Done\n\nGo.\n",
	})
	outer := part(map[string]string{"Export-Part-1.zip": string(p1), "Export-Part-2.zip": string(p2)})
	if !IsMarkdownZip(outer) {
		t.Fatal("a zip of parts is not taken as a folder")
	}
	final, _, err := ImportZipTree("Export.zip", outer, filepath.Join(t.TempDir(), "Imported"), true)
	if err != nil {
		t.Fatal(err)
	}
	read := func(p string) string {
		b, err := os.ReadFile(filepath.Join(final, filepath.FromSlash(p)))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	if got := read("Home.md"); got != "# Home\n\n[Tasks](Home/Tasks.md)\n" {
		t.Errorf("Home.md = %q", got)
	}
	if got := read("Home/Tasks.md"); !strings.Contains(got, "| [Ship](Tasks/Ship.md) | Done |") {
		t.Errorf("Tasks.md = %q", got)
	}
	if got := read("Home/Tasks/Ship.md"); got != "---\nStatus: Done\n---\n\n# Ship\n\nGo.\n" {
		t.Errorf("Ship.md = %q", got)
	}
	// The same export unzipped is found and named as Notion's.
	root := t.TempDir()
	dir := filepath.Join(root, "Export")
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "Home "+notionID1+".md"), []byte("# Home\n"), 0o644)
	if f := Detect(map[string]int{root: 2}, ""); len(f) != 1 || f[0].App != AppNotion {
		t.Errorf("found %+v, want one Notion export", f)
	}
}
