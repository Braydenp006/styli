package localnet

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
	"time"
)

func TestLocal(t *testing.T) {
	for s, want := range map[string]bool{
		"127.0.0.1": true, "::1": true, "10.1.2.3": true, "172.16.0.9": true, "192.168.2.10": true,
		"fd7a:115c:a1e0::1": true, "fe80::1": true, "169.254.10.1": true, "100.101.102.103": true, "::ffff:192.168.1.1": true,
		"8.8.8.8": false, "1.1.1.1": false, "172.32.0.1": false, "2606:4700::1111": false, "169.254.169.254": false,
		"100.128.0.1": false, "0.0.0.0": false,
	} {
		if got := Local(netip.MustParseAddr(s)); got != want {
			t.Errorf("%s: %v, want %v", s, got, want)
		}
	}
	if HostOK("8.8.8.8") || !HostOK("192.168.1.5") || !HostOK("nas.local") || HostOK("") {
		t.Fatal("HostOK")
	}
}

// The client reaches a server on this machine, and refuses an address off the
// network before any byte is sent.
func TestClientOnlyConnectsLocally(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) }))
	defer srv.Close()
	c := Client(5 * time.Second)
	res, err := c.Get(srv.URL)
	if err != nil {
		t.Fatalf("local server: %v", err)
	}
	res.Body.Close()
	if _, err := c.Get("http://203.0.113.7:9/v1"); !errors.Is(err, ErrNotLocal) {
		t.Fatalf("an outside address: %v, want ErrNotLocal", err)
	}
}
