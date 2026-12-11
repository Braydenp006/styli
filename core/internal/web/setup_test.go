package web

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"styli/core/internal/devicekey"
	"styli/core/internal/discovery"
	"styli/core/internal/pairing"
	"styli/core/internal/settings"
)

var testRow = []pairing.Symbol{{Char: "🏺", Name: "amphora"}, {Char: "🦅", Name: "eagle"}}

// setupEnv is the first-run handler with a pretend atrium: join compares the
// emoji and then returns what result says.
type setupEnv struct {
	h      http.Handler
	set    *settings.Store
	config string
	mu     sync.Mutex
	done   []string
	joins  int
	result func(matched bool) (string, error)
}

func newSetupEnv(t *testing.T) *setupEnv {
	t.Helper()
	e := &setupEnv{config: t.TempDir()}
	e.set = must(settings.Open(t.TempDir(), e.config))
	e.result = func(matched bool) (string, error) {
		if !matched {
			return "", pairing.ErrCancelled
		}
		return testAtriumID, nil
	}
	e.h = NewSetup(SetupDeps{Window: "wails://wails", Settings: e.set, ConfigDir: e.config, Logf: t.Logf,
		Done: func(role string) { e.mu.Lock(); e.done = append(e.done, role); e.mu.Unlock() },
		Browse: func(context.Context, time.Duration) ([]discovery.Found, error) {
			return []discovery.Found{{ID: "x", Name: "styli-ab12cd34", Addrs: []string{"192.168.2.10:7879"}}}, nil
		},
		Join: func(ctx context.Context, addr string, key *devicekey.Key, words, name string, compare func([]pairing.Symbol) bool) (string, error) {
			e.mu.Lock()
			e.joins++
			e.mu.Unlock()
			return e.result(compare(testRow))
		}})
	return e
}

func (e *setupEnv) call(t *testing.T, method, path string, body any, hdr ...string) (int, map[string]any) {
	t.Helper()
	var b []byte
	if body != nil {
		b = must(json.Marshal(body))
	}
	r := httptest.NewRequest(method, "wails://wails"+path, bytes.NewReader(b))
	r.Host = "wails"
	if method != "GET" {
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", "wails://wails")
	}
	for i := 0; i+1 < len(hdr); i += 2 {
		if hdr[i] == "Host" {
			r.Host = hdr[i+1]
		} else {
			r.Header.Set(hdr[i], hdr[i+1])
		}
	}
	w := httptest.NewRecorder()
	e.h.ServeHTTP(w, r)
	var m map[string]any
	json.Unmarshal(w.Body.Bytes(), &m)
	return w.Code, m
}

