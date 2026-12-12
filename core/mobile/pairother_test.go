package mobile

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"styli/core/internal/devicekey"
	"styli/core/internal/pairing"
)

// The tablet, the first device and so able to pair others, pairs a phone: the words and the emoji on the tablet, the
// approval there too. The phone doesn't get the switch, and is refused when it tries.
func TestTabletPairsAPhone(t *testing.T) {
	a, tablet, _ := pairedTablet(t, nil)
	step := func(c *Core, s string) pairing.Status {
		t.Helper()
		js, err := c.PairOther(s)
		if err != nil {
			t.Fatalf("%q: %v", s, err)
		}
		var st pairing.Status
		json.Unmarshal([]byte(js), &st)
		return st
	}
	st := step(tablet, "open")
	if st.Phase != pairing.Waiting || st.Words == "" {
		t.Fatalf("open: %+v", st)
	}
	phone, err := Open(t.TempDir(), t.TempDir(), "Phone", logs{t}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(phone.Close)
	l := newListener()
	if err := phone.Pair(a.addr, st.Words, true, l); err != nil {
		t.Fatal(err)
	}
	select {
	case <-l.emoji:
	case <-time.After(10 * time.Second):
		t.Fatal("no emoji on the phone")
	}
	for st.Phase != pairing.Comparing {
		time.Sleep(20 * time.Millisecond)
		st = step(tablet, "")
	}
	if len(st.Emoji) != 6 || st.DeviceName != "Phone" {
		t.Fatalf("on the tablet: %+v", st)
	}
	if st = step(tablet, "approve"); !st.AtriumApproved {
		t.Fatalf("approve: %+v", st)
	}
	phone.ConfirmEmoji(true)
	select {
	case r := <-l.done:
		if r[0] != "" {
			t.Fatalf("pairing failed: %v", r)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("pairing did not finish")
	}
	key, _ := devicekey.Load(phone.configDir)
	if !a.devs.Trusted(key.ID) || a.devs.Admin(key.ID) {
		t.Fatalf("phone trusted %v, admin %v", a.devs.Trusted(key.ID), a.devs.Admin(key.ID))
	}
	if _, err := phone.PairOther(""); err == nil || !strings.HasPrefix(err.Error(), "this device can't pair new devices") {
		t.Fatalf("the phone without the switch: %v", err)
	}
}
