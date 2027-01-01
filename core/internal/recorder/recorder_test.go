package recorder

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"styli/core/internal/audire"
	"styli/core/internal/audire/audiretest"
	"styli/core/internal/settings"
	"styli/core/internal/vault"
)

// Fake programs stand in for styli-audio and whisper-cli. Sample sound only.
const fakeAudio = `#!/bin/sh
case "$1" in
record)
  if [ -n "$FAIL_RECORD" ]; then
    echo "ALSA lib pcm.c: Unknown PCM default" >&2
    echo "styli-audio: no-microphone: can't open the microphone" >&2
    exit 1
  fi
  trap 'exit 0' INT TERM
  head -c 32000 /dev/urandom
  while :; do sleep 0.05; done ;;
encode) cp "$FAKE_DIR/sample.opus" "$2" ;;
decode) cp "$FAKE_DIR/sample.wav" "$3" ;;
*) exit 1 ;;
esac
`

const fakeWhisper = `#!/bin/sh
while [ $# -gt 0 ]; do
  case "$1" in
  -f) in=$2; shift ;;
  -of) out=$2; shift ;;
  esac
  shift
done
echo "whisper_print_progress_callback: progress =  50%" >&2
case "$in" in
*mic*) printf 'WEBVTT\n\n00:00:00.500 --> 00:00:01.000\nHello from me.\n\n00:00:02.000 --> 00:00:03.000\n[BLANK_AUDIO]\n' > "$out.vtt" ;;
*sound*) printf 'WEBVTT\n\n00:00:00.100 --> 00:00:00.400\nHello from them.\n' > "$out.vtt" ;;
*) printf 'WEBVTT\n\n00:00:00.000 --> 00:00:01.000\nSaid again.\n' > "$out.vtt" ;;
esac
`

type rig struct {
	t       *testing.T
	v       *vault.Vault
	set     *settings.Store
	dir     string
	fake    string
	mu      sync.Mutex
	changed []string
	r       *Recorder
}

