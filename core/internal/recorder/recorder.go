package recorder

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"styli/core/internal/atomicfile"
	"styli/core/internal/audire"
	"styli/core/internal/settings"
	"styli/core/internal/vault"
)

var (
	ErrRecording    = errors.New("recorder: already recording")
	ErrNotRecording = errors.New("recorder: not recording")
	ErrNoCapture    = errors.New("recorder: the recording program (styli-audio) is missing")
	ErrNoCallAudio  = errors.New("recorder: this computer's sound can't be recorded here")
	ErrNoSpeech     = errors.New("recorder: no speech model or whisper.cpp")
	ErrBusy         = errors.New("recorder: that recording is being transcribed already")
)

// Options are what a Recorder works with.
type Options struct {
	// Dir is this computer's own folder for recordings in progress and speech models, outside the notes (the device's
	// settings folder): nothing in it syncs.
	Dir      string
	Vault    *vault.Vault
	Settings *settings.Store
	Logf     func(string, ...any)
	// Changed is told when a recording's audio or transcript is saved into note id, so the search index and the screens
	// catch up; transcribed says it was the transcript, which is when notes are filled out.
	Changed func(id string, transcribed bool)
	// LookPath finds a program on the PATH (exec.LookPath; tests give their own).
	LookPath func(string) (string, error)
	// ModelBase is where speech models are downloaded from (whisper.cpp's published models), HTTP the client.
	ModelBase string
	HTTP      *http.Client
}

// Recorder records one recording at a time and transcribes them one after another.
type Recorder struct {
	o       Options
	changed atomic.Pointer[func(string, bool)]
	ctx     context.Context
	cancel  context.CancelFunc
	wg      sync.WaitGroup
	work    chan struct{} // wakes the transcriber

	mu       sync.Mutex
	live     *session
	jobs     map[string]*Job // by recording session (and "again:" note + audio for transcribing again)
	download *Download
}

// session is a recording in progress or waiting for its transcript, kept on disk in Dir/recordings/<id>/ until both
// the audio and the transcript are safely in the note.
type session struct {
	id     string
	dir    string
	file   sessionFile
	paused atomic.Bool
	mic    *source
	sys    *source
	began  time.Time
	// liveText is what live transcription heard in the last few seconds; stopLive ends it.
	liveText atomic.Pointer[string]
	stopLive context.CancelFunc
}

type sessionFile struct {
	Note    string    `json:"note"`
	Call    bool      `json:"call"`
	Started time.Time `json:"started"`
	Stopped bool      `json:"stopped"`
	Audio   string    `json:"audio,omitempty"` // the attached file's name, once it is in the note
	Plan    string    `json:"plan,omitempty"`  // the name chosen at the start, which Mark links use
}

// Job is a transcription waiting or running.
type Job struct {
	Note     string `json:"note"`
	Audio    string `json:"audio"`
	Progress int    `json:"progress"` // 0 to 100
	Running  bool   `json:"running"`
	Error    string `json:"error,omitempty"`
}

const (
	micFile     = "mic.raw"
	sysFile     = "sound.raw"
	recDir      = "recordings"
	sessionName = "session.json"
)

var sessionRe = regexp.MustCompile(`^[0-9]{14}-[0-9a-f]{8}$`)

// New makes a recorder and picks up what an earlier run left: a recording cut off by a crash is finished and
// transcribed, so it is never lost.
func New(o Options) *Recorder {
	if o.Logf == nil {
		o.Logf = func(string, ...any) {}
	}
	pickUp := o.Changed != nil // without it, what an earlier run left waits for SetChanged
	if o.Changed == nil {
		o.Changed = func(string, bool) {}
	}
	if o.LookPath == nil {
		o.LookPath = exec.LookPath
	}
	if o.ModelBase == "" {
		o.ModelBase = "https://huggingface.co/ggerganov/whisper.cpp/resolve/main/"
	}
	if o.HTTP == nil {
		o.HTTP = &http.Client{Timeout: 0}
	}
	r := &Recorder{o: o, jobs: map[string]*Job{}, work: make(chan struct{}, 1)}
	r.changed.Store(&o.Changed)
	r.ctx, r.cancel = context.WithCancel(context.Background())
	r.wg.Add(1)
	go r.transcriber()
	if pickUp {
		r.wake()
	}
	return r
}

// Close stops a recording in progress (it is finished at the next start) and the transcriber.
func (r *Recorder) Close() {
	r.mu.Lock()
	s := r.live
	r.live = nil
	r.mu.Unlock()
	if s != nil {
		s.stopSources()
	}
	r.cancel()
	r.wg.Wait()
}

// SetChanged replaces Options.Changed (the window's server sets it once it is made, so a recording finished then is
// indexed and filled out).
// It also starts picking up what an earlier run left.
func (r *Recorder) SetChanged(f func(id string, transcribed bool)) {
	r.changed.Store(&f)
	r.wake()
}

func (r *Recorder) notify(id string, transcribed bool) { (*r.changed.Load())(id, transcribed) }

