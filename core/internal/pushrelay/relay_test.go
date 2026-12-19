package pushrelay

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type spySender struct {
	calls []WakeRequest
}

func (s *spySender) Send(_ context.Context, platform, token string) error {
	s.calls = append(s.calls, WakeRequest{Platform: platform, Token: token})
	return nil
}

func TestRelayValidationAndRateLimit(t *testing.T) {
	now := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	spy := &spySender{}
	h := &Handler{Sender: spy, Secret: "s3cret", MinGap: 5 * time.Second, Now: func() time.Time { return now }}

	post := func(body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, "/v1/wake", strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer s3cret")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}

	// Rejects a wrong secret.
	bad := httptest.NewRequest(http.MethodPost, "/v1/wake", strings.NewReader(`{"platform":"ios","token":"abc"}`))
	bad.Header.Set("Authorization", "Bearer nope")
	bw := httptest.NewRecorder()
	h.ServeHTTP(bw, bad)
	if bw.Code != http.StatusUnauthorized || len(spy.calls) != 0 {
		t.Fatalf("wrong secret: got %d, want 401", bw.Code)
	}

	// Rejects unknown fields (never allows note text or extra data).
	if w := post(`{"platform":"ios","token":"abc","text":"secret note"}`); w.Code != http.StatusBadRequest {
		t.Fatalf("extra field: got %d, want 400", w.Code)
	}
	// Rejects invalid platform or empty token.
	if w := post(`{"platform":"web","token":"abc"}`); w.Code != http.StatusBadRequest {
		t.Fatalf("bad platform: got %d, want 400", w.Code)
	}
	if w := post(`{"platform":"ios","token":""}`); w.Code != http.StatusBadRequest {
		t.Fatalf("empty token: got %d, want 400", w.Code)
	}

	// Valid wake-up succeeds and delivers.
	if w := post(`{"platform":"ios","token":"ab01"}`); w.Code != http.StatusAccepted {
		t.Fatalf("valid wake: got %d %s", w.Code, w.Body.String())
	}
	if len(spy.calls) != 1 || spy.calls[0].Platform != "ios" || spy.calls[0].Token != "ab01" {
		t.Fatalf("calls: %+v", spy.calls)
	}

	// Second wake-up within MinGap is throttled (202, no second upstream send).
	now = now.Add(2 * time.Second)
	if w := post(`{"platform":"ios","token":"ab01"}`); w.Code != http.StatusAccepted {
		t.Fatalf("throttled wake: got %d", w.Code)
	}
	if len(spy.calls) != 1 {
		t.Fatalf("expected throttle, got %d calls", len(spy.calls))
	}

	// After MinGap, wake-up delivers again.
	now = now.Add(4 * time.Second)
	if w := post(`{"platform":"ios","token":"ab01"}`); w.Code != http.StatusAccepted {
		t.Fatalf("after gap: got %d", w.Code)
	}
	if len(spy.calls) != 2 {
		t.Fatalf("expected 2 calls after gap, got %d", len(spy.calls))
	}

	// A token with characters its platform never uses is refused, so "ab01?1"
	// can't dodge the limit as a new key for the same phone.
	for _, body := range []string{
		`{"platform":"ios","token":"ab01?1"}`,
		`{"platform":"ios","token":"ab01#x"}`,
		`{"platform":"ios","token":"../ab01"}`,
		`{"platform":"android","token":"abc/def"}`,
	} {
		if w := post(body); w.Code != http.StatusBadRequest {
			t.Fatalf("%s: got %d, want 400", body, w.Code)
		}
	}
	if w := post(`{"platform":"android","token":"cX9_k-2:APA91b"}`); w.Code != http.StatusAccepted {
		t.Fatalf("FCM-style token: got %d, want 202", w.Code)
	}
}
