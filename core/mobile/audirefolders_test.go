package mobile

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// Audire's folders: New folder makes one inside Audire, AudireJSON lists it, and a recording moves into it with its
// audio and transcript.
func TestRecordingMovesIntoAnAudireFolderWithItsFiles(t *testing.T) {
	c, notes := pathTablet(t, nil)
	id, err := c.NewRecording("", "")
	if err != nil {
		t.Fatal(err)
	}
	audio, err := c.AddRecordingFile(id, fakeOpus(t, 3))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.PutTranscript(id, audio, sampleVTT); err != nil {
		t.Fatal(err)
	}
	if _, err := c.MakeAudireFolder("", "a/b"); err == nil {
		t.Fatal("a name with a slash was taken")
	}
	dir, err := c.MakeAudireFolder("", "Meetings")
	if err != nil || dir != "Audire/Meetings" {
		t.Fatalf("MakeAudireFolder: %q %v", dir, err)
	}
	var list struct {
		Folders    []string `json:"folders"`
		Recordings []struct {
			Path string `json:"path"`
		} `json:"recordings"`
	}
	js, _ := c.AudireJSON()
	if err := json.Unmarshal([]byte(js), &list); err != nil || len(list.Folders) != 1 || list.Folders[0] != "Audire/Meetings" {
		t.Fatalf("folders: %s", js)
	}
	p, err := c.MoveNote(id, dir)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(p) != "Audire/Meetings" {
		t.Fatalf("moved to %q", p)
	}
	if _, err := os.Stat(filepath.Join(notes, "Audire", "Meetings", audio)); err != nil {
		t.Fatalf("the audio didn't move: %v", err)
	}
	st := recordingsOf(t, c, id)
	if len(st.Recordings) != 1 || len(st.Recordings[0].Cues) == 0 {
		t.Fatalf("the recording lost its transcript: %+v", st)
	}
	js, _ = c.AudireJSON()
	json.Unmarshal([]byte(js), &list)
	if len(list.Recordings) != 1 || list.Recordings[0].Path != p {
		t.Fatalf("list after move: %s", js)
	}
}
