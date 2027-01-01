// Package recovery brings the devices back together after the atrium is lost
// (see docs/ATRIUM-HANDOVER.md, "Recovery"). A new atrium starts from whatever
// there is (a backup, a device's folder, or nothing) with a new key. One
// trusted device confirms it with the magic words and emoji, as in pairing,
// and signs a statement saying so. Every other device checks that statement
// against the device list it keeps, and follows the new atrium after one tap.
//
// No cryptography is written here: the signature is Ed25519 from Go's standard
// library, made with the device's own key (see devicekey). This package only
// decides what is signed and who is believed.
package recovery

import (
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"time"

	"styli/core/internal/devicekey"
)

// The kinds of statement. KindRecovery: a device confirming a new atrium after
// the old one was lost; believed if a device in the reader's list signed it
// (Verify), and followed after a tap. KindHandover: the old atrium saying a new
// one took over from it; believed if the atrium the reader follows signed it
// (VerifyHandover), and followed without asking.
const (
	KindRecovery = "recovery"
	KindHandover = "handover"
)

// signLabel goes in front of every signed body, so a signature made here can
// never be taken for one made for anything else.
const signLabel = "styli atrium statement v1\x00"

// Body is what a statement says.
type Body struct {
	Kind   string    `json:"kind"`
	Atrium string    `json:"atrium"`  // the new atrium's key ID
	Addrs  []string  `json:"addrs"`   // where the confirming device reached it
	Epoch  string    `json:"epoch"`   // the new atrium's epoch when it was confirmed
	By     string    `json:"by"`      // the key ID of the device that confirmed it (a handover: the old atrium)
	ByName string    `json:"by_name"` // that device's name
	At     time.Time `json:"at"`
	// Seq is the old atrium's change counter at a handover: the new atrium
	// carries on from it, so devices that follow need no full check.
	Seq uint64 `json:"seq,omitempty"`
}

// Statement is a signed Body. Body holds the exact bytes that were signed, so
// nothing is lost or reordered by decoding and encoding it again. Key is the
// signer's public key; it is believed only if its fingerprint is a device in
// the reader's own list (see Verify).
type Statement struct {
	Body []byte `json:"body"` // JSON of a Body
	Key  []byte `json:"key"`  // the signer's public key (SubjectPublicKeyInfo, DER)
	Sig  []byte `json:"sig"`  // Ed25519 over signLabel followed by Body
}

// Why a statement is not believed.
var (
	ErrBadStatement  = errors.New("recovery: the statement is not valid")
	ErrUnknownSigner = errors.New("recovery: the statement was signed by a device this one does not know")
	ErrRevokedSigner = errors.New("recovery: the statement was signed by a device that was removed")
	ErrBadSignature  = errors.New("recovery: the statement's signature does not check out")
	ErrOtherAtrium   = errors.New("recovery: the statement is about another atrium")
	ErrNotAdmin      = errors.New("recovery: the statement was signed by a device that can't pair new devices")
	ErrStale         = errors.New("recovery: the statement is older than this device's last sync with its atrium")
	ErrFuture        = errors.New("recovery: the statement is dated more than a day from now; check the clock of the device that made it")
)

// Slack is how far before a device last reached its atrium a statement may
// still be dated: clocks differ between devices, and Seen is kept hourly.
const Slack = 2 * time.Hour

// timeNow is the reader's clock; tests move it.
var timeNow = time.Now

// fresh says a statement made at at can be about the atrium this device
// follows being gone: that atrium was not seen well after it. seen is zero for
// a device that never kept it, and then any statement is fresh.
func fresh(at, seen time.Time) bool {
	return seen.IsZero() || !at.Before(seen.Add(-Slack))
}

// Ahead is how far in the future a recovery may be dated. One dated further would stay "fresh" long after the atrium
// it is about was back, so it is refused; clocks a few hours out still work.
const Ahead = 24 * time.Hour

// Future says a statement made at at is dated too far ahead of now to be believed.
func Future(at, now time.Time) bool { return at.After(now.Add(Ahead)) }

