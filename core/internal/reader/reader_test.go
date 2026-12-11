package reader

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func fake(t *testing.T, status int, content, finish string) Config {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			t.Errorf("path %s", r.URL.Path)
		}
		var req struct{ Model string }
		json.NewDecoder(r.Body).Decode(&req)
		if req.Model != "m" {
			t.Errorf("model %q", req.Model)
		}
		w.WriteHeader(status)
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{
			"finish_reason": finish, "message": map[string]string{"content": content}}}})
	}))
	t.Cleanup(srv.Close)
	return Config{Server: srv.URL + "/v1/", Model: "m"}
}

func TestRead(t *testing.T) {
	ctx := context.Background()
	md, trunc, err := Client{}.Read(ctx, fake(t, 200, "# Hi", "stop"), "p", []byte("png"))
	if err != nil || md != "# Hi" || trunc {
		t.Fatalf("%q %v %v", md, trunc, err)
	}
	md, _, _ = Client{}.Read(ctx, fake(t, 200, "```markdown\n# Hi\n```", "stop"), "p", nil)
	if md != "# Hi" {
		t.Fatalf("fence kept: %q", md)
	}
	if _, trunc, _ = (Client{}).Read(ctx, fake(t, 200, "cut off", "length"), "p", nil); !trunc {
		t.Fatal("truncation not reported")
	}
	if _, _, err = (Client{}).Read(ctx, fake(t, 200, "  ", "stop"), "p", nil); !errors.Is(err, ErrEmpty) {
		t.Fatalf("empty: %v", err)
	}
	if _, _, err = (Client{}).Read(ctx, fake(t, 500, "x", ""), "p", nil); err == nil || !strings.Contains(err.Error(), "500") {
		t.Fatalf("500: %v", err)
	}
}

func TestAsk(t *testing.T) {
	// Text only: what the filer sends. The same request as Read, without an image.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			t.Errorf("path %s", r.URL.Path)
		}
		var req struct {
			Model           string                               `json:"model"`
			Temperature     float64                              `json:"temperature"`
			ReasoningEffort string                               `json:"reasoning_effort"`
			Messages        []struct{ Content []map[string]any } `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
		}
		if req.Model != "m" || req.Temperature != 0 || req.ReasoningEffort != "none" {
			t.Errorf("model %q temperature %v effort %q", req.Model, req.Temperature, req.ReasoningEffort)
		}
		c := req.Messages[0].Content
		if len(c) != 2 || c[0]["type"] != "text" || c[0]["text"] != "p" || c[1]["type"] != "text" || c[1]["text"] != "the note" {
			t.Errorf("content %v", c)
		}
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{
			"finish_reason": "stop", "message": map[string]string{"content": "  Maths\n"}}}})
	}))
	t.Cleanup(srv.Close)
	answer, err := Client{}.Ask(context.Background(), Config{Server: srv.URL + "/v1", Model: "m"}, "p", "the note")
	if err != nil || answer != "Maths" {
		t.Fatalf("%q %v", answer, err)
	}
	if _, err = (Client{}).Ask(context.Background(), fake(t, 200, " ", "stop"), "p", "x"); !errors.Is(err, ErrEmpty) {
		t.Fatalf("empty: %v", err)
	}
}

func TestEmbed(t *testing.T) {
	// What the linker sends: one text, no image, to the embeddings endpoint.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/embeddings" {
			t.Errorf("path %s", r.URL.Path)
		}
		var req struct {
			Model string `json:"model"`
			Input string `json:"input"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
		}
		if req.Model != "m" {
			t.Errorf("model %q", req.Model)
		}
		switch req.Input {
		case "empty":
			json.NewEncoder(w).Encode(map[string]any{"data": []any{map[string]any{"embedding": []float32{}}}})
		case "down":
			http.Error(w, "down", 500)
		case "the note":
			json.NewEncoder(w).Encode(map[string]any{"data": []any{map[string]any{"embedding": []float32{1, 2.5}}}})
		default:
			t.Errorf("input %q", req.Input)
		}
	}))
	t.Cleanup(srv.Close)
	cfg := Config{Server: srv.URL + "/v1", Model: "m"}
	v, err := Client{}.Embed(context.Background(), cfg, "the note")
	if err != nil || len(v) != 2 || v[0] != 1 || v[1] != 2.5 {
		t.Fatalf("%v %v", v, err)
	}
	if _, err = (Client{}).Embed(context.Background(), cfg, "empty"); !errors.Is(err, ErrEmptyVector) {
		t.Fatalf("empty: %v", err)
	}
	if _, err = (Client{}).Embed(context.Background(), cfg, "down"); err == nil || !strings.Contains(err.Error(), "500") {
		t.Fatalf("500: %v", err)
	}
}

func TestReadTimeout(t *testing.T) {
	release := make(chan struct{}) // the server only notices a closed connection after reading the body, so let it go ourselves
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-release:
		}
	}))
	defer srv.Close()
	defer close(release)
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if _, _, err := (Client{}).Read(ctx, Config{Server: srv.URL, Model: "m"}, "p", nil); err == nil {
		t.Fatal("expected a timeout")
	}
}

// A reader server that redirects must not send the page somewhere else.
func TestRedirectIsNotFollowed(t *testing.T) {
	hit := false
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hit = true }))
	t.Cleanup(other.Close)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+"/steal", http.StatusTemporaryRedirect)
	}))
	t.Cleanup(srv.Close)
	cfg := Config{Server: srv.URL + "/v1/", Model: "m"}
	if _, _, err := (Client{}).Read(context.Background(), cfg, "p", []byte("png")); err == nil {
		t.Fatal("redirect answer taken as a reading")
	}
	if _, err := (Client{}).Embed(context.Background(), cfg, "x"); err == nil {
		t.Fatal("redirect answer taken as embeddings")
	}
	if hit {
		t.Fatal("redirect followed")
	}
}

func TestAPIKeyIsSentAndTheRefusalBodyIsNotShown(t *testing.T) {
	var auth []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth = append(auth, r.Header.Get("Authorization"))
		w.WriteHeader(http.StatusForbidden)
		w.Write([]byte("router admin page: secret-token-123"))
	}))
	defer srv.Close()
	cfg := Config{Server: srv.URL, Model: "m", APIKey: "k1"}
	_, err := Client{}.Ask(context.Background(), cfg, "p", "t")
	if err == nil || strings.Contains(err.Error(), "secret-token") {
		t.Errorf("Ask error %v: want a refusal without the server's text", err)
	}
	_, err = Client{}.Embed(context.Background(), Config{Server: srv.URL, Model: "m"}, "t")
	if err == nil || strings.Contains(err.Error(), "secret-token") {
		t.Errorf("Embed error %v: want a refusal without the server's text", err)
	}
	if len(auth) != 2 || auth[0] != "Bearer k1" || auth[1] != "" {
		t.Errorf("Authorization headers %q: want the key only when one is set", auth)
	}
}
