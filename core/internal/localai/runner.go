package localai

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strings"
	"time"

	"styli/core/internal/localnet"
	"styli/core/internal/vault"
)

// Runner executes a single on-click local AI request (either via an in-app
// native llama.cpp callback or a local OpenAI-compatible HTTP server).
type Runner interface {
	Complete(ctx context.Context, modelPath, mmprojPath, systemPrompt, userPrompt string, imagesPNG [][]byte) (string, error)
	Embed(ctx context.Context, modelPath, text string) ([]float32, error)
}

// HTTPRunner talks to a local OpenAI-compatible server (Ollama, llama-server, LM Studio).
type HTTPRunner struct {
	BaseURL string
	Model   string
	Client  *http.Client
}

func (h *HTTPRunner) client() *http.Client {
	if h.Client != nil {
		return h.Client
	}
	return localnet.Client(5 * time.Minute) // own network only, like the atrium's reader
}

// Complete sends a chat completion (with optional PNG images) to the local server.
func (h *HTTPRunner) Complete(ctx context.Context, _, _, systemPrompt, userPrompt string, imagesPNG [][]byte) (string, error) {
	if strings.TrimSpace(h.BaseURL) == "" || strings.TrimSpace(h.Model) == "" {
		return "", errors.New("set the local server address and model name first")
	}
	var content any = userPrompt
	if len(imagesPNG) > 0 {
		parts := []map[string]any{{"type": "text", "text": userPrompt}}
		for _, img := range imagesPNG {
			parts = append(parts, map[string]any{
				"type":      "image_url",
				"image_url": map[string]string{"url": "data:image/png;base64," + base64.StdEncoding.EncodeToString(img)},
			})
		}
		content = parts
	}
	msgs := []map[string]any{}
	if systemPrompt != "" {
		msgs = append(msgs, map[string]any{"role": "system", "content": systemPrompt})
	}
	msgs = append(msgs, map[string]any{"role": "user", "content": content})
	body, _ := json.Marshal(map[string]any{"model": h.Model, "messages": msgs})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(h.BaseURL, "/")+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := h.client().Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return "", fmt.Errorf("local AI server returned HTTP %d", resp.StatusCode)
	}
	var out struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", err
	}
	if len(out.Choices) == 0 {
		return "", errors.New("local AI server returned no response")
	}
	return strings.TrimSpace(out.Choices[0].Message.Content), nil
}

// Embed requests an embedding vector from the local OpenAI-compatible server.
func (h *HTTPRunner) Embed(ctx context.Context, _, text string) ([]float32, error) {
	if strings.TrimSpace(h.BaseURL) == "" || strings.TrimSpace(h.Model) == "" {
		return nil, errors.New("set the local server address and embedding model name first")
	}
	body, _ := json.Marshal(map[string]any{"model": h.Model, "input": text})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(h.BaseURL, "/")+"/embeddings", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := h.client().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("local embedding server returned HTTP %d", resp.StatusCode)
	}
	var out struct {
		Data []struct {
			Embedding []float32 `json:"embedding"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	if len(out.Data) == 0 || len(out.Data[0].Embedding) == 0 {
		return nil, errors.New("local embedding server returned no vector")
	}
	return out.Data[0].Embedding, nil
}

// RelatedHit is one on-device related-note suggestion.
type RelatedHit struct {
	ID    string  `json:"id"`
	Path  string  `json:"path"`
	Score float64 `json:"score"`
}

// FindRelatedHere is the notes on this device most alike in meaning to noteID, notebooks included, read with the local
// embedding runner. cache may be nil, which reads every note again.
func FindRelatedHere(ctx context.Context, v *vault.Vault, runner Runner, modelPath string, cache *EmbedCache, noteID string, topK int) ([]RelatedHit, error) {
	if cache == nil {
		cache = OpenEmbedCache("")
	}
	all, err := ReadAll(ctx, v, runner, modelPath, cache, nil)
	if err != nil {
		return nil, err
	}
	return Related(all, noteID, topK)
}

func trimForEmbed(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > 4000 {
		s = s[:4000]
	}
	return s
}

func cosine(a, b []float32) float64 {
	if len(a) == 0 || len(a) != len(b) {
		return 0
	}
	var dot, na, nb float64
	for i := range a {
		x, y := float64(a[i]), float64(b[i])
		dot += x * y
		na += x * x
		nb += y * y
	}
	if na == 0 || nb == 0 {
		return 0
	}
	return dot / (math.Sqrt(na) * math.Sqrt(nb))
}
