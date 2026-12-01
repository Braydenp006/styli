// Package reader talks to the user's reader: any OpenAI-compatible vision
// server (llama.cpp, Ollama, LM Studio). It takes the server and model as
// input and knows nothing about notes.
package reader

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Config says where the reader is.
type Config struct {
	Server string // base address, e.g. http://localhost:11434/v1
	Model  string
}

// ErrEmpty means the server answered with nothing (often a thinking model
// that spent its whole token limit).
var ErrEmpty = errors.New("reader: empty answer")

// Client sends requests; the zero value works. Tests set HTTP.
type Client struct {
	HTTP *http.Client
}

// Read sends a prompt and one PNG page image and returns the Markdown.
// truncated is true when the reader hit its limit, so the page may be cut off;
// the caller warns on it.
func (c Client) Read(ctx context.Context, cfg Config, prompt string, png []byte) (md string, truncated bool, err error) {
	hc := c.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 10 * time.Minute}
	}
	body, _ := json.Marshal(map[string]any{
		"model":       cfg.Model,
		"temperature": 0,
		"messages": []any{map[string]any{"role": "user", "content": []any{
			map[string]any{"type": "text", "text": prompt},
			map[string]any{"type": "image_url", "image_url": map[string]string{"url": "data:image/png;base64," + base64.StdEncoding.EncodeToString(png)}},
		}}},
		// Thinking builds spend the token limit and answer nothing (phase 0b).
		"reasoning_effort": "none",
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(cfg.Server, "/")+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return "", false, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := hc.Do(req)
	if err != nil {
		return "", false, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return "", false, err
	}
	if resp.StatusCode != http.StatusOK {
		return "", false, fmt.Errorf("reader: server said %d: %.200s", resp.StatusCode, data)
	}
	var r struct {
		Choices []struct {
			FinishReason string `json:"finish_reason"`
			Message      struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(data, &r); err != nil || len(r.Choices) == 0 {
		return "", false, errors.New("reader: the server sent a reply that is not a chat completion")
	}
	c0 := r.Choices[0]
	if strings.TrimSpace(c0.Message.Content) == "" {
		return "", false, ErrEmpty
	}
	return stripFence(c0.Message.Content), c0.FinishReason == "length", nil
}

// stripFence removes a ```markdown fence the model sometimes wraps around the whole page.
func stripFence(s string) string {
	t := strings.TrimSpace(s)
	if strings.HasPrefix(t, "```markdown\n") && strings.HasSuffix(t, "\n```") {
		return strings.TrimSpace(t[len("```markdown\n") : len(t)-len("\n```")])
	}
	return t
}
