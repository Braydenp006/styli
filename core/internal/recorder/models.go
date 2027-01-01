package recorder

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// A speech model offered for download: whisper.cpp's published models, multilingual, by size.
type Model struct {
	Key   string `json:"key"`
	File  string `json:"file"`
	Size  int64  `json:"size"` // bytes, as published
	About string `json:"about"`
	// SHA256 is the file's, so a changed file is refused even if the site it comes from says it is right. Empty means
	// Styli doesn't know it yet, and the site's own is used.
	SHA256 string `json:"-"`
}

var Models = []Model{
	{"tiny", "ggml-tiny.bin", 77691713, "Fastest, least accurate", ""},
	{"base", "ggml-base.bin", 147951465, "Fast, good for clear speech", ""},
	{"small", "ggml-small.bin", 487601967, "Slower, more accurate", ""},
	{"turbo", "ggml-large-v3-turbo-q5_0.bin", 574041195, "Most accurate; best with a graphics card", ""},
}

// ModelChoice is a model with whether it is on this computer and in use.
type ModelChoice struct {
	Model
	Here  bool `json:"here"`
	InUse bool `json:"in_use"`
}

func (r *Recorder) modelDir() string { return filepath.Join(r.o.Dir, "speech-models") }

func (r *Recorder) modelChoices() []ModelChoice {
	inUse := r.o.Settings.Device().SpeechModel
	out := make([]ModelChoice, 0, len(Models))
	for _, m := range Models {
		p := filepath.Join(r.modelDir(), m.File)
		fi, err := os.Stat(p)
		out = append(out, ModelChoice{m, err == nil && fi.Size() == m.Size, inUse == p})
	}
	return out
}

// Download is a model download in progress, or how the last one ended.
type Download struct {
	Key   string `json:"key"`
	Done  int64  `json:"done"`
	Size  int64  `json:"size"`
	Error string `json:"error,omitempty"`
	Over  bool   `json:"over"`
}

var (
	ErrDownloading = errors.New("recorder: a model is being downloaded already")
	ErrNoModel     = errors.New("recorder: no such model")
	ErrNotAModel   = errors.New("recorder: that file isn't a whisper.cpp model")
)

// DownloadModel downloads a model in the background, checks it against its size and its SHA-256 (see Model), and
// uses it from then on. Nothing of the person's is sent: it is a plain download.
func (r *Recorder) DownloadModel(key string) error {
	var m *Model
	for i := range Models {
		if Models[i].Key == key {
			m = &Models[i]
		}
	}
	if m == nil {
		return ErrNoModel
	}
	r.mu.Lock()
	if r.download != nil && !r.download.Over {
		r.mu.Unlock()
		return ErrDownloading
	}
	d := &Download{Key: key, Size: m.Size}
	r.download = d
	r.mu.Unlock()
	r.wg.Add(1)
	go func() {
		defer r.wg.Done()
		err := r.fetch(*m, d)
		r.mu.Lock()
		d.Over = true
		if err != nil {
			d.Error = err.Error()
		}
		r.mu.Unlock()
		if err != nil {
			r.o.Logf("recorder: downloading %s: %v", m.File, err)
			return
		}
		r.Retry()
	}()
	return nil
}

func (r *Recorder) fetch(m Model, d *Download) error {
	if err := os.MkdirAll(r.modelDir(), 0o700); err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(r.ctx, http.MethodGet, r.o.ModelBase+m.File, nil)
	if err != nil {
		return err
	}
	// Where Styli has no SHA-256 of its own, the published one is on the first answer, before the redirect to the file's
	// storage.
	want := m.SHA256
	c := *r.o.HTTP
	c.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if want == "" && req.Response != nil {
			want = linkedHash(req.Response.Header)
		}
		if len(via) > 5 {
			return errors.New("too many redirects")
		}
		return nil
	}
	resp, err := c.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("the download answered %s", resp.Status)
	}
	if want == "" {
		want = linkedHash(resp.Header)
	}
	if want == "" {
		return errors.New("the model's checksum wasn't published, so it can't be checked")
	}
	part := filepath.Join(r.modelDir(), m.File+".part")
	f, err := os.Create(part)
	if err != nil {
		return err
	}
	h := sha256.New()
	_, err = io.Copy(io.MultiWriter(f, h, counter{r, d}), io.LimitReader(resp.Body, m.Size+1))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		switch got := hex.EncodeToString(h.Sum(nil)); {
		case d.Done != m.Size:
			err = errors.New("the download was cut short or the wrong size")
		case got != want:
			err = errors.New("the model didn't match its checksum")
		}
	}
	if err != nil {
		os.Remove(part)
		return err
	}
	final := filepath.Join(r.modelDir(), m.File)
	if err := os.Rename(part, final); err != nil {
		return err
	}
	return r.useModel(final)
}

// linkedHash is the SHA-256 Hugging Face gives for a large file (X-Linked-Etag), or "".
func linkedHash(h http.Header) string {
	v := strings.Trim(strings.TrimPrefix(h.Get("X-Linked-Etag"), "W/"), `"`)
	if len(v) == 64 {
		if _, err := hex.DecodeString(v); err == nil {
			return strings.ToLower(v)
		}
	}
	return ""
}

type counter struct {
	r *Recorder
	d *Download
}

func (c counter) Write(p []byte) (int, error) {
	c.r.mu.Lock()
	c.d.Done += int64(len(p))
	c.r.mu.Unlock()
	return len(p), nil
}

// UseModel uses a model file the person chose (one they downloaded themselves, say).
func (r *Recorder) UseModel(path string) error {
	if !filepath.IsAbs(path) {
		return ErrNotAModel
	}
	if err := r.useModel(path); err != nil {
		return err
	}
	r.Retry()
	return nil
}

func (r *Recorder) useModel(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	head := make([]byte, 4)
	_, err = io.ReadFull(f, head)
	f.Close()
	if err != nil || string(head) != "lmgg" { // whisper.cpp's ggml files start with the magic 0x67676d6c
		return ErrNotAModel
	}
	d := r.o.Settings.Device()
	d.SpeechModel = path
	return r.o.Settings.SetDevice(d)
}

// SetWhisper sets another whisper-cli to transcribe with, in place of the one beside the app ("" goes back to it).
func (r *Recorder) SetWhisper(whisper string) error {
	d := r.o.Settings.Device()
	d.WhisperPath = whisper
	if err := r.o.Settings.SetDevice(d); err != nil {
		return err
	}
	r.Retry()
	return nil
}
