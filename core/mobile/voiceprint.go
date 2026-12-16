package mobile

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"styli/core/internal/audire"
)

// Telling speakers apart in Audire, on the device that transcribes: a small voice model turns a stretch of the
// recording into a vector, and audire.Diarize groups the lines by those vectors into Speaker 1, Speaker 2…, or You
// where a line matches the person's saved voiceprint ("Remember my voice"). Nothing is sent anywhere; only the
// voiceprint (a vector, never audio) is kept, in configDir, and never synced.

// SpeakerEmbedder is the app's voice model runner (sherpa-onnx on Android and iPhone).
type SpeakerEmbedder interface {
	// EmbedSlices loads the model at modelPath once and returns, as a JSON array, one voice vector (an array of
	// floats) for each [startMs, endMs] in slicesJSON, read from rawPath: 16 kHz, 16-bit, mono PCM, as the apps record.
	// [0, 0] is the whole file. A slice that is too short or past the end gives [].
	EmbedSlices(modelPath, rawPath, slicesJSON string) (string, error)
}

// SetSpeakerEmbedder registers the platform's voice model runner.
func (c *Core) SetSpeakerEmbedder(e SpeakerEmbedder) {
	c.mu.Lock()
	c.embedder = e
	c.mu.Unlock()
}

// The voice model: 3D-Speaker's CAM++ trained on VoxCeleb (English), from sherpa-onnx's release of speaker models, at
// its published size and SHA-256.
const (
	voiceModelURL  = "https://github.com/k2-fsa/sherpa-onnx/releases/download/speaker-recongition-models/3dspeaker_speech_campplus_sv_en_voxceleb_16k.onnx"
	voiceModelFile = "3dspeaker_speech_campplus_sv_en_voxceleb_16k.onnx"
	voiceModelSize = 29596979
	voiceModelSHA  = "98daf9bcf1c8abf3db374fec4c27a5eda7c58705bb3f180d057b085a72a88bb5"
)

// How alike two lines' voices must be (cosine of the CAM++ vectors), measured 2026-12-15 on sherpa-onnx's test clips:
// slices of 1.5 s mixed voices up (same speaker 0.06 to 0.8, different up to 0.39), slices of 3 s did not (same 0.52 or
// more, different 0.43 at most), and a whole clip against 3 s slices gave the same speaker 0.56 or more, another 0.40
// at most.
// shortcut: measured on two speakers' clips, not on Audire meetings; tune if real ones split one voice or merge two.
const (
	selfLikeness    = 0.50 // to be You
	speakerLikeness = 0.48 // to be the same Speaker N
	minSliceMs      = 3000 // a shorter line is heard with the audio around it
)

func (c *Core) voiceModelPath() string {
	return filepath.Join(c.configDir, "audire", "voice-model", voiceModelFile)
}

func (c *Core) voiceModelHere() bool {
	fi, err := os.Stat(c.voiceModelPath())
	return err == nil && fi.Size() == voiceModelSize
}

// VoiceModelJSON is {"here":bool,"size":bytes}: whether Audire can tell speakers apart on this device.
func (c *Core) VoiceModelJSON() string {
	b, _ := json.Marshal(map[string]any{"here": c.voiceModelHere(), "size": voiceModelSize})
	return string(b)
}

// DownloadVoiceModel downloads the voice model (about 30 MB), keeping it only if its SHA-256 is the published one. It
// returns when it is done. It must not be called on the UI thread.
func (c *Core) DownloadVoiceModel() error {
	dst := c.voiceModelPath()
	if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, voiceModelURL, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return errors.New("the voice model could not be downloaded: check the connection")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("the voice model could not be downloaded (the server said %d)", resp.StatusCode)
	}
	return keepIfSum(resp.Body, dst, voiceModelSize, voiceModelSHA)
}

// keepIfSum writes r to dst through dst.tmp, keeping it only if it is size bytes with that SHA-256 (hex).
func keepIfSum(r io.Reader, dst string, size int64, sum string) error {
	tmp := dst + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, h), io.LimitReader(r, size+1))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil && (n != size || hex.EncodeToString(h.Sum(nil)) != sum) {
		err = errors.New("the downloaded voice model was not the expected file, so it was thrown away. Try again later")
	}
	if err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, dst)
}

// DeleteVoiceModel removes the voice model; Audire stops telling speakers apart on this device.
func (c *Core) DeleteVoiceModel() error {
	if err := os.Remove(c.voiceModelPath()); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func (c *Core) embedSlices(rawPath string, slices [][2]int64) ([][]float32, error) {
	c.mu.Lock()
	emb := c.embedder
	c.mu.Unlock()
	if emb == nil || !c.voiceModelHere() {
		return nil, errors.New("download the voice model in Settings, On-device AI first")
	}
	in, _ := json.Marshal(slices)
	out, err := emb.EmbedSlices(c.voiceModelPath(), rawPath, string(in))
	if err != nil {
		return nil, err
	}
	var vecs [][]float32
	if err := json.Unmarshal([]byte(out), &vecs); err != nil || len(vecs) != len(slices) {
		return nil, errors.New("the voice model gave an answer Styli could not read")
	}
	return vecs, nil
}

// HasVoiceprint reports whether the user has saved their own voiceprint on this device.
func (c *Core) HasVoiceprint() bool { return audire.HasVoiceprint(c.configDir) }

// EnrollVoice saves the voice in rawPath (the person reading a sentence, 16 kHz 16-bit mono PCM) as their voiceprint,
// so Audire marks their lines You. rawPath is deleted either way: only the vector is kept.
func (c *Core) EnrollVoice(rawPath string) error {
	defer os.Remove(rawPath)
	vecs, err := c.embedSlices(rawPath, [][2]int64{{0, 0}})
	if err != nil {
		return err
	}
	if len(vecs[0]) == 0 {
		return errors.New("that was too short to remember: read the whole sentence")
	}
	return audire.SaveVoiceprint(c.configDir, vecs[0])
}

// DeleteVoiceprint forgets the user's saved voiceprint on this device.
func (c *Core) DeleteVoiceprint() error { return audire.DeleteVoiceprint(c.configDir) }

// labelSpeakers marks who said each line, from the recording's raw audio. With no voice model, or if it fails, the
// lines stay as they were: a transcript is never held back for its speakers.
func (c *Core) labelSpeakers(cues []audire.Cue, rawPath string) []audire.Cue {
	if rawPath == "" || len(cues) == 0 || !c.voiceModelHere() {
		return cues
	}
	slices := make([][2]int64, len(cues))
	for i, q := range cues {
		s, e := q.Start.Milliseconds(), q.End.Milliseconds()
		if short := minSliceMs - (e - s); short > 0 { // widened evenly, or forward at the very start
			s, e = s-short/2, e+short-short/2
			if s < 0 {
				s, e = 0, e-s
			}
		}
		slices[i] = [2]int64{s, e}
	}
	vecs, err := c.embedSlices(rawPath, slices)
	if err != nil {
		c.logf("audire: telling speakers apart: %v", err)
		return cues
	}
	self, _ := audire.LoadVoiceprint(c.configDir)
	out := audire.Diarize(cues, vecs, self, selfLikeness, speakerLikeness)
	for i := range out { // a line with no vector of its own (past the end) goes with the one before it
		if len(vecs[i]) == 0 && i > 0 {
			out[i].Speaker = out[i-1].Speaker
		}
	}
	return out
}
