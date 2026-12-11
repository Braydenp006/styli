package web

import (
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"google.golang.org/protobuf/encoding/protodelim"

	"styli/core/internal/ink/inkpb"
	"styli/core/internal/inkdraw"
	"styli/core/internal/vault"
)

func pageLog(t *testing.T, set *inkpb.PageSet, text string) string {
	t.Helper()
	var b bytes.Buffer
	protodelim.MarshalTo(&b, &inkpb.Record{Body: &inkpb.Record_Header{Header: &inkpb.Header{Version: 1}}})
	evs := []*inkpb.Event{
		{Device: "t", Seq: 1, Kind: &inkpb.Event_PageSet{PageSet: set}},
		{Device: "t", Seq: 2, Id: []byte("a"), Kind: &inkpb.Event_TextBoxSet{TextBoxSet: &inkpb.TextBoxSet{X: 1000, Y: 1000, Width: 8000, FontSize: 600, Text: text}}},
	}
	for _, e := range evs {
		protodelim.MarshalTo(&b, &inkpb.Record{Body: &inkpb.Record_Event{Event: e}})
	}
	return b.String()
}

// notebookEnv is an atrium with a notebook of two pages, the second to the right of the first and a different size.
func notebookEnv(t *testing.T) (*tenv, string) {
	t.Helper()
	e := newEnv(t)
	e.v.SetNotebooks(true)
	vault.Settle = 0 // a file is not too fresh to be read
	dir := filepath.Join(e.root, "Maths", "N.ink")
	must(0, os.MkdirAll(dir, 0o755))
	write := func(name, content string) { must(0, os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644)) }
	write("page-001.stylog", pageLog(t, &inkpb.PageSet{Width: 21000, Height: 29700}, "First <page> & more"))
	write("page-002.stylog", pageLog(t, &inkpb.PageSet{Width: 29700, Height: 21000, Col: 1}, "Second page"))
	write("note.json", `{"title":"N","kind":"ink","made":1}`)
	write("conflict-page-001-0123456789abcdef.stylog", pageLog(t, &inkpb.PageSet{Width: 1000, Height: 1000}, "a copy"))
	must(0, os.MkdirAll(filepath.Join(dir, ".deleted"), 0o755))
	var id string
	e.v.Rescan()
	gs := must(e.v.List())
	for _, g := range gs {
		if g.Dir != "" {
			id = g.ID
		}
	}
	if id == "" {
		t.Fatal("no notebook found")
	}
	return e, id
}

func TestNotebookPagesAndPicture(t *testing.T) {
	e, id := notebookEnv(t)
	var note struct {
		Notebook, HasNote bool
		Files             []struct{ Name string }
	}
	_, b := e.req(t, "GET", "/api/notes/"+id, nil)
	json.Unmarshal(b, &note)
	if !note.Notebook || note.HasNote {
		t.Fatalf("%s", b)
	}
	// The list says it is a notebook, so the web draws its pages and does not call it "File only".
	must(0, e.st.Reindex(e.v))
	if _, b := e.req(t, "GET", "/api/notes", nil); !strings.Contains(string(b), `"notebook":true`) {
		t.Fatalf("%s", b)
	}
	var list struct {
		Pages []nbPageDTO
		Pdf   int
		Cover int
	}
	resp, b := e.req(t, "GET", "/api/notes/"+id+"/pages", nil)
	if resp.StatusCode != 200 || json.Unmarshal(b, &list) != nil || len(list.Pages) != 2 || list.Pdf != -1 || list.Cover != -1 {
		t.Fatalf("%d %s", resp.StatusCode, b)
	}
	if p := list.Pages[0]; p.Name != "page-001.stylog" || p.Width != 21000 || p.Height != 29700 {
		t.Fatalf("%+v", p)
	}
	if p := list.Pages[1]; p.Name != "page-002.stylog" || p.Width != 29700 {
		t.Fatalf("%+v", p)
	}
	resp, b = e.req(t, "GET", "/api/notes/"+id+"/pages/"+itoa(list.Pages[0].Index), nil)
	if resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "image/svg+xml" || !strings.Contains(resp.Header.Get("Content-Security-Policy"), "sandbox") {
		t.Fatalf("%d %v", resp.StatusCode, resp.Header)
	}
	if s := string(b); !strings.HasPrefix(s, "<svg") || !strings.Contains(s, "First &lt;page&gt; &amp; more") || strings.Contains(s, "<page>") {
		t.Fatalf("the text is not safe in the picture: %s", s)
	}
	// Asked again with the tag it gave, it says nothing changed; dark is another picture.
	tag := resp.Header.Get("ETag")
	if r, _ := e.req(t, "GET", "/api/notes/"+id+"/pages/"+itoa(list.Pages[0].Index), nil, "If-None-Match", tag); r.StatusCode != http.StatusNotModified {
		t.Fatal(r.StatusCode)
	}
	if r, dark := e.req(t, "GET", "/api/notes/"+id+"/pages/"+itoa(list.Pages[0].Index)+"?dark=1", nil, "If-None-Match", tag); r.StatusCode != 200 || !strings.Contains(string(dark), "#1c1c1e") {
		t.Fatal(r.StatusCode)
	}
}

