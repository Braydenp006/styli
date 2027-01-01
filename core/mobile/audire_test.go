package mobile

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"styli/core/internal/aiqueue"
	"styli/core/internal/audire/audiretest"
	"styli/core/internal/reader"
	"styli/core/internal/speak"
	"styli/core/internal/syncsrv"
	"styli/core/internal/vault"
)

// A tiny Ogg Opus file that says seconds long. Sample data only.
func fakeOpus(t *testing.T, seconds uint32) string {
	p := filepath.Join(t.TempDir(), "rec.opus")
	if err := os.WriteFile(p, audiretest.Opus(time.Duration(seconds)*time.Second), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

const sampleVTT = "WEBVTT\n\n00:04:12.000 --> 00:04:15.000\n<v Person 1>Q1 numbers are due Friday.\n"

type audireState struct {
	Recordings []struct {
		Audio    string            `json:"audio"`
		State    string            `json:"state"`
		LengthMS int64             `json:"length_ms"`
		Names    map[string]string `json:"names"`
		Cues     []struct {
			Speaker string `json:"speaker"`
		} `json:"cues"`
	} `json:"recordings"`
	Section *struct{ Edited bool } `json:"section"`
}

func recordingsOf(t *testing.T, c *Core, id string) audireState {
	t.Helper()
	js, err := c.RecordingsJSON(id)
	if err != nil {
		t.Fatal(err)
	}
	var st audireState
	if err := json.Unmarshal([]byte(js), &st); err != nil {
		t.Fatal(err)
	}
	return st
}

func TestTabletRecordsTranscribesNamesAndFillsOutOnItsOwnReader(t *testing.T) {
	c, notes := pathTablet(t, nil)
	says := "### Budget\n- Q1 numbers are due Friday. [4:12]"
	rd := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"finish_reason": "stop", "message": map[string]string{"content": says}}}})
	}))
	defer rd.Close()
	if err := c.SetAudireReader(true, rd.URL, "chat"); err != nil {
		t.Fatal(err)
	}
	if err := c.SetAudireTapOnly(true); err != nil {
		t.Fatal(err)
	}

	id, err := c.NewRecording("", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.AddRecordingFile(id, filepath.Join(t.TempDir(), "missing.opus")); err == nil {
		t.Fatal("a missing file was added")
	}
	audio, err := c.AddRecordingFile(id, fakeOpus(t, 300))
	if err != nil {
		t.Fatal(err)
	}
	if st := recordingsOf(t, c, id); len(st.Recordings) != 1 || st.Recordings[0].State != "transcribing" || st.Recordings[0].LengthMS != 300000 {
		t.Fatalf("before the transcript: %+v", st)
	}
	if err := c.FillOut(id, false); err == nil || !strings.Contains(err.Error(), "transcribed") {
		t.Fatalf("filled out without a transcript: %v", err)
	}
	if _, err := c.PutTranscript(id, audio, "not a transcript"); err == nil {
		t.Fatal("a bad transcript was saved")
	}
	started, err := c.PutTranscript(id, audio, sampleVTT)
	if err != nil || started {
		t.Fatalf("transcript: started=%v %v (tap only)", started, err)
	}
	if err := c.SetSpeakers(id, audio, `{"1":"Dana"}`); err != nil {
		t.Fatal(err)
	}
	st := recordingsOf(t, c, id)
	if st.Recordings[0].State != "transcribed" || st.Recordings[0].Names["1"] != "Dana" || len(st.Recordings[0].Cues) != 1 {
		t.Fatalf("after the transcript: %+v", st)
	}

	if err := c.FillOut(id, false); err != nil {
		t.Fatal(err)
	}
	g, _ := c.v.Get(id)
	b, _ := os.ReadFile(filepath.Join(notes, filepath.FromSlash(g.Note.Path)))
	if !strings.Contains(string(b), "Q1 numbers are due Friday. [4:12]("+strings.ReplaceAll(audio, " ", "%20")+"#t=252)") {
		t.Fatalf("note after filling out:\n%s", b)
	}
	if !strings.HasPrefix(g.Note.Path, "Audire/") {
		t.Fatalf("the note is at %s", g.Note.Path)
	}
	js, err := c.AudireJSON()
	if err != nil || !strings.Contains(js, `"state":"filled"`) || !strings.Contains(js, `"tap_only":true`) {
		t.Fatalf("list: %s %v", js, err)
	}
}

func TestTabletFillsOutByItselfUnlessTapOnly(t *testing.T) {
	c, _ := pathTablet(t, nil)
	rd := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"finish_reason": "stop", "message": map[string]string{"content": "- Due Friday. [4:12]"}}}})
	}))
	defer rd.Close()
	c.SetAudireReader(true, rd.URL, "chat")
	id, _ := c.NewRecording("", "")
	audio, err := c.AddRecordingFile(id, fakeOpus(t, 300))
	if err != nil {
		t.Fatal(err)
	}
	started, err := c.PutTranscript(id, audio, sampleVTT)
	if err != nil || !started {
		t.Fatalf("started=%v %v", started, err)
	}
	for i := 0; ; i++ {
		if st := recordingsOf(t, c, id); st.Section != nil && !c.isFilling(id) {
			break
		}
		if i > 200 {
			t.Fatal("never filled out")
		}
		time.Sleep(20 * time.Millisecond)
	}
	if started, _ := c.PutTranscript(id, audio, sampleVTT); started {
		t.Fatal("filled out again over the section")
	}
}

