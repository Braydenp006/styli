package pairing

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"slices"
	"time"

	"filippo.io/cpace"

	"styli/core/internal/devicekey"
	"styli/core/internal/recovery"
)

// Join pairs this device with the atrium at addr (host:port of its sync port)
// using the magic words. compare shows the emoji to the person and reports
// whether they match the atrium's screen. It returns the atrium's key ID,
// which the caller saves: from then on sync only talks to that key.
func Join(ctx context.Context, addr string, key *devicekey.Key, typedWords, name string, compare func([]Symbol) bool) (string, error) {
	return join(ctx, addr, key, typedWords, name, compare, nil)
}

// ErrSameAtrium means the atrium a device tried to confirm is the one it
// already follows: it was not lost.
var ErrSameAtrium = errors.New("pairing: this is the atrium this device already follows")

// ErrClock means this device's clock is more than a day ahead of the new atrium's, so the confirmation it signs would be
// refused everywhere (recovery.Ahead).
var ErrClock = errors.New("pairing: this device's clock is more than a day ahead of the atrium's")

// ConfirmAtrium confirms, from a device that followed the lost atrium, the new
// atrium at addr that replaces it (see recovery). It is pairing's words and
// emoji, then the device signs a statement that this is its atrium now and
// sends it with the device list it kept (known), so the new atrium knows the
// devices even if it started from nothing. current is the atrium this device
// followed. It returns the new atrium's key ID, which the caller saves.
func ConfirmAtrium(ctx context.Context, addr string, key *devicekey.Key, typedWords, name, current string, known []recovery.KnownDevice, compare func([]Symbol) bool) (string, error) {
	if recovery.Revoked(known, key.ID) {
		return "", ErrRevokedKey // a removed device can never confirm a new atrium
	}
	if recovery.HasAdmins(known) && !slices.ContainsFunc(known, func(d recovery.KnownDevice) bool { return d.ID == key.ID && d.Admin }) {
		return "", ErrNotAdmin // its statement would be refused by every other device (recovery.Verify)
	}
	return join(ctx, addr, key, typedWords, name, compare, &confirming{addr: addr, current: current, known: known})
}

type confirming struct {
	addr, current string
	known         []recovery.KnownDevice
}