func itoa(n int) string { return string(must(json.Marshal(n))) }

func TestNotebookExportAsPDF(t *testing.T) {
	e, id := notebookEnv(t)
	resp, b := e.req(t, "GET", "/api/notes/"+id+"/export.pdf", nil)
	if resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "application/pdf" || !strings.Contains(resp.Header.Get("Content-Disposition"), `filename=N.pdf`) {
		t.Fatalf("%d %v", resp.StatusCode, resp.Header)
	}
	if !bytes.HasPrefix(b, []byte("%PDF-")) || bytes.Count(b, []byte("/Type /Page ")) != 2 {
		t.Fatal("not a PDF of two pages")
	}
	// Each page keeps its own size: A4 portrait, then landscape (in points).
	if !bytes.Contains(b, []byte("/MediaBox [0 0 595.28 841.89]")) || !bytes.Contains(b, []byte("/MediaBox [0 0 841.89 595.28]")) {
		t.Fatal("the sizes are not kept")
	}
}

// Only the pages chosen go into the PDF, in the notebook's order whatever order they were listed in.
func TestNotebookExportOfChosenPages(t *testing.T) {
	e, id := notebookEnv(t)
	var list struct{ Pages []nbPageDTO }
	_, b := e.req(t, "GET", "/api/notes/"+id+"/pages", nil)
	json.Unmarshal(b, &list)
	if len(list.Pages) != 2 {
		t.Fatalf("%d pages", len(list.Pages))
	}
	first, second := itoa(list.Pages[0].Index), itoa(list.Pages[1].Index)
	resp, b := e.req(t, "GET", "/api/notes/"+id+"/export.pdf?pages="+second, nil)
	if resp.StatusCode != 200 || bytes.Count(b, []byte("/Type /Page ")) != 1 || !bytes.Contains(b, []byte("/MediaBox [0 0 841.89 595.28]")) || bytes.Contains(b, []byte("/MediaBox [0 0 595.28 841.89]")) {
		t.Fatalf("%d: not just the second (landscape) page", resp.StatusCode)
	}
	_, b = e.req(t, "GET", "/api/notes/"+id+"/export.pdf?pages="+second+","+first, nil)
	if bytes.Count(b, []byte("/Type /Page ")) != 2 || bytes.Index(b, []byte("595.28 841.89]")) > bytes.Index(b, []byte("841.89 595.28]")) {
		t.Fatal("both pages, in the notebook's order")
	}
	// A page that is not in the notebook, an empty list or a list that is not numbers exports nothing.
	for _, q := range []string{"99", first + ",99", "", "a", first + ",,"} {
		if r, b := e.req(t, "GET", "/api/notes/"+id+"/export.pdf?pages="+q, nil); r.StatusCode != 422 || !strings.Contains(string(b), "Choose the pages again") {
			t.Errorf("pages=%q: %d %s", q, r.StatusCode, b)
		}
	}
}

func TestNotebookRoutesRefuseWhatIsNotANotebookPage(t *testing.T) {
	e, id := notebookEnv(t)
	var list struct{ Pages []nbPageDTO }
	_, b := e.req(t, "GET", "/api/notes/"+id+"/pages", nil)
	json.Unmarshal(b, &list)
	for _, p := range []string{"/api/notes/" + id + "/pages/99", "/api/notes/" + id + "/pages/-1", "/api/notes/" + id + "/pages/x", "/api/notes/nope/pages", "/api/notes/nope/export.pdf"} {
		if r, _ := e.req(t, "GET", p, nil); r.StatusCode != 404 {
			t.Errorf("%s: %d", p, r.StatusCode)
		}
	}
	// A Markdown note is not a notebook.
	_, b = e.req(t, "POST", "/api/notes", map[string]string{"path": "a.md", "text": "# a"})
	var made struct{ ID string }
	json.Unmarshal(b, &made)
	for _, p := range []string{"/pages", "/export.pdf"} {
		if r, _ := e.req(t, "GET", "/api/notes/"+made.ID+p, nil); r.StatusCode != 404 {
			t.Errorf("%s: %d", p, r.StatusCode)
		}
	}
	// A page that cannot be read stops the export and says which; it is still listed, with a reason.
	must(0, os.WriteFile(filepath.Join(e.root, "Maths", "N.ink", "page-003.stylog"), []byte("not a log"), 0o644))
	e.v.Rescan()
	if r, b := e.req(t, "GET", "/api/notes/"+id+"/export.pdf", nil); r.StatusCode != 422 || !strings.Contains(string(b), "page-003") {
		t.Fatalf("%d %s", r.StatusCode, b)
	}
	_, b = e.req(t, "GET", "/api/notes/"+id+"/pages", nil)
	if !strings.Contains(string(b), `"error"`) {
		t.Fatalf("%s", b)
	}
}

