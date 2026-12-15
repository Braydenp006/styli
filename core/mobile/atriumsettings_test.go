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
