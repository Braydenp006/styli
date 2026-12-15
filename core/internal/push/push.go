// Package push holds the atrium's registered device push tokens and sends
// empty wake-up requests to the push relay when new activity happens
// (docs/NOTIFICATIONS.md, step 7). Tokens stay in configDir and are never synced.
package push

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"styli/core/internal/atomicfile"
)

const (
	fileName = "push-tokens.json"
	maxToken = 512
)

// ErrBadPlatform or ErrBadToken are returned on invalid registration input.
var (
	ErrBadPlatform = errors.New("push: platform must be ios or android")
	ErrBadToken    = errors.New("push: invalid push token")
)

// Registration is one paired device's push token.
type Registration struct {
	Platform string    `json:"platform"`
	Token    string    `json:"token"`
	Updated  time.Time `json:"updated"`
}

// Store persists push tokens per device ID and sends debounced wake-ups.
type Store struct {
	path     string
	relayURL string
	secret   string
	client   *http.Client
	debounce time.Duration
	logf     func(string, ...any)

	mu     sync.Mutex
	tokens map[string]Registration
	timer  *time.Timer

	// Trusted, if set, says whether a device may still be woken: a revoked device's token is skipped.
	Trusted func(deviceID string) bool
}

// Open loads or initializes the push token store in configDir.
// relayURL is the base URL of styli-relay and secret the relay's shared secret; cloud wake-ups are off unless both are
// given and the URL is https (plain http only to this machine, for tests and a local proxy).
func Open(configDir, relayURL, secret string, logf func(string, ...any)) *Store {
	if logf == nil {
		logf = func(string, ...any) {}
	}
	relayURL = strings.TrimRight(strings.TrimSpace(relayURL), "/")
	if relayURL != "" && (secret == "" || !safeRelay(relayURL)) {
		logf("push: the relay needs an https address and STYLI_PUSH_RELAY_SECRET; cloud notifications are off")
		relayURL = ""
	}
	s := &Store{
		path:     filepath.Join(configDir, fileName),
		relayURL: relayURL,
		secret:   secret,
		client:   &http.Client{Timeout: 10 * time.Second},
		debounce: 2 * time.Second,
		logf:     logf,
		tokens:   map[string]Registration{},
	}
	if b, err := os.ReadFile(s.path); err == nil {
		_ = json.Unmarshal(b, &s.tokens)
	}
	return s
}

func safeRelay(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return false
	}
	if u.Scheme == "https" {
		return true
	}
	ip := net.ParseIP(u.Hostname())
	return u.Scheme == "http" && (u.Hostname() == "localhost" || (ip != nil && ip.IsLoopback()))
}

// Available reports whether a push relay URL is configured on this atrium.
func (s *Store) Available() bool { return s != nil && s.relayURL != "" }

// Register saves a device's push token, or removes it when token is empty.
func (s *Store) Register(deviceID, platform, token string) error {
	if s == nil {
		return nil
	}
	platform = strings.ToLower(strings.TrimSpace(platform))
	token = strings.TrimSpace(token)
	s.mu.Lock()
	defer s.mu.Unlock()
	if token == "" {
		delete(s.tokens, deviceID)
		return s.saveLocked()
	}
	if platform != "ios" && platform != "android" {
		return ErrBadPlatform
	}
	if len(token) > maxToken {
		return ErrBadToken
	}
	s.tokens[deviceID] = Registration{Platform: platform, Token: token, Updated: time.Now().UTC()}
	return s.saveLocked()
}

// Get returns a device's registration, if any.
func (s *Store) Get(deviceID string) (Registration, bool) {
	if s == nil {
		return Registration{}, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.tokens[deviceID]
	return r, ok
}

// Revoke removes a device's push token so revoked devices are never woken.
func (s *Store) Revoke(deviceID string) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.tokens[deviceID]; ok {
		delete(s.tokens, deviceID)
		_ = s.saveLocked()
	}
}

func (s *Store) saveLocked() error {
	b, err := json.MarshalIndent(s.tokens, "", "  ")
	if err != nil {
		return err
	}
	_, err = atomicfile.Write(s.path, bytes.NewReader(b), true)
	return err
}

// Wake schedules a debounced empty wake-up to all registered devices.
func (s *Store) Wake() {
	if s == nil || s.relayURL == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.tokens) == 0 {
		return
	}
	if s.timer != nil {
		return // already scheduled
	}
	s.timer = time.AfterFunc(s.debounce, func() {
		s.mu.Lock()
		s.timer = nil
		list := s.wakeListLocked()
		s.mu.Unlock()
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		for _, r := range list {
			s.sendWake(ctx, r)
		}
	})
}

// WakeNow sends empty wake-ups immediately (useful in tests).
func (s *Store) WakeNow(ctx context.Context) {
	if s == nil || s.relayURL == "" {
		return
	}
	s.mu.Lock()
	list := s.wakeListLocked()
	s.mu.Unlock()
	for _, r := range list {
		s.sendWake(ctx, r)
	}
}

// wakeListLocked is every registration whose device is still trusted; the caller holds mu.
func (s *Store) wakeListLocked() []Registration {
	list := make([]Registration, 0, len(s.tokens))
	for id, r := range s.tokens {
		if s.Trusted == nil || s.Trusted(id) {
			list = append(list, r)
		}
	}
	return list
}

func (s *Store) sendWake(ctx context.Context, r Registration) {
	body, _ := json.Marshal(map[string]string{"platform": r.Platform, "token": r.Token})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.relayURL+"/v1/wake", bytes.NewReader(body))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+s.secret)
	resp, err := s.client.Do(req)
	if err != nil {
		s.logf("push: wake %s failed: %v", r.Platform, err)
		return
	}
	resp.Body.Close()
	if resp.StatusCode >= 300 {
		s.logf("push: wake %s returned %d", r.Platform, resp.StatusCode)
	}
}
