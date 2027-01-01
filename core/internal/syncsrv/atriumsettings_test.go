package syncsrv

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"styli/core/internal/activity"
	"styli/core/internal/browsers"
	"styli/core/internal/settings"
)

// fakePassword is the atrium's password: "hunter2", and three wrong tries from one id lock that id out.
type fakePassword struct {
	mu    sync.Mutex
	set   bool
	wrong map[string]int
	ids   []string
}

func (p *fakePassword) HasPassword() bool { return p.set }

func (p *fakePassword) CheckPassword(id, pw string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.ids = append(p.ids, id)
	if p.wrong == nil {
		p.wrong = map[string]int{}
	}
	if p.wrong[id] >= 3 {
		return browsers.ErrLocked
	}
	if !p.set || pw != "hunter2" {
		p.wrong[id]++
		return browsers.ErrBadPassword
	}
	return nil
}

func settingsSetup(t *testing.T) (*tlsEnv, *settings.Store, *fakePassword) {
	t.Helper()
	pw := &fakePassword{set: true}
	var st *settings.Store
	e := tlsSetupWith(t, func(d *Deps) {
		var err error
		if st, err = settings.Open(d.Vault.Root(), t.TempDir()); err != nil {
			t.Fatal(err)
		}
		d.Settings, d.Password = st, pw
	})
	return e, st, pw
}

// send sends one request with a JSON body and gives the status, the error code and the answer. Status 0: no connection.
func send(t *testing.T, c *http.Client, method, url, body string) (int, string, map[string]any) {
	t.Helper()
	var r *bytes.Reader
	if body != "" {
		r = bytes.NewReader([]byte(body))
	} else {
		r = bytes.NewReader(nil)
	}
	req, _ := http.NewRequest(method, url, r)
	res, err := c.Do(req)
	if err != nil {
		return 0, "", nil
	}
	defer res.Body.Close()
	var out map[string]any
	json.NewDecoder(res.Body).Decode(&out)
	code, _ := out["code"].(string)
	return res.StatusCode, code, out
}

func TestADeviceChangesOnlyTheSettingsItSends(t *testing.T) {
	e, st, _ := settingsSetup(t)
	_, a := e.device(t, true)
	_, b := e.device(t, true)
	h := st.Hub()
	h.Name = "Home"
	if err := st.SetHub(h); err != nil {
		t.Fatal(err)
	}

	if s, code, _ := send(t, a, "PUT", e.url+"/sync/v1/settings", `{"ai":{"filer_on":true}}`); s != 200 {
		t.Fatalf("filer on: %d %s", s, code)
	}
	// Another device, another field inside ai: the first change stays.
	if s, code, _ := send(t, b, "PUT", e.url+"/sync/v1/settings", `{"ai":{"link_hour":5}}`); s != 200 {
		t.Fatalf("link hour: %d %s", s, code)
	}
	got := st.Hub()
	if !got.AI.FilerOn || got.AI.LinkHour != 5 || got.Name != "Home" {
		t.Fatalf("settings after two devices: filer %v, hour %d, name %q", got.AI.FilerOn, got.AI.LinkHour, got.Name)
	}
	// The same field from both: the last one to reach the atrium wins.
	send(t, a, "PUT", e.url+"/sync/v1/settings", `{"name":"From A"}`)
	send(t, b, "PUT", e.url+"/sync/v1/settings", `{"name":"From B"}`)
	if n := st.Hub().Name; n != "From B" {
		t.Fatalf("name %q, want the last change", n)
	}
}

