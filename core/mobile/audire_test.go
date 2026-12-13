package mobile

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"styli/core/internal/aiqueue"
	"styli/core/internal/reader"
	"styli/core/internal/syncsrv"
	"styli/core/internal/vault"
)

// A tiny .m4a: ftyp, then a moov whose mvhd says seconds long. Sample data only.
func fakeM4A(t *testing.T, seconds uint32) string {
	box := func(kind string, body []byte) []byte {
		b := make([]byte, 8, 8+len(body))
		binary.BigEndian.PutUint32(b, uint32(8+len(body)))
		copy(b[4:], kind)
		return append(b, body...)
	}
	mvhd := make([]byte, 100)
	binary.BigEndian.PutUint32(mvhd[12:], 1)
	binary.BigEndian.PutUint32(mvhd[16:], seconds)
	f := append(box("ftyp", []byte("M4A isom")), box("moov", box("mvhd", mvhd))...)
	f = append(f, box("mdat", make([]byte, 32))...)
	p := filepath.Join(t.TempDir(), "rec.m4a")
	if err := os.WriteFile(p, f, 0o600); err != nil {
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

	id, err := c.NewRecordingNote()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.AddRecordingFile(id, filepath.Join(t.TempDir(), "missing.m4a")); err == nil {
		t.Fatal("a missing file was added")
	}
	audio, err := c.AddRecordingFile(id, fakeM4A(t, 300))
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
	id, _ := c.NewRecordingNote()
	audio, err := c.AddRecordingFile(id, fakeM4A(t, 300))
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
	return aiqueue.FillOut(ctx, v, reader.Client{}, reader.Config{Server: f.url, Model: "chat"}, id, force)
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
	id, err := c.NewRecordingNote()
	if err != nil {
		t.Fatal(err)
	}
	audio, err := c.AddRecordingFile(id, fakeM4A(t, 300))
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
