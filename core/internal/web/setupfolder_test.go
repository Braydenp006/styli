package web

import (
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestFolderSetup(t *testing.T) {
	var used []string
	picked := ""
	h := NewFolderSetup(FolderDeps{Window: "wails://wails", Suggested: "/home/ada/Styli", Missing: "/media/usb/notes", Logf: t.Logf,
		PickFolder: func() (string, error) { return picked, nil },
		Use: func(dir string) error {
			if dir == "/" {
				return errors.New("Choose another one.")
			}
			used = append(used, dir)
			return nil
		}})
	call := func(method, path, body string, want int, holds string) {
		t.Helper()
		r := httptest.NewRequest(method, "wails://wails"+path, strings.NewReader(body))
		r.Host = "wails"
		if method != "GET" {
			r.Header.Set("Content-Type", "application/json")
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want || !strings.Contains(w.Body.String(), holds) {
			t.Fatalf("%s %s %s: %d %s", method, path, body, w.Code, w.Body)
		}
	}
	call("GET", "/api/setup", "", 200, `"/media/usb/notes"`)
	call("GET", "/", "", 200, "<html")
	call("GET", "/api/notes", "", 404, "")
	if used != nil {
		t.Fatal("a folder was used before one was chosen")
	}
	call("POST", "/api/setup/folder", `{"pick":true}`, 200, `"opening":false`) // the dialog was closed
	picked = "/"
	call("POST", "/api/setup/folder", `{"pick":true}`, 400, "Choose another one.")
	picked = "/home/ada/notes"
	call("POST", "/api/setup/folder", `{"pick":true}`, 200, `"opening":true`)
	call("POST", "/api/setup/folder", `{}`, 200, `"opening":true`)
	if got := strings.Join(used, " "); got != "/home/ada/notes /home/ada/Styli" {
		t.Fatalf("used %s", got)
	}
}
