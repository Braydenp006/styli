package recovery

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"sync"
	"time"

	"styli/core/internal/devicekey"
)

// The atrium's recovery endpoints, on its sync port (see syncsrv).
const (
	// StatementPath answers the statement that confirmed this atrium, or 404.
	StatementPath = "/recover/v1/statement"
	// ReportPath takes a device's report: the notes it knows of but does not hold.
	ReportPath = "/recover/v1/report"
)

// Offer is a new atrium a device found and may follow, once the person says so.
type Offer struct {
	Atrium string    `json:"atrium"` // its key ID
	Name   string    `json:"name"`   // what discovery calls it: styli- and the start of its key
	Addr   string    `json:"addr"`   // where it answered
	Addrs  []string  `json:"addrs"`  // where the confirming device reached it
	By     string    `json:"by"`     // the name of the device that confirmed it
	ByID   string    `json:"by_id"`
	At     time.Time `json:"at"` // when it was confirmed
	// Handover: the atrium this device follows signed it over to this one, so
	// it is followed without asking (see VerifyHandover).
	Handover bool `json:"handover,omitempty"`
}

// ErrNoneFound means no new atrium with a statement this device believes
// answered at any of the addresses.
var ErrNoneFound = errors.New("recovery: no new atrium was found")

// Look asks each address in turn for a new atrium's statement, and returns the
// first one this device believes: about the atrium that answered, and signed
// by a device in known that was not removed. current is the atrium this
// device follows now; an address where it answers is passed over (it is not
// gone). Looking sends nothing but this device's key, in the TLS handshake,
// and the request for the statement: nothing changes until the person follows.
//
// lastSeen is when the current atrium last answered this device (LastSeen): a
// statement made well before then is an old one, not believed (see Verify).
func Look(ctx context.Context, key *devicekey.Key, current string, addrs []string, known []KnownDevice, lastSeen time.Time) (*Offer, error) {
	var errs []error
	seen := map[string]bool{}
	for _, a := range addrs {
		if seen[a] {
			continue
		}
		seen[a] = true
		o, err := lookAt(ctx, key, current, a, known, lastSeen)
		if err == nil {
			return o, nil
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		errs = append(errs, fmt.Errorf("%s: %w", a, err))
	}
	if len(errs) == 0 {
		return nil, ErrNoneFound
	}
	return nil, fmt.Errorf("%w (%w)", ErrNoneFound, errors.Join(errs...))
}

var errStillThere = errors.New("the atrium this device follows answered there")

func lookAt(ctx context.Context, key *devicekey.Key, current, addr string, known []KnownDevice, seen time.Time) (*Offer, error) {
	var mu sync.Mutex
	var peer string
	conf := &tls.Config{
		MinVersion:   tls.VersionTLS13,
		Certificates: []tls.Certificate{key.Cert},
		// The new atrium's key is not known yet: the statement is what makes
		// it trusted, and it is checked against the key TLS saw here.
		InsecureSkipVerify: true,
		VerifyPeerCertificate: func(raw [][]byte, _ [][]*x509.Certificate) error {
			if len(raw) == 0 {
				return errors.New("no certificate")
			}
			c, err := x509.ParseCertificate(raw[0])
			if err != nil {
				return err
			}
			mu.Lock()
			peer = devicekey.Fingerprint(c)
			mu.Unlock()
			return nil
		},
	}
	tr := &http.Transport{
		TLSClientConfig:     conf,
		DialContext:         (&net.Dialer{Timeout: 5 * time.Second}).DialContext,
		TLSHandshakeTimeout: 5 * time.Second,
		DisableKeepAlives:   true,
	}
	defer tr.CloseIdleConnections()
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://"+addr+StatementPath, nil)
	if err != nil {
		return nil, err
	}
	res, err := (&http.Client{Transport: tr}).Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	mu.Lock()
	got := peer
	mu.Unlock()
	if got == current {
		return nil, errStillThere
	}
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("the atrium there has no statement (%d)", res.StatusCode)
	}
	var st Statement
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<16)).Decode(&st); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrBadStatement, err)
	}
	if b, err := VerifyHandover(st, current, got, seen); err == nil {
		return &Offer{Atrium: got, Name: "styli-" + got[:8], Addr: addr, Addrs: b.Addrs, By: b.ByName, ByID: b.By, At: b.At, Handover: true}, nil
	}
	b, err := Verify(st, got, known, seen)
	if err != nil {
		return nil, err
	}
	by := b.ByName
	if d, ok := find(known, b.By); ok && d.Name != "" {
		by = d.Name // what the atrium called it, rather than what it says of itself
	}
	return &Offer{Atrium: got, Name: "styli-" + got[:8], Addr: addr, Addrs: b.Addrs, By: by, ByID: b.By, At: b.At}, nil
}