func (r *Recorder) wake() {
	select {
	case r.work <- struct{}{}:
	default:
	}
}

// Live is the recording in progress.
type Live struct {
	Note      string  `json:"note"`
	Call      bool    `json:"call"`
	Paused    bool    `json:"paused"`
	Audio     string  `json:"audio"`      // the audio file's name once it is in the note: what Mark links to
	ElapsedMS int64   `json:"elapsed_ms"` // the recording's own time: what Mark links to
	Level     float32 `json:"level"`      // 0 to 1, the louder source
	Started   int64   `json:"started"`    // unix milliseconds
	Text      string  `json:"text"`       // live transcription of the last few seconds, a guide only ("" until heard)
}

func (s *session) live() *Live {
	l := &Live{Note: s.file.Note, Audio: s.file.Plan, Call: s.file.Call, Paused: s.paused.Load(), Started: s.file.Started.UnixMilli()}
	l.ElapsedMS = s.mic.written.Load() * 1000 / bytesPerSec
	l.Level = math.Float32frombits(s.mic.level.Load())
	if s.sys != nil {
		l.Level = max(l.Level, math.Float32frombits(s.sys.level.Load()))
	}
	if t := s.liveText.Load(); t != nil {
		l.Text = *t
	}
	return l
}

// Status is what the screens show: what this computer can do and what is happening.
type Status struct {
	CanRecord     bool              `json:"can_record"`
	CallAudio     bool              `json:"call_audio"` // "Microphone and this computer's sound" can be offered
	CanTranscribe bool              `json:"can_transcribe"`
	Missing       []string          `json:"missing"` // "audio", "whisper", "model"
	Model         string            `json:"model"`   // the speech model's file name, if set
	Models        []ModelChoice     `json:"models"`
	Download      *Download         `json:"download"`
	Live          *Live             `json:"live"`
	Jobs          []Job             `json:"jobs"`
	NoticeSeen    bool              `json:"notice_seen"`
	Tools         map[string]string `json:"tools"`
}

func (r *Recorder) Status() Status {
	t := r.tools()
	st := Status{Missing: []string{}, Jobs: []Job{}, NoticeSeen: r.o.Settings.Device().AudireNoticeSeen,
		Tools: map[string]string{"audio": t.Audio, "whisper": t.Whisper, "model": t.Model}}
	if t.Audio == "" {
		st.Missing = append(st.Missing, "audio")
	}
	if t.Whisper == "" {
		st.Missing = append(st.Missing, "whisper")
	}
	if t.Model == "" {
		st.Missing = append(st.Missing, "model")
	} else {
		st.Model = filepath.Base(t.Model)
	}
	st.CanRecord = t.Audio != ""
	st.CallAudio = st.CanRecord && callAudio()
	st.CanTranscribe = t.Whisper != "" && t.Model != ""
	st.Models = r.modelChoices()
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.live != nil {
		st.Live = r.live.live()
	}
	if r.download != nil {
		d := *r.download
		st.Download = &d
	}
	for _, j := range r.jobs {
		st.Jobs = append(st.Jobs, *j)
	}
	sort.Slice(st.Jobs, func(i, j int) bool { return st.Jobs[i].Note+st.Jobs[i].Audio < st.Jobs[j].Note+st.Jobs[j].Audio })
	return st
}

// NoticeSeen records that the recording notice was shown on this computer.
func (r *Recorder) NoticeSeen() error {
	d := r.o.Settings.Device()
	d.AudireNoticeSeen = true
	return r.o.Settings.SetDevice(d)
}

// Start records into note id (a typed note), or into a new note in the Audire folder when id is "". call records this
// computer's sound too. It returns the note's id.
func (r *Recorder) Start(id string, call bool) (string, error) {
	t := r.tools()
	switch {
	case t.Audio == "":
		return "", ErrNoCapture
	case call && !callAudio():
		return "", ErrNoCallAudio
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.live != nil {
		return "", ErrRecording
	}
	var g vault.Group
	var err error
	if id == "" {
		if g, err = audire.NewNote(r.o.Vault, time.Now(), nil); err != nil {
			return "", err
		}
		id = g.ID
		r.notify(id, false)
	} else if g, err = r.o.Vault.Get(id); err != nil {
		return "", err
	} else if g.Dir != "" {
		return "", audire.ErrNotebook
	} else if g.Note == nil {
		return "", vault.ErrNoNote
	}
	sid, err := newSessionID()
	if err != nil {
		return "", err
	}
	s := &session{id: sid, dir: filepath.Join(r.o.Dir, recDir, sid), file: sessionFile{Note: id, Call: call, Started: time.Now(), Plan: r.planName(g)}}
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return "", err
	}
	if err := s.save(); err != nil {
		os.RemoveAll(s.dir)
		return "", err
	}
	if s.mic, err = startSource(t, false, filepath.Join(s.dir, micFile), &s.paused); err != nil {
		os.RemoveAll(s.dir)
		return "", err
	}
	if call {
		if s.sys, err = startSource(t, true, filepath.Join(s.dir, sysFile), &s.paused); err != nil {
			s.mic.stop()
			os.RemoveAll(s.dir)
			return "", err
		}
	}
	r.live = s
	go r.watch(s)
	ctx, cancel := context.WithCancel(r.ctx)
	s.stopLive = cancel
	r.wg.Add(1)
	go func() { defer r.wg.Done(); r.transcribeLive(ctx, s) }()
	return id, nil
}

