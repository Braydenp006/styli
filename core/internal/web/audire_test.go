package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"styli/core/internal/audire"
	"styli/core/internal/audire/audiretest"
	"styli/core/internal/settings"
)

// fakeOpus is a small Ogg Opus file that plays for seconds: enough for the server to take it.
func fakeOpus(seconds uint32) string {
	return string(audiretest.Opus(time.Duration(seconds) * time.Second))
}

func TestAudireRecordTranscribeAndFillOut(t *testing.T) {
	e := newEnv(t)
	says := "### Budget\n- Q1 numbers are due to Dana by Friday. [4:12]"
	reader := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"finish_reason": "stop", "message": map[string]string{"content": says}}}})
	}))
	defer reader.Close()
	h := e.set.Hub()
	h.AI.Conversion = settings.Reader{Server: reader.URL, Model: "chat"}
	h.AI.AudireTapOnly = true // filled out by the test, not in the background
	must(0, e.set.SetHub(h))

	n := e.call(t, "POST", "/api/audire", nil, 201)
	id, p := n["id"].(string), n["path"].(string)
	if !strings.HasPrefix(p, "Audire/") || !strings.HasSuffix(p, ".md") {
		t.Fatalf("path %q", p)
	}
	e.call(t, "POST", "/api/notes/"+id+"/audire", "not audio", 400)
	audio := e.call(t, "POST", "/api/notes/"+id+"/audire", fakeOpus(600), 201)["audio"].(string)
	if audio != strings.TrimSuffix(strings.TrimPrefix(p, "Audire/"), ".md")+".opus" {
		t.Fatalf("audio %q", audio)
	}

	list := e.call(t, "GET", "/api/audire", nil, 200)
	recs := list["recordings"].([]any)
	if len(recs) != 1 || recs[0].(map[string]any)["state"] != "transcribing" || recs[0].(map[string]any)["length_ms"] != 600000.0 {
		t.Fatalf("list %v", list)
	}
	if list["settings"].(map[string]any)["tap_only"] != true {
		t.Fatalf("settings %v", list["settings"])
	}

	vtt := string(audire.FormatVTT([]audire.Cue{{Start: 252 * time.Second, End: 256 * time.Second, Speaker: "Person 1", Text: "Q1 numbers due Friday."}}))
	e.call(t, "PUT", "/api/notes/"+id+"/audire/transcript?audio="+url.QueryEscape(audio), "nonsense", 400)
	if r := e.call(t, "PUT", "/api/notes/"+id+"/audire/transcript?audio="+url.QueryEscape(audio), vtt, 200); r["filling"] != false {
		t.Fatalf("filled out with Only when I tap on: %v", r)
	}
	e.call(t, "PUT", "/api/notes/"+id+"/audire/speakers", map[string]any{"audio": audio, "names": map[string]string{"1": "Dana"}}, 200)
	if got := e.search(t, "q=quarterly"); len(got) != 0 {
		t.Fatal(got)
	}
	if got := e.search(t, "q=numbers"); len(got) != 1 {
		t.Fatalf("transcript not searched: %v", got)
	}

	e.call(t, "POST", "/api/notes/"+id+"/audire/fill", map[string]bool{"force": false}, 200)
	text := e.call(t, "GET", "/api/notes/"+id, nil, 200)["text"].(string)
	if !strings.Contains(text, "[4:12]("+url.PathEscape(audio)+"#t=252)") || !strings.Contains(text, "1=Dana -->") {
		t.Fatalf("note:\n%s", text)
	}

	if r := e.call(t, "POST", "/api/notes/"+id+"/rename", map[string]string{"name": "Team standup"}, 200); r["path"] != "Audire/Team standup.md" {
		t.Fatalf("rename %v", r)
	}
	e.call(t, "POST", "/api/notes/"+id+"/rename", map[string]string{"name": "a/b"}, 400)
	if l := e.call(t, "GET", "/api/audire", nil, 200)["recordings"].([]any)[0].(map[string]any); l["title"] != "Team standup" || l["audio"] != audio {
		t.Fatalf("after rename %v", l)
	}

	one := e.call(t, "GET", "/api/notes/"+id+"/audire", nil, 200)
	r0 := one["recordings"].([]any)[0].(map[string]any)
	if r0["state"] != "filled" || r0["names"].(map[string]any)["1"] != "Dana" || len(r0["cues"].([]any)) != 1 {
		t.Fatalf("%v", one)
	}
	if sec := one["section"].(map[string]any); sec["edited"] != false || sec["changed"] != false {
		t.Fatalf("%v", one["section"])
	}
	// The audio plays from the note's files.
	resp, _ := e.req(t, "GET", "/api/notes/"+id+"/files/"+jsonInt(r0["audio_file"]), nil)
	if resp.Header.Get("Content-Type") != "audio/ogg" {
		t.Fatalf("type %q", resp.Header.Get("Content-Type"))
	}

	// "Only when I tap" off: a new transcript with no section fills out by itself.
	e.call(t, "PUT", "/api/audire/settings", map[string]any{"tap_only": false}, 200)
	n2 := e.call(t, "POST", "/api/audire", nil, 201)["id"].(string)
	a2 := e.call(t, "POST", "/api/notes/"+n2+"/audire", fakeOpus(60), 201)["audio"].(string)
	if r := e.call(t, "PUT", "/api/notes/"+n2+"/audire/transcript?audio="+url.QueryEscape(a2), vtt, 200); r["filling"] != true {
		t.Fatalf("not filled out by itself: %v", r)
	}
	deadline := time.Now().Add(5 * time.Second)
	for !strings.Contains(e.call(t, "GET", "/api/notes/"+n2, nil, 200)["text"].(string), "styli:audire") {
		if time.Now().After(deadline) {
			t.Fatal("never filled out")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func jsonInt(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func TestAudireFoldersAndMovingARecording(t *testing.T) {
	e := newEnv(t)
	id := e.call(t, "POST", "/api/audire", nil, 201)["id"].(string)
	audio := e.call(t, "POST", "/api/notes/"+id+"/audire", fakeOpus(5), 201)["audio"].(string)
	e.call(t, "POST", "/api/audire/folders", map[string]string{"name": "a:b"}, 400)
	if r := e.call(t, "POST", "/api/audire/folders", map[string]string{"name": "Lectures"}, 201); r["path"] != "Audire/Lectures" {
		t.Fatalf("folder %v", r)
	}
	if fs := e.call(t, "GET", "/api/audire", nil, 200)["folders"].([]any); len(fs) != 1 || fs[0] != "Audire/Lectures" {
		t.Fatalf("folders %v", fs)
	}
	p := e.call(t, "POST", "/api/notes/"+id+"/move", map[string]string{"folder": "Audire/Lectures"}, 200)["path"].(string)
	if !strings.HasPrefix(p, "Audire/Lectures/") {
		t.Fatalf("moved to %q", p)
	}
	l := e.call(t, "GET", "/api/audire", nil, 200)["recordings"].([]any)[0].(map[string]any)
	if l["path"] != p || l["audio"] != audio || l["length_ms"] != 5000.0 {
		t.Fatalf("after move %v", l)
	}
}
