package web

import (
	"context"
	"net/http"
	"time"

	"styli/core/internal/localai"
)

// Window-only routes for per-device local AI settings and GGUF model management
// on the desktop app (docs/LOCAL-AI.md).

func (s *server) localAIRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/local-ai", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, s.LocalAI.Snapshot(0))
	})
	mux.HandleFunc("PUT /api/local-ai/task", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Task             string `json:"task"`
			Enabled          bool   `json:"enabled"`
			Backend          string `json:"backend"`
			ModelID          string `json:"model_id"`
			CustomPath       string `json:"custom_path"`
			CustomMmprojPath string `json:"custom_mmproj_path"`
			ServerURL        string `json:"server_url"`
			ServerModel      string `json:"server_model"`
		}
		if err := readJSON(w, r, &req); err != nil {
			s.failErr(w, err)
			return
		}
		tc := localai.TaskConfig{
			Enabled:          req.Enabled,
			Backend:          req.Backend,
			ModelID:          req.ModelID,
			CustomPath:       req.CustomPath,
			CustomMmprojPath: req.CustomMmprojPath,
			ServerURL:        req.ServerURL,
			ServerModel:      req.ServerModel,
		}
		if err := s.LocalAI.SetTask(req.Task, tc); err != nil {
			fail(w, http.StatusBadRequest, "invalid", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, s.LocalAI.Snapshot(0))
	})
	mux.HandleFunc("POST /api/local-ai/download", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ModelID string `json:"model_id"`
		}
		if err := readJSON(w, r, &req); err != nil {
			s.failErr(w, err)
			return
		}
		if _, ok := localai.FindModel(req.ModelID); !ok {
			fail(w, http.StatusBadRequest, "invalid", "unknown model")
			return
		}
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
			defer cancel()
			if err := s.LocalAI.Download(ctx, req.ModelID); err != nil {
				s.Logf("localai: download %s: %v", req.ModelID, err)
			}
		}()
		writeJSON(w, http.StatusAccepted, s.LocalAI.Snapshot(0))
	})
	mux.HandleFunc("POST /api/local-ai/delete", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ModelID string `json:"model_id"`
		}
		if err := readJSON(w, r, &req); err != nil {
			s.failErr(w, err)
			return
		}
		if err := s.LocalAI.DeleteModel(req.ModelID); err != nil {
			fail(w, http.StatusBadRequest, "invalid", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, s.LocalAI.Snapshot(0))
	})
	mux.HandleFunc("POST /api/local-ai/custom", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Task       string `json:"task"`
			Path       string `json:"path"`
			MmprojPath string `json:"mmproj_path"`
		}
		if err := readJSON(w, r, &req); err != nil {
			s.failErr(w, err)
			return
		}
		if err := s.LocalAI.UseCustomGGUF(req.Task, req.Path, req.MmprojPath); err != nil {
			fail(w, http.StatusBadRequest, "invalid", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, s.LocalAI.Snapshot(0))
	})
}