func join(ctx context.Context, addr string, key *devicekey.Key, typedWords, name string, compare func([]Symbol) bool, cf *confirming) (string, error) {
	words, err := NormalizeWords(typedWords)
	if err != nil {
		return "", err
	}
	if !ValidName(name) {
		return "", ErrBadName
	}

	// The atrium's key is not known yet: the words are what prove it is the
	// right one. TLS still checks that the atrium holds the key it shows.
	var atriumID string
	conf := &tls.Config{
		MinVersion:         tls.VersionTLS13,
		Certificates:       []tls.Certificate{key.Cert},
		InsecureSkipVerify: true, // replaced by the PAKE below, which binds this key
		VerifyPeerCertificate: func(raw [][]byte, _ [][]*x509.Certificate) error {
			id, err := certID(raw)
			atriumID = id
			return err
		},
	}
	d := tls.Dialer{NetDialer: &net.Dialer{Timeout: 10 * time.Second}, Config: conf}
	c, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return "", fmt.Errorf("pairing: cannot reach the atrium at %s: %w", addr, err)
	}
	conn := c.(*tls.Conn)
	defer conn.Close()
	cs := conn.ConnectionState()
	exporter, err := cs.ExportKeyingMaterial(ExporterLabel, nil, ExporterLen)
	if err != nil {
		return "", err
	}

	// Every request goes over this one connection, because the PAKE is bound
	// to it. If it drops, pairing has to start again.
	used := false
	cl := &http.Client{Transport: &http.Transport{
		DialTLSContext: func(context.Context, string, string) (net.Conn, error) {
			if used {
				return nil, errors.New("pairing: the connection to the atrium was lost; start again")
			}
			used = true
			return conn, nil
		},
	}}
	p := peer{cl, "https://" + addr}
	if cf != nil && atriumID == cf.current {
		return "", ErrSameAtrium
	}

	msgA, st, err := cpace.Start(words, contextInfo(key.ID, atriumID, exporter))
	if err != nil {
		return "", err
	}
	var started struct {
		MsgB  []byte `json:"msg_b"`
		Proof []byte `json:"proof"`
	}
	start := map[string]any{"msg_a": msgA, "name": name}
	if cf != nil {
		start["confirm"] = true
	}
	if err := p.call(ctx, "POST", "/pair/v1/start", start, &started); err != nil {
		// With no pairing open, the atrium refuses an unknown key during the
		// TLS handshake; TLS 1.3 reports that on the first request.
		// Go reports that alert from the other side as a "remote error"
		// with an unexported type, so it is recognised by its message.
		var op *net.OpError
		if errors.As(err, &op) && op.Op == "remote error" && op.Err != nil && op.Err.Error() == "tls: bad certificate" {
			return "", ErrNoPairing
		}
		return "", err
	}
	shared, err := st.Finish(started.MsgB)
	if err != nil {
		return "", ErrWrongWords
	}
	// Send our proof even if theirs is wrong, so the atrium's screen says at
	// once that the words did not match.
	var confirmed struct {
		Emoji []Symbol `json:"emoji"`
	}
	cerr := p.call(ctx, "POST", "/pair/v1/confirm", map[string]any{"proof": proof(shared, "device")}, &confirmed)
	if !hmac.Equal(started.Proof, proof(shared, "atrium")) {
		return "", ErrWrongWords
	}
	if cerr != nil {
		return "", cerr
	}

	// Our own emoji, worked out here; the atrium's copy must agree.
	mine := emojiFor(exporter, atriumID, key.ID)
	if !sameEmoji(mine, confirmed.Emoji) || !compare(mine) {
		p.call(ctx, "POST", "/pair/v1/cancel", nil, nil)
		return "", ErrCancelled
	}
	// The approval may be refused because the pairing already ended (it was
	// cancelled on the atrium, or timed out): the status below says which.
	p.call(ctx, "POST", "/pair/v1/approve", nil, nil)
	// Wait for the person to approve on the atrium too.
	vouched := false
	for {
		var s Status
		if err := p.call(ctx, "GET", "/pair/v1/status", nil, &s); err != nil {
			return "", err
		}
		switch s.Phase {
		case Paired:
			if cf != nil && !vouched {
				return "", errors.New("pairing: the atrium did not wait for this device's confirmation")
			}
			return atriumID, nil
		case Vouching:
			if cf == nil || vouched {
				break // not asked of a device that pairs; sent already
			}
			// Both sides approved: this device now says, under its own key,
			// that this is its atrium. Its other devices check that.
			stmt, err := recovery.Sign(key, recovery.Body{Kind: recovery.KindRecovery, Atrium: atriumID, Addrs: []string{cf.addr}, Epoch: s.Epoch, ByName: name, At: time.Now().UTC()})
			if err != nil {
				p.call(ctx, "POST", "/pair/v1/cancel", nil, nil)
				return "", err
			}
			list := cf.known
			if list == nil {
				list = []recovery.KnownDevice{}
			}
			if err := p.call(ctx, "POST", "/pair/v1/vouch", map[string]any{"statement": stmt, "devices": list}, nil); err != nil {
				return "", err
			}
			vouched = true
			continue
		case Comparing:
		case Cancelled:
			return "", ErrCancelled
		default:
			return "", fmt.Errorf("pairing: %s", s.Reason)
		}
		select {
		case <-ctx.Done():
			p.call(context.Background(), "POST", "/pair/v1/cancel", nil, nil)
			return "", ctx.Err()
		case <-time.After(time.Second):
		}
	}
}

func sameEmoji(a, b []Symbol) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

type peer struct {
	cl   *http.Client
	base string
}

// errorCodes turns the atrium's answers back into this package's errors.
var errorCodes = map[string]error{
	"no_pairing":     ErrNoPairing,
	"wrong_words":    ErrWrongWords,
	"known_key":      ErrKnownKey,
	"revoked_key":    ErrRevokedKey,
	"bad_name":       ErrBadName,
	"recovering":     ErrRecovering,
	"not_recovering": ErrNotRecovering,
	"busy":           ErrBusy,
	"clock":          ErrClock,
}

func (p peer) call(ctx context.Context, method, path string, in, out any) error {
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, p.base+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := p.cl.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	b, err := io.ReadAll(io.LimitReader(res.Body, 1<<16))
	if err != nil {
		return err
	}
	if res.StatusCode != http.StatusOK {
		var e struct{ Code, Error string }
		json.Unmarshal(b, &e)
		if known := errorCodes[e.Code]; known != nil {
			return known
		}
		return fmt.Errorf("pairing: the atrium answered %d: %s", res.StatusCode, e.Error)
	}
	if out != nil {
		return json.Unmarshal(b, out)
	}
	return nil
}

// ErrorCode is the code the atrium sends for a pairing error.
func ErrorCode(err error) string {
	for code, e := range errorCodes {
		if errors.Is(err, e) {
			return code
		}
	}
	return ""
}