func TestSettleANotebookFromTheWeb(t *testing.T) {
	e, id := notebookEnv(t)
	must(0, e.v.SetConflict(id, true))
	var list struct {
		Conflicts []conflictDTO
	}
	_, b := e.req(t, "GET", "/api/conflicts", nil)
	if json.Unmarshal(b, &list) != nil || len(list.Conflicts) != 1 || !list.Conflicts[0].Notebook || len(list.Conflicts[0].Clashes) != 1 {
		t.Fatalf("%s", b)
	}
	c := list.Conflicts[0].Clashes[0]
	if c.Page != "page-001.stylog" || c.PageIndex < 0 || !c.CanMerge || c.Deleted || c.Cover {
		t.Fatalf("%+v", c)
	}
	req := map[string]string{"copy": c.Copy, "copy_version": c.CopyVersion, "page": c.Page, "page_version": c.PageVersion}
	q := "?copy=" + c.Copy + "&copy_version=" + c.CopyVersion + "&page=" + c.Page + "&page_version=" + c.PageVersion
	// The copy and the preview are drawn like any page.
	if r, b := e.req(t, "GET", "/api/notes/"+id+"/pages/"+itoa(c.CopyIndex), nil); r.StatusCode != 200 || !strings.Contains(string(b), "a copy") {
		t.Fatal(r.StatusCode)
	}
	if r, b := e.req(t, "GET", "/api/notes/"+id+"/clash/merged"+q, nil); r.StatusCode != 422 && (r.StatusCode != 200 || !strings.HasPrefix(string(b), "<svg")) {
		t.Fatal(r.StatusCode, string(b))
	}
	// A choice that is not one, and one for what is not there now, change nothing.
	req["choice"] = "keep"
	if r, _ := e.req(t, "POST", "/api/notes/"+id+"/clash/settle", req); r.StatusCode != 400 {
		t.Fatal(r.StatusCode)
	}
	stale := map[string]string{"copy": c.Copy, "copy_version": c.PageVersion, "page": c.Page, "page_version": c.PageVersion, "choice": "atrium"}
	if r, _ := e.req(t, "POST", "/api/notes/"+id+"/clash/settle", stale); r.StatusCode != 409 {
		t.Fatal(r.StatusCode)
	}
	if _, err := os.Stat(filepath.Join(e.root, "Maths", "N.ink", c.Copy)); err != nil {
		t.Fatal("changed by a refused choice")
	}
	req["choice"] = "both"
	r, b := e.req(t, "POST", "/api/notes/"+id+"/clash/settle", req)
	var done struct {
		Clashes  []clashDTO
		Conflict bool
	}
	if r.StatusCode != 200 || json.Unmarshal(b, &done) != nil || len(done.Clashes) != 0 || done.Conflict {
		t.Fatalf("%d %s", r.StatusCode, b)
	}
	if _, err := os.Stat(filepath.Join(e.root, "Maths", "N.ink", ".deleted", c.Copy)); err != nil {
		t.Fatal("the copy was not put aside")
	}
	if r, _ := e.req(t, "POST", "/api/notes/"+id+"/clash/settle", req); r.StatusCode != 409 {
		t.Fatal("settled twice", r.StatusCode)
	}
	_, b = e.req(t, "GET", "/api/conflicts", nil)
	if strings.Contains(string(b), id) {
		t.Fatalf("still listed: %s", b)
	}
}

func originalPDF(text string) []byte {
	p := inkdraw.NewPDF()
	p.BeginPage(0, 0, 21000, 29700, inkdraw.ARGB(0xFFFFFFFF))
	p.Text(3000, 5000, text, 900, inkdraw.ARGB(0xFF000000), false, 0)
	p.EndPage()
	return p.Bytes()
}

func pdfText(t *testing.T, b []byte) string {
	t.Helper()
	f := filepath.Join(t.TempDir(), "x.pdf")
	must(0, os.WriteFile(f, b, 0o644))
	out, err := exec.Command("pdftotext", f, "-").Output()
	if err != nil {
		t.Skip("no pdftotext here")
	}
	return string(out)
}

