package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"styli/core/internal/devices"
	"styli/core/internal/handover"
)

var studyPC, tablet = strings.Repeat("a", 64), strings.Repeat("b", 64)

// The atrium's side of a move: only a device that said it can be an atrium is
// offered, the page turns read-only while it moves, and the move can be
// stopped until it is signed.
func TestChangeAtrium(t *testing.T) {
	hs := must(handover.Open(t.TempDir()))
	var devs *devices.List
	e := newEnvDeps(t, nil, func(d *Deps) {
		devs = must(devices.Open(d.Vault.Root()))
		must(0, devs.Add(studyPC, "Study PC"))
		must(0, devs.Add(tablet, "Tablet"))
		d.Devices, d.Handover = devs, hs
	})
	hs.CanHost(studyPC)

	m := e.call(t, "GET", "/api/handover", nil, 200)
	hosts := m["hosts"].([]any)
	if m["role"] != "atrium" || m["phase"] != "" || len(hosts) != 1 || hosts[0].(map[string]any)["name"] != "Study PC" {
		t.Fatalf("before: %v", m)
	}
	e.call(t, "POST", "/api/handover", map[string]any{"to": tablet}, 400) // the tablet can't be an atrium
	m = e.call(t, "POST", "/api/handover", map[string]any{"to": studyPC}, 200)
	if m["phase"] != handover.Moving || m["to_name"] != "Study PC" {
		t.Fatalf("moving: %v", m)
	}
	e.call(t, "POST", "/api/handover", map[string]any{"to": studyPC}, 409)

	// Nothing in the vault changes while it moves; reading still works.
	e.call(t, "POST", "/api/notes", map[string]any{"path": "New.md", "text": "x"}, 409)
	e.call(t, "GET", "/api/folders", nil, 200)

	m = e.call(t, "POST", "/api/handover/cancel", nil, 200)
	if m["phase"] != "" {
		t.Fatalf("stopped: %v", m)
	}
	e.call(t, "POST", "/api/notes", map[string]any{"path": "New.md", "text": "x"}, 201)
}

// A device asks for the atrium's move only on a desktop computer.
func TestRecoverHereIsOnlyOffered(t *testing.T) {
	e := newEnv(t)
	e.call(t, "POST", "/api/sync/recover-here", nil, 404)
	asked := 0
	e = newEnvDeps(t, nil, func(d *Deps) { d.RecoverHere = func() error { asked++; return nil } })
	e.call(t, "POST", "/api/sync/recover-here", nil, 204)
	if asked != 1 {
		t.Fatalf("asked %d times", asked)
	}
}

// On the computer the atrium moves to, only its own window answers, and only for the move it was shown.
func TestTheWindowAnswersAMoveHere(t *testing.T) {
	c := &handover.Copier{Dir: t.TempDir()}
	i := handover.Info{Phase: handover.Moving, Since: time.Now().UTC(), From: "Home server"}
	c.Asked("a", i)
	answer := func(d Deps, origin string, since time.Time) int {
		b, _ := json.Marshal(map[string]any{"yes": true, "since": since})
		r := httptest.NewRequest(http.MethodPost, origin+"/api/handover/answer", strings.NewReader(string(b)))
		r.Header.Set("Origin", origin)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		New(d).ServeHTTP(w, r)
		return w.Code
	}
	if code := answer(Deps{Addr: "127.0.0.1:7878", HandoverCopy: c}, "http://127.0.0.1:7878", i.Since); code != 404 && code != 405 {
		t.Fatalf("a browser answered: %d", code)
	}
	win := Deps{Window: "wails://wails", HandoverCopy: c}
	if code := answer(win, "wails://wails", i.Since.Add(-time.Hour)); code != 409 || c.Asked("a", i) {
		t.Fatalf("an answer to an older move: %d", code)
	}
	if code := answer(win, "wails://wails", i.Since); code != 200 || !c.Asked("a", i) {
		t.Fatalf("the window's yes: %d", code)
	}
}
