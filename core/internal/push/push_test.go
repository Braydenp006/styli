package push

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestStoreRegisterWakeAndRevoke(t *testing.T) {
	var got []map[string]string
	relay := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/wake" {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("Authorization") != "Bearer s3cret" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		var m map[string]string
		_ = json.NewDecoder(r.Body).Decode(&m)
		got = append(got, m)
		w.WriteHeader(http.StatusAccepted)
	}))
	defer relay.Close()

	dir := t.TempDir()
	s := Open(dir, relay.URL, "s3cret", nil)
	if !s.Available() {
		t.Fatal("expected Available() == true")
	}
	if err := s.Register("dev1", "ios", "apns-tok-1"); err != nil {
		t.Fatalf("Register: %v", err)
	}
	if err := s.Register("dev2", "web", "bad"); err != ErrBadPlatform {
		t.Fatalf("want ErrBadPlatform, got %v", err)
	}

	// Persists across reopen.
	s2 := Open(dir, relay.URL, "s3cret", nil)
	if r, ok := s2.Get("dev1"); !ok || r.Token != "apns-tok-1" || r.Platform != "ios" {
		t.Fatalf("reopened Get: ok=%v %+v", ok, r)
	}

	// Sends empty wake-up with only platform and token (zero note text).
	s2.WakeNow(context.Background())
	if len(got) != 1 || len(got[0]) != 2 || got[0]["platform"] != "ios" || got[0]["token"] != "apns-tok-1" {
		t.Fatalf("wake payload: %+v", got)
	}

	// A revoked device is not woken.
	s2.Trusted = func(id string) bool { return id != "dev1" }
	s2.WakeNow(context.Background())
	if len(got) != 1 {
		t.Fatalf("revoked device was woken: %+v", got)
	}

	// Revoke removes token.
	s2.Revoke("dev1")
	if _, ok := s2.Get("dev1"); ok {
		t.Fatal("expected dev1 to be removed after Revoke")
	}
}

func TestStoreRefusesUnsafeRelay(t *testing.T) {
	for _, c := range []struct{ url, secret string }{
		{"http://relay.example.com", "s3cret"}, // plain http off this machine
		{"https://relay.example.com", ""},      // no secret
	} {
		if Open(t.TempDir(), c.url, c.secret, nil).Available() {
			t.Errorf("%q with secret %q: want cloud off", c.url, c.secret)
		}
	}
	if !Open(t.TempDir(), "https://relay.example.com", "s3cret", nil).Available() {
		t.Error("https with a secret: want cloud on")
	}
}
