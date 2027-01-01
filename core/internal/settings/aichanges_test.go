package settings

import (
	"strings"
	"testing"
)

// A device that moves a reader to another address is remembered, so the address from before can come back when the
// device is removed.
func TestUndoingADevicesAIChange(t *testing.T) {
	root, dir := t.TempDir(), t.TempDir()
	s, err := Open(root, dir)
	if err != nil {
		t.Fatal(err)
	}
	set := func(device, server string) int {
		t.Helper()
		h := s.Hub()
		h.AI.Conversion = Reader{}
		if server != "" {
			h.AI.Conversion = Reader{Server: "http://" + server + "/v1", Model: "m"}
		}
		if device == "" {
			if err := s.SetHub(h); err != nil {
				t.Fatal(err)
			}
			return 0
		}
		made, err := s.SetHubBy(h, device)
		if err != nil {
			t.Fatal(err)
		}
		return len(made)
	}
	removed := map[string]bool{}
	gone := func(id string) bool { return removed[id] }
	undo := func(device string) string {
		t.Helper()
		back, err := s.AIUndo(device, gone)
		if err != nil {
			t.Fatal(err)
		}
		if len(back) == 0 {
			return "nothing"
		}
		return back[0].From.Server
	}

	set("", "192.168.1.5:1")
	if n := set("phone", "192.168.1.5:1"); n != 0 || undo("phone") != "nothing" {
		t.Fatal("a change of something else counted")
	}
	for range 300 { // flooding the record doesn't push out what was there before
		set("phone", "10.0.0.8:1")
		set("phone", "10.0.0.9:1")
	}
	if got := undo("phone"); got != "http://192.168.1.5:1/v1" {
		t.Fatalf("the phone's change goes back to %s", got)
	}
	// Another stolen device moved it on: undoing that one doesn't go back to the removed phone's choice.
	set("tablet", "10.0.0.10:1")
	if got := undo("phone"); got != "nothing" {
		t.Fatalf("the phone's address is not in use any more, and yet %s", got)
	}
	if got := undo("tablet"); got != "http://10.0.0.9:1/v1" {
		t.Fatalf("with the phone still trusted: %s", got)
	}
	removed["phone"] = true
	if got := undo("tablet"); got != "http://192.168.1.5:1/v1" {
		t.Fatalf("with the phone removed: %s", got)
	}

	if s, err = Open(root, dir); err != nil { // kept over a restart
		t.Fatal(err)
	}
	back, err := s.UndoAI("tablet", gone)
	if err != nil || len(back) != 1 || s.Hub().AI.Conversion.Server != "http://192.168.1.5:1/v1" {
		t.Fatalf("undo: %v %v %+v", back, err, s.Hub().AI.Conversion)
	}
	if undo("tablet") != "nothing" {
		t.Fatal("still offered after the undo")
	}
	// Once the person set the address themselves, there is nothing to undo.
	set("laptop", "10.0.0.11:1")
	set("", "192.168.1.6:1")
	if undo("laptop") != "nothing" {
		t.Fatal("offered to undo the person's own choice")
	}
}

func TestAIChangeText(t *testing.T) {
	c := AIChange{Task: "conversion", From: Reader{Server: "http://a.local:1/v1"}, To: Reader{Server: "http://10.0.0.9:2/v1"}}
	if got := c.Text("Old phone"); got != "“Old phone” moved the AI that reads your handwriting from a.local:1 to 10.0.0.9:2." {
		t.Fatal(got)
	}
	if got := c.BackText(); got != "move the AI that reads your handwriting back from 10.0.0.9:2 to a.local:1" {
		t.Fatal(got)
	}
	c.From = Reader{}
	if got := c.Text("P"); !strings.Contains(got, "turned on") {
		t.Fatal(got)
	}
}
