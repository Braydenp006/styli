package importer

import (
	"crypto/md5"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"golang.org/x/net/html"
)

// exTestNote builds one <note> of an export: what goes before the body
// (created, tags, resources) and the ENML body itself.
func exTestNote(title string, parts ...string) string {
	return "<note><title>" + title + "</title>" + strings.Join(parts, "") + "</note>"
}

// exTestBody is a note's <content>, the ENML inside the CDATA.
func exTestBody(enml string) string {
	return `<content><![CDATA[<?xml version="1.0" encoding="UTF-8"?>` +
		`<!DOCTYPE en-note SYSTEM "http://xml.evernote.com/pub/enml2.dtd"><en-note>` +
		enml + `</en-note>]]></content>`
}

// exTestExport wraps notes in the file an Evernote export is.
func exTestExport(notes ...string) []byte {
	return []byte(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE en-export SYSTEM "http://xml.evernote.com/pub/evernote-export3.dtd">
<en-export export-date="20200102T000000Z" application="Evernote" version="10.6">
` + strings.Join(notes, "\n") + `
</en-export>`)
}

func exTestImport(t *testing.T, data []byte) (string, *TreeReport) {
	t.Helper()
	dir, rep, err := ImportEnex("notes.enex", data, t.TempDir(), false)
	if err != nil {
		t.Fatalf("ImportEnex: %v", err)
	}
	if rep == nil {
		t.Fatal("ImportEnex: no report")
	}
	return dir, rep
}

func exTestRead(t *testing.T, dir, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name)))
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}
	return string(b)
}

func exTestHash(b []byte) string {
	sum := md5.Sum(b)
	return hex.EncodeToString(sum[:])
}

func TestEnexFrontmatterAndDates(t *testing.T) {
	data := exTestExport(
		exTestNote("Trip",
			"<created>20200101T000000Z</created>",
			"<updated>20200102T030405Z</updated>",
			"<note-attributes><source-url>https://example.com/a</source-url></note-attributes>",
			exTestBody("<div>Hello there</div>"),
		),
		exTestNote("Bad date", "<created>yesterday</created>", exTestBody("<div>Body</div>")),
	)
	dir, _ := exTestImport(t, data)
	want := `---
created: 2020-01-01T00:00:00Z
updated: 2020-01-02T03:04:05Z
source: https://example.com/a
---

Hello there
`
	if got := exTestRead(t, dir, "Trip.md"); got != want {
		t.Fatalf("Trip.md =\n%q\nwant\n%q", got, want)
	}
	if got := exTestRead(t, dir, "Bad date.md"); strings.Contains(got, "created:") {
		t.Fatalf("a date that doesn't parse was written: %q", got)
	}
}

func TestEnexTags(t *testing.T) {
	data := exTestExport(exTestNote("Tagged",
		"<tag>one</tag><tag>two words</tag>",
		exTestBody("<div>Body</div>"),
	))
	dir, _ := exTestImport(t, data)
	if got := exTestRead(t, dir, "Tagged.md"); !strings.Contains(got, "tags: [one, \"two words\"]\n") {
		t.Fatalf("tags missing or wrong: %q", got)
	}
}

func TestEnexPictureResource(t *testing.T) {
	png := []byte("\x89PNG\r\n\x1a\nnot really a picture")
	hash := exTestHash(png)
	data := exTestExport(exTestNote("With picture",
		"<created>20200101T000000Z</created>",
		exTestBody(`<div>Before</div><div><en-media type="image/png" hash="`+hash+`"/></div><div>After</div>`),
		`<resource><data encoding="base64">`+base64.StdEncoding.EncodeToString(png)+`</data>`+
			`<mime>image/png</mime><resource-attributes><file-name>shot.png</file-name></resource-attributes></resource>`,
	))
	dir, _ := exTestImport(t, data)
	got := exTestRead(t, dir, "With picture.md")
	if !strings.Contains(got, "Before\n\n![shot.png](_resources/shot.png)\n\nAfter\n") {
		t.Fatalf("the picture is not where the note had it: %q", got)
	}
	file, err := os.ReadFile(filepath.Join(dir, "_resources", "shot.png"))
	if err != nil {
		t.Fatalf("read the picture: %v", err)
	}
	if string(file) != string(png) {
		t.Fatalf("the picture was not written as it was: %q", file)
	}
}

func TestEnexBadResources(t *testing.T) {
	data := exTestExport(exTestNote("Broken",
		exTestBody(`<div><en-media type="image/png" hash="00ff00ff"/></div>`),
		`<resource><data encoding="base64">not base64 at all!</data><mime>image/png</mime></resource>`,
	))
	_, rep := exTestImport(t, data)
	if rep.Skipped["attachment that was missing"] != 1 {
		t.Fatalf("a missing attachment was not counted: %v", rep.Skipped)
	}
	if rep.Skipped["attachment that couldn't be read"] != 1 {
		t.Fatalf("an unreadable attachment was not counted: %v", rep.Skipped)
	}
}

func TestEnexCheckboxes(t *testing.T) {
	data := exTestExport(exTestNote("Todos",
		exTestBody(`<div><en-todo checked="true"/>Buy milk</div><div><en-todo/>Call the bank</div>`),
	))
	dir, _ := exTestImport(t, data)
	want := "- [x] Buy milk\n\n- [ ] Call the bank\n"
	if got := exTestRead(t, dir, "Todos.md"); !strings.HasSuffix(got, want) {
		t.Fatalf("checkboxes =\n%q\nwant it to end with\n%q", got, want)
	}
}

func TestEnexNestedList(t *testing.T) {
	data := exTestExport(exTestNote("List",
		exTestBody(`<ul><li>one<ul><li>sub</li></ul></li><li>two</li></ul>`),
	))
	dir, _ := exTestImport(t, data)
	want := "- one\n  - sub\n- two\n"
	if got := exTestRead(t, dir, "List.md"); !strings.HasSuffix(got, want) {
		t.Fatalf("nested list =\n%q\nwant it to end with\n%q", got, want)
	}
}

func TestEnexTable(t *testing.T) {
	data := exTestExport(exTestNote("Table",
		exTestBody(`<table><tr><th>a</th><th>b</th></tr><tr><td>1</td><td>2 | 3</td></tr></table>`),
	))
	dir, _ := exTestImport(t, data)
	want := "| a | b |\n| --- | --- |\n| 1 | 2 \\| 3 |\n"
	if got := exTestRead(t, dir, "Table.md"); !strings.HasSuffix(got, want) {
		t.Fatalf("table =\n%q\nwant it to end with\n%q", got, want)
	}
}

func TestEnexEncrypted(t *testing.T) {
	data := exTestExport(exTestNote("Secret",
		exTestBody(`<div>open</div><div><en-crypt hint="a hint">AQIDBA==</en-crypt></div><div>close</div>`),
	))
	dir, rep := exTestImport(t, data)
	if rep.Skipped["encrypted section"] != 1 {
		t.Fatalf("the encrypted section was not counted: %v", rep.Skipped)
	}
	got := exTestRead(t, dir, "Secret.md")
	if !strings.Contains(got, "open\n\nclose\n") || strings.Contains(got, "AQIDBA==") {
		t.Fatalf("the encrypted section was not left out: %q", got)
	}
}

func TestEnexBrokenMarkup(t *testing.T) {
	data := exTestExport(exTestNote("Broken",
		exTestBody(`<div><b>x</div>`),
	))
	dir, _ := exTestImport(t, data)
	if got := exTestRead(t, dir, "Broken.md"); !strings.Contains(got, "**x**") {
		t.Fatalf("broken markup was not read: %q", got)
	}
}

func TestEnexDuplicateTitles(t *testing.T) {
	data := exTestExport(
		exTestNote("Same", exTestBody("<div>first</div>")),
		exTestNote("Same", exTestBody("<div>second</div>")),
	)
	dir, _ := exTestImport(t, data)
	if got := exTestRead(t, dir, "Same.md"); !strings.Contains(got, "first") {
		t.Fatalf("the first note is not Same.md: %q", got)
	}
	if got := exTestRead(t, dir, "Same 2.md"); !strings.Contains(got, "second") {
		t.Fatalf("the second note is not Same 2.md: %q", got)
	}
}

func TestEnexNoteLinks(t *testing.T) {
	data := exTestExport(
		exTestNote("Other note", exTestBody("<div>the other one</div>")),
		exTestNote("Main", exTestBody(
			`<div>see <a href="evernote:///view/1/s1/abc/abc/">Other note</a></div>`+
				`<div>and <a href="evernote:///view/2/s1/def/def/">Gone</a></div>`,
		)),
	)
	dir, rep := exTestImport(t, data)
	got := exTestRead(t, dir, "Main.md")
	if !strings.Contains(got, "[Other note](Other%20note.md)") {
		t.Fatalf("the link to the other note is wrong: %q", got)
	}
	if !strings.Contains(got, "and Gone\n") {
		t.Fatalf("a link to a note that isn't there should be its text alone: %q", got)
	}
	if rep.Skipped["link to a note that wasn't in the export"] != 1 {
		t.Fatalf("the link to a missing note was not counted: %v", rep.Skipped)
	}
}

func TestEnexIsEnex(t *testing.T) {
	cases := []struct {
		name string
		data []byte
		want bool
	}{
		{"notes.enex", nil, true},
		{"NOTES.ENEX", nil, true},
		{"notes.zip", []byte(`<?xml version="1.0"?><en-export version="10">`), true},
		{"notes.zip", []byte("just some text"), false},
		{"notes.md", []byte("# a note"), false},
		{"", nil, false},
	}
	for _, c := range cases {
		if got := IsEnex(c.name, c.data); got != c.want {
			t.Fatalf("IsEnex(%q, %.20q) = %v, want %v", c.name, c.data, got, c.want)
		}
	}
}

func TestEnexNotXML(t *testing.T) {
	dir := t.TempDir()
	if _, _, err := ImportEnex("bad.enex", []byte("this is not an export"), dir, false); !errors.Is(err, ErrNotRecognised) {
		t.Fatalf("ImportEnex(not XML) = %v, want ErrNotRecognised", err)
	}
}

func TestEnexSamples(t *testing.T) {
	files, err := filepath.Glob("../../../samples/public/evernote/*.enex")
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Skip("no sample exports")
	}
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatalf("read %s: %v", f, err)
		}
		if !IsEnex(filepath.Base(f), data) {
			t.Fatalf("%s is not seen as an export", f)
		}
		dir, rep, err := ImportEnex(filepath.Base(f), data, t.TempDir(), false)
		if err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		if rep.Notes == 0 {
			t.Fatalf("%s brought in no notes (folder %s)", f, dir)
		}
	}
}

// TestEnexNewerMarkup covers what Evernote 10 writes: code, Mermaid and
// formula blocks, checklists as lists, a list straight inside a list, a
// picture written <en-media/> with more after it, and a hidden marker.
func TestEnexNewerMarkup(t *testing.T) {
	png := []byte("\x89PNG not really")
	sum := md5.Sum(png)
	body := `<en-note>` +
		`<div><en-media hash="` + hex.EncodeToString(sum[:]) + `" type="image/png"/></div>` +
		`<div style="--en-codeblock:true; --en-syntaxLanguage:go;"><div>func main() {</div><div>    x := 1</div><div><br/></div><div>}</div></div>` +
		`<div style="--en-mermaidblock:true;"><div>graph TD</div><div>  A --&gt; B</div></div>` +
		`<div style="--en-formulablock:true;"><div>e=mc^2</div></div>` +
		`<ul style="--en-todo:true;"><li style="--en-checked:false;"><div>Open</div></li><ul style="--en-todo:true;"><li style="--en-checked:true;"><div>Done</div></li></ul></ul>` +
		`<div><sub><span style="--en-markholder:true;"><br/></span></sub></div>` +
		`<div>end<br/></div></en-note>`
	enex := `<en-export><note><title>New</title><content><![CDATA[` + body + `]]></content>` +
		`<resource><data encoding="base64">` + base64.StdEncoding.EncodeToString(png) + `</data><mime>image/png</mime><resource-attributes><file-name>p.png</file-name></resource-attributes></resource></note></en-export>`
	dir := t.TempDir()
	final, _, err := ImportEnex("n.enex", []byte(enex), dir, true)
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(final, "New.md"))
	if err != nil {
		t.Fatal(err)
	}
	want := "![p.png](_resources/p.png)\n\n" +
		"```go\nfunc main() {\n    x := 1\n\n}\n```\n\n" +
		"```mermaid\ngraph TD\n  A --> B\n```\n\n" +
		"$$\ne=mc^2\n$$\n\n" +
		"- [ ] Open\n  - [x] Done\n\n" +
		"end\n"
	if string(b) != want {
		t.Errorf("note is\n%q\nwant\n%q", b, want)
	}
}

// FuzzEnexBody feeds broken ENML to the converter: it may write anything,
// but never panic.
func FuzzEnexBody(f *testing.F) {
	f.Add(`<en-note><div><b>x</div><ul><li>a</li><ul><li>b</li></ul></ul><table><tr><td>|</td></tr></table></en-note>`)
	f.Add(`<en-note><div style="--en-codeblock:true"><div>x</div></div><en-todo checked="true"/>y<en-media hash="00"/></en-note>`)
	f.Fuzz(func(t *testing.T, s string) {
		e := &enex{links: map[string]string{}, resNames: map[string]bool{}, skips: map[string]int{}, fsys: fstest.MapFS{}}
		e.body(s, map[string]enexFile{})
	})
}

func TestEnexCutOffSaysSo(t *testing.T) {
	whole := `<en-export><note><title>One</title><content>&lt;en-note&gt;a&lt;/en-note&gt;</content></note>`
	for name, data := range map[string]string{"cut in a note": whole + `<note><title>Two</title><content>`, "whole": whole + `</en-export>`} {
		fsys, skips, err := enexFS("x.enex", []byte(data))
		if err != nil || len(fsys) != 1 {
			t.Fatalf("%s: %v %v", name, err, fsys)
		}
		if (len(skips) > 0) != (name != "whole") {
			t.Fatalf("%s: %v", name, skips)
		}
	}
}

func TestLongEvernoteCodeBlock(t *testing.T) {
	n, err := html.Parse(strings.NewReader("<pre>" + strings.Repeat("<div>"+strings.Repeat("x", 100)+"</div>", 100000) + "a<br>b</pre>"))
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if got := codeText(n); !strings.HasSuffix(got, "x\na\nb") || len(got) != 101*100000+3 {
		t.Fatalf("%d", len(got))
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Fatal("took", d)
	}
}
