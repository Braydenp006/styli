package mobile

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"time"

	"styli/core/internal/localai"
)

// NativeAIRunner is implemented by Android (JNI llama.cpp) and iOS (Metal llama.cpp)
// to execute on-click local GGUF inference (load -> run -> unload).
type NativeAIRunner interface {
	Complete(modelPath, mmprojPath, systemPrompt, userPrompt, imageBase64 string) (string, error)
	Embed(modelPath, text string) (string, error) // returns JSON array of floats
}

type nativeBridge struct{ r NativeAIRunner }

func (b nativeBridge) Complete(_ context.Context, modelPath, mmprojPath, systemPrompt, userPrompt string, imagesPNG [][]byte) (string, bool, error) {
	imgB64 := ""
	if len(imagesPNG) > 0 {
		imgB64 = base64.StdEncoding.EncodeToString(imagesPNG[0])
	}
	answer, err := b.r.Complete(modelPath, mmprojPath, systemPrompt, userPrompt, imgB64)
	answer, cut := localai.CutOff(answer)
	return answer, cut, err
}

func (b nativeBridge) Embed(_ context.Context, modelPath, text string) ([]float32, error) {
	raw, err := b.r.Embed(modelPath, text)
	if err != nil {
		return nil, err
	}
	var vec []float32
	if err := json.Unmarshal([]byte(raw), &vec); err != nil {
		return nil, err
	}
	return vec, nil
}

// localAIShown mirrors LOCAL_AI_READY (Android) and SettingsSection.shown (iPhone): while the screen is hidden, a choice
// saved before stays off, so it can't break Fill out with no way to turn it back.
const localAIShown = true

func (c *Core) localStore() *localai.Store {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.localAI == nil {
		c.localAI = localai.Open(c.configDir)
	}
	return c.localAI
}

// SetNativeAIRunner registers the platform's embedded llama.cpp runner.
func (c *Core) SetNativeAIRunner(r NativeAIRunner) {
	c.mu.Lock()
	c.nativeAI = r
	c.mu.Unlock()
}

// LocalAIJSON returns the per-device local AI settings, RAM-tier recommendations,
// downloaded model sizes, and any active download progress.
func (c *Core) LocalAIJSON(ramMB int64) string {
	b, _ := json.Marshal(c.localStore().Snapshot(ramMB))
	return string(b)
}

// SetLocalAITask saves one task's ("vision", "fillout", or "embedding") local override.
func (c *Core) SetLocalAITask(task string, enabled bool, backend, modelID, serverURL, serverModel string) error {
	s := c.localStore()
	tc := s.Task(task)
	tc.Enabled = enabled
	if backend != "" {
		tc.Backend = backend
	}
	tc.ModelID = modelID
	if modelID != "" {
		tc.CustomPath = ""
		tc.CustomMmprojPath = ""
	}
	tc.ServerURL = serverURL
	tc.ServerModel = serverModel
	return s.SetTask(task, tc)
}

// DownloadLocalModel starts downloading a catalog GGUF model in the background.
// Poll LocalAIJSON for progress.
func (c *Core) DownloadLocalModel(modelID string) error {
	if _, ok := localai.FindModel(modelID); !ok {
		return errors.New("unknown model: " + modelID)
	}
	s := c.localStore()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
		defer cancel()
		if err := s.Download(ctx, modelID); err != nil {
			c.logf("localai: download %s: %v", modelID, err)
		}
	}()
	return nil
}

// DeleteLocalModel removes a downloaded GGUF model from private storage.
func (c *Core) DeleteLocalModel(modelID string) error {
	return c.localStore().DeleteModel(modelID)
}

// UseCustomLocalModel sets a user-chosen GGUF file (and optional mmproj GGUF for vision)
// for a task, overriding Styli's recommendation.
func (c *Core) UseCustomLocalModel(task, ggufPath, mmprojPath string) error {
	return c.localStore().UseCustomGGUF(task, ggufPath, mmprojPath)
}

func (c *Core) runnerFor(task string) (localai.Runner, string, string, error) {
	s := c.localStore()
	tc := s.Task(task)
	if !tc.Enabled {
		return nil, "", "", errors.New("local AI is turned off for " + task)
	}
	if tc.Backend == localai.BackendServer {
		return &localai.HTTPRunner{BaseURL: tc.ServerURL, Model: tc.ServerModel}, "", "", nil
	}
	mp, vp, err := s.ActiveModelPaths(task)
	if err != nil {
		return nil, "", "", err
	}
	c.mu.Lock()
	nr := c.nativeAI
	c.mu.Unlock()
	if nr == nil {
		return nil, "", "", errors.New("on-device AI could not start in this app")
	}
	return nativeBridge{nr}, mp, vp, nil
}

// LinkNoteHere runs on-click local node linking for noteID against notes present on this device.
func (c *Core) LinkNoteHere(noteID string) (string, error) {
	runner, mp, _, err := c.runnerFor(localai.TaskEmbedding)
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	hits, err := localai.FindRelatedHere(ctx, c.v, runner, mp, nil, noteID, 5)
	if err != nil {
		return "", err
	}
	b, err := json.Marshal(map[string]any{"hits": hits})
	return string(b), err
}

// RunLocalVision runs on-click local handwriting/diagram reading on a single PNG page (base64).
func (c *Core) RunLocalVision(systemPrompt, userPrompt, imageBase64 string) (string, error) {
	runner, mp, vp, err := c.runnerFor(localai.TaskVision)
	if err != nil {
		return "", err
	}
	var imgs [][]byte
	if imageBase64 != "" {
		b, err := base64.StdEncoding.DecodeString(imageBase64)
		if err != nil {
			return "", err
		}
		imgs = [][]byte{b}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	answer, _, err := runner.Complete(ctx, mp, vp, systemPrompt, userPrompt, imgs)
	return answer, err
}

// RunLocalFillOut runs on-click local Audire note fill-out.
func (c *Core) RunLocalFillOut(systemPrompt, userPrompt string) (string, error) {
	runner, mp, _, err := c.runnerFor(localai.TaskFillOut)
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	answer, _, err := runner.Complete(ctx, mp, "", systemPrompt, userPrompt, nil)
	return answer, err
}
