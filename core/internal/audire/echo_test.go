package audire

import (
	"testing"
	"time"
)

func TestDropEchoRemovesSpeakerBleedAndKeepsRealSpeech(t *testing.T) {
	cues := []Cue{
		{Start: 1 * time.Second, End: 4 * time.Second, Speaker: "Speaker 1", Text: "Let's ship the release on Friday afternoon."},
		// Microphone picked up the speaker's line 300ms later with slight punctuation/word drift.
		{Start: 1300 * time.Millisecond, End: 4200 * time.Millisecond, Speaker: "You", Text: "Let's ship the release on Friday."},
		// Real reply from You right after.
		{Start: 5 * time.Second, End: 7 * time.Second, Speaker: "You", Text: "Sounds good, I'll tag it after lunch."},
		// Unrelated short "yes" during someone else speaking is NOT dropped (too short to be certain echo).
		{Start: 10 * time.Second, End: 13 * time.Second, Speaker: "Speaker 1", Text: "Yes, we should check the docs too."},
		{Start: 10500 * time.Millisecond, End: 11 * time.Second, Speaker: "You", Text: "Yes."},
	}
	got := DropEcho(cues)
	if len(got) != 4 {
		t.Fatalf("len(got) = %d, want 4: %+v", len(got), got)
	}
	if got[1].Speaker != "You" || got[1].Text != "Sounds good, I'll tag it after lunch." {
		t.Fatalf("got[1] = %+v, want real reply", got[1])
	}
	if got[3].Speaker != "You" || got[3].Text != "Yes." {
		t.Fatalf("got[3] = %+v, want short backchannel kept", got[3])
	}
}

func TestDropEchoLeavesSingleSourceUntouched(t *testing.T) {
	cues := []Cue{
		{Start: 0, End: 2 * time.Second, Speaker: "You", Text: "Hello there"},
		{Start: 2 * time.Second, End: 4 * time.Second, Speaker: "You", Text: "Hello there"},
	}
	got := DropEcho(cues)
	if len(got) != 2 {
		t.Fatalf("single-source cues changed: %+v", got)
	}
}
