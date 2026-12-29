package localai

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"styli/core/internal/reader"
)

type fakeRunner struct {
	model, mmproj, user string
	images              [][]byte
	cut                 bool
}

func (f *fakeRunner) Complete(_ context.Context, model, mmproj, _, user string, images [][]byte) (string, bool, error) {
	f.model, f.mmproj, f.user, f.images = model, mmproj, user, images
	return "# Read here", f.cut, nil
}

func (f *fakeRunner) Embed(_ context.Context, model, _ string) ([]float32, error) {
	f.model = model
	return []float32{1, 2}, nil
}

func TestTheReaderRunsOnThisDevice(t *testing.T) {
	f := &fakeRunner{}
	pick := func(task string) (Runner, string, string, error) {
		if task == TaskEmbedding {
			return f, "embed.gguf", "", nil
		}
		if task != TaskVision {
			return nil, "", "", errors.New("off")
		}
		return f, "vision.gguf", "mmproj.gguf", nil
	}
	c := reader.Client{HTTP: &http.Client{Transport: Transport{For: pick}}}

	md, _, err := c.Read(context.Background(), reader.Config{Server: Server, Model: TaskVision}, "Read this page", []byte("PNG"))
	if err != nil || md != "# Read here" {
		t.Fatalf("Read: %q %v", md, err)
	}
	if f.model != "vision.gguf" || f.mmproj != "mmproj.gguf" || f.user != "Read this page" || len(f.images) != 1 || string(f.images[0]) != "PNG" {
		t.Fatalf("the runner was given %+v", f)
	}
	f.cut = true
	if _, cut, err := c.Read(context.Background(), reader.Config{Server: Server, Model: TaskVision}, "Read this page", []byte("PNG")); err != nil || !cut {
		t.Fatalf("an answer that ran into the limit was not flagged: %v %v", cut, err)
	}
	if s, cut := CutOff("half a page\x03"); s != "half a page" || !cut {
		t.Fatalf("CutOff: %q %v", s, cut)
	}
	if s, cut := CutOff("a page"); s != "a page" || cut {
		t.Fatalf("CutOff: %q %v", s, cut)
	}
	vec, err := c.Embed(context.Background(), reader.Config{Server: Server, Model: TaskEmbedding}, "a note")
	if err != nil || len(vec) != 2 || f.model != "embed.gguf" {
		t.Fatalf("Embed: %v %v", vec, err)
	}
	if _, err := c.Ask(context.Background(), reader.Config{Server: Server, Model: TaskFillOut}, "p", "t"); err == nil {
		t.Fatal("a task that is off was answered")
	}
	if _, err := c.Ask(context.Background(), reader.Config{Server: "http://example.invalid/v1", Model: TaskVision}, "p", "t"); err == nil {
		t.Fatal("a request for another server was answered here")
	}
}