// waitFor polls the screen's state until the pairing reaches state.
func (e *setupEnv) waitFor(t *testing.T, state string) map[string]any {
	t.Helper()
	for range 200 {
		_, m := e.call(t, "GET", "/api/setup", nil)
		if j, _ := m["join"].(map[string]any); j != nil && j["state"] == state {
			return j
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("the pairing never reached %q", state)
	return nil
}

func (e *setupEnv) roles() []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return slices.Clone(e.done)
}

const goodWords = "amphora legion stylus fig"

// testAtriumID has the shape of a key fingerprint.
var testAtriumID = strings.Repeat("ab", 32)

func TestSetupJoinsAnAtriumAndSavesTheChoices(t *testing.T) {
	e := newSetupEnv(t)
	if code, m := e.call(t, "GET", "/api/setup", nil); code != 200 || m["setup"] != true {
		t.Fatalf("setup state: %d %v", code, m)
	}
	if code, m := e.call(t, "GET", "/api/setup/atriums", nil); code != 200 || len(m["atriums"].([]any)) != 1 {
		t.Fatalf("atriums: %d %v", code, m)
	}
	if code, m := e.call(t, "POST", "/api/setup/join", map[string]any{"addr": "leonard.home", "typed": true, "words": goodWords, "name": "Laptop", "storage": "text", "cache_limit_mb": 3072}); code != 202 {
		t.Fatalf("join: %d %v", code, m)
	}
	j := e.waitFor(t, "emoji")
	if len(j["emoji"].([]any)) != len(testRow) {
		t.Fatalf("emoji: %v", j)
	}
	if code, _ := e.call(t, "POST", "/api/setup/join/answer", map[string]any{"match": true}); code != 204 {
		t.Fatalf("answer: %d", code)
	}
	e.waitFor(t, "done")
	d := e.set.Device()
	if d.Atrium == nil || d.Atrium.ID != testAtriumID || d.Atrium.Addr != "leonard.home:7879" || !slices.Equal(d.Atrium.Addrs, []string{"leonard.home:7879"}) {
		t.Fatalf("saved atrium: %+v", d.Atrium)
	}
	if d.Name != "Laptop" || !slices.Equal(d.OnlineOnly, []string{"ink", "pdf"}) || d.CacheLimitMB != 3072 {
		t.Fatalf("name %q, online only %v, room for opened notes %d MiB", d.Name, d.OnlineOnly, d.CacheLimitMB)
	}
	if r := e.roles(); !slices.Equal(r, []string{"device"}) {
		t.Fatalf("done: %v", r)
	}
	// Set up: nothing more to choose.
	if code, _ := e.call(t, "POST", "/api/setup/atrium", map[string]any{"name": "Laptop"}); code != 409 {
		t.Fatalf("atrium after joining: %d, want 409", code)
	}
}

func TestSetupFullSyncKeepsEverything(t *testing.T) {
	e := newSetupEnv(t)
	e.call(t, "POST", "/api/setup/join", map[string]any{"addr": "192.168.2.10:7879", "words": goodWords, "name": "Desk", "storage": "full", "cache_limit_mb": 2048})
	e.waitFor(t, "emoji")
	e.call(t, "POST", "/api/setup/join/answer", map[string]any{"match": true})
	e.waitFor(t, "done")
	// Full sync keeps every note, so a room for opened notes means nothing and is not kept.
	if d := e.set.Device(); len(d.OnlineOnly) != 0 || len(d.Atrium.Addrs) != 0 || d.CacheLimitMB != 0 {
		t.Fatalf("full sync, found address: online only %v, addrs %v, room %d MiB", d.OnlineOnly, d.Atrium.Addrs, d.CacheLimitMB)
	}
}

func TestSetupSavesNothingWhenTheEmojiDiffer(t *testing.T) {
	e := newSetupEnv(t)
	e.call(t, "POST", "/api/setup/join", map[string]any{"addr": "a:7879", "words": goodWords, "name": "Desk", "storage": "default"})
	e.waitFor(t, "emoji")
	e.call(t, "POST", "/api/setup/join/answer", map[string]any{"match": false})
	j := e.waitFor(t, "failed")
	if j["code"] != "cancelled" || e.set.Device().Atrium != nil || len(e.roles()) != 0 {
		t.Fatalf("after a mismatch: %v, atrium %+v, done %v", j, e.set.Device().Atrium, e.roles())
	}
	// A new try is allowed.
	if code, _ := e.call(t, "POST", "/api/setup/join", map[string]any{"addr": "a:7879", "words": goodWords, "name": "Desk", "storage": "default"}); code != 202 {
		t.Fatalf("second try: %d", code)
	}
	e.waitFor(t, "emoji")
	e.call(t, "POST", "/api/setup/join/cancel", nil)
	if j := e.waitFor(t, "failed"); j["code"] != "cancelled" {
		t.Fatalf("cancel: %v", j)
	}
}

func TestSetupRefusesBadInputBeforeUsingTheWords(t *testing.T) {
	e := newSetupEnv(t)
	for name, body := range map[string]map[string]any{
		"not the words": {"addr": "a", "words": "hello world foo bar", "name": "Desk", "storage": "default"},
		"no name":       {"addr": "a", "words": goodWords, "name": " ", "storage": "default"},
		"bad storage":   {"addr": "a", "words": goodWords, "name": "Desk", "storage": "everything"},
		"negative room": {"addr": "a", "words": goodWords, "name": "Desk", "storage": "default", "cache_limit_mb": -1},
		"too much room": {"addr": "a", "words": goodWords, "name": "Desk", "storage": "default", "cache_limit_mb": 100000*1024 + 1},
		"no address":    {"addr": "", "words": goodWords, "name": "Desk", "storage": "default"},
		"unknown field": {"addr": "a", "words": goodWords, "name": "Desk", "storage": "default", "extra": 1},
	} {
		if code, m := e.call(t, "POST", "/api/setup/join", body); code != 400 {
			t.Errorf("%s: %d %v, want 400", name, code, m)
		}
	}
	if e.joins != 0 {
		t.Fatalf("pairing was tried %d times", e.joins)
	}
}

func TestSetupMakesANewKeyOnlyAfterARevokedOne(t *testing.T) {
	e := newSetupEnv(t)
	if code, _ := e.call(t, "POST", "/api/setup/new-key", nil); code != 409 {
		t.Fatalf("new key with no reason: %d, want 409", code)
	}
	old := must(devicekey.Load(e.config)).ID
	e.result = func(bool) (string, error) { return "", pairing.ErrRevokedKey }
	e.call(t, "POST", "/api/setup/join", map[string]any{"addr": "a", "words": goodWords, "name": "Desk", "storage": "default"})
	e.waitFor(t, "emoji")
	e.call(t, "POST", "/api/setup/join/answer", map[string]any{"match": true})
	if j := e.waitFor(t, "failed"); j["code"] != "revoked_key" {
		t.Fatalf("revoked: %v", j)
	}
	if code, _ := e.call(t, "POST", "/api/setup/new-key", nil); code != 204 {
		t.Fatalf("new key: %d", code)
	}
	if must(devicekey.Load(e.config)).ID == old {
		t.Fatal("the key did not change")
	}
}

func TestSetupBecomesTheAtrium(t *testing.T) {
	e := newSetupEnv(t)
	if code, _ := e.call(t, "POST", "/api/setup/atrium", map[string]any{"name": ""}); code != 400 {
		t.Fatalf("no name: %d, want 400", code)
	}
	if code, _ := e.call(t, "POST", "/api/setup/atrium", map[string]any{"name": "Study"}); code != 204 {
		t.Fatalf("atrium: %d", code)
	}
	if r := e.roles(); !slices.Equal(r, []string{"atrium"}) || e.set.Device().Name != "Study" || e.set.Device().Atrium != nil {
		t.Fatalf("done %v, device %+v", r, e.set.Device())
	}
	if _, m := e.call(t, "GET", "/api/setup", nil); m["finished"] != "atrium" {
		t.Fatalf("state: %v", m)
	}
	if code, _ := e.call(t, "POST", "/api/setup/join", map[string]any{"addr": "a", "words": goodWords, "name": "Desk", "storage": "default"}); code != 409 {
		t.Fatalf("join after choosing atrium: %d, want 409", code)
	}
}

func TestSetupIsTheWindowsAlone(t *testing.T) {
	e := newSetupEnv(t)
	for _, hdr := range [][]string{
		{"Host", "127.0.0.1:7878"},
		{"Host", "localhost"},
		{"Origin", "https://evil.example.com"},
		{"Sec-Fetch-Site", "cross-site"},
	} {
		if code, _ := e.call(t, "POST", "/api/setup/atrium", map[string]any{"name": "X"}, hdr...); code != 403 {
			t.Errorf("%v: %d, want 403", hdr, code)
		}
	}
	if len(e.roles()) != 0 {
		t.Fatal("a refused request finished setup")
	}
	// None of the app's own API is here.
	if code, _ := e.call(t, "GET", "/api/notes", nil); code != 404 {
		t.Fatalf("notes on the setup handler: %d, want 404", code)
	}
}

func TestSetupReadsTheWordsAsTheyAreTyped(t *testing.T) {
	e := newSetupEnv(t)
	code, m := e.call(t, "POST", "/api/setup/words", map[string]any{"words": "amb anch anv ap"})
	if code != 200 || m["ready"] != false || len(m["suggest"].([]any)) == 0 {
		t.Fatalf("%d %v", code, m)
	}
	code, m = e.call(t, "POST", "/api/setup/words", map[string]any{"words": "amb anch anv app"})
	if code != 200 || m["ready"] != true || m["words"].([]any)[3] != "apple" {
		t.Fatalf("%d %v", code, m)
	}
	if code, _ := e.call(t, "GET", "/api/setup/words", nil); code != 405 {
		t.Fatalf("GET: %d, want 405 so the words stay out of logs", code)
	}
	if e.joins != 0 {
		t.Fatal("reading the words tried to pair")
	}
}

// My atrium is gone: setup says what the notes folder holds, and the choice
// starts this computer as the atrium that replaces the lost one.
func TestSetupReplacesALostAtrium(t *testing.T) {
	e := newSetupEnv(t)
	if _, m := e.call(t, "GET", "/api/setup", nil); m["vault"] != nil {
		t.Fatalf("no folder given, but setup names one: %v", m)
	}
	folder := t.TempDir()
	os.WriteFile(filepath.Join(folder, ".hidden"), nil, 0o644)
	e.h = NewSetup(SetupDeps{Window: "wails://wails", Settings: e.set, ConfigDir: e.config, Vault: folder, Logf: t.Logf,
		Done: func(role string) { e.mu.Lock(); e.done = append(e.done, role); e.mu.Unlock() }})
	if _, m := e.call(t, "GET", "/api/setup", nil); m["vault"] != folder || m["vault_empty"] != true {
		t.Fatalf("empty folder: %v", m)
	}
	os.WriteFile(filepath.Join(folder, "Note.md"), []byte("kept"), 0o644)
	if _, m := e.call(t, "GET", "/api/setup", nil); m["vault_empty"] != false {
		t.Fatalf("folder with a note: %v", m)
	}
	if code, _ := e.call(t, "POST", "/api/setup/recover", map[string]any{"name": ""}); code != 400 {
		t.Fatalf("no name: %d, want 400", code)
	}
	if code, _ := e.call(t, "POST", "/api/setup/recover", map[string]any{"name": "Study"}); code != 204 {
		t.Fatalf("recover: %d", code)
	}
	if r := e.roles(); !slices.Equal(r, []string{"recover"}) || e.set.Device().Name != "Study" {
		t.Fatalf("done %v, device %+v", r, e.set.Device())
	}
	if code, _ := e.call(t, "POST", "/api/setup/atrium", map[string]any{"name": "Study"}); code != 409 {
		t.Fatalf("a second choice: %d, want 409", code)
	}
}
