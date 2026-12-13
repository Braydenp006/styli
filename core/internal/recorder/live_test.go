package recorder

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLiveTranscriptShowsWhileRecording(t *testing.T) {
	liveEvery = 50 * time.Millisecond
	t.Cleanup(func() { liveEvery = 3 * time.Second })
	g := newRig(t, true)
	r := g.start()
	if _, err := r.Start("", false); err != nil {
		t.Fatal(err)
	}
	for i := 0; r.Live() == nil || r.Live().Text == ""; i++ {
		if i > 300 {
			t.Fatalf("no live text: %+v", r.Live())
		}
		time.Sleep(10 * time.Millisecond)
	}
	if got := r.Live().Text; got != "Said again." {
		t.Fatalf("live text %q", got)
	}
	if got := r.Status().Live.Text; got != "Said again." {
		t.Fatalf("status live text %q", got)
	}
	if _, err := r.Stop(); err != nil {
		t.Fatal(err)
	}
}

func TestLiveUsesTheSmallestModelHere(t *testing.T) {
	g := newRig(t, true)
	r := g.start()
	chosen := g.set.Device().SpeechModel
	if got := r.LiveModel(); got != chosen {
		t.Fatalf("with no small model, live should use the chosen one: %q", got)
	}
	os.MkdirAll(r.modelDir(), 0o700)
	tiny := filepath.Join(r.modelDir(), "ggml-tiny.bin")
	if err := os.WriteFile(tiny, make([]byte, Models[0].Size), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := r.LiveModel(); got != tiny {
		t.Fatalf("live model %q, want the tiny one", got)
	}
}

func TestLastMixedLinesUpTheEnds(t *testing.T) {
	d := t.TempDir()
	a, b := filepath.Join(d, "a.raw"), filepath.Join(d, "b.raw")
	os.WriteFile(a, []byte{100, 0, 100, 0, 100, 0}, 0o600) // three samples of 100
	os.WriteFile(b, []byte{50, 0, 50, 0}, 0o600)           // two samples of 50
	got := lastMixed([]string{a, b}, 1000)
	if len(got) != 4 || got[0] != 75 || got[2] != 75 {
		t.Fatalf("mixed %v", got)
	}
	if got := lastMixed([]string{a}, 2); len(got) != 2 {
		t.Fatalf("last bytes %v", got)
	}
}
