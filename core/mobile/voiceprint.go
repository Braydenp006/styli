package mobile

import (
	"encoding/json"
	"errors"
	"os"

	"styli/core/internal/audire"
)

// SpeakerEmbedder is implemented by Android/iOS using a lightweight on-device
// speaker embedding model (e.g. WeSpeaker / sherpa-onnx, ~20-30 MB) to extract
// a voice vector from a slice of WAV audio.
type SpeakerEmbedder interface {
	EmbedAudio(wavPath string, startMs, endMs int64) (string, error) // returns JSON array of floats
}

// SetSpeakerEmbedder registers the platform's on-device speaker embedding extractor.
func (c *Core) SetSpeakerEmbedder(e SpeakerEmbedder) {
	c.mu.Lock()
	c.embedder = e
	c.mu.Unlock()
}

// HasVoiceprint reports whether the user has saved their own voiceprint on this device.
func (c *Core) HasVoiceprint() bool { return audire.HasVoiceprint(c.configDir) }

// SaveVoiceprintJSON saves a normalized voiceprint vector (JSON float array) on this device.
func (c *Core) SaveVoiceprintJSON(vectorJSON string) error {
	var vec []float32
	if err := json.Unmarshal([]byte(vectorJSON), &vec); err != nil {
		return err
	}
	return audire.SaveVoiceprint(c.configDir, vec)
}

// EnrollVoice extracts a voiceprint from wavPath (deleting the temp audio afterwards)
// and saves it in configDir so Audire recognizes the user as "You".
func (c *Core) EnrollVoice(wavPath string) error {
	defer os.Remove(wavPath)
	c.mu.Lock()
	emb := c.embedder
	c.mu.Unlock()
	if emb == nil {
		return errors.New("on-device speaker recognition model is not bundled in this build yet")
	}
	raw, err := emb.EmbedAudio(wavPath, 0, 0)
	if err != nil {
		return err
	}
	return c.SaveVoiceprintJSON(raw)
}

// DeleteVoiceprint forgets the user's saved voiceprint on this device.
func (c *Core) DeleteVoiceprint() error { return audire.DeleteVoiceprint(c.configDir) }

// DiarizeCuesJSON labels a JSON array of cues using matching voice embeddings
// (JSON array of float arrays) and this device's saved voiceprint, returning
// the updated cues JSON with "You", "Person 1", "Person 2", ... speakers.
func (c *Core) DiarizeCuesJSON(cuesJSON, embeddingsJSON string) (string, error) {
	var cues []audire.Cue
	if err := json.Unmarshal([]byte(cuesJSON), &cues); err != nil {
		return "", err
	}
	var embs [][]float32
	if err := json.Unmarshal([]byte(embeddingsJSON), &embs); err != nil {
		return "", err
	}
	self, _ := audire.LoadVoiceprint(c.configDir)
	labeled := audire.Diarize(cues, embs, self, 0, 0)
	b, err := json.Marshal(labeled)
	return string(b), err
}
