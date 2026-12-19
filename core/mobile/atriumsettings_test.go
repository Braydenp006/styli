package mobile

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"styli/core/internal/settings"
	"styli/core/internal/syncsrv"
	"styli/core/internal/vault"
)

type onePassword struct{}

func (onePassword) HasPassword() bool { return true }
func (onePassword) CheckPassword(_, pw string) error {
	if pw != "hunter2" {
		return errors.New("wrong")
	}
	return nil
}

// The tablet changes the atrium's settings, gives the password when the atrium asks for it, and when the atrium is
// gone shows the last settings it heard, marked offline, and changes nothing.
func TestTabletChangesTheAtriumsSettings(t *testing.T) {
	var st *settings.Store
	atriumMore = func(d *syncsrv.Deps, v *vault.Vault) {
		var err error
		if st, err = settings.Open(v.Root(), t.TempDir()); err != nil {
			t.Fatal(err)
		}
		d.Settings, d.Password = st, onePassword{}
	}
	t.Cleanup(func() { atriumMore = nil })
	a, c, _ := pairedTablet(t, nil)

	if _, err := c.SetAtriumSettings(`{"ai":{"filer_on":true}}`); err != nil || !st.Hub().AI.FilerOn {
		t.Fatalf("filer on: %v", err)
	}
	if err := c.SetAudireTapOnly(true); err != nil || !st.Hub().AI.AudireTapOnly {
		t.Fatalf("tap only: %v", err)
	}

	h := st.Hub()
	h.DevicesNeedPassword = true
	st.SetHub(h)
	if out, err := c.SetAtriumSettings(`{"name":"Asked"}`); err != nil || out != `{"need_password":true}` {
		t.Fatalf("before the password: %q %v", out, err)
	}
	if _, err := c.ConfirmAtriumPassword("nope"); err == nil {
		t.Fatal("a wrong password was taken")
	}
	if _, err := c.ConfirmAtriumPassword("hunter2"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.SetAtriumSettings(`{"name":"Home"}`); err != nil || st.Hub().Name != "Home" {
		t.Fatalf("after the password: %v", err)
	}

	a.stop()
	out, err := c.AtriumSettingsJSON()
	var got struct {
		Hub     settings.Hub `json:"hub"`
		Offline bool         `json:"offline"`
	}
	if err != nil || json.Unmarshal([]byte(out), &got) != nil || !got.Offline || got.Hub.Name != "Home" || !got.Hub.AI.FilerOn {
		t.Fatalf("offline read: %v %s", err, out)
	}
	if _, err := c.SetAtriumSettings(`{"name":"Later"}`); err == nil || !strings.Contains(err.Error(), "couldn't be reached") {
		t.Fatalf("offline change: %v", err)
	}
	if st.Hub().Name != "Home" {
		t.Fatal("an offline change reached the atrium")
	}
}

// A tablet that is the atrium changes its own settings, with no sync call and no password: only the fields sent
// change, an unknown field or a web-only one is refused, and a reader's key is kept but never shown.
func TestTabletAtriumChangesItsOwnSettings(t *testing.T) {
	c, err := Open(t.TempDir(), t.TempDir(), "My Tablet", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if err := c.SetAtriumMode(true); err != nil {
		t.Fatal(err)
	}
	before := c.set.Hub()
	out, err := c.SetAtriumSettings(`{"ai":{"conversion":{"server":"http://pc.home:11434/v1","model":"qwen3-vl"}}}`)
	if err != nil || !strings.Contains(out, "pc.home:11434") {
		t.Fatalf("set reader: %s %v", out, err)
	}
	h := c.set.Hub()
	if h.AI.Conversion.Server != "http://pc.home:11434/v1" || h.History != before.History || h.TrashRetentionDays != before.TrashRetentionDays {
		t.Fatalf("hub after patch: %+v", h)
	}
	if _, err := c.SetAtriumSettings(`{"nope":1}`); err == nil {
		t.Fatal("unknown field taken")
	}
	if _, err := c.SetAtriumSettings(`{"devices_need_password":false}`); err == nil {
		t.Fatal("web-only field taken")
	}
	// The AI is local only, so no reader takes an API key.
	if out, err = c.SetAtriumReaderKey("conversion", "sk-secret"); err == nil || strings.Contains(out, "sk-secret") {
		t.Fatalf("reader key: %s %v", out, err)
	}
	var got struct {
		ReaderKeys map[string]bool `json:"reader_keys"`
	}
	if out, _ = c.AtriumSettingsJSON(); json.Unmarshal([]byte(out), &got) != nil || got.ReaderKeys["conversion"] {
		t.Fatalf("settings: %s", out)
	}
}
