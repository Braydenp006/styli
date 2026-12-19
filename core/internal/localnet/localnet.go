// Package localnet says whether an address is on the person's own network, and
// gives an HTTP client that only connects to such addresses. Styli's AI runs on
// the person's own machines (Ollama, llama.cpp, LM Studio), never a hosted
// service, so the AI reader is held to this: a changed setting can't send note
// text or page images off the network.
package localnet

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"syscall"
	"time"
)

// cgnat is 100.64.0.0/10: shared address space, used by Tailscale and other VPNs.
var cgnat = netip.MustParsePrefix("100.64.0.0/10")

// metadata is the cloud instance metadata address, link-local but never an AI.
var metadata = netip.MustParseAddr("169.254.169.254")

// Local says whether ip is on this machine or the person's own network:
// loopback, private ranges (10/8, 172.16/12, 192.168/16, fc00::/7), link-local,
// or a VPN's shared range (100.64/10).
func Local(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsValid() || ip == metadata {
		return false
	}
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || cgnat.Contains(ip)
}

// ErrNotLocal is a connection to an address off the person's own network.
var ErrNotLocal = errors.New("only a server on your own network can be used")

// HostOK says whether host (a URL's host name, no port) could be local: an IP
// address must be local now; a name is checked when it is connected to, since
// only then is its address known.
func HostOK(host string) bool {
	if ip, err := netip.ParseAddr(host); err == nil {
		return Local(ip)
	}
	return host != ""
}

// Client is an HTTP client that only connects to local addresses, checked
// after the name is looked up, and never follows a redirect.
func Client(timeout time.Duration) *http.Client {
	d := &net.Dialer{Timeout: 10 * time.Second, Control: control}
	tr := &http.Transport{
		Proxy:               nil, // a proxy would carry the request off the network
		DialContext:         d.DialContext,
		TLSHandshakeTimeout: 10 * time.Second,
		MaxIdleConns:        4,
		IdleConnTimeout:     90 * time.Second,
	}
	return &http.Client{Timeout: timeout, Transport: tr, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

func control(_, address string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return err
	}
	ip, err := netip.ParseAddr(host)
	if err != nil || !Local(ip) {
		return fmt.Errorf("%w (%s)", ErrNotLocal, host)
	}
	return nil
}
