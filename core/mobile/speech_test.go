package mobile

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type speechState struct {
	Model  string `json:"model"`
	Live   string `json:"live_model"`
	Models []struct {
		Key  string `json:"key"`
		Here bool   `json:"here"`
	} `json:"models"`
	NoticeSeen bool `json:"notice_seen"`
}

func speechOf(t *testing.T, c *Core) speechState {
	t.Helper()
	js, err := c.SpeechJSON()
	if err != nil {
		t.Fatal(err)
	}
	var st speechState
	if err := json.Unmarshal([]byte(js), &st); err != nil {
		t.Fatal(err)
	}
	return st
}

func TestTheTabletsSpeechModelAndNotice(t *testing.T) {
	c, _ := pathTablet(t, nil)
	if st := speechOf(t, c); st.Model != "" || len(st.Models) != 4 || st.NoticeSeen {
		t.Fatalf("at first: %+v", st)
	}
	if err := c.AudireNoticeSeen(); err != nil {
		t.Fatal(err)
	}
	junk := filepath.Join(t.TempDir(), "junk.bin")
	os.WriteFile(junk, []byte("not a model"), 0o600)
	if err := c.UseSpeechModel(junk); err == nil || !strings.Contains(err.Error(), "isn't a whisper.cpp") {
		t.Fatalf("junk was taken as a model: %v", err)
	}
	if err := c.DownloadSpeechModel("enormous"); err == nil || !strings.Contains(err.Error(), "no such") {
		t.Fatalf("an unknown model: %v", err)
	}
	model := filepath.Join(t.TempDir(), "ggml-sample.bin")
	os.WriteFile(model, []byte("lmgg sample model"), 0o600)
	if err := c.UseSpeechModel(model); err != nil {
		t.Fatal(err)
	}
	if st := speechOf(t, c); st.Model != model || st.Live != model || !st.NoticeSeen {
		t.Fatalf("after: %+v", st)
	}
	os.Remove(model)
	if st := speechOf(t, c); st.Model != "" || st.Live != "" {
		t.Fatalf("a model that was removed is still offered: %+v", st)
	}
}

func TestTheTabletsOwnTranscriptAndAudioFile(t *testing.T) {
	c, notes := pathTablet(t, nil)
	id, err := c.NewRecording("", "")
	if err != nil {
		t.Fatal(err)
	}
	audio, err := c.AddRecordingFile(id, fakeOpus(t, 30))
	if err != nil {
		t.Fatal(err)
	}
	p, err := c.RecordingFile(id, audio)
	if err != nil || !strings.HasPrefix(p, notes) || filepath.Base(p) != audio {
		t.Fatalf("the audio file: %q %v", p, err)
	}
	if _, err := c.RecordingFile(id, "Other.opus"); err == nil {
		t.Fatal("a recording the note doesn't have was found")
	}
	if _, err := c.PutTranscriptCues(id, audio, "nonsense", "", ""); err == nil {
		t.Fatal("a transcript that isn't JSON was saved")
	}
	c.SetAudireTapOnly(true)
	cues := `[{"start_ms":0,"end_ms":2500,"text":" Hello, everyone."},{"start_ms":2500,"end_ms":2500,"text":"  "},{"start_ms":3000,"end_ms":5000,"text":"Q1 numbers <are> due."}]`
	if _, err := c.PutTranscriptCues(id, audio, cues, "", ""); err != nil {
		t.Fatal(err)
	}
	js, err := c.RecordingsJSON(id)
	if err != nil {
		t.Fatal(err)
	}
	var st struct {
		Recordings []struct {
			State string `json:"state"`
			Cues  []struct {
				Start   int64  `json:"start_ms"`
				End     int64  `json:"end_ms"`
				Speaker string `json:"speaker"`
				Text    string `json:"text"`
			} `json:"cues"`
		} `json:"recordings"`
	}
	json.Unmarshal([]byte(js), &st)
	r := st.Recordings[0]
	if r.State != "transcribed" || len(r.Cues) != 2 || r.Cues[0].Text != "Hello, everyone." || r.Cues[1].Text != "Q1 numbers <are> due." || r.Cues[1].Start != 3000 || r.Cues[0].Speaker != "" {
		t.Fatalf("the transcript: %s", js)
	}
}