// The atrium's filler, writing with the real code and a sample reader.
type atriumFiller struct{ url string }

func (f atriumFiller) FillOut(ctx context.Context, v *vault.Vault, id string, force bool) (string, error) {
	return aiqueue.FillOut(ctx, v, reader.Client{}, reader.Config{Server: f.url, Model: "chat"}, id, force, nil)
}

func TestTabletFillsOutOnTheAtriumsReader(t *testing.T) {
	rd := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"finish_reason": "stop", "message": map[string]string{"content": "- Due Friday. [4:12]"}}}})
	}))
	defer rd.Close()
	atriumMore = func(d *syncsrv.Deps, v *vault.Vault) { d.Audire = boundFiller{atriumFiller{rd.URL}, v} }
	t.Cleanup(func() { atriumMore = nil })
	_, c, _ := pairedTablet(t, nil)
	c.SetAudireTapOnly(true)
	id, err := c.NewRecording("", "")
	if err != nil {
		t.Fatal(err)
	}
	audio, err := c.AddRecordingFile(id, fakeOpus(t, 300))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.PutTranscript(id, audio, sampleVTT); err != nil {
		t.Fatal(err)
	}
	if err := c.FillOut(id, false); err != nil {
		t.Fatal(err)
	}
	if st := recordingsOf(t, c, id); st.Section == nil {
		t.Fatalf("the section didn't come back: %+v", st)
	}
}

type boundFiller struct {
	f atriumFiller
	v *vault.Vault
}

func (b boundFiller) FillOut(ctx context.Context, id string, force bool) (string, error) {
	return b.f.FillOut(ctx, b.v, id, force)
}

func (b boundFiller) AddSpoken(ctx context.Context, id, words string, place speak.Place) (speak.Addition, error) {
	if words == "locked" {
		return speak.Addition{}, aiqueue.ErrLockedNote
	}
	return aiqueue.AddSpoken(ctx, func(ctx context.Context, system, user string) (string, error) {
		return reader.Client{}.Ask(ctx, reader.Config{Server: b.f.url, Model: "chat"}, system, user)
	}, speak.Templates(), words, place, time.Now())
}

func TestTabletRenamesARecording(t *testing.T) {
	c, notes := pathTablet(t, nil)
	id, err := c.NewRecording("", "")
	if err != nil {
		t.Fatal(err)
	}
	audio, err := c.AddRecordingFile(id, fakeOpus(t, 60))
	if err != nil {
		t.Fatal(err)
	}
	p, err := c.RenameNote(id, "Team standup")
	if err != nil || p != "Audire/Team standup.md" {
		t.Fatalf("got %q, %v", p, err)
	}
	if _, err := os.Stat(filepath.Join(notes, "Audire", "Team standup.md")); err != nil {
		t.Fatal(err)
	}
	if st := recordingsOf(t, c, id); len(st.Recordings) != 1 || st.Recordings[0].Audio != audio {
		t.Fatalf("%+v", st)
	}
	if js, err := c.AudireJSON(); err != nil || !strings.Contains(js, `"title":"Team standup"`) {
		t.Fatalf("%s %v", js, err)
	}
	if _, err := c.RenameNote(id, "a/b"); err == nil || !strings.Contains(err.Error(), "can't be used") {
		t.Fatalf("a slash was taken: %v", err)
	}
}

// A note saved a moment ago, or notes still arriving from the atrium, once held every one of these for two to eight
// seconds: opening Audire, a recording or a note's cards, and starting a recording.
func TestReadingAndRecordingWaitForNoFileBeingWritten(t *testing.T) {
	c, notes := pathTablet(t, map[string]string{"A.md": "one"})
	vault.Settle = time.Hour // every file counts as still being written
	defer func() { vault.Settle = 0 }()
	write(t, notes, "A.md", "two")
	start := time.Now()
	id, err := c.NewRecording("", "Audire/Work")
	if err != nil {
		t.Fatal(err)
	}
	if g, err := c.v.Get(id); err != nil || !strings.HasPrefix(g.Note.Path, "Audire/Work/") {
		t.Fatal(g.Note, err)
	}
	other, err := c.NewRecording("", "Elsewhere") // no folder of Audire's: it goes in Audire
	if err != nil {
		t.Fatal(err)
	}
	if g, err := c.v.Get(other); err != nil || !strings.HasPrefix(g.Note.Path, "Audire/") {
		t.Fatal(g.Note, err)
	}
	for name, read := range map[string]func() (string, error){
		"AudireJSON": c.AudireJSON, "PathsJSON": c.PathsJSON, "NoteIDsJSON": c.NoteIDsJSON,
		"RecordingsJSON": func() (string, error) { return c.RecordingsJSON(id) }, "CardsJSON": func() (string, error) { return c.CardsJSON(id) },
	} {
		if _, err := read(); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	if took := time.Since(start); took > 5*time.Second {
		t.Fatalf("they waited: %v", took)
	}
}