// planName is the audio file name a new recording into note g will get, so Mark can link to it while recording:
// the next free one after the note's files and the names other recordings into it, not yet attached, will take.
func (r *Recorder) planName(g vault.Group) string {
	var taken []string
	for _, f := range g.Files {
		taken = append(taken, f.Path)
	}
	ents, _ := os.ReadDir(filepath.Join(r.o.Dir, recDir))
	for _, e := range ents {
		var f sessionFile
		if b, err := os.ReadFile(filepath.Join(r.o.Dir, recDir, e.Name(), sessionName)); err == nil && json.Unmarshal(b, &f) == nil && f.Note == g.ID && f.Audio == "" && f.Plan != "" {
			taken = append(taken, f.Plan)
		}
	}
	base := path.Base(g.Note.Path)
	return audire.NextAudioName(strings.TrimSuffix(base, path.Ext(base)), taken)
}

// watch stops the recording if a capture program stops by itself (a microphone unplugged): what was recorded is kept
// and transcribed.
func (r *Recorder) watch(s *session) {
	for {
		time.Sleep(time.Second)
		r.mu.Lock()
		if r.live != s {
			r.mu.Unlock()
			return
		}
		r.mu.Unlock()
		if s.mic.exited.Load() || (s.sys != nil && s.sys.exited.Load()) {
			r.o.Logf("recorder: a capture program stopped by itself; finishing the recording")
			r.stop(s)
			return
		}
	}
}

func newSessionID() (string, error) {
	b := make([]byte, 4)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return time.Now().UTC().Format("20060102150405") + "-" + hex.EncodeToString(b), nil
}

func (s *session) save() error {
	b, err := json.Marshal(s.file)
	if err != nil {
		return err
	}
	_, err = atomicfile.Write(filepath.Join(s.dir, sessionName), bytes.NewReader(b), true)
	return err
}

// Pause and Resume drop the sound in between: the recording's time runs on from where it paused.
func (r *Recorder) Pause(paused bool) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.live == nil {
		return ErrNotRecording
	}
	r.live.paused.Store(paused)
	return nil
}

// Live is the recording in progress, or nil.
func (r *Recorder) Live() *Live {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.live == nil {
		return nil
	}
	return r.live.live()
}

// Stop ends the recording. The audio is made, attached to the note and transcribed in the background; it returns the
// note's id.
func (r *Recorder) Stop() (string, error) { return r.stop(nil) }

// stop stops the recording in progress, or only want if want is set.
func (r *Recorder) stop(want *session) (string, error) {
	r.mu.Lock()
	s := r.live
	if want != nil && s != want {
		s = nil
	}
	if s != nil {
		r.live = nil
	}
	if s != nil {
		r.jobs[s.id] = &Job{Note: s.file.Note}
	}
	r.mu.Unlock()
	if s == nil {
		return "", ErrNotRecording
	}
	if err := s.stopSources(); err != nil {
		r.o.Logf("recorder: stopping: %v", err)
	}
	s.file.Stopped = true
	if err := s.save(); err != nil {
		r.o.Logf("recorder: %v", err) // the recording is still on disk; the next start finishes it
	}
	r.wake()
	return s.file.Note, nil
}

func (s *session) stopSources() error {
	if s.stopLive != nil {
		s.stopLive()
	}
	err := s.mic.stop()
	if s.sys != nil {
		err = errors.Join(err, s.sys.stop())
	}
	return err
}

// TranscribeAgain transcribes an attached recording again on this computer (a faster one, say), replacing its
// transcript. It runs in the background; Status shows it.
func (r *Recorder) TranscribeAgain(id, audio string) error {
	g, err := r.o.Vault.Get(id)
	if err != nil {
		return err
	}
	found := false
	for _, rec := range audire.List(g) {
		found = found || rec.Audio == audio
	}
	if !found {
		return audire.ErrNoRecording
	}
	t := r.tools()
	if t.Audio == "" {
		return ErrNoCapture
	}
	if t.Whisper == "" || t.Model == "" {
		return ErrNoSpeech
	}
	key := "again:" + id + "\x00" + audio
	r.mu.Lock()
	defer r.mu.Unlock()
	if j, ok := r.jobs[key]; ok && j.Error == "" {
		return ErrBusy
	}
	r.jobs[key] = &Job{Note: id, Audio: audio}
	r.wake()
	return nil
}

// Retry tries again the transcriptions that failed (after a speech model was set, say).
func (r *Recorder) Retry() {
	r.mu.Lock()
	for _, j := range r.jobs {
		j.Error = ""
	}
	r.mu.Unlock()
	r.wake()
}
