package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestStats(t *testing.T) {
	xs := []float64{10, 3, 8, 1, 9, 2, 7, 4, 6, 5}
	median, p95, max := stats(xs)
	if median != 5.5 {
		t.Errorf("median = %v, want 5.5", median)
	}
	// sorted[ceil(0.95*10)-1] is sorted[9].
	if p95 != 10 {
		t.Errorf("p95 = %v, want 10", p95)
	}
	if max != 10 {
		t.Errorf("max = %v, want 10", max)
	}

	median, p95, max = stats(nil)
	if median != 0 || p95 != 0 || max != 0 {
		t.Errorf("empty series = %v %v %v, want zeros", median, p95, max)
	}
}

// testEnv seeds five notes and returns the wrapped handler for that vault.
func testEnv(t *testing.T, window bool) http.Handler {
	t.Helper()
	e, err := setup(5, spikeAddr)
	if err != nil {
		t.Fatalf("setup: %v", err)
	}
	t.Cleanup(e.Close)
	return handler(e.h, window, func([]byte) {})
}

func get(t *testing.T, h http.Handler, method, target, host string, body string, origin string) *httptest.ResponseRecorder {
	t.Helper()
	var r *http.Request
	if body == "" {
		r = httptest.NewRequest(method, target, nil)
	} else {
		r = httptest.NewRequest(method, target, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
	}
	r.Host = host
	if origin != "" {
		r.Header.Set("Origin", origin)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}

func TestIndexLoadsTheScript(t *testing.T) {
	h := testEnv(t, false)
	rec := get(t, h, http.MethodGet, "http://127.0.0.1:7878/", "127.0.0.1:7878", "", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET / = %d, want 200", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "/spike/measure.js") {
		t.Errorf("GET / does not load /spike/measure.js")
	}
}

func TestWindowRequestIsAccepted(t *testing.T) {
	h := testEnv(t, true)
	if rec := get(t, h, http.MethodGet, "http://wails/api/notes", "wails", "", ""); rec.Code != http.StatusOK {
		t.Errorf("GET /api/notes from the window = %d, want 200", rec.Code)
	}
	rec := get(t, h, http.MethodPost, "http://wails/api/render", "wails", `{"text":"# hi"}`, "wails://wails")
	if rec.Code == http.StatusForbidden {
		t.Errorf("POST /api/render from the window = 403, want it accepted")
	}
}

func TestBrowserRequestFromAnotherHostIsRefused(t *testing.T) {
	h := testEnv(t, false)
	if rec := get(t, h, http.MethodGet, "http://evil.example/api/notes", "evil.example", "", ""); rec.Code != http.StatusForbidden {
		t.Errorf("GET /api/notes from evil.example = %d, want 403", rec.Code)
	}
}