// An imported PDF's page goes under the ink in the export; one that cannot be used is said to be missing, on the page.
func TestExportPutsTheOriginalPDFUnderTheInk(t *testing.T) {
	for _, good := range []bool{true, false} {
		e := newEnv(t)
		e.v.SetNotebooks(true)
		vault.Settle = 0
		dir := filepath.Join(e.root, "Slides.ink")
		must(0, os.MkdirAll(dir, 0o755))
		must(0, os.WriteFile(filepath.Join(dir, "page-001.stylog"), []byte(pageLog(t, &inkpb.PageSet{Width: 21000, Height: 29700, PdfPage: 1}, "Handwritten over it")), 0o644))
		pdf := originalPDF("ORIGINAL SLIDE")
		if !good {
			pdf = []byte("this is not a pdf")
		}
		must(0, os.WriteFile(filepath.Join(dir, "source.pdf"), pdf, 0o644))
		e.v.Rescan()
		var id string
		for _, g := range must(e.v.List()) {
			id = g.ID
		}
		var list struct{ Pages []nbPageDTO }
		_, b := e.req(t, "GET", "/api/notes/"+id+"/pages", nil)
		json.Unmarshal(b, &list)
		if len(list.Pages) != 1 || list.Pages[0].PdfPage != 1 || list.Pages[0].Source < 0 {
			t.Fatalf("%s", b)
		}
		if _, svg := e.req(t, "GET", "/api/notes/"+id+"/pages/"+itoa(list.Pages[0].Index)+"?behind=1", nil); strings.Contains(string(svg), "is not shown here") || strings.Contains(string(svg), `fill="#ffffff"`) {
			t.Fatal("the picture to go over the PDF has its own paper or says it is missing")
		}
		resp, b := e.req(t, "GET", "/api/notes/"+id+"/export.pdf", nil)
		if resp.StatusCode != 200 {
			t.Fatalf("%d %s", resp.StatusCode, b)
		}
		txt := pdfText(t, b)
		if !strings.Contains(txt, "Handwritten over it") || strings.Contains(txt, "ORIGINAL SLIDE") != good || strings.Contains(txt, "is not shown here yet") == good {
			t.Fatalf("good=%v: %q", good, txt)
		}
	}
}

// A page list keeps page sizes by version: listing again reads no logs, and a changed page is read afresh.
func TestPageListRemembersSizesUntilAPageChanges(t *testing.T) {
	e, id := notebookEnv(t)
	list := func() []nbPageDTO {
		var l struct{ Pages []nbPageDTO }
		_, b := e.req(t, "GET", "/api/notes/"+id+"/pages", nil)
		must(0, json.Unmarshal(b, &l))
		return l.Pages
	}
	first := list()
	if again := list(); len(again) != 2 || again[1].Width != first[1].Width {
		t.Fatalf("%+v", again)
	}
	dir := filepath.Join(e.root, "Maths", "N.ink")
	must(0, os.WriteFile(filepath.Join(dir, "page-002.stylog"), []byte(pageLog(t, &inkpb.PageSet{Width: 10000, Height: 10000, Col: 1}, "Second page")), 0o644))
	e.v.Rescan()
	if p := list(); len(p) != 2 || p[1].Width != 10000 || p[1].Version == first[1].Version {
		t.Fatalf("the changed page kept its old size: %+v", p)
	}
}

// A page over a PDF names the PDF's version, and a new PDF gives a new one, so the web UI can tell when a thumbnail it
// kept of that PDF page is out of date.
func TestPagesNameTheirPDFsVersion(t *testing.T) {
	e := newEnv(t)
	e.v.SetNotebooks(true)
	vault.Settle = 0
	dir := filepath.Join(e.root, "Slides.ink")
	must(0, os.MkdirAll(dir, 0o755))
	must(0, os.WriteFile(filepath.Join(dir, "page-001.stylog"), []byte(pageLog(t, &inkpb.PageSet{Width: 21000, Height: 29700, PdfPage: 1}, "Handwritten over it")), 0o644))
	sourceVersion := func(pdf []byte) string {
		t.Helper()
		must(0, os.WriteFile(filepath.Join(dir, "source.pdf"), pdf, 0o644))
		e.v.Rescan()
		var id string
		for _, g := range must(e.v.List()) {
			id = g.ID
		}
		var list struct{ Pages []nbPageDTO }
		_, b := e.req(t, "GET", "/api/notes/"+id+"/pages", nil)
		json.Unmarshal(b, &list)
		if len(list.Pages) != 1 || list.Pages[0].SourceVersion == "" || list.Pages[0].SourceVersion == list.Pages[0].Version {
			t.Fatalf("%s", b)
		}
		return list.Pages[0].SourceVersion
	}
	first := sourceVersion(originalPDF("FIRST SLIDE"))
	if again := sourceVersion(originalPDF("FIRST SLIDE")); again != first {
		t.Fatalf("the same PDF got a new version: %q then %q", first, again)
	}
	if second := sourceVersion(originalPDF("SECOND SLIDE")); second == first {
		t.Fatal("a new PDF kept the old version")
	}
}
