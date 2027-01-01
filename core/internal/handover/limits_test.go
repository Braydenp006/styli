package handover

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestTheListOfFilesIsLimited(t *testing.T) {
	old := maxManifest
	maxManifest = 64
	t.Cleanup(func() { maxManifest = old })
	answer := ""
	c := &Copier{Do: func(context.Context, string, string, io.Reader, int64) (*http.Response, error) {
		return &http.Response{Body: io.NopCloser(strings.NewReader(answer))}, nil
	}}
	answer = `{"files":[]}`
	if _, err := c.manifest(context.Background()); err != nil {
		t.Fatal(err)
	}
	answer = `{"files":[{"path":"` + strings.Repeat("x", 100) + `"}]}`
	if _, err := c.manifest(context.Background()); err == nil || !strings.Contains(err.Error(), "over") {
		t.Fatalf("a list over the limit: %v", err)
	}
}
