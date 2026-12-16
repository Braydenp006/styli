package mobile

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"styli/core/internal/audire"
)

// voices answers each slice with the voice of whoever speaks at its middle: [1,0] before 10 s, [0,1] until 20 s,
// [-1,0] after.
type voices struct{ asked [][2]int64 }

func (v *voices) EmbedSlices(_, _, slicesJSON string) (string, error) {
	json.Unmarshal([]byte(slicesJSON), &v.asked)
	var out [][]float32
	for _, s := range v.asked {
		switch mid := (s[0] + s[1]) / 2; {
		case s[0] == 0 && s[1] == 0, mid < 10000:
			out = append(out, []float32{1, 0})
		case mid < 20000:
			out = append(out, []float32{0, 1})
		default:
			out = append(out, []float32{-1, 0})
		}
	}
	b, _ := json.Marshal(out)
	return string(b), nil
}

func TestSpeakersAreToldApartAndYouAreKnown(t *testing.T) {
	c := &Core{configDir: t.TempDir(), logf: t.Logf}
	cues := []audire.Cue{{Start: 0, End: 3 * time.Second, Text: "a"}, {Start: 12 * time.Second, End: 12500 * time.Millisecond, Text: "b"},
		{Start: 14 * time.Second, End: 16 * time.Second, Text: "c"}, {Start: 25 * time.Second, End: 27 * time.Second, Text: "d"}}
	v := &voices{}
	c.SetSpeakerEmbedder(v)
	if got := c.labelSpeakers(cues, "/r.raw"); got[0].Speaker != "" {
		t.Fatal("labelled with no voice model", got)
	}
	if err := os.MkdirAll(filepath.Dir(c.voiceModelPath()), 0o700); err != nil {
		t.Fatal(err)
	}
	f, _ := os.Create(c.voiceModelPath())
	f.Truncate(voiceModelSize)
	f.Close()

	raw := filepath.Join(t.TempDir(), "me.raw")
	os.WriteFile(raw, []byte("sample"), 0o600)
	if err := c.EnrollVoice(raw); err != nil || !c.HasVoiceprint() {
		t.Fatal("enrol:", err)
	}
	if _, err := os.Stat(raw); err == nil {
		t.Fatal("the enrolment audio was kept")
	}
	got := c.labelSpeakers(cues, "/r.raw")
	var who []string
	for _, q := range got {
		who = append(who, q.Speaker)
	}
	if strings.Join(who, ",") != "You,Speaker 1,Speaker 1,Speaker 2" {
		t.Fatalf("speakers: %v", who)
	}
	if s := v.asked[1]; s[1]-s[0] != minSliceMs || s[0] != 10750 {
		t.Fatalf("a half-second line was not widened around its middle: %v", s)
	}
}

func TestTheVoiceModelIsKeptOnlyIfItIsTheOne(t *testing.T) {
	dst := filepath.Join(t.TempDir(), "m.onnx")
	if err := keepIfSum(bytes.NewReader([]byte("abc")), dst, 3, "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"); err != nil {
		t.Fatal(err)
	}
	if err := keepIfSum(bytes.NewReader([]byte("abd")), dst+"2", 3, "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"); err == nil {
		t.Fatal("a file with the wrong sum was kept")
	}
	if _, err := os.Stat(dst + "2"); err == nil {
		t.Fatal("kept anyway")
	}
}
