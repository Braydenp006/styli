package web

import (
	"encoding/json"
	"testing"
)

// newWindowEnv is the desktop app's own handler on an atrium (one with a
// browser list), reached as the window reaches it. httptest serves it only so
// the test can send requests; the app never gives it to a listener.
func newWindowEnv(t *testing.T, origin string) *tenv {
	t.Helper()
	e := newEnvDeps(t, nil, func(d *Deps) { d.Window = origin })
	e.cookie = "" // the window has no session
	return e
}

func TestTheWindowNeedsNoSignInButOnlyItsOwnOrigin(t *testing.T) {
	for _, c := range []struct{ origin, host string }{
		{"wails://wails", "wails"},                    // Linux and macOS
		{"http://wails.localhost", "wails.localhost"}, // Windows
	} {
		e := newWindowEnv(t, c.origin)
		n := 0
		post := func(hdr ...string) int {
			n++
			resp, _ := e.req(t, "POST", "/api/notes", map[string]string{"path": "w" + string(rune('a'+n)) + ".md", "text": "x"}, append([]string{"Host", c.host}, hdr...)...)
			return resp.StatusCode
		}
		if resp, b := e.req(t, "GET", "/api/folders", nil, "Host", c.host); resp.StatusCode != 200 {
			t.Fatalf("%s: GET with no session: %d %s", c.origin, resp.StatusCode, b)
		}
		for name, want := range map[string]struct {
			hdr  []string
			code int
		}{
			"own origin":       {[]string{"Origin", c.origin, "Sec-Fetch-Site", "same-origin"}, 201},
			"no origin":        {nil, 201},
			"loopback origin":  {[]string{"Origin", "http://127.0.0.1:7878"}, 403},
			"other scheme":     {[]string{"Origin", "https://" + c.host}, 403},
			"foreign origin":   {[]string{"Origin", "https://evil.example.com"}, 403},
			"null origin":      {[]string{"Origin", "null"}, 403},
			"cross-site fetch": {[]string{"Sec-Fetch-Site", "cross-site"}, 403},
		} {
			if got := post(want.hdr...); got != want.code {
				t.Errorf("%s, %s: %d, want %d", c.origin, name, got, want.code)
			}
		}
		// Nothing but the window's host: not loopback, not the address the
		// listener would have, so the handler is useless on a port.
		for _, h := range []string{e.host, "localhost:" + e.host[len("127.0.0.1:"):], "evil.example.com", "wails:80", "x" + c.host} {
			if resp, _ := e.req(t, "GET", "/api/folders", nil, "Host", h); resp.StatusCode != 403 {
				t.Errorf("%s: Host %q: %d, want 403", c.origin, h, resp.StatusCode)
			}
		}
	}
}

func TestTheWindowIsNotABrowser(t *testing.T) {
	e := newWindowEnv(t, "wails://wails")
	resp, b := e.req(t, "GET", "/api/session", nil, "Host", "wails")
	var got map[string]any
	if resp.StatusCode != 200 || json.Unmarshal(b, &got) != nil || got["window"] != true {
		t.Fatalf("session: %d %s, want the window", resp.StatusCode, b)
	}
	// With no network name, a sign-in link would point at the window itself.
	if resp, b := e.req(t, "POST", "/api/browsers/links", map[string]any{}, "Host", "wails"); resp.StatusCode != 409 {
		t.Fatalf("browser link from the window: %d %s, want 409", resp.StatusCode, b)
	}
}

func TestTheUsualHandlerRefusesTheWindowsOrigin(t *testing.T) {
	e := newEnv(t)
	if resp, _ := e.req(t, "GET", "/api/folders", nil, "Host", "wails"); resp.StatusCode != 403 {
		t.Fatalf("Host wails on the listener's handler: %d, want 403", resp.StatusCode)
	}
	if resp, _ := e.req(t, "GET", "/api/folders", nil, "Cookie", ""); resp.StatusCode != 401 {
		t.Fatalf("no session on the listener's handler: %d, want 401", resp.StatusCode)
	}
}

func TestTheWindowOpensWebAndMailLinksOnly(t *testing.T) {
	var opened []string
	e := newEnvDeps(t, nil, func(d *Deps) {
		d.Window = "wails://wails"
		d.OpenURL = func(u string) { opened = append(opened, u) }
	})
	e.cookie = ""
	for link, want := range map[string]int{
		"https://example.com/a?b=c":                   204,
		"http://example.com":                          204,
		"mailto:someone@example.com":                  204,
		"file:///etc/passwd":                          400,
		"javascript:alert(1)":                         400,
		"https://":                                    400,
		"smb://server/share":                          400,
		"/relative/path":                              400,
		"https://e.com/" + string(make([]byte, 5000)): 400,
	} {
		if resp, b := e.req(t, "POST", "/api/open-link", map[string]string{"url": link}, "Host", "wails"); resp.StatusCode != want {
			t.Errorf("%.40q: %d %s, want %d", link, resp.StatusCode, b, want)
		}
	}
	if len(opened) != 3 {
		t.Errorf("opened %q, want the three good links", opened)
	}
	// Not on the listener's handler, even signed in.
	if resp, _ := newEnv(t).req(t, "POST", "/api/open-link", map[string]string{"url": "https://example.com"}); resp.StatusCode != 404 && resp.StatusCode != 405 {
		t.Errorf("open-link on the listener's handler: %d, want none", resp.StatusCode)
	}
}

// The atrium's own window sets its web password, though it is no browser; a
// wrong current one is refused as anywhere else.
func TestTheWindowSetsTheAtriumsPassword(t *testing.T) {
	e := newWindowEnv(t, "wails://wails")
	if resp, b := e.req(t, "POST", "/api/password", map[string]string{"new": "correct horse"}, "Host", "wails"); resp.StatusCode != 200 {
		t.Fatalf("set: %d %s", resp.StatusCode, b)
	}
	if !e.br.HasPassword() {
		t.Fatal("no password set")
	}
	if resp, _ := e.req(t, "POST", "/api/password", map[string]string{"current": "wrong one!", "new": "another one"}, "Host", "wails"); resp.StatusCode == 200 {
		t.Fatal("changed with a wrong current password")
	}
	if resp, b := e.req(t, "POST", "/api/password", map[string]string{"current": "correct horse", "new": ""}, "Host", "wails"); resp.StatusCode != 200 || e.br.HasPassword() {
		t.Fatalf("remove: %d %s", resp.StatusCode, b)
	}
}

// A browser may change this device's settings, but not the programs and files
// it runs for transcription: those come only from its own window. Otherwise a
// signed-in browser could set whisper-cli to /bin/sh and the model to a note.
func TestOnlyTheWindowChoosesSpeechPrograms(t *testing.T) {
	sh := "/bin/sh"
	e := newEnv(t)
	e.call(t, "PUT", "/api/settings/device", map[string]any{"name": "Laptop", "whisper_path": sh, "speech_model": sh}, 200)
	if d := e.set.Device(); d.WhisperPath != "" || d.SpeechModel != "" || d.Name != "Laptop" {
		t.Fatalf("browser change: whisper %q, model %q, name %q", d.WhisperPath, d.SpeechModel, d.Name)
	}
	w := newWindowEnv(t, "wails://wails")
	w.window(t, "PUT", "/api/settings/device", map[string]any{"whisper_path": sh}, 200)
	if got := w.set.Device().WhisperPath; got != sh {
		t.Fatalf("window change: whisper %q, want %q", got, sh)
	}
}
