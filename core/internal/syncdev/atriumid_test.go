package syncdev

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"styli/core/internal/devicekey"
	"styli/core/internal/syncsrv"
	"styli/core/internal/vault"
)

// A broken or hostile atrium sends a note whose ID climbs out of
// .ids/sync/state. The device skips it and writes nothing outside the vault.
func TestAnAtriumCannotNameAPathOutsideTheVault(t *testing.T) {
	top := t.TempDir()
	root := filepath.Join(top, "home", "vault")
	os.MkdirAll(root, 0o755)
	v, err := vault.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	akey, _ := devicekey.Load(t.TempDir())
	dkey, _ := devicekey.Load(t.TempDir())
	evil := "../../../../PWNED"
	h := 64
	ver := strings.Repeat("a", h)
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Styli-Epoch", "e1")
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/sync/v1/hello":
			json.NewEncoder(w).Encode(map[string]any{"protocol": 2, "version": "x", "epoch": "e1", "seq": 5, "forgotten": 0, "ranges": []any{}, "choices": []any{}})
		case "/sync/v1/changes":
			json.NewEncoder(w).Encode(map[string]any{"groups": []any{map[string]any{"id": evil, "rev": 5, "note": map[string]any{"path": "a.md", "version": ver}, "files": []any{}}}, "next": 5, "more": false})
		default:
			t.Logf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(404)
			w.Write([]byte(`{"code":"not_found"}`))
		}
	})
	srv := httptest.NewUnstartedServer(mux)
	srv.TLS = syncsrv.ServerTLS(akey, func(string) bool { return true })
	srv.StartTLS()
	defer srv.Close()
	addr := strings.TrimPrefix(srv.URL, "https://")
	e := New(v, nil, syncsrv.ClientTLS(dkey, akey.ID), addr, t.Logf)
	e.OnlineOnly = map[string]bool{"markdown": true, "ink": true, "pdf": true}
	if err := e.Sync(context.Background()); err != nil {
		t.Fatalf("one bad note should be skipped, not stop the sync: %v", err)
	}
	out := filepath.Clean(filepath.Join(root, ".ids", "sync", "state", evil))
	if _, err := os.Stat(out); err == nil {
		t.Fatalf("wrote outside the vault: %s", out)
	}
	for _, id := range []string{evil, "../x", "a/b", ""} {
		if err := e.rec.saveBase(id, Base{}); err == nil {
			t.Fatalf("saveBase(%q) should be refused", id)
		}
		if err := e.rec.removeBase(id); err == nil {
			t.Fatalf("removeBase(%q) should be refused", id)
		}
	}
}
