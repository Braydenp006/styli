package localai

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"styli/core/internal/localnet"
	"styli/core/internal/vault"
)

func TestRecommendByRAMTier(t *testing.T) {
	low := Recommend(4096)
	if low[TaskVision].Recommended || low[TaskVision].ModelID != "" || low[TaskVision].Warning == "" {
		t.Fatalf("4 GB vision rec: %+v", low[TaskVision])
	}
	if !low[TaskEmbedding].Recommended || low[TaskEmbedding].ModelID == "" {
		t.Fatalf("4 GB embedding rec: %+v", low[TaskEmbedding])
	}

	mid := Recommend(8192)
	if !mid[TaskVision].Recommended || mid[TaskVision].ModelID != "qwen3-vl-4b-q4" {
		t.Fatalf("8 GB vision rec: %+v", mid[TaskVision])
	}

	high := Recommend(16384)
	if !high[TaskVision].Recommended || high[TaskVision].ModelID != "qwen3-vl-8b-q4" {
		t.Fatalf("16 GB vision rec: %+v", high[TaskVision])
	}
}

func TestStoreCustomGGUFDownloadAndDelete(t *testing.T) {
	dir := t.TempDir()
	s := Open(dir)

	// Invalid GGUF file is refused.
	badFile := filepath.Join(dir, "not-a-model.bin")
	_ = os.WriteFile(badFile, []byte("JUNK"), 0o600)
	if err := s.UseCustomGGUF(TaskVision, badFile, ""); err == nil {
		t.Fatal("expected bad GGUF to be rejected")
	}

	// Valid GGUF file is accepted and persisted.
	goodFile := filepath.Join(dir, "custom.gguf")
	_ = os.WriteFile(goodFile, []byte("GGUF\x03\x00\x00\x00payload"), 0o600)
	if err := s.UseCustomGGUF(TaskVision, goodFile, ""); err != nil {
		t.Fatalf("UseCustomGGUF: %v", err)
	}
	s2 := Open(dir)
	if got := s2.Task(TaskVision); !got.Enabled || got.CustomPath != goodFile {
		t.Fatalf("reopened vision task: %+v", got)
	}

	// Simulate a downloaded catalog model and verify DeleteModel removes it.
	spec, _ := FindModel("nomic-embed-v1.5-q8")
	mp, _ := s2.ModelPaths(spec)
	_ = os.MkdirAll(filepath.Dir(mp), 0o700)
	_ = os.WriteFile(mp, []byte("GGUF\x03\x00\x00\x00embed"), 0o600)
	if ok, sz := s2.IsDownloaded(spec); !ok || sz == 0 {
		t.Fatalf("expected downloaded model, ok=%v sz=%d", ok, sz)
	}
	if err := s2.DeleteModel(spec.ID); err != nil {
		t.Fatalf("DeleteModel: %v", err)
	}
	if ok, _ := s2.IsDownloaded(spec); ok {
		t.Fatal("expected model to be deleted")
	}
}

func TestHTTPRunnerAndFindRelatedHere(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Input string `json:"input"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		vec := []float32{0, 1, 0}
		if strings.Contains(req.Input, "quantum") {
			vec = []float32{1, 0, 0}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"data": []map[string]any{{"embedding": vec}},
		})
	}))
	defer srv.Close()

	v, err := vault.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	n1, _ := v.CreateNote("physics.md", []byte("notes on quantum mechanics"))
	_, _ = v.CreateNote("quantum-lab.md", []byte("quantum entanglement lab"))
	_, _ = v.CreateNote("recipes.md", []byte("tomato soup recipe"))

	runner := &HTTPRunner{BaseURL: srv.URL, Model: "nomic-embed-text"}
	hits, err := FindRelatedHere(context.Background(), v, runner, "", nil, n1.ID, 5)
	if err != nil {
		t.Fatalf("FindRelatedHere: %v", err)
	}
	if len(hits) != 1 || hits[0].Path != "quantum-lab.md" {
		t.Fatalf("hits: %+v", hits)
	}
}

func TestFetchKeepsOnlyTheFileItsChecksumNames(t *testing.T) {
	body := []byte("GGUF sample model bytes")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write(body) }))
	defer srv.Close()
	s := Open(t.TempDir())
	dst := filepath.Join(t.TempDir(), "m.gguf")
	var base int64

	sum := sha256.Sum256(body)
	if err := s.fetchFile(context.Background(), srv.URL, dst, hex.EncodeToString(sum[:]), &base); err != nil {
		t.Fatalf("matching file: %v", err)
	}
	if _, err := os.Stat(dst); err != nil {
		t.Fatal("matching file was not kept")
	}

	other := filepath.Join(t.TempDir(), "x.gguf")
	if err := s.fetchFile(context.Background(), srv.URL, other, strings.Repeat("0", 64), &base); !errors.Is(err, ErrChecksum) {
		t.Fatalf("wrong checksum: got %v", err)
	}
	if _, err := os.Stat(other); err == nil {
		t.Fatal("a file with the wrong checksum was kept")
	}
	if _, err := os.Stat(other + ".tmp"); err == nil {
		t.Fatal("the partial download was left behind")
	}
	if err := s.fetchFile(context.Background(), srv.URL, other, "", &base); err == nil {
		t.Fatal("a file with no checksum was kept")
	}
}

func TestEveryCatalogFileHasAChecksum(t *testing.T) {
	for _, m := range Catalog {
		if len(m.SHA256) != 64 || (m.MmprojURL != "" && len(m.MmprojSHA) != 64) || strings.Contains(m.URL+m.MmprojURL, "/resolve/main/") {
			t.Errorf("%s: every file needs a SHA-256 and a pinned revision", m.ID)
		}
	}
}

func TestHTTPRunnerStaysOnTheOwnNetwork(t *testing.T) {
	r := &HTTPRunner{BaseURL: "http://203.0.113.7:9/v1", Model: "m"}
	if _, _, err := r.Complete(context.Background(), "", "", "", "note text", nil); !errors.Is(err, localnet.ErrNotLocal) {
		t.Fatalf("%v, want ErrNotLocal", err)
	}
}