func TestADeviceCannotChangeWhatOnlyTheWebPageMay(t *testing.T) {
	e, st, _ := settingsSetup(t)
	_, c := e.device(t, true)
	before := st.Hub()
	for _, body := range []string{`{"signin_per_address":true}`, `{"devices_need_password":false}`, `{"name":"x","signin_per_address":true}`} {
		if s, code, _ := send(t, c, "PUT", e.url+"/sync/v1/settings", body); s != http.StatusForbidden || code != "web_only" {
			t.Fatalf("%s: %d %s", body, s, code)
		}
	}
	for _, body := range []string{`{"no_such_setting":1}`, `[1]`, `null`, `{"ai":{"link_hour":99}}`} {
		if s, _, _ := send(t, c, "PUT", e.url+"/sync/v1/settings", body); s != http.StatusBadRequest {
			t.Fatalf("%s: %d, want 400", body, s)
		}
	}
	if after := st.Hub(); after.Name != before.Name || after.SignInPerAddress || after.AI.LinkHour != before.AI.LinkHour {
		t.Fatal("a refused change changed something")
	}
}

func TestAStrangerOrARevokedDeviceCannotReachTheSettings(t *testing.T) {
	e, st, _ := settingsSetup(t)
	_, stranger := e.device(t, false)
	if s, _, _ := send(t, stranger, "GET", e.url+"/sync/v1/settings", ""); s != 0 {
		t.Fatalf("a stranger was answered: %d", s)
	}
	k, c := e.device(t, true)
	if err := e.devs.Revoke(k.ID); err != nil {
		t.Fatal(err)
	}
	if s, _, _ := send(t, c, "PUT", e.url+"/sync/v1/settings", `{"name":"Taken"}`); s == 200 || st.Hub().Name == "Taken" {
		t.Fatalf("a revoked device changed the settings: %d", s)
	}
}

func TestReaderKeysAreSetButNeverSentBack(t *testing.T) {
	e, st, _ := settingsSetup(t)
	_, c := e.device(t, true)
	// The AI is local only, so no device can give a reader an API key.
	if s, _, _ := send(t, c, "PUT", e.url+"/sync/v1/settings/reader-key", `{"task":"conversion","key":"sk-secret-123"}`); s != http.StatusBadRequest {
		t.Fatalf("set key: %d, want 400", s)
	}
	if st.Hub().AI.Conversion.APIKey != "" {
		t.Fatal("a key was saved")
	}
	s, _, out := send(t, c, "PUT", e.url+"/sync/v1/settings/reader-key", `{"task":"filing","key":""}`)
	if keys, _ := out["reader_keys"].(map[string]any); s != 200 || keys["conversion"] != false {
		t.Fatalf("forgetting: %d %v", s, out["reader_keys"])
	}
	if s, _, _ := send(t, c, "PUT", e.url+"/sync/v1/settings/reader-key", `{"task":"nope","key":""}`); s != http.StatusBadRequest {
		t.Fatalf("unknown reader: %d", s)
	}
	// Nor point a reader off the network.
	if s, _, _ := send(t, c, "PUT", e.url+"/sync/v1/settings", `{"ai":{"conversion":{"server":"https://203.0.113.9/v1","model":"x"}}}`); s != http.StatusBadRequest {
		t.Fatalf("an outside reader: %d, want 400", s)
	}
}