// Sign makes a statement with the device key k. b.By is filled in from k.
func Sign(k *devicekey.Key, b Body) (Statement, error) {
	priv, ok := k.Cert.PrivateKey.(ed25519.PrivateKey)
	if !ok || k.Cert.Leaf == nil {
		return Statement{}, errors.New("recovery: this device's key cannot sign")
	}
	b.By = k.ID
	body, err := json.Marshal(b)
	if err != nil {
		return Statement{}, err
	}
	spki := k.Cert.Leaf.RawSubjectPublicKeyInfo
	return Statement{Body: body, Key: spki, Sig: ed25519.Sign(priv, append([]byte(signLabel), body...))}, nil
}

// Read checks that a statement is well formed and correctly signed by the key
// it carries, and that the key is the one Body.By names. It does not say
// whether that key is to be trusted: Verify does.
func Read(s Statement) (Body, error) {
	var b Body
	if err := json.Unmarshal(s.Body, &b); err != nil {
		return Body{}, fmt.Errorf("%w: %v", ErrBadStatement, err)
	}
	if (b.Kind != KindRecovery && b.Kind != KindHandover) || !validID(b.Atrium) || !validID(b.By) || b.Atrium == b.By || b.At.IsZero() {
		return Body{}, ErrBadStatement
	}
	pub, err := x509.ParsePKIXPublicKey(s.Key)
	if err != nil {
		return Body{}, fmt.Errorf("%w: %v", ErrBadStatement, err)
	}
	ed, ok := pub.(ed25519.PublicKey)
	if !ok {
		return Body{}, ErrBadStatement
	}
	// A device's ID is the hash of exactly these bytes (devicekey.Fingerprint),
	// so a key that hashes to By is By's key.
	sum := sha256.Sum256(s.Key)
	if hex.EncodeToString(sum[:]) != b.By {
		return Body{}, ErrBadStatement
	}
	if !ed25519.Verify(ed, append([]byte(signLabel), s.Body...), s.Sig) {
		return Body{}, ErrBadSignature
	}
	return b, nil
}

// Verify reads a statement and checks that it is about the atrium with key
// atriumID (the one the reader is talking to) and was signed by a device in
// known that was not removed.
//
// When any device in known can pair new devices, only such a device is
// believed: so one stolen phone without that switch can't move the others. And
// a statement dated well before seen, when this device's atrium last answered
// it, is not believed: the atrium was still there after it was made, so it is
// an old one used again. Nothing expires: a device that hasn't synced since
// believes it as before. One dated more than a day ahead is refused (Ahead).
func Verify(s Statement, atriumID string, known []KnownDevice, seen time.Time) (Body, error) {
	b, err := Read(s)
	if err != nil {
		return Body{}, err
	}
	if b.Kind != KindRecovery {
		return Body{}, ErrBadStatement
	}
	if b.Atrium != atriumID {
		return Body{}, ErrOtherAtrium
	}
	d, ok := find(known, b.By)
	switch {
	case !ok:
		return Body{}, ErrUnknownSigner
	case d.Revoked:
		return Body{}, ErrRevokedSigner
	case HasAdmins(known) && !d.Admin:
		return Body{}, ErrNotAdmin
	case !fresh(b.At, seen):
		return Body{}, ErrStale
	case Future(b.At, timeNow()):
		return Body{}, ErrFuture
	}
	return b, nil
}

// idRe is a key ID: the hex SHA-256 of a public key, in lower case.
var idRe = regexp.MustCompile(`^[0-9a-f]{64}$`)

func validID(id string) bool { return idRe.MatchString(id) }

// ErrNotFromMyAtrium means a handover statement was not signed by the atrium
// the reader follows.
var ErrNotFromMyAtrium = errors.New("recovery: the handover was not signed by this device's atrium")

// VerifyHandover reads a handover statement and checks that the atrium the
// reader follows (current) signed it. newAtrium, if not "", must be the atrium
// it names: the one that showed it.
//
// seen, if not zero, is when the current atrium last answered: a handover it
// signed well before then was undone since (it moved back and carried on), so
// it is not followed again. Zero inside a sync pass, where the atrium itself
// says it is moving.
func VerifyHandover(s Statement, current, newAtrium string, seen time.Time) (Body, error) {
	b, err := Read(s)
	if err != nil {
		return Body{}, err
	}
	if b.Kind != KindHandover {
		return Body{}, ErrBadStatement
	}
	if b.By != current {
		return Body{}, ErrNotFromMyAtrium
	}
	if newAtrium != "" && b.Atrium != newAtrium {
		return Body{}, ErrOtherAtrium
	}
	if !fresh(b.At, seen) {
		return Body{}, ErrStale
	}
	return b, nil
}
