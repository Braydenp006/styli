package recorder

import (
	"context"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Live transcription: while recording, the last few seconds are transcribed again and again with the smallest speech
// model here, so the recording bar can show what is being said. Only a guide: the transcript kept is made from the
// whole recording at Stop, with the model chosen in Settings. Nothing leaves the computer.

var (
	liveEvery  = 3 * time.Second // how often a new window is transcribed (a slow computer simply falls behind)
	liveWindow = 8 * time.Second // how much of the end of the recording each window holds
)

const liveMin = bytesPerSec / 2 // under half a second there is nothing to hear

// LiveModel is the speech model live transcription uses: the tiny model, then the base model, if downloaded (fast
// enough to keep up), else the model in Settings. "" if there is none.
func (r *Recorder) LiveModel() string {
	for _, m := range r.modelChoices() {
		if m.Here && (m.Key == "tiny" || m.Key == "base") {
			return filepath.Join(r.modelDir(), m.File)
		}
	}
	return r.tools().Model
}

// transcribeLive runs while s records, keeping s.liveText to what was said in its last few seconds.
func (r *Recorder) transcribeLive(ctx context.Context, s *session) {
	wav := filepath.Join(s.dir, "live.wav")
	defer os.Remove(wav)
	defer os.Remove(filepath.Join(s.dir, "live.vtt"))
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(liveEvery):
		}
		if s.paused.Load() {
			continue
		}
		t := r.tools()
		t.Model = r.LiveModel()
		if t.Whisper == "" || t.Model == "" {
			continue // a model may be downloaded while recording
		}
		srcs := []string{filepath.Join(s.dir, micFile)}
		if s.sys != nil {
			srcs = append(srcs, filepath.Join(s.dir, sysFile))
		}
		pcm := lastMixed(srcs, int64(liveWindow/time.Second)*bytesPerSec)
		if len(pcm) < liveMin {
			continue
		}
		if err := writeWAV(wav, pcm); err != nil {
			r.o.Logf("recorder: live: %v", err)
			continue
		}
		cues, err := transcribe(ctx, t, wav, nil)
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			r.o.Logf("recorder: live: %v", err)
			continue
		}
		var said []string
		for _, c := range cues {
			said = append(said, strings.TrimSpace(c.Text))
		}
		text := strings.Join(said, " ")
		s.liveText.Store(&text)
	}
}

// lastMixed reads the last n bytes of each raw file and mixes them (the microphone and the computer's sound on a call).
func lastMixed(paths []string, n int64) []byte {
	var out []byte
	for _, p := range paths {
		b := lastBytes(p, n)
		if out == nil {
			out = b
			continue
		}
		if len(b) < len(out) { // line the two up at their ends
			out = out[len(out)-len(b):]
		} else {
			b = b[len(b)-len(out):]
		}
		for i := 0; i+1 < len(out); i += 2 {
			m := (int32(int16(binary.LittleEndian.Uint16(out[i:]))) + int32(int16(binary.LittleEndian.Uint16(b[i:])))) / 2
			binary.LittleEndian.PutUint16(out[i:], uint16(int16(m)))
		}
	}
	return out
}

func lastBytes(path string, n int64) []byte {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return nil
	}
	size := fi.Size() &^ 1
	from := max(0, size-n)
	b := make([]byte, size-from)
	got, _ := f.ReadAt(b, from)
	return b[:got&^1]
}

// writeWAV writes raw 16 kHz, 16-bit mono with a WAV header.
func writeWAV(path string, pcm []byte) error {
	raw := path + ".raw"
	if err := os.WriteFile(raw, pcm, 0o600); err != nil {
		return err
	}
	defer os.Remove(raw)
	return toWAV(raw, path)
}
