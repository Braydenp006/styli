package web

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"styli/core/internal/audire"
	"styli/core/internal/recorder"
	"styli/core/internal/settings"
)

// Stand-ins for styli-audio and whisper-cli; sample sound only.
var fakePrograms = map[string]string{
	"styli-audio": "#!/bin/sh\ncase \"$1\" in\nrecord) trap 'exit 0' INT TERM; head -c 64000 /dev/urandom; while :; do sleep 0.05; done ;;\n" +
		"encode) cp \"$FAKE_DIR/sample.opus\" \"$2\" ;;\nesac\n",
	"whisper-cli": "#!/bin/sh\nwhile [ $# -gt 0 ]; do case \"$1\" in -of) out=$2; shift ;; esac; shift; done\n" +
		"printf 'WEBVTT\\n\\n00:00:01.000 --> 00:00:02.000\\nQ1 numbers are due Friday.\\n' > \"$out.vtt\"\n",
}

func newRecorderEnv(t *testing.T) (*tenv, *recorder.Recorder) {
	t.Helper()
	fake := t.TempDir()
	for name, body := range fakePrograms {
		must(0, os.WriteFile(filepath.Join(fake, name), []byte(body), 0o755))
	}
	must(0, os.WriteFile(filepath.Join(fake, "sample.opus"), []byte(fakeOpus(2)), 0o644))
	must(0, os.WriteFile(filepath.Join(fake, "model.bin"), []byte("lmgg sample"), 0o644))
	t.Setenv("FAKE_DIR", fake)
	var rec *recorder.Recorder
	e := newEnvDeps(t, nil, func(d *Deps) {
		dev := d.Settings.Device()
		dev.SpeechModel = filepath.Join(fake, "model.bin")
		must(0, d.Settings.SetDevice(dev))
		rec = recorder.New(recorder.Options{Dir: t.TempDir(), Vault: d.Vault, Settings: d.Settings, Logf: t.Logf,
			LookPath: func(n string) (string, error) {
				if _, ok := fakePrograms[n]; ok {
					return filepath.Join(fake, n), nil
				}
				return "", errors.New("not found")
			}})
		t.Cleanup(rec.Close)
		d.Window, d.Recorder = "wails://wails", rec
	})
	e.cookie = ""
	return e, rec
}

func (e *tenv) window(t *testing.T, method, path string, body any, want int) map[string]any {
	t.Helper()
	resp, b := e.req(t, method, path, body, "Host", "wails", "Origin", "wails://wails")
	if resp.StatusCode != want {
		t.Fatalf("%s %s: %d %s, want %d", method, path, resp.StatusCode, b, want)
	}
	var out map[string]any
	json.Unmarshal(b, &out)
	return out
}

func TestTheWindowRecordsTranscribesAndFillsOut(t *testing.T) {
	e, _ := newRecorderEnv(t)
	reader := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"finish_reason": "stop", "message": map[string]string{"content": "- Q1 numbers are due Friday. [0:01]"}}}})
	}))
	defer reader.Close()
	h := e.set.Hub()
	h.AI.Conversion = settings.Reader{Server: reader.URL, Model: "chat"}
	must(0, e.set.SetHub(h))

	st := e.window(t, "GET", "/api/audire/recorder", nil, 200)
	if st["can_record"] != true || st["can_transcribe"] != true || st["notice_seen"] != false || st["call_audio"] != (runtime.GOOS == "linux" || runtime.GOOS == "windows") {
		t.Fatalf("status %v", st)
	}
	e.window(t, "POST", "/api/audire/recorder/notice", nil, 200)
	id := e.window(t, "POST", "/api/audire/recorder/start", map[string]any{"call": false}, 201)["note"].(string)
	e.window(t, "POST", "/api/audire/recorder/start", map[string]any{}, 409)
	time.Sleep(300 * time.Millisecond) // the fake microphone writes its sound
	e.window(t, "POST", "/api/audire/recorder/pause", map[string]any{"paused": true}, 200)
	if got := e.window(t, "POST", "/api/audire/recorder/stop", nil, 200)["note"]; got != id {
		t.Fatalf("stopped %v, want %s", got, id)
	}
	e.window(t, "POST", "/api/audire/recorder/stop", nil, 409)
	var text string
	for i := 0; !strings.Contains(text, "styli:audire"); i++ {
		if i > 300 {
			t.Fatalf("never filled out:\n%s\nstatus %v", text, e.window(t, "GET", "/api/audire/recorder", nil, 200))
		}
		time.Sleep(20 * time.Millisecond)
		text = e.window(t, "GET", "/api/notes/"+id, nil, 200)["text"].(string)
	}
	if !strings.Contains(text, "#t=1)") {
		t.Fatalf("note:\n%s", text)
	}
	for i := 0; ; i++ {
		got := e.window(t, "GET", "/api/audire", nil, 200)["recordings"].([]any)
		if len(got) == 1 && got[0].(map[string]any)["state"] == "filled" {
			break
		}
		if i > 100 {
			t.Fatalf("list %v", got)
		}
		time.Sleep(20 * time.Millisecond)
	}
	g := must(e.v.Get(id))
	audio := audire.List(g)[0].Audio
	e.window(t, "POST", "/api/notes/"+id+"/audire/transcribe?audio=nope.opus", nil, 404)
	e.window(t, "POST", "/api/notes/"+id+"/audire/transcribe?audio="+url.QueryEscape(audio), nil, 202)
	e.window(t, "POST", "/api/audire/recorder/model", map[string]string{"key": "nope"}, 404)
	e.window(t, "POST", "/api/audire/recorder/model", map[string]string{"path": filepath.Join(os.Getenv("FAKE_DIR"), "sample.opus")}, 400)
}

// The listener's handler, the one browsers reach, has no recorder: no one elsewhere can start this computer's
// microphone.
func TestBrowsersCannotRecordOnTheAtrium(t *testing.T) {
	e := newEnv(t)
	if resp, _ := e.req(t, "POST", "/api/audire/recorder/start", map[string]any{}); resp.StatusCode != 404 && resp.StatusCode != 405 {
		t.Fatalf("start from a browser: %d", resp.StatusCode)
	}
}
