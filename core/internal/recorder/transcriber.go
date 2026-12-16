package recorder

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"styli/core/internal/audire"
	"styli/core/internal/vault"
)

// transcriber finishes stopped recordings, oldest first, and transcribes again what was asked, one at a time (whisper
// takes the whole computer). A failure is kept on the job and tried again on Retry or at the next start.
func (r *Recorder) transcriber() {
	defer r.wg.Done()
	for {
		select {
		case <-r.ctx.Done():
			return
		case <-r.work:
		}
		for r.ctx.Err() == nil && r.next() {
		}
	}
}

// next does one piece of work, and says whether there was one.
func (r *Recorder) next() bool {
	for _, sid := range r.waiting() {
		r.mu.Lock()
		j := r.jobs[sid]
		if j == nil {
			j = &Job{}
			r.jobs[sid] = j
		}
		failed := j.Error != ""
		r.mu.Unlock()
		if failed {
			continue
		}
		r.finish(sid, j)
		return true
	}
	r.mu.Lock()
	var key string
	var job *Job
	for k, j := range r.jobs {
		if strings.HasPrefix(k, "again:") && j.Error == "" && (key == "" || k < key) {
			key, job = k, j
		}
	}
	r.mu.Unlock()
	if job == nil {
		return false
	}
	r.again(key, job)
	return true
}

// waiting is the recordings on disk that are not being recorded, oldest first.
func (r *Recorder) waiting() []string {
	ents, err := os.ReadDir(filepath.Join(r.o.Dir, recDir))
	if err != nil {
		return nil
	}
	r.mu.Lock()
	live := ""
	if r.live != nil {
		live = r.live.id
	}
	r.mu.Unlock()
	var out []string
	for _, e := range ents {
		if e.IsDir() && sessionRe.MatchString(e.Name()) && e.Name() != live {
			out = append(out, e.Name())
		}
	}
	sort.Strings(out)
	return out
}

func (r *Recorder) setJob(j *Job, f func(*Job)) {
	r.mu.Lock()
	f(j)
	r.mu.Unlock()
}

// finish takes a stopped recording through to the end: the audio into the note, then the transcript. Its folder is
// removed only once both are safely in the note, so a crash at any step loses nothing.
func (r *Recorder) finish(sid string, j *Job) {
	dir := filepath.Join(r.o.Dir, recDir, sid)
	s := &session{id: sid, dir: dir}
	b, err := os.ReadFile(filepath.Join(dir, sessionName))
	if err == nil {
		err = json.Unmarshal(b, &s.file)
	}
	if err != nil {
		r.o.Logf("recorder: %s can't be read (%v); it is left in %s", sid, err, dir)
		r.setJob(j, func(j *Job) { j.Error = "This recording's details can't be read." })
		return
	}
	r.setJob(j, func(j *Job) { j.Note, j.Running = s.file.Note, true })
	defer r.setJob(j, func(j *Job) { j.Running = false })
	raws := []string{filepath.Join(dir, micFile)}
	if s.file.Call {
		raws = append(raws, filepath.Join(dir, sysFile))
	}
	if s.file.Audio == "" {
		if !hasSound(raws[0]) {
			r.o.Logf("recorder: %s recorded nothing; removing it", sid)
			r.done(sid, dir)
			return
		}
		if err := r.attach(s, raws); err != nil {
			r.o.Logf("recorder: saving %s: %v", sid, err)
			r.setJob(j, func(j *Job) { j.Error = "The recording couldn't be saved: " + err.Error() })
			return
		}
	}
	r.setJob(j, func(j *Job) { j.Note, j.Audio = s.file.Note, s.file.Audio })
	t := r.tools()
	var sources [][]audire.Cue
	speakers := []string{""}
	if s.file.Call {
		speakers = []string{"You", "Speaker 1"}
	}
	for i, raw := range raws {
		if !hasSound(raw) {
			sources = append(sources, nil)
			continue
		}
		wav := strings.TrimSuffix(raw, ".raw") + ".wav"
		if err := toWAV(raw, wav); err != nil {
			r.setJob(j, func(j *Job) { j.Error = err.Error() })
			return
		}
		n := len(raws)
		cues, err := transcribe(r.ctx, t, wav, func(p int) {
			r.setJob(j, func(j *Job) { j.Progress = (i*100 + p) / n })
		})
		os.Remove(wav)
		if err != nil {
			if r.ctx.Err() == nil {
				r.o.Logf("recorder: transcribing %s: %v", sid, err)
				r.setJob(j, func(j *Job) { j.Error = describe(err) })
			}
			return
		}
		sources = append(sources, cues)
	}
	vtt := audire.FormatVTT(merge(sources, speakers))
	if err := audire.PutTranscript(r.o.Vault, s.file.Note, s.file.Audio, vtt); err != nil {
		r.o.Logf("recorder: saving the transcript of %s: %v", sid, err)
		r.setJob(j, func(j *Job) { j.Error = "The transcript couldn't be saved: " + err.Error() })
		return
	}
	r.done(sid, dir)
	r.notify(s.file.Note, true)
}

