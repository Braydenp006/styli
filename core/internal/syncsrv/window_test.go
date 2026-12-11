package syncsrv

import (
	"encoding/json"
	"net/http"
	"testing"

	"styli/core/internal/windowlock"
)

type alwaysPassword struct{}

func (alwaysPassword) HasPassword() bool     { return true }
func (alwaysPassword) Check(pw string) error { return nil }

func post(t *testing.T, c *http.Client, url string) (int, string, map[string]bool) {
	t.Helper()
	res, err := c.Post(url, "application/json", nil)
	if err != nil {
		return 0, "", nil
	}
	defer res.Body.Close()
	var body map[string]any
	json.NewDecoder(res.Body).Decode(&body)
	code, _ := body["code"].(string)
	got := map[string]bool{}
	for k, v := range body {
		if b, ok := v.(bool); ok {
			got[k] = b
		}
	}
	return res.StatusCode, code, got
}

func TestAPairedDeviceLocksTheAtriumsWindow(t *testing.T) {
	lock := windowlock.Open(t.TempDir())
	lock.Use(alwaysPassword{})
	e := tlsSetupWith(t, func(d *Deps) { d.WindowLock = lock })
	_, c := e.device(t, true)

	if st, code, _ := post(t, c, e.url+"/sync/v1/window/lock"); st != http.StatusConflict || code != "remote_off" {
		t.Fatalf("with the switch off: %d %s", st, code)
	}
	if lock.Locked() {
		t.Fatal("locked with the switch off")
	}
	if _, err := lock.Set(windowlock.Settings{Remote: true}); err != nil {
		t.Fatal(err)
	}
	st, _, got := post(t, c, e.url+"/sync/v1/window/lock")
	if st != http.StatusOK || !got["locked"] || !lock.Locked() {
		t.Fatalf("lock: %d %v", st, got)
	}

	// A device that is not paired never gets past the handshake.
	_, stranger := e.device(t, false)
	lock.Unlock("x")
	if st, _, _ := post(t, stranger, e.url+"/sync/v1/window/lock"); st != 0 || lock.Locked() {
		t.Fatalf("a stranger locked the window: %d", st)
	}
}

func TestAnAtriumWithNoWindowSaysSo(t *testing.T) {
	e := tlsSetup(t)
	_, c := e.device(t, true)
	if st, code, _ := post(t, c, e.url+"/sync/v1/window/lock"); st != http.StatusConflict || code != "no_window" {
		t.Fatalf("got %d %s", st, code)
	}
}
