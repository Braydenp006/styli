// Package pushrelay is the minimal, stateless wake-up push relay for Styli's
// opt-in Cloud notifications (docs/NOTIFICATIONS.md, step 7).
//
// Privacy rule: the relay accepts ONLY {platform, token} and sends an empty
// wake-up push (APNs content-available:1 / FCM data:{wake:1}). It never sees
// note content, titles, or notification text — the device fetches what happened
// directly from its paired atrium over mutual TLS.
package pushrelay

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/subtle"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const (
	maxBody  = 2048
	maxToken = 512
)

// WakeRequest is the only payload accepted by POST /v1/wake.
type WakeRequest struct {
	Platform string `json:"platform"` // "ios" or "android"
	Token    string `json:"token"`
}

// Sender delivers a silent wake-up to APNs or FCM.
type Sender interface {
	Send(ctx context.Context, platform, token string) error
}

// Handler serves POST /v1/wake and GET /healthz with per-token rate limiting.
type Handler struct {
	Sender Sender
	// Secret is the shared secret atriums send as "Authorization: Bearer <secret>". Empty refuses every wake-up.
	Secret  string
	MinGap  time.Duration // minimum time between wake-ups to the same token (default 5s)
	Now     func() time.Time
	mu      sync.Mutex
	lastHit map[string]time.Time
}