// attach makes the Ogg Opus file and puts it in the note. A note deleted or made a notebook meanwhile gets a new note in the
// Audire folder instead, so the recording is never lost.
func (r *Recorder) attach(s *session, raws []string) error {
	out := filepath.Join(s.dir, "audio.opus")
	if err := encode(r.ctx, r.tools().Audio, out, raws...); err != nil {
		return err
	}
	name, err := r.addFile(s.file.Note, s.file.Plan, out)
	if errors.Is(err, vault.ErrNotFound) || errors.Is(err, vault.ErrNoNote) || errors.Is(err, audire.ErrNotebook) {
		var g vault.Group
		if g, err = audire.NewNote(r.o.Vault, s.file.Started, nil); err == nil {
			s.file.Note = g.ID
			name, err = r.addFile(g.ID, "", out) // the marks were in the note that went
		}
	}
	if err != nil {
		return err
	}
	s.file.Audio = name
	if err := s.save(); err != nil {
		return err
	}
	os.Remove(out)
	r.notify(s.file.Note, false)
	return nil
}

func (r *Recorder) addFile(id, want, path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	return audire.AddAudioNamed(r.o.Vault, id, want, f)
}

// done removes a finished recording's own temporary folder, and its job.
func (r *Recorder) done(sid, dir string) {
	if !sessionRe.MatchString(sid) || filepath.Dir(dir) != filepath.Join(r.o.Dir, recDir) {
		return // never anything but a recording folder of ours
	}
	if err := os.RemoveAll(dir); err != nil {
		r.o.Logf("recorder: removing %s: %v", dir, err)
	}
	r.mu.Lock()
	delete(r.jobs, sid)
	r.mu.Unlock()
}

func hasSound(raw string) bool {
	fi, err := os.Stat(raw)
	return err == nil && fi.Size() >= bytesPerSec/10
}

// again transcribes an attached recording again from its audio file.
func (r *Recorder) again(key string, j *Job) {
	r.setJob(j, func(j *Job) { j.Running, j.Progress = true, 0 })
	err := r.transcribeFile(j.Note, j.Audio, func(p int) { r.setJob(j, func(j *Job) { j.Progress = p }) })
	r.mu.Lock()
	j.Running = false
	if err != nil {
		if r.ctx.Err() == nil {
			j.Error = describe(err)
		}
	} else {
		delete(r.jobs, key)
	}
	r.mu.Unlock()
	if err == nil {
		r.notify(j.Note, true)
	} else if r.ctx.Err() == nil {
		r.o.Logf("recorder: transcribing %s again: %v", j.Audio, err)
	}
}

func (r *Recorder) transcribeFile(id, audio string, progress func(int)) error {
	g, err := r.o.Vault.Get(id)
	if err != nil {
		return err
	}
	idx := -1
	for i, f := range g.Files {
		if filepath.Base(f.Path) == audio {
			idx = i
		}
	}
	if idx < 0 {
		return audire.ErrNoRecording
	}
	f, rel, err := r.o.Vault.OpenFile(id, idx)
	if err != nil {
		return err
	}
	f.Close()
	path := filepath.Join(r.o.Vault.Root(), filepath.FromSlash(rel))
	tmp, err := os.MkdirTemp(r.o.Dir, "again-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	t := r.tools()
	wav := filepath.Join(tmp, "audio.wav")
	ctx, cancel := context.WithTimeout(r.ctx, 6*time.Hour)
	defer cancel()
	if err := decode(ctx, t.Audio, path, wav); err != nil {
		return err
	}
	cues, err := transcribe(ctx, t, wav, progress)
	if err != nil {
		return err
	}
	return audire.PutTranscript(r.o.Vault, id, audio, audire.FormatVTT(merge([][]audire.Cue{cues}, []string{""})))
}

// describe puts a failure into words for the person.
func describe(err error) string {
	switch {
	case errors.Is(err, ErrNoSpeech):
		return "Set up a speech model in Settings, Audire to transcribe."
	case errors.Is(err, vault.ErrInUse):
		return "The note was busy; it will be tried again."
	}
	return err.Error()
}
