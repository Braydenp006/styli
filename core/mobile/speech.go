package mobile

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"

	"styli/core/internal/audire"
	"styli/core/internal/recorder"
)

// What the apps need around their own recording and transcribing (DESIGN.md, Audire): the speech models (Android uses
// whisper.cpp, with the models the desktop app offers), the recording notice, the transcript from the app's own cues,
// and the audio file to play.

// speechModelBase is where speech models come from; tests set their own.
var speechModelBase = ""

// speech is the core's model store: a recorder that never records here (the app records), kept for its downloads.
func (c *Core) speech() *recorder.Recorder {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.models == nil {
		c.models = recorder.New(recorder.Options{
			Dir: filepath.Join(c.configDir, "audire"), Vault: c.v, Settings: c.set, Logf: c.logf, ModelBase: speechModelBase,
			LookPath: func(string) (string, error) { return "", os.ErrNotExist }, // the app records and transcribes itself
		})
	}
	return c.models
}

// SpeechJSON is what Settings, Audire shows: {"model": the model's full path or "", "live_model": the model live
// transcription uses (the tiny or base model if here, else the model) or "", "models":[{"key","file","size","about",
// "here","in_use"}], "download":{"key","done","size","error","over"} or null, "notice_seen"}.
func (c *Core) SpeechJSON() (string, error) {
	r := c.speech()
	st := r.Status()
	model := c.set.Device().SpeechModel
	if model != "" {
		if _, err := os.Stat(model); err != nil {
			model = ""
		}
	}
	live := ""
	if model != "" {
		live = r.LiveModel()
	}
	b, err := json.Marshal(map[string]any{"model": model, "live_model": live, "models": st.Models, "download": st.Download, "notice_seen": st.NoticeSeen})
	return string(b), err
}

// DownloadSpeechModel downloads a speech model ("tiny", "base", "small" or "turbo") in the background, checked against
// the size and SHA-256 Hugging Face publishes for it, and uses it once it is here. SpeechJSON follows it.
func (c *Core) DownloadSpeechModel(key string) error {
	return speechPlain(c.speech().DownloadModel(key))
}

// UseSpeechModel uses a whisper.cpp model file the person chose (a full path the app can read).
func (c *Core) UseSpeechModel(path string) error {
	return speechPlain(c.speech().UseModel(path))
}

// AudireNoticeSeen records that the recording notice was shown on this device.
func (c *Core) AudireNoticeSeen() error { return c.speech().NoticeSeen() }

// PutTranscriptCues is PutTranscript from the app's own transcription: cuesJSON is [{"start_ms","end_ms","text"}] and
// speaker, where one is given, names every line. With "", the lines are told apart by voice from rawPath, the
// recording's raw audio (16 kHz, 16-bit, mono), once the voice model is on this device (voiceprint.go).
func (c *Core) PutTranscriptCues(id, audio, cuesJSON, speaker, rawPath string) (bool, error) {
	cues, err := readCues(cuesJSON, speaker)
	if err != nil {
		return false, err
	}
	if speaker == "" {
		cues = c.labelSpeakers(cues, rawPath)
	}
	return c.PutTranscript(id, audio, string(audire.FormatVTT(cues)))
}

// readCues reads the app's own transcription: [{"start_ms","end_ms","text"}], every line by speaker.
func readCues(cuesJSON, speaker string) ([]audire.Cue, error) {
	var in []struct {
		Start int64  `json:"start_ms"`
		End   int64  `json:"end_ms"`
		Text  string `json:"text"`
	}
	if err := json.Unmarshal([]byte(cuesJSON), &in); err != nil {
		return nil, errors.New("that transcript could not be read")
	}
	cues := make([]audire.Cue, 0, len(in))
	for _, q := range in {
		cues = append(cues, audire.Cue{Start: time.Duration(q.Start) * time.Millisecond, End: time.Duration(q.End) * time.Millisecond, Speaker: speaker, Text: q.Text})
	}
	return cues, nil
}

// RecordingFile is the full path of recording audio of note id on this device, to play or transcribe again. A recording
// that is only on the atrium so far is refused.
func (c *Core) RecordingFile(id, audio string) (string, error) {
	if err := c.settle(); err != nil {
		return "", err
	}
	g, err := c.v.Get(id)
	if err != nil {
		return "", audirePlain(err)
	}
	for _, f := range g.Files {
		if filepath.Base(filepath.FromSlash(f.Path)) != audio {
			continue
		}
		p := filepath.Join(c.v.Root(), filepath.FromSlash(f.Path))
		if fi, err := os.Stat(p); err == nil && fi.Size() > 0 {
			return p, nil
		}
		return "", errors.New("this recording isn't on this device yet")
	}
	return "", errors.New("this note has no such recording")
}

func speechPlain(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, recorder.ErrDownloading):
		return errors.New("a speech model is being downloaded already")
	case errors.Is(err, recorder.ErrNoModel):
		return errors.New("there's no such speech model")
	case errors.Is(err, recorder.ErrNotAModel):
		return errors.New("that file isn't a whisper.cpp speech model")
	}
	return plain(err)
}
