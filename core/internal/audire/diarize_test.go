package audire

import (
	"testing"
	"time"
)

func TestVoiceprintPersistenceAndDiarization(t *testing.T) {
	dir := t.TempDir()
	if HasVoiceprint(dir) {
		t.Fatal("expected no voiceprint initially")
	}

	myVoice := []float32{1, 0, 0, 0}
	if err := SaveVoiceprint(dir, myVoice); err != nil {
		t.Fatalf("SaveVoiceprint: %v", err)
	}
	if !HasVoiceprint(dir) {
		t.Fatal("expected HasVoiceprint == true")
	}
	loaded, err := LoadVoiceprint(dir)
	if err != nil || len(loaded) != 4 {
		t.Fatalf("LoadVoiceprint: %v %v", loaded, err)
	}

	cues := []Cue{
		{Start: 0, End: 2 * time.Second, Text: "Hey everyone"},
		{Start: 2 * time.Second, End: 5 * time.Second, Text: "Hi, ready for standup"},
		{Start: 5 * time.Second, End: 8 * time.Second, Text: "Sounds good to me"},
		{Start: 8 * time.Second, End: 10 * time.Second, Text: "Let's start with design"},
		{Start: 10 * time.Second, End: 12 * time.Second, Text: "Design is done"},
	}
	embs := [][]float32{
		{0.98, 0.1, 0, 0},   // matches myVoice -> You
		{0, 1, 0.05, 0},     // speaker A -> Speaker 1
		{0, 0, 1, 0.05},     // speaker B -> Speaker 2
		{0.95, -0.05, 0, 0}, // matches myVoice -> You
		{0.05, 0.99, 0, 0},  // matches speaker A -> Speaker 1
	}

	labeled := Diarize(cues, embs, loaded, 0, 0)
	want := []string{"You", "Speaker 1", "Speaker 2", "You", "Speaker 1"}
	for i, w := range want {
		if labeled[i].Speaker != w {
			t.Errorf("cue %d: got %q, want %q", i, labeled[i].Speaker, w)
		}
	}

	if err := DeleteVoiceprint(dir); err != nil {
		t.Fatalf("DeleteVoiceprint: %v", err)
	}
	if HasVoiceprint(dir) {
		t.Fatal("expected voiceprint deleted")
	}
}