func TestTheAtriumAsksDevicesForItsPasswordWhenSwitchedOn(t *testing.T) {
	now := time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)
	settingsNow = func() time.Time { return now }
	t.Cleanup(func() { settingsNow = time.Now })

	e, st, pw := settingsSetup(t)
	h := st.Hub()
	h.DevicesNeedPassword = true
	if err := st.SetHub(h); err != nil {
		t.Fatal(err)
	}
	ka, a := e.device(t, true)
	_, b := e.device(t, true)

	if _, _, out := send(t, a, "GET", e.url+"/sync/v1/settings", ""); out["ask_password"] != true || out["confirmed"] != false {
		t.Fatalf("read before the password: %v %v", out["ask_password"], out["confirmed"])
	}
	for _, p := range []string{"/sync/v1/settings", "/sync/v1/settings/reader-key"} {
		if s, code, _ := send(t, a, "PUT", e.url+p, `{"task":"conversion","key":"k"}`); s != http.StatusForbidden || code != "confirm_password" {
			t.Fatalf("%s before the password: %d %s", p, s, code)
		}
	}
	if s, code, _ := send(t, a, "POST", e.url+"/sync/v1/settings/confirm", `{"password":"wrong"}`); s != http.StatusForbidden || code != "bad_password" {
		t.Fatalf("wrong password: %d %s", s, code)
	}
	if s, _, out := send(t, a, "POST", e.url+"/sync/v1/settings/confirm", `{"password":"hunter2"}`); s != 200 || out["confirmed"] != true {
		t.Fatalf("right password: %d %v", s, out)
	}
	if pw.ids[0] != "device:"+ka.ID {
		t.Fatalf("checked as %q", pw.ids[0])
	}
	if s, _, _ := send(t, a, "PUT", e.url+"/sync/v1/settings", `{"name":"Confirmed"}`); s != 200 || st.Hub().Name != "Confirmed" {
		t.Fatalf("after the password: %d", s)
	}
	// Another device has not given it.
	if s, code, _ := send(t, b, "PUT", e.url+"/sync/v1/settings", `{"name":"B"}`); s != http.StatusForbidden || code != "confirm_password" {
		t.Fatalf("the other device: %d %s", s, code)
	}
	// It lasts ConfirmFor, then is asked again.
	now = now.Add(ConfirmFor - time.Second)
	if s, _, _ := send(t, a, "PUT", e.url+"/sync/v1/settings", `{"name":"Still"}`); s != 200 {
		t.Fatalf("just inside the window: %d", s)
	}
	now = now.Add(2 * time.Second)
	if s, code, _ := send(t, a, "PUT", e.url+"/sync/v1/settings", `{"name":"Late"}`); s != http.StatusForbidden || code != "confirm_password" {
		t.Fatalf("after the window: %d %s", s, code)
	}
	// Wrong tries lock that device out, even of the right password.
	for range 3 {
		send(t, b, "POST", e.url+"/sync/v1/settings/confirm", `{"password":"guess"}`)
	}
	if s, code, _ := send(t, b, "POST", e.url+"/sync/v1/settings/confirm", `{"password":"hunter2"}`); s != http.StatusTooManyRequests || code != "locked" {
		t.Fatalf("after three wrong: %d %s", s, code)
	}

	// With no password on the atrium the switch asks nothing.
	pw.set = false
	if s, _, _ := send(t, b, "PUT", e.url+"/sync/v1/settings", `{"name":"Open"}`); s != 200 {
		t.Fatalf("switch on but no password: %d", s)
	}
}

// A device that points the AI at another address is named in the feed, which every device shows.
func TestADeviceMovingTheAIIsSaid(t *testing.T) {
	var said []string
	var st *settings.Store
	e := tlsSetupWith(t, func(d *Deps) {
		var err error
		if st, err = settings.Open(d.Vault.Root(), t.TempDir()); err != nil {
			t.Fatal(err)
		}
		d.Settings = st
		d.Observe = func(kind, text string) {
			if kind == activity.AIAddress {
				said = append(said, text)
			}
		}
	})
	_, phone := e.device(t, true)
	put := func(body string) {
		t.Helper()
		if code, c, _ := send(t, phone, "PUT", e.url+"/sync/v1/settings", body); code != 200 {
			t.Fatalf("PUT %s: %d %s", body, code, c)
		}
	}
	put(`{"trash_retention_days":5}`)
	if len(said) != 0 {
		t.Fatalf("another setting was announced: %v", said)
	}
	put(`{"ai":{"conversion":{"server":"http://10.0.0.9:11434/v1","model":"m"}}}`)
	if len(said) != 1 || !strings.Contains(said[0], "turned on the AI that reads your handwriting, at 10.0.0.9:11434") {
		t.Fatalf("said: %v", said)
	}
}
