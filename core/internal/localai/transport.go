package localai

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// Server is the address the on-device reader goes by. Nothing listens there: a reader.Client given Transport as its
// HTTP client's transport is answered in this process, so the AI queue's own code (its prompts, how it writes what it
// read, how it merges with the person's edits) runs unchanged with a model on this device (docs/LOCAL-AI.md).
const Server = "http://on-device.styli.invalid/v1"

// Transport answers the two calls reader.Client makes, POST /chat/completions and POST /embeddings, with this device's
// model for the task the request's "model" names (TaskVision, TaskFillOut or TaskEmbedding).
type Transport struct {
	// For gives the runner chosen for a task and its model file (and vision part, if any), or why the task is off.
	For func(task string) (r Runner, model, mmproj string, err error)
}

func (t Transport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Body != nil {
		defer req.Body.Close()
	}
	if !strings.HasPrefix(req.URL.String(), Server+"/") || req.Method != http.MethodPost {
		return nil, fmt.Errorf("localai: %s is not the on-device reader", req.URL.Redacted())
	}
	body, err := io.ReadAll(io.LimitReader(req.Body, 64<<20))
	if err != nil {
		return nil, err
	}
	var out any
	switch strings.TrimPrefix(req.URL.Path, "/v1") {
	case "/chat/completions":
		out, err = t.chat(req, body)
	case "/embeddings":
		out, err = t.embed(req, body)
	default:
		return nil, fmt.Errorf("localai: the on-device reader has no %s", req.URL.Path)
	}
	if err != nil {
		return nil, err // the reason reaches the person: it is this device's own, with nothing from the network in it
	}
	b, _ := json.Marshal(out)
	return &http.Response{StatusCode: http.StatusOK, Status: "200 OK", Proto: "HTTP/1.1", ProtoMajor: 1, ProtoMinor: 1,
		Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(bytes.NewReader(b)),
		ContentLength: int64(len(b)), Request: req}, nil
}

func (t Transport) chat(req *http.Request, body []byte) (any, error) {
	var in struct {
		Model    string `json:"model"`
		Messages []struct {
			Role    string `json:"role"`
			Content []struct {
				Type     string `json:"type"`
				Text     string `json:"text"`
				ImageURL struct {
					URL string `json:"url"`
				} `json:"image_url"`
			} `json:"content"`
		} `json:"messages"`
	}
	if err := json.Unmarshal(body, &in); err != nil {
		return nil, errors.New("localai: not a chat request")
	}
	var system, user []string
	var images [][]byte
	for _, m := range in.Messages {
		for _, c := range m.Content {
			switch c.Type {
			case "text":
				if m.Role == "system" {
					system = append(system, c.Text)
				} else {
					user = append(user, c.Text)
				}
			case "image_url":
				_, data, ok := strings.Cut(c.ImageURL.URL, ";base64,")
				img, err := base64.StdEncoding.DecodeString(data)
				if !ok || err != nil {
					return nil, errors.New("localai: a picture that is not base64")
				}
				images = append(images, img)
			}
		}
	}
	r, model, mmproj, err := t.For(in.Model)
	if err != nil {
		return nil, err
	}
	answer, cut, err := r.Complete(req.Context(), model, mmproj, strings.Join(system, "\n\n"), strings.Join(user, "\n\n"), images)
	if err != nil {
		return nil, err
	}
	finish := "stop"
	if cut {
		finish = "length" // the reader flags the page, and it doesn't replace a longer reading
	}
	return map[string]any{"choices": []any{map[string]any{"finish_reason": finish, "message": map[string]string{"role": "assistant", "content": answer}}}}, nil
}

func (t Transport) embed(req *http.Request, body []byte) (any, error) {
	var in struct {
		Model string `json:"model"`
		Input string `json:"input"`
	}
	if err := json.Unmarshal(body, &in); err != nil {
		return nil, errors.New("localai: not an embeddings request")
	}
	r, model, _, err := t.For(in.Model)
	if err != nil {
		return nil, err
	}
	vec, err := r.Embed(req.Context(), model, in.Input)
	if err != nil {
		return nil, err
	}
	return map[string]any{"data": []any{map[string]any{"embedding": vec}}}, nil
}
