package localai

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"styli/core/internal/atomicfile"
)

const (
	configFile = "local-ai.json"
	modelsDir  = "local-models"
)

// TaskConfig holds one task's device-local override settings.
type TaskConfig struct {
	Enabled          bool   `json:"enabled"`
	Backend          string `json:"backend"` // "inapp" or "server"
	ModelID          string `json:"model_id,omitempty"`
	CustomPath       string `json:"custom_path,omitempty"`
	CustomMmprojPath string `json:"custom_mmproj_path,omitempty"`
	ServerURL        string `json:"server_url,omitempty"`
	ServerModel      string `json:"server_model,omitempty"`
}

// Config is persisted in configDir/local-ai.json (never synced across devices).
type Config struct {
	Tasks map[string]TaskConfig `json:"tasks"`
}

// DownloadProgress tracks an in-flight model download.
type DownloadProgress struct {
	ModelID    string `json:"model_id"`
	Downloaded int64  `json:"downloaded"`
	Total      int64  `json:"total"`
	Error      string `json:"error,omitempty"`
}

// Store manages per-device local AI settings and downloaded GGUF models.
type Store struct {
	cfgPath   string
	modelsDir string
	client    *http.Client

	mu       sync.Mutex
	cfg      Config
	progress *DownloadProgress
}

// Open loads or initializes the device-local AI store inside configDir.
func Open(configDir string) *Store {
	s := &Store{
		cfgPath:   filepath.Join(configDir, configFile),
		modelsDir: filepath.Join(configDir, modelsDir),
		client:    &http.Client{},
		cfg:       defaultConfig(),
	}
	if b, err := os.ReadFile(s.cfgPath); err == nil {
		var got Config
		if json.Unmarshal(b, &got) == nil && got.Tasks != nil {
			for k, v := range got.Tasks {
				if ValidTask(k) {
					if v.Backend == "" {
						v.Backend = BackendInApp
					}
					s.cfg.Tasks[k] = v
				}
			}
		}
	}
	return s
}

func defaultConfig() Config {
	return Config{
		Tasks: map[string]TaskConfig{
			TaskVision:    {Backend: BackendInApp},
			TaskFillOut:   {Backend: BackendInApp},
			TaskEmbedding: {Backend: BackendInApp},
		},
	}
}

// Config returns a copy of the current local AI settings.
func (s *Store) Config() Config {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := Config{Tasks: make(map[string]TaskConfig, len(s.cfg.Tasks))}
	for k, v := range s.cfg.Tasks {
		out.Tasks[k] = v
	}
	return out
}

// Task returns the config for one task.
func (s *Store) Task(task string) TaskConfig {
	s.mu.Lock()
	defer s.mu.Unlock()
	if tc, ok := s.cfg.Tasks[task]; ok {
		return tc
	}
	return TaskConfig{Backend: BackendInApp}
}

// SetTask updates one task's configuration and saves it atomically.
func (s *Store) SetTask(task string, tc TaskConfig) error {
	task = strings.ToLower(strings.TrimSpace(task))
	if !ValidTask(task) {
		return fmt.Errorf("localai: unknown task %q", task)
	}
	if tc.Backend != BackendInApp && tc.Backend != BackendServer {
		tc.Backend = BackendInApp
	}
	tc.ServerURL = strings.TrimSpace(tc.ServerURL)
	tc.ServerModel = strings.TrimSpace(tc.ServerModel)
	tc.CustomPath = strings.TrimSpace(tc.CustomPath)
	tc.CustomMmprojPath = strings.TrimSpace(tc.CustomMmprojPath)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cfg.Tasks[task] = tc
	return s.saveLocked()
}

