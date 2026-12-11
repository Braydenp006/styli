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

// ErrEmptyVector means the server answered with an embedding that is not
// one (no numbers in it).
var ErrEmptyVector = errors.New("reader: empty embedding")

// Client sends requests; the zero value works. Tests set HTTP.
type Client struct {
	HTTP *http.Client
}

// httpClient is c.HTTP, or one that waits long enough for a slow model. It
// never follows a redirect: the reader is set to one address, and following
// one would let the setting reach any other machine on the network.
func (c Client) httpClient() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return &http.Client{Timeout: 10 * time.Minute, CheckRedirect: noRedirect}
}

func noRedirect(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

// Read sends a prompt and one PNG page image and returns the Markdown.
// truncated is true when the reader hit its limit, so the page may be cut off;
// the caller warns on it.
func (c Client) Read(ctx context.Context, cfg Config, prompt string, png []byte) (md string, truncated bool, err error) {
	md, finish, err := c.ask(ctx, cfg, []any{
		map[string]any{"type": "text", "text": prompt},
		map[string]any{"type": "image_url", "image_url": map[string]string{"url": "data:image/png;base64," + base64.StdEncoding.EncodeToString(png)}},
	})
	return stripFence(md), finish == "length", err
}

// Ask sends a prompt and one piece of text, no image, and returns the answer
// trimmed: the same reader, asked about text rather than a page. An empty
// answer is ErrEmpty.
func (c Client) Ask(ctx context.Context, cfg Config, prompt, text string) (string, error) {
	md, _, err := c.ask(ctx, cfg, []any{
		map[string]any{"type": "text", "text": prompt},
		map[string]any{"type": "text", "text": text},
	})
	return strings.TrimSpace(md), err
}

// Embed sends one piece of text to the embeddings endpoint and returns its
// vector, as the server made it. An empty vector is an error. The same reader
// as Ask, asked for an embedding rather than an answer.
func (c Client) Embed(ctx context.Context, cfg Config, text string) ([]float32, error) {
	hc := c.httpClient()
	body, _ := json.Marshal(map[string]any{"model": cfg.Model, "input": text})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(cfg.Server, "/")+"/embeddings", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("reader: server said %d: %.200s", resp.StatusCode, data)
	}
	var r struct {
		Data []struct {
			Embedding []float32 `json:"embedding"`
		} `json:"data"`
	}
	if err := json.Unmarshal(data, &r); err != nil || len(r.Data) == 0 {
		return nil, errors.New("reader: the server sent a reply that is not an embedding")
	}
	if len(r.Data[0].Embedding) == 0 {
		return nil, ErrEmptyVector
	}
	return r.Data[0].Embedding, nil
}

// ask posts one chat completion and returns the answer, untrimmed, and why it
// ended. Thinking builds spend the token limit and answer nothing (phase 0b),
// so the effort is off.
func (c Client) ask(ctx context.Context, cfg Config, content []any) (string, string, error) {
	hc := c.httpClient()
	body, _ := json.Marshal(map[string]any{
		"model":            cfg.Model,
		"temperature":      0,
		"messages":         []any{map[string]any{"role": "user", "content": content}},
		"reasoning_effort": "none",
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(cfg.Server, "/")+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return "", "", err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := hc.Do(req)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return "", "", err
	}
	if resp.StatusCode != http.StatusOK {
		return "", "", fmt.Errorf("reader: server said %d: %.200s", resp.StatusCode, data)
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
		return "", "", errors.New("reader: the server sent a reply that is not a chat completion")
	}
	c0 := r.Choices[0]
	if strings.TrimSpace(c0.Message.Content) == "" {
		return "", "", ErrEmpty
	}
	return c0.Message.Content, c0.FinishReason, nil
}

// stripFence removes a ```markdown fence the model sometimes wraps around the whole page.
func stripFence(s string) string {
	t := strings.TrimSpace(s)
	if strings.HasPrefix(t, "```markdown\n") && strings.HasSuffix(t, "\n```") {
		return strings.TrimSpace(t[len("```markdown\n") : len(t)-len("\n```")])
	}
	return t
}
