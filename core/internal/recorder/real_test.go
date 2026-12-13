package recorder

import (
	"context"
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"styli/core/internal/audire"
)

// With STYLI_AUDIO set to a built styli-audio (make desktop-audio), the real program writes and reads a recording:
// two sources mixed, the Ogg Opus file the core takes, and back to a WAV of the same length. Sample sound only.
func TestRealStyliAudio(t *testing.T) {
	prog := os.Getenv("STYLI_AUDIO")
	if prog == "" {
		t.Skip("STYLI_AUDIO is not set")
	}
	dir := t.TempDir()
	tone := func(name string, hz float64, d time.Duration) string {
		n := int(d.Seconds() * sampleRate)
		b := make([]byte, 2*n)
		for i := range n {
			binary.LittleEndian.PutUint16(b[2*i:], uint16(int16(8000*math.Sin(2*math.Pi*hz*float64(i)/sampleRate))))
		}
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, b, 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	mic, sys := tone("mic.raw", 440, 4250*time.Millisecond), tone("sound.raw", 660, 2*time.Second)
	out := filepath.Join(dir, "audio.opus")
	ctx := context.Background()
	if err := encode(ctx, prog, out, mic, sys); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(out)
	if err != nil {
		t.Fatal(err)
	}
	head := make([]byte, 64)
	f.Read(head)
	f.Seek(0, 0)
	d, err := audire.Duration(f)
	f.Close()
	if !audire.IsOpus(head) || err != nil || d != 4250*time.Millisecond {
		t.Fatalf("opus %v, %v long, %v", audire.IsOpus(head), d, err)
	}
	if fi, _ := os.Stat(out); fi.Size() > 4250*20000/8*12/10 { // 20 kbit/s, with room for the container
		t.Fatalf("%d bytes for 4.25 s", fi.Size())
	}
	wav := filepath.Join(dir, "back.wav")
	if err := decode(ctx, prog, out, wav); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(wav)
	if len(b) < 44 || string(b[:4]) != "RIFF" || binary.LittleEndian.Uint32(b[40:]) != 4250*bytesPerSec/1000 {
		t.Fatalf("wav of %d bytes", len(b))
	}
	if err := decode(ctx, prog, mic, wav); err == nil || err.Error() != "styli-audio: format: not an Opus file" {
		t.Fatalf("decoding raw sound: %v", err)
	}
}