// UseCustomGGUF validates a user-chosen GGUF file (and optional mmproj GGUF for vision)
// and sets it as the active model for task.
func (s *Store) UseCustomGGUF(task, ggufPath, mmprojPath string) error {
	task = strings.ToLower(strings.TrimSpace(task))
	if !ValidTask(task) {
		return fmt.Errorf("localai: unknown task %q", task)
	}
	if err := CheckGGUFFile(ggufPath); err != nil {
		return err
	}
	if mmprojPath != "" {
		if err := CheckGGUFFile(mmprojPath); err != nil {
			return fmt.Errorf("vision projector: %w", err)
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	tc := s.cfg.Tasks[task]
	tc.Enabled = true
	tc.Backend = BackendInApp
	tc.ModelID = ""
	tc.CustomPath = ggufPath
	tc.CustomMmprojPath = mmprojPath
	s.cfg.Tasks[task] = tc
	return s.saveLocked()
}

// CheckGGUFFile verifies that path exists, is readable, and begins with the
// 4-byte "GGUF" magic header.
func CheckGGUFFile(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("could not open model file: %w", err)
	}
	defer f.Close()
	var hdr [4]byte
	if _, err := io.ReadFull(f, hdr[:]); err != nil || string(hdr[:]) != "GGUF" {
		return errors.New("that file isn't a GGUF model")
	}
	return nil
}

// ModelPaths returns the on-disk GGUF (and optional mmproj) paths for a catalog model.
func (s *Store) ModelPaths(spec ModelSpec) (modelPath, mmprojPath string) {
	modelPath = filepath.Join(s.modelsDir, spec.FileName)
	if spec.MmprojFile != "" {
		mmprojPath = filepath.Join(s.modelsDir, spec.MmprojFile)
	}
	return modelPath, mmprojPath
}

// IsDownloaded reports whether a catalog model (and its mmproj, if any) is on disk.
func (s *Store) IsDownloaded(spec ModelSpec) (bool, int64) {
	mp, vp := s.ModelPaths(spec)
	fi, err := os.Stat(mp)
	if err != nil || fi.Size() < 4 {
		return false, 0
	}
	total := fi.Size()
	if vp != "" {
		vfi, err := os.Stat(vp)
		if err != nil || vfi.Size() < 4 {
			return false, 0
		}
		total += vfi.Size()
	}
	return true, total
}

// DeleteModel removes a downloaded catalog model (and its mmproj, if any) from disk.
func (s *Store) DeleteModel(modelID string) error {
	spec, ok := FindModel(modelID)
	if !ok {
		return fmt.Errorf("localai: unknown model %q", modelID)
	}
	mp, vp := s.ModelPaths(spec)
	if err := os.Remove(mp); err != nil && !os.IsNotExist(err) {
		return err
	}
	_ = os.Remove(mp + ".tmp")
	if vp != "" {
		if err := os.Remove(vp); err != nil && !os.IsNotExist(err) {
			return err
		}
		_ = os.Remove(vp + ".tmp")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, tc := range s.cfg.Tasks {
		if tc.ModelID == modelID {
			tc.ModelID = ""
			s.cfg.Tasks[k] = tc
		}
	}
	return s.saveLocked()
}

// Progress returns the current download progress, if any.
func (s *Store) Progress() *DownloadProgress {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.progress == nil {
		return nil
	}
	cp := *s.progress
	return &cp
}

// Download fetches a catalog model (and its mmproj if needed) into modelsDir
// atomically, updating Progress as bytes arrive.
func (s *Store) Download(ctx context.Context, modelID string) error {
	spec, ok := FindModel(modelID)
	if !ok {
		return fmt.Errorf("localai: unknown model %q", modelID)
	}
	if err := os.MkdirAll(s.modelsDir, 0o700); err != nil {
		return err
	}
	s.mu.Lock()
	if s.progress != nil && s.progress.Error == "" && s.progress.Downloaded < s.progress.Total {
		s.mu.Unlock()
		return errors.New("another model download is already in progress")
	}
	s.progress = &DownloadProgress{ModelID: modelID, Total: spec.TotalBytes()}
	s.mu.Unlock()

	mp, vp := s.ModelPaths(spec)
	var base int64
	if err := s.fetchFile(ctx, spec.URL, mp, spec.SHA256, &base); err != nil {
		s.setDownloadErr(modelID, err)
		return err
	}
	if vp != "" && spec.MmprojURL != "" {
		if err := s.fetchFile(ctx, spec.MmprojURL, vp, spec.MmprojSHA, &base); err != nil {
			s.setDownloadErr(modelID, err)
			return err
		}
	}
	s.mu.Lock()
	s.progress = nil
	tc := s.cfg.Tasks[spec.Task]
	tc.Enabled = true
	tc.Backend = BackendInApp
	tc.ModelID = spec.ID
	tc.CustomPath = ""
	tc.CustomMmprojPath = ""
	s.cfg.Tasks[spec.Task] = tc
	err := s.saveLocked()
	s.mu.Unlock()
	return err
}

func (s *Store) setDownloadErr(modelID string, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.progress != nil && s.progress.ModelID == modelID {
		s.progress.Error = err.Error()
	}
}

// ErrChecksum is a download that is not the file the catalog names: damaged on the way, or changed at the source.
var ErrChecksum = errors.New("the downloaded file did not match the expected one, so it was thrown away. Try again later")

// fetchFile downloads url to dst through dst.tmp, keeping it only if its SHA-256 is wantSHA (hex).
func (s *Store) fetchFile(ctx context.Context, url, dst, wantSHA string, base *int64) error {
	if wantSHA == "" {
		return fmt.Errorf("localai: no checksum for %s", filepath.Base(dst)) // never keep a file nobody can vouch for
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("download returned HTTP %d", resp.StatusCode)
	}
	tmp := dst + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	buf := make([]byte, 64<<10)
	var nTotal int64
	sum := sha256.New()
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			sum.Write(buf[:n])
			if _, werr := f.Write(buf[:n]); werr != nil {
				f.Close()
				_ = os.Remove(tmp)
				return werr
			}
			nTotal += int64(n)
			s.mu.Lock()
			if s.progress != nil {
				s.progress.Downloaded = *base + nTotal
			}
			s.mu.Unlock()
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			f.Close()
			_ = os.Remove(tmp)
			return rerr
		}
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if hex.EncodeToString(sum.Sum(nil)) != strings.ToLower(wantSHA) {
		_ = os.Remove(tmp)
		return ErrChecksum
	}
	if err := CheckGGUFFile(tmp); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, dst); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	*base += nTotal
	return nil
}

