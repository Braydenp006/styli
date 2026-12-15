package web

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"styli/core/internal/pairing"
	"styli/core/internal/recovery"
)

type fakeConfirmer struct {
	confirmFn func(ctx context.Context, addr string, typed bool, words string, compare func([]pairing.Symbol) bool) (*recovery.Offer, error)
}

func (f *fakeConfirmer) Offer() *recovery.Offer                  { return nil }
func (f *fakeConfirmer) LookNow(context.Context) *recovery.Offer { return nil }
func (f *fakeConfirmer) Follow() (*recovery.Offer, error)        { return nil, nil }
func (f *fakeConfirmer) Confirm(ctx context.Context, addr string, typed bool, words string, compare func([]pairing.Symbol) bool) (*recovery.Offer, error) {
	return f.confirmFn(ctx, addr, typed, words, compare)
}

func TestConfirmAtriumWindowOnlyAndFlow(t *testing.T) {
	cf := &fakeConfirmer{
		confirmFn: func(ctx context.Context, addr string, typed bool, words string, compare func([]pairing.Symbol) bool) (*recovery.Offer, error) {
			ok := compare([]pairing.Symbol{{Char: "🦊", Name: "fox"}, {Char: "🌙", Name: "moon"}})
			if !ok {
				return nil, pairing.ErrCancelled
			}
			return &recovery.Offer{Atrium: "new-id", Addr: addr, By: "Desktop"}, nil
		},
	}

	// Network listener must NOT expose /api/sync/confirm.
	netSrv := New(Deps{Addr: "127.0.0.1:7878", Moved: cf})
	req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:7878/api/sync/confirm", nil)
	rec := httptest.NewRecorder()
	netSrv.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("network listener /api/sync/confirm: got %d, want 404", rec.Code)
	}

	// Window handler exposes the full confirm flow.
	winSrv := New(Deps{Window: "wails://wails", Moved: cf})
	call := func(method, path, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "wails://wails"+path, strings.NewReader(body))
		r.Header.Set("Origin", "wails://wails")
		if body != "" {
			r.Header.Set("Content-Type", "application/json")
		}
		w := httptest.NewRecorder()
		winSrv.ServeHTTP(w, r)
		return w
	}

	// Four valid words from the pairing list.
	words := goodWords
	w := call(http.MethodPost, "/api/sync/confirm", `{"addr":"192.168.1.5","typed":true,"words":"`+words+`"}`)
	if w.Code != http.StatusAccepted {
		t.Fatalf("startConfirm: %d %s", w.Code, w.Body.String())
	}

	// Poll until emoji state appears.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		g := call(http.MethodGet, "/api/sync/confirm", "")
		var out struct{ Confirm *joinSession }
		_ = json.Unmarshal(g.Body.Bytes(), &out)
		if out.Confirm != nil && out.Confirm.State == "emoji" && len(out.Confirm.Emoji) == 2 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	// Answer match: true.
	if a := call(http.MethodPost, "/api/sync/confirm/answer", `{"match":true}`); a.Code != http.StatusOK {
		t.Fatalf("answerConfirm: %d %s", a.Code, a.Body.String())
	}

	// Poll until done.
	done := false
	for time.Now().Before(deadline) {
		g := call(http.MethodGet, "/api/sync/confirm", "")
		var out struct{ Confirm *joinSession }
		_ = json.Unmarshal(g.Body.Bytes(), &out)
		if out.Confirm != nil && out.Confirm.State == "done" {
			done = true
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !done {
		t.Fatal("confirm did not reach done state")
	}
}
