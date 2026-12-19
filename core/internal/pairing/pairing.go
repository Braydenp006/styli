// Package pairing adds a new device to the atrium with four magic words and
// an emoji check. See "Devices and pairing" in docs/DESIGN.md.
//
// How it works, for both sides:
//
//  1. The atrium opens a pairing window (5 minutes) and shows four words.
//  2. The device connects to the atrium's sync port over TLS 1.3, each side
//     showing its own key. Neither knows the other's key yet.
//  3. The two run CPace (a PAKE, from filippo.io/cpace) with the words as the
//     password, bound to both keys and to this exact TLS connection. Each side
//     then proves it got the same result. Wrong words, or anyone relaying the
//     connection, makes that proof fail, and the words are used up after one
//     try either way.
//  4. Both screens show six emoji, worked out from this TLS connection and both
//     keys (not from the PAKE, so a flaw in one check is caught by the other).
//     The person confirms on both devices.
//  5. Only then does the atrium add the device's key to its paired devices, and
//     the device saves the atrium's key. From then on sync uses those keys.
//
// No cryptography is written here: CPace, HKDF, HMAC, SHA-256 and TLS all come
// from vetted libraries. This package only decides what goes into them.
package pairing

import (
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"filippo.io/cpace"

	"styli/core/internal/devicekey"
)

const (
	WordCount  = 4
	EmojiCount = 6
	// Window is how long the words work, and how long the emoji wait to be
	// compared.
	Window = 5 * time.Minute
	// StartedFor is how long a device that used the words has to prove it knew them. A device that starts and never
	// finishes would otherwise hold the pairing until Window ends.
	StartedFor = 30 * time.Second

	protocolLabel = "styli pairing v1"
	// ExporterLabel names the value both sides take from their TLS connection.
	ExporterLabel = "EXPORTER-styli-pairing-v1"
)

var (
	ErrNoPairing  = errors.New("pairing: no pairing is open for this device")
	ErrWrongWords = errors.New("pairing: the words did not match")
	ErrKnownKey   = errors.New("pairing: this device's key is already paired")
	ErrRevokedKey = errors.New("pairing: this device's key was revoked")
	// ErrNotAdmin: a device without "Can pair new devices" can't confirm a new
	// atrium while another device has it: the others would not believe it.
	ErrNotAdmin  = errors.New("pairing: only a device that can pair new devices can confirm a new atrium")
	ErrCancelled = errors.New("pairing: cancelled")
	ErrBadWords  = errors.New("pairing: not four magic words")
	ErrBadName   = errors.New("pairing: bad device name")
	// ErrBusy means another network address is already pairing with the atrium: a pairing is kept to the first
	// address that reaches it.
	ErrBusy = errors.New("pairing: another device is pairing with the atrium right now; if it isn't yours, restart pairing on the atrium for new words")
	// ErrRecovering: this atrium replaces a lost one and waits to be confirmed
	// by one of the devices before anything can pair with it.
	ErrRecovering = errors.New("pairing: this atrium is waiting to be confirmed by one of your devices first")
	// ErrNotRecovering: a device tried to confirm an atrium that was not
	// started to replace a lost one.
	ErrNotRecovering = errors.New("pairing: this atrium was not started to replace a lost one")
)

// Symbol is one emoji of the check.
type Symbol struct {
	Char string `json:"char"`
	Name string `json:"name"`
}

// newWords picks WordCount words at random.
func newWords() string {
	out := make([]string, WordCount)
	for i := range out {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(words))))
		if err != nil {
			panic(err) // the OS random source failing is not recoverable
		}
		out[i] = words[n.Int64()]
	}
	return strings.Join(out, "-")
}

var known = func() map[string]bool {
	m := map[string]bool{}
	for _, w := range words {
		m[w] = true
	}
	return m
}()

// NormalizeWords turns what the person typed ("Copper otter, lan  fig")
// into the form both sides use ("copper-otter-lantern-fig"). A word may be
// typed by its first MinPrefix or more letters when they fit only one word. It refuses
// anything that is not four words from the list, so a typing mistake is caught
// here and does not use up the one try.
func NormalizeWords(typed string) (string, error) {
	ws, _ := splitWords(typed)
	if len(ws) != WordCount {
		return "", ErrBadWords
	}
	for i, w := range ws {
		full, ok := expand(w)
		if !ok {
			return "", fmt.Errorf("%w: %q is not one of the words", ErrBadWords, w)
		}
		ws[i] = full
	}
	return strings.Join(ws, "-"), nil
}

// contextInfo binds the PAKE to both keys and to this TLS connection, so the
// result is only the same if the two sides really talk to each other.
func contextInfo(deviceID, atriumID string, exporter []byte) *cpace.ContextInfo {
	return cpace.NewContextInfo(deviceID, atriumID, append([]byte(protocolLabel+"\x00"), exporter...))
}

// proof is what one side sends to show it derived the same key. Each side's
// proof is different, so one cannot simply echo the other's.
func proof(key []byte, who string) []byte {
	b, err := hkdf.Expand(sha256.New, key, protocolLabel+" proof "+who, 32)
	if err != nil {
		panic(err) // only for a length HKDF cannot give
	}
	return b
}

// emojiFor works out the emoji row from the TLS connection and both keys.
func emojiFor(exporter []byte, atriumID, deviceID string) []Symbol {
	h := sha256.New()
	h.Write([]byte(protocolLabel + " emoji\x00"))
	h.Write(exporter)
	h.Write([]byte("\x00" + atriumID + "\x00" + deviceID))
	sum := h.Sum(nil)
	// 6 bits per emoji, taken in order from the hash.
	var acc uint64
	for _, b := range sum[:8] {
		acc = acc<<8 | uint64(b)
	}
	out := make([]Symbol, EmojiCount)
	for i := range out {
		e := emoji[(acc>>(58-6*i))&63]
		out[i] = Symbol{e.Char, e.Name}
	}
	return out
}

// ExporterLen is the length of the value taken from the TLS connection.
const ExporterLen = 32

// certID returns the fingerprint of the first certificate in raw.
func certID(raw [][]byte) (string, error) {
	if len(raw) == 0 {
		return "", errors.New("pairing: no certificate")
	}
	c, err := x509.ParseCertificate(raw[0])
	if err != nil {
		return "", err
	}
	return devicekey.Fingerprint(c), nil
}

// ValidName reports whether a device name is acceptable: up to 100
// characters, none of them control or invisible format characters, not empty.
func ValidName(n string) bool {
	if n == "" || !utf8.ValidString(n) || utf8.RuneCountInString(n) > 100 {
		return false
	}
	for _, r := range n {
		// Format characters (invisible ones, and the controls that turn text
		// right to left) can make one name look like another.
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return false
		}
	}
	return true
}
