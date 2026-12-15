package syncsrv

import (
	"testing"

	"styli/core/internal/push"
)

func TestDevicesRegisterAndClearPushTokens(t *testing.T) {
	ps := push.Open(t.TempDir(), "https://relay.example.test", "s3cret", nil)
	e := tlsSetupWith(t, func(d *Deps) { d.Push = ps })

	_, c := e.device(t, true)
	s, _, out := send(t, c, "GET", e.url+"/sync/v1/push", "")
	if s != 200 || out["relay"] != true || out["registered"] != false {
		t.Fatalf("initial status: %d %v", s, out)
	}

	s, _, out = send(t, c, "POST", e.url+"/sync/v1/push", `{"platform":"ios","token":"tok-123"}`)
	if s != 200 || out["ok"] != true || out["relay"] != true {
		t.Fatalf("register: %d %v", s, out)
	}

	s, _, out = send(t, c, "GET", e.url+"/sync/v1/push", "")
	if s != 200 || out["registered"] != true || out["platform"] != "ios" {
		t.Fatalf("after register: %d %v", s, out)
	}

	// Bad platform is refused.
	if s, _, _ = send(t, c, "POST", e.url+"/sync/v1/push", `{"platform":"web","token":"tok-123"}`); s != 400 {
		t.Fatalf("bad platform: got %d, want 400", s)
	}

	// Empty token unregisters.
	if s, _, out = send(t, c, "POST", e.url+"/sync/v1/push", `{"platform":"ios","token":""}`); s != 200 || out["ok"] != true {
		t.Fatalf("unregister: %d %v", s, out)
	}
	s, _, out = send(t, c, "GET", e.url+"/sync/v1/push", "")
	if s != 200 || out["registered"] != false {
		t.Fatalf("after unregister: %d %v", s, out)
	}

	// Unpaired device is refused by mutual TLS.
	_, stranger := e.device(t, false)
	if s, _, _ := send(t, stranger, "POST", e.url+"/sync/v1/push", `{"platform":"ios","token":"x"}`); s != 0 {
		t.Fatalf("stranger was answered: %d", s)
	}
}