// ServeHTTP routes /healthz and /v1/wake.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/healthz":
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"ok":true}`))
	case r.Method == http.MethodPost && r.URL.Path == "/v1/wake":
		h.wake(w, r)
	default:
		http.NotFound(w, r)
	}
}

func (h *Handler) wake(w http.ResponseWriter, r *http.Request) {
	got := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	if h.Secret == "" || subtle.ConstantTimeCompare([]byte(got), []byte(h.Secret)) != 1 {
		writeErr(w, http.StatusUnauthorized, "unauthorized", "wrong or missing relay secret")
		return
	}
	var req WakeRequest
	dec := json.NewDecoder(io.LimitReader(r.Body, maxBody))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil || dec.More() {
		writeErr(w, http.StatusBadRequest, "bad_request", "invalid JSON")
		return
	}
	req.Platform = strings.ToLower(strings.TrimSpace(req.Platform))
	req.Token = strings.TrimSpace(req.Token)
	if req.Platform != "ios" && req.Platform != "android" {
		writeErr(w, http.StatusBadRequest, "bad_platform", "platform must be ios or android")
		return
	}
	if req.Token == "" || len(req.Token) > maxToken || !tokenChars(req.Platform, req.Token) {
		writeErr(w, http.StatusBadRequest, "bad_token", "invalid push token")
		return
	}
	if h.rateLimited(req.Platform + ":" + req.Token) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusAccepted)
		w.Write([]byte(`{"ok":true,"throttled":true}`))
		return
	}
	if h.Sender == nil {
		writeErr(w, http.StatusServiceUnavailable, "not_configured", "push sender is not configured")
		return
	}
	if err := h.Sender.Send(r.Context(), req.Platform, req.Token); err != nil {
		writeErr(w, http.StatusBadGateway, "upstream_failed", "push delivery failed")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	w.Write([]byte(`{"ok":true}`))
}

func (h *Handler) rateLimited(key string) bool {
	gap := h.MinGap
	if gap <= 0 {
		gap = 5 * time.Second
	}
	now := time.Now
	if h.Now != nil {
		now = h.Now
	}
	t := now()
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.lastHit == nil {
		h.lastHit = map[string]time.Time{}
	}
	if prev, ok := h.lastHit[key]; ok && t.Sub(prev) < gap {
		return true
	}
	if len(h.lastHit) > 10000 { // simple bound against unbounded map growth
		cutoff := t.Add(-gap)
		for k, v := range h.lastHit {
			if v.Before(cutoff) {
				delete(h.lastHit, k)
			}
		}
	}
	h.lastHit[key] = t
	return false
}

// tokenChars says the token has only the characters its platform uses: hex for
// APNs, letters, digits, '-', '_' and ':' for FCM. The token goes into Apple's
// URL path and is the rate-limit key, so "abc?1" must not pass as a new token
// for the same phone.
func tokenChars(platform, token string) bool {
	for _, c := range token {
		switch {
		case c >= '0' && c <= '9', c >= 'a' && c <= 'f', c >= 'A' && c <= 'F':
		case platform == "android" && (c >= 'g' && c <= 'z' || c >= 'G' && c <= 'Z' || c == '-' || c == '_' || c == ':'):
		default:
			return false
		}
	}
	return true
}

func writeErr(w http.ResponseWriter, status int, code, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]string{"code": code, "error": msg})
}

// ---- APNs & FCM senders ----

// APNsConfig holds the Apple Push Notification service token-auth credentials.
type APNsConfig struct {
	KeyPEM   []byte // PKCS#8 .p8 ECDSA P-256 private key
	KeyID    string
	TeamID   string
	BundleID string
	Sandbox  bool
	Client   *http.Client // optional; defaults to a 10s-timeout client
}

// FCMConfig holds the Firebase Cloud Messaging HTTP v1 credentials.
type FCMConfig struct {
	ProjectID string
	TokenFunc func(ctx context.Context) (string, error) // returns OAuth2 Bearer token
	Client    *http.Client
}

// MultiSender routes "ios" to APNs and "android" to FCM.
type MultiSender struct {
	APNs *APNsSender
	FCM  *FCMSender
}

func (m *MultiSender) Send(ctx context.Context, platform, token string) error {
	switch platform {
	case "ios":
		if m.APNs == nil {
			return errors.New("apns not configured")
		}
		return m.APNs.Send(ctx, token)
	case "android":
		if m.FCM == nil {
			return errors.New("fcm not configured")
		}
		return m.FCM.Send(ctx, token)
	default:
		return fmt.Errorf("unknown platform %q", platform)
	}
}

// APNsSender sends silent background wake-ups via APNs HTTP/2 token auth.
type APNsSender struct {
	key      *ecdsa.PrivateKey
	keyID    string
	teamID   string
	bundleID string
	host     string
	client   *http.Client

	mu      sync.Mutex
	jwt     string
	jwtTime time.Time
}

// NewAPNsSender parses the .p8 private key and returns an APNsSender.
func NewAPNsSender(cfg APNsConfig) (*APNsSender, error) {
	block, _ := pem.Decode(cfg.KeyPEM)
	if block == nil {
		return nil, errors.New("apns: invalid PEM key")
	}
	raw, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("apns: parse key: %w", err)
	}
	k, ok := raw.(*ecdsa.PrivateKey)
	if !ok {
		return nil, errors.New("apns: key is not ECDSA")
	}
	host := "https://api.push.apple.com"
	if cfg.Sandbox {
		host = "https://api.sandbox.push.apple.com"
	}
	cl := cfg.Client
	if cl == nil {
		cl = &http.Client{Timeout: 10 * time.Second}
	}
	return &APNsSender{key: k, keyID: cfg.KeyID, teamID: cfg.TeamID, bundleID: cfg.BundleID, host: host, client: cl}, nil
}

// Send delivers an empty content-available wake-up to APNs.
func (a *APNsSender) Send(ctx context.Context, token string) error {
	jwt, err := a.bearer(time.Now())
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.host+"/3/device/"+token, bytes.NewReader([]byte(`{"aps":{"content-available":1}}`)))
	if err != nil {
		return err
	}
	req.Header.Set("authorization", "bearer "+jwt)
	req.Header.Set("apns-topic", a.bundleID)
	req.Header.Set("apns-push-type", "background")
	req.Header.Set("apns-priority", "5")
	req.Header.Set("content-type", "application/json")
	resp, err := a.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("apns: status %d", resp.StatusCode)
	}
	return nil
}

func (a *APNsSender) bearer(now time.Time) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.jwt != "" && now.Sub(a.jwtTime) < 45*time.Minute { // Apple refuses tokens older than an hour
		return a.jwt, nil
	}
	t := jwt.NewWithClaims(jwt.SigningMethodES256, jwt.MapClaims{"iss": a.teamID, "iat": now.Unix()})
	t.Header["kid"] = a.keyID
	signed, err := t.SignedString(a.key)
	if err != nil {
		return "", err
	}
	a.jwt, a.jwtTime = signed, now
	return a.jwt, nil
}

// FCMSender sends data-only wake-ups via FCM HTTP v1.
type FCMSender struct {
	projectID string
	tokenFunc func(context.Context) (string, error)
	endpoint  string
	client    *http.Client
}

// NewFCMSender creates an FCMSender for the given Firebase project.
func NewFCMSender(cfg FCMConfig) *FCMSender {
	cl := cfg.Client
	if cl == nil {
		cl = &http.Client{Timeout: 10 * time.Second}
	}
	return &FCMSender{
		projectID: cfg.ProjectID,
		tokenFunc: cfg.TokenFunc,
		endpoint:  fmt.Sprintf("https://fcm.googleapis.com/v1/projects/%s/messages:send", cfg.ProjectID),
		client:    cl,
	}
}

// Send delivers a data-only wake-up message to FCM.
func (f *FCMSender) Send(ctx context.Context, token string) error {
	tok, err := f.tokenFunc(ctx)
	if err != nil {
		return err
	}
	body, _ := json.Marshal(map[string]any{
		"message": map[string]any{
			"token":   token,
			"data":    map[string]string{"wake": "1"},
			"android": map[string]string{"priority": "high"},
		},
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, f.endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("Content-Type", "application/json")
	resp, err := f.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("fcm: status %d", resp.StatusCode)
	}
	return nil
}