// ActiveModelPaths resolves the on-disk GGUF (and optional mmproj) path for task.
func (s *Store) ActiveModelPaths(task string) (modelPath, mmprojPath string, err error) {
	tc := s.Task(task)
	if tc.CustomPath != "" {
		if err := CheckGGUFFile(tc.CustomPath); err != nil {
			return "", "", err
		}
		return tc.CustomPath, tc.CustomMmprojPath, nil
	}
	if tc.ModelID == "" {
		return "", "", errors.New("no local model selected for " + task)
	}
	spec, ok := FindModel(tc.ModelID)
	if !ok {
		return "", "", fmt.Errorf("unknown model %q", tc.ModelID)
	}
	if ok, _ := s.IsDownloaded(spec); !ok {
		return "", "", fmt.Errorf("model %q is not downloaded yet", spec.Name)
	}
	mp, vp := s.ModelPaths(spec)
	return mp, vp, nil
}

// Snapshot builds the JSON-ready view for Settings -> AI (local overrides).
type Snapshot struct {
	RAMMB           int64                     `json:"ram_mb"`
	Tasks           map[string]TaskConfig     `json:"tasks"`
	Recommendations map[string]Recommendation `json:"recommendations"`
	Models          []ModelStatus             `json:"models"`
	Download        *DownloadProgress         `json:"download,omitempty"`
}

// ModelStatus is a Catalog entry enriched with download & recommendation state.
type ModelStatus struct {
	ModelSpec
	TotalBytes  int64 `json:"total_bytes"`
	Downloaded  bool  `json:"downloaded"`
	DiskBytes   int64 `json:"disk_bytes,omitempty"`
	Recommended bool  `json:"recommended"`
}

// Snapshot returns the full UI state for a device with ramMB physical RAM.
func (s *Store) Snapshot(ramMB int64) Snapshot {
	recs := Recommend(ramMB)
	models := make([]ModelStatus, 0, len(Catalog))
	for _, m := range Catalog {
		dl, bytesOnDisk := s.IsDownloaded(m)
		models = append(models, ModelStatus{
			ModelSpec:   m,
			TotalBytes:  m.TotalBytes(),
			Downloaded:  dl,
			DiskBytes:   bytesOnDisk,
			Recommended: recs[m.Task].ModelID == m.ID && recs[m.Task].Recommended,
		})
	}
	return Snapshot{
		RAMMB:           ramMB,
		Tasks:           s.Config().Tasks,
		Recommendations: recs,
		Models:          models,
		Download:        s.Progress(),
	}
}

func (s *Store) saveLocked() error {
	b, err := json.MarshalIndent(s.cfg, "", "  ")
	if err != nil {
		return err
	}
	_, err = atomicfile.Write(s.cfgPath, bytes.NewReader(b), true)
	return err
}
