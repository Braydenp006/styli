package web

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"styli/core/internal/vault"
)

func TestImportSamsungNote(t *testing.T) {
	e := newEnv(t)
	e.v.SetNotebooks(true)
	vault.Settle = 0
	data := must(os.ReadFile(filepath.Join("..", "importer", "testdata", "samsung-text.sdocx")))
	body := map[string]any{"name": "Lecture 3_251009_012211.sdocx", "data": data}
	got := e.call(t, "POST", "/api/import", body, 201)
	notes := got["notes"].([]any)
	if len(notes) != 1 {
		t.Fatalf("want one note, got %v", got)
	}
	n := notes[0].(map[string]any)
	if n["title"] != "Lecture 3" || n["id"] == "" || n["id"] == nil {
		t.Fatalf("note %v", n)
	}
	if _, err := os.Stat(filepath.Join(e.root, "Imported", "Lecture 3.ink", "note.json")); err != nil {
		t.Fatal("the notebook should be in the Imported folder")
	}
	// It opens like any notebook.
	pages := e.call(t, "GET", "/api/notes/"+n["id"].(string)+"/pages", nil, 200)
	if len(pages["pages"].([]any)) != 1 {
		t.Errorf("pages %v", pages)
	}
	// Bringing it in again keeps both.
	again := e.call(t, "POST", "/api/import", body, 201)["notes"].([]any)[0].(map[string]any)
	if again["title"] != "Lecture 3 2" || again["id"] == n["id"] {
		t.Errorf("a second import should be a second note, got %v", again)
	}
}

func TestImportRefusals(t *testing.T) {
	e := newEnv(t)
	e.v.SetNotebooks(true)
	for _, c := range []struct {
		name string
		data []byte
		code string
	}{
		{"Physics.goodnotes", []byte("x"), "goodnotes"},
		{"notes.txt", []byte("hello"), "not_recognised"},
	} {
		resp, b := e.req(t, "POST", "/api/import", map[string]any{"name": c.name, "data": c.data})
		if resp.StatusCode != 422 || !strings.Contains(string(b), c.code) {
			t.Errorf("%s: %d %s", c.name, resp.StatusCode, b)
		}
	}
	if resp, _ := e.req(t, "POST", "/api/import", `{"name":"a.note","data":"not base64!"}`); resp.StatusCode != 400 {
		t.Errorf("bad data: %d", resp.StatusCode)
	}
	if entries, _ := os.ReadDir(filepath.Join(e.root, "Imported")); len(entries) != 0 {
		t.Errorf("a refused import should write nothing, got %d entries", len(entries))
	}
}

func TestImportFolderRoutesAreWindowOnly(t *testing.T) {
	e := newEnv(t) // the network handler, as a browser reaches it
	for _, c := range []struct{ method, path string }{
		{"GET", "/api/import/scan"}, {"POST", "/api/import/detect"}, {"POST", "/api/import/folder"},
	} {
		if resp, _ := e.req(t, c.method, c.path, map[string]string{"path": "/"}); resp.StatusCode != 404 && resp.StatusCode != 405 {
			t.Errorf("%s %s reachable from a browser: %d", c.method, c.path, resp.StatusCode)
		}
	}
}

func TestImportFolderInTheWindow(t *testing.T) {
	e := newWindowEnv(t, "wails://wails")
	vault.Settle = 0
	src := filepath.Join(t.TempDir(), "Uni")
	for rel, body := range map[string]string{".obsidian/a.json": "{}", "a.md": "[[b]]", "sub/b.md": "b"} {
		p := filepath.Join(src, filepath.FromSlash(rel))
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(body), 0o644)
	}
	win := func(path string, body any, want int) map[string]any {
		resp, b := e.req(t, "POST", path, body, "Host", "wails")
		var m map[string]any
		if resp.StatusCode != want || json.Unmarshal(b, &m) != nil {
			t.Fatalf("%s: %d %s", path, resp.StatusCode, b)
		}
		return m
	}
	found := win("/api/import/detect", map[string]string{"path": src}, 200)["found"].([]any)
	if len(found) != 1 || found[0].(map[string]any)["app"] != "obsidian" {
		t.Fatalf("found %v", found)
	}
	got := win("/api/import/folder", map[string]string{"path": src}, 201)
	if got["folder"] != "Imported/Uni" || got["md_notes"].(float64) != 2 {
		t.Fatalf("import %v", got)
	}
	if b, _ := os.ReadFile(filepath.Join(e.root, "Imported", "Uni", "a.md")); string(b) != "[b](sub/b.md)" {
		t.Errorf("a.md: %q", b)
	}
	// The notes folder itself is refused.
	if resp, _ := e.req(t, "POST", "/api/import/folder", map[string]string{"path": e.root}, "Host", "wails"); resp.StatusCode != 422 {
		t.Errorf("notes folder: %d", resp.StatusCode)
	}
	if resp, _ := e.req(t, "POST", "/api/import/folder", map[string]string{"path": "relative/path"}, "Host", "wails"); resp.StatusCode != 400 {
		t.Errorf("relative path: %d", resp.StatusCode)
	}
}

func TestImportZippedVault(t *testing.T) {
	e := newEnv(t)
	vault.Settle = 0
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for n, b := range map[string]string{"Vault/a.md": "[[b]]", "Vault/b.md": "b"} {
		w, _ := zw.Create(n)
		w.Write([]byte(b))
	}
	zw.Close()
	got := e.call(t, "POST", "/api/import", map[string]any{"name": "Vault.zip", "data": buf.Bytes()}, 201)
	if got["folder"] != "Imported/Vault" || got["md_notes"].(float64) != 2 {
		t.Fatalf("import %v", got)
	}
}

func TestImportEvernote(t *testing.T) {
	e := newEnv(t)
	vault.Settle = 0
	enex := `<?xml version="1.0" encoding="UTF-8"?><en-export><note><title>Shopping</title><content><![CDATA[<en-note><div>milk</div></en-note>]]></content></note></en-export>`
	got := e.call(t, "POST", "/api/import", map[string]any{"name": "Home.enex", "data": []byte(enex)}, 201)
	if got["folder"] != "Imported/Home" || got["md_notes"].(float64) != 1 {
		t.Fatalf("import %v", got)
	}
}

// TestImportPDF: a PDF brought in becomes a notebook with its handwriting
// editable, both PDFs served.
func TestImportPDF(t *testing.T) {
	e := newEnv(t)
	e.v.SetNotebooks(true)
	vault.Settle = 0
	data := must(os.ReadFile(filepath.Join("..", "importer", "testdata", "handwriting.pdf")))
	got := e.call(t, "POST", "/api/import", map[string]any{"name": "Lecture 3.pdf", "data": data}, 201)
	n := got["notes"].([]any)[0].(map[string]any)
	if n["title"] != "Lecture 3" {
		t.Fatalf("note %v", n)
	}
	for _, f := range []string{"source.pdf", "source-2.pdf"} {
		if _, err := os.Stat(filepath.Join(e.root, "Imported", "Lecture 3.ink", f)); err != nil {
			t.Error(err)
		}
	}
	pages := e.call(t, "GET", "/api/notes/"+n["id"].(string)+"/pages", nil, 200)
	if len(pages["pages"].([]any)) != 1 {
		t.Errorf("pages %v", pages)
	}
}