func newRig(t *testing.T, withModel bool) *rig {
	t.Helper()
	vault.Settle = 0
	startWait = 50 * time.Millisecond
	g := &rig{t: t, dir: t.TempDir(), fake: t.TempDir()}
	var err error
	root := t.TempDir()
	if g.v, err = vault.Open(root); err != nil {
		t.Fatal(err)
	}
	if g.set, err = settings.Open(root, t.TempDir()); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{"styli-audio": fakeAudio, "whisper-cli": fakeWhisper} {
		if err := os.WriteFile(filepath.Join(g.fake, name), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	os.WriteFile(filepath.Join(g.fake, "sample.opus"), audiretest.Opus(3*time.Second), 0o644)
	os.WriteFile(filepath.Join(g.fake, "sample.wav"), []byte("RIFF"), 0o644)
	t.Setenv("FAKE_DIR", g.fake)
	if withModel {
		g.model()
	}
	return g
}

func (g *rig) model() string {
	p := filepath.Join(g.fake, "ggml-test.bin")
	os.WriteFile(p, []byte("lmgg and the rest"), 0o644)
	d := g.set.Device()
	d.SpeechModel = p
	if err := g.set.SetDevice(d); err != nil {
		g.t.Fatal(err)
	}
	return p
}

func (g *rig) start(o ...func(*Options)) *Recorder {
	opts := Options{Dir: g.dir, Vault: g.v, Settings: g.set, Logf: g.t.Logf,
		Changed: func(id string, tr bool) {
			g.mu.Lock()
			defer g.mu.Unlock()
			if tr {
				g.changed = append(g.changed, id)
			}
		},
		LookPath: func(name string) (string, error) {
			p := filepath.Join(g.fake, name)
			if _, err := os.Stat(p); err != nil {
				return "", errors.New("not found")
			}
			return p, nil
		}}
	for _, f := range o {
		f(&opts)
	}
	g.r = New(opts)
	g.t.Cleanup(g.r.Close)
	return g.r
}

// transcribed waits for note id to have a transcript, and returns its cues.
func (g *rig) transcribed(id string) []audire.Cue {
	g.t.Helper()
	for i := 0; i < 300; i++ {
		if gr, err := g.v.Get(id); err == nil {
			for _, rec := range audire.List(gr) {
				if rec.Transcript != "" {
					_, cues, err := audire.ReadTranscript(g.v, id, rec.Audio)
					if err != nil {
						g.t.Fatal(err)
					}
					return cues
				}
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	g.t.Fatalf("never transcribed; status %+v", g.r.Status())
	return nil
}

func (g *rig) leftovers() []string {
	ents, _ := os.ReadDir(filepath.Join(g.dir, recDir))
	var out []string
	for _, e := range ents {
		out = append(out, e.Name())
	}
	return out
}

func TestRecordingACallMarksYouAndTheOthers(t *testing.T) {
	g := newRig(t, true)
	r := g.start()
	id, err := r.Start("", true)
	if !callAudio() {
		if !errors.Is(err, ErrNoCallAudio) {
			t.Fatalf("a call where its sound can't be recorded: %v", err)
		}
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.Start("", false); !errors.Is(err, ErrRecording) {
		t.Fatalf("a second recording: %v", err)
	}
	for i := 0; r.Live() == nil || r.Live().ElapsedMS < 1000; i++ {
		if i > 200 {
			t.Fatalf("nothing recorded: %+v", r.Live())
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := r.Pause(true); err != nil {
		t.Fatal(err)
	}
	if !r.Live().Paused || r.Live().Level <= 0 {
		t.Fatalf("live: %+v", r.Live())
	}
	mark := r.Live().Audio
	if got, err := r.Stop(); err != nil || got != id {
		t.Fatalf("stop: %q %v", got, err)
	}
	cues := g.transcribed(id)
	if len(cues) != 2 || cues[0].Speaker != "Speaker 1" || cues[0].Text != "Hello from them." || cues[1].Speaker != "You" {
		t.Fatalf("cues: %+v", cues)
	}
	gr, _ := g.v.Get(id)
	if !strings.HasPrefix(gr.Note.Path, "Audire/") || len(audire.List(gr)) != 1 {
		t.Fatalf("note: %+v", gr)
	}
	if got := audire.List(gr)[0].Audio; mark == "" || got != mark {
		t.Fatalf("Mark linked to %q, the audio is %q", mark, got) // a Mark made while recording must find its audio
	}
	for i := 0; len(g.leftovers()) > 0; i++ {
		if i > 100 {
			t.Fatalf("left behind: %v", g.leftovers())
		}
		time.Sleep(10 * time.Millisecond)
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if len(g.changed) != 1 || g.changed[0] != id {
		t.Fatalf("changed: %v", g.changed)
	}
}

// writeSession leaves a recording on disk as a crash would.
func (g *rig) writeSession(sid string, f sessionFile, mic int) {
	dir := filepath.Join(g.dir, recDir, sid)
	os.MkdirAll(dir, 0o700)
	b, _ := json.Marshal(f)
	os.WriteFile(filepath.Join(dir, "session.json"), b, 0o600)
	os.WriteFile(filepath.Join(dir, micFile), make([]byte, mic), 0o600)
}

func TestARecordingCutOffByACrashIsFinishedAtTheNextStart(t *testing.T) {
	g := newRig(t, true)
	note, err := audire.NewNote(g.v, time.Now(), []byte("my notes\n"))
	if err != nil {
		t.Fatal(err)
	}
	g.writeSession("20261213140200-0a1b2c3d", sessionFile{Note: note.ID, Started: time.Now()}, 64000)
	gone, _ := audire.NewNote(g.v, time.Now().Add(-time.Hour), nil)
	if err := g.v.Trash(gone.ID); err != nil {
		t.Fatal(err)
	}
	g.writeSession("20261213130000-0a1b2c3e", sessionFile{Note: gone.ID, Started: time.Now().Add(-time.Hour)}, 64000)
	g.writeSession("20261213120000-0a1b2c3f", sessionFile{Note: note.ID, Started: time.Now()}, 10) // nothing recorded
	g.start()
	if cues := g.transcribed(note.ID); len(cues) != 1 || cues[0].Speaker != "" {
		t.Fatalf("cues: %+v", cues)
	}
	// The recording whose note was deleted went into a new note, not lost.
	found := false
	for i := 0; i < 200 && !found; i++ {
		gs, _ := g.v.List()
		for _, gr := range gs {
			if gr.ID != note.ID && len(audire.List(gr)) == 1 && audire.List(gr)[0].Transcript != "" {
				found = true
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !found {
		t.Fatal("the recording of the deleted note was lost")
	}
	for i := 0; len(g.leftovers()) > 0; i++ {
		if i > 100 {
			t.Fatalf("left behind: %v", g.leftovers())
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestWithoutASpeechModelTheRecordingWaitsAndIsKept(t *testing.T) {
	g := newRig(t, false)
	note, _ := audire.NewNote(g.v, time.Now(), nil)
	g.writeSession("20261213140200-0a1b2c3d", sessionFile{Note: note.ID, Started: time.Now(), Stopped: true}, 64000)
	r := g.start()
	var st Status
	for i := 0; ; i++ {
		st = r.Status()
		if len(st.Jobs) == 1 && st.Jobs[0].Error != "" {
			break
		}
		if i > 200 {
			t.Fatalf("status: %+v", st)
		}
		time.Sleep(10 * time.Millisecond)
	}
	if st.CanTranscribe || !strings.Contains(st.Jobs[0].Error, "speech model") || st.Jobs[0].Audio == "" {
		t.Fatalf("status: %+v", st)
	}
	if len(g.leftovers()) != 1 {
		t.Fatal("the recording was not kept")
	}
	if err := r.UseModel(filepath.Join(g.fake, "sample.wav")); !errors.Is(err, ErrNotAModel) {
		t.Fatalf("a WAV as a model: %v", err)
	}
	os.WriteFile(filepath.Join(g.fake, "m.bin"), []byte("lmgg..."), 0o644)
	if err := r.UseModel(filepath.Join(g.fake, "m.bin")); err != nil {
		t.Fatal(err)
	}
	if cues := g.transcribed(note.ID); len(cues) != 1 {
		t.Fatalf("cues: %+v", cues)
	}
	if gr, _ := g.v.Get(note.ID); len(gr.Files) != 2 {
		t.Fatalf("the audio was attached twice: %+v", gr.Files)
	}
}

func TestTranscribingAgainReplacesTheTranscript(t *testing.T) {
	g := newRig(t, true)
	note, _ := audire.NewNote(g.v, time.Now(), nil)
	f := filepath.Join(g.fake, "sample.opus")
	in, _ := os.Open(f)
	audio, err := audire.AddAudio(g.v, note.ID, in)
	in.Close()
	if err != nil {
		t.Fatal(err)
	}
	r := g.start()
	if err := r.TranscribeAgain(note.ID, "nope.opus"); !errors.Is(err, audire.ErrNoRecording) {
		t.Fatal(err)
	}
	if err := r.TranscribeAgain(note.ID, audio); err != nil {
		t.Fatal(err)
	}
	if cues := g.transcribed(note.ID); len(cues) != 1 || cues[0].Text != "Said again." {
		t.Fatalf("cues: %+v", cues)
	}
}

func TestDownloadingAModelChecksItsChecksum(t *testing.T) {
	body := []byte("lmgg a tiny sample model")
	sum := sha256.Sum256(body)
	good := hex.EncodeToString(sum[:])
	hash := good
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/resolve/") {
			w.Header().Set("X-Linked-Etag", `"`+hash+`"`)
			http.Redirect(w, r, "/files/"+strings.TrimPrefix(r.URL.Path, "/resolve/"), http.StatusFound)
			return
		}
		w.Write(body)
	}))
	defer srv.Close()
	old := Models
	Models = []Model{{"t", "ggml-t.bin", int64(len(body)), "test", ""}}
	t.Cleanup(func() { Models = old })
	g := newRig(t, false)
	r := g.start(func(o *Options) { o.ModelBase = srv.URL + "/resolve/" })
	wait := func() Download {
		for i := 0; i < 300; i++ {
			if d := r.Status().Download; d != nil && d.Over {
				return *d
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatal("the download never ended")
		return Download{}
	}
	hash = strings.Repeat("0", 64)
	if err := r.DownloadModel("t"); err != nil {
		t.Fatal(err)
	}
	if d := wait(); !strings.Contains(d.Error, "checksum") || g.set.Device().SpeechModel != "" {
		t.Fatalf("a wrong model was kept: %+v", d)
	}
	hash = good
	Models[0].SHA256 = strings.Repeat("1", 64) // Styli's own comes first: the site vouches for the file, and it is refused
	if err := r.DownloadModel("t"); err != nil {
		t.Fatal(err)
	}
	if d := wait(); !strings.Contains(d.Error, "checksum") || g.set.Device().SpeechModel != "" {
		t.Fatalf("a model that isn't the one Styli knows was kept: %+v", d)
	}
	Models[0].SHA256 = good
	hash = ""
	if err := r.DownloadModel("t"); err != nil {
		t.Fatal(err)
	}
	if d := wait(); d.Error != "" {
		t.Fatal(d.Error)
	}
	st := r.Status()
	if !st.CanTranscribe || len(st.Models) != 1 || !st.Models[0].Here || !st.Models[0].InUse {
		t.Fatalf("status: %+v", st)
	}
	if err := r.DownloadModel("nope"); !errors.Is(err, ErrNoModel) {
		t.Fatal(err)
	}
}

func TestSaidDropsWhispersMarkers(t *testing.T) {
	for text, want := range map[string]bool{"[BLANK_AUDIO]": false, "(music)": false, " ": false, "Hello.": true, "[Laughs, then: no way.]": true} {
		if said(text) != want {
			t.Errorf("said(%q) = %v", text, !want)
		}
	}
	if level(make([]byte, 3200)) != 0 {
		t.Error("silence has a level")
	}
}

func TestNothingToRecordWithSaysSo(t *testing.T) {
	g := newRig(t, true)
	os.Remove(filepath.Join(g.fake, "styli-audio"))
	r := g.start()
	if _, err := r.Start("", false); !errors.Is(err, ErrNoCapture) {
		t.Fatal(err)
	}
	if st := r.Status(); st.CanRecord || len(st.Missing) != 1 || st.Missing[0] != "audio" {
		t.Fatalf("status: %+v", st)
	}
}

func TestAMicrophoneThatCantBeOpenedSaysWhy(t *testing.T) {
	g := newRig(t, true)
	t.Setenv("FAIL_RECORD", "1")
	r := g.start()
	note, _ := audire.NewNote(g.v, time.Now(), nil)
	_, err := r.Start(note.ID, false)
	var ce *CaptureError
	if !errors.As(err, &ce) || ce.Words != "can't open the microphone" {
		t.Fatalf("%v", err)
	}
	if r.Status().Live != nil {
		t.Fatal("still recording")
	}
	if left, _ := os.ReadDir(filepath.Join(g.dir, recDir)); len(left) != 0 {
		t.Fatalf("left behind: %v", left)
	}
}
