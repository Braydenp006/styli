package web

import (
	"errors"
	"net/http"

	"styli/core/internal/audire"
	"styli/core/internal/recorder"
)

// Recording on this computer (the desktop app only; see Deps.Recorder). The window records, pauses and stops; the
// recorder makes the audio, attaches it and transcribes it; then the notes are filled out as for any transcript.
func (s *server) recorderRoutes(mux *http.ServeMux) {
	s.Recorder.SetChanged(func(id string, transcribed bool) {
		s.reindex(id)
		if transcribed {
			s.transcribed(id)
		}
	})
	mux.HandleFunc("GET /api/audire/recorder", s.recorderStatus)
	mux.HandleFunc("POST /api/audire/recorder/start", s.recorderStart)
	mux.HandleFunc("POST /api/audire/recorder/pause", s.recorderPause)
	mux.HandleFunc("POST /api/audire/recorder/stop", s.recorderStop)
	mux.HandleFunc("POST /api/audire/recorder/notice", s.recorderNotice)
	mux.HandleFunc("POST /api/audire/recorder/retry", s.recorderRetry)
	mux.HandleFunc("POST /api/audire/recorder/model", s.recorderModel)
	mux.HandleFunc("PUT /api/audire/recorder/programs", s.recorderPrograms)
	mux.HandleFunc("POST /api/notes/{id}/audire/transcribe", s.transcribeAgain)
}

// recorderRetry tries the failed transcriptions again (after a speech model was set, say).
func (s *server) recorderRetry(w http.ResponseWriter, r *http.Request) {
	s.Recorder.Retry()
	writeJSON(w, http.StatusOK, s.Recorder.Status())
}

func (s *server) recorderStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.Recorder.Status())
}

func (s *server) recorderStart(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Note string `json:"note"`
		Call bool   `json:"call"`
	}
	if err := readJSON(w, r, &req); err != nil {
		s.failErr(w, err)
		return
	}
	id, err := s.Recorder.Start(req.Note, req.Call)
	if err != nil {
		s.recorderFailed(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"note": id, "live": s.Recorder.Live()})
}

func (s *server) recorderPause(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Paused bool `json:"paused"`
	}
	if err := readJSON(w, r, &req); err != nil {
		s.failErr(w, err)
		return
	}
	if err := s.Recorder.Pause(req.Paused); err != nil {
		s.recorderFailed(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"live": s.Recorder.Live()})
}

func (s *server) recorderStop(w http.ResponseWriter, r *http.Request) {
	id, err := s.Recorder.Stop()
	if err != nil {
		s.recorderFailed(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"note": id})
}

func (s *server) recorderNotice(w http.ResponseWriter, r *http.Request) {
	if err := s.Recorder.NoticeSeen(); err != nil {
		s.failErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"notice_seen": true})
}

// recorderModel downloads one of the offered models ({"key"}) or uses a file the person chose ({"path"}).
func (s *server) recorderModel(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Key  string `json:"key"`
		Path string `json:"path"`
	}
	if err := readJSON(w, r, &req); err != nil {
		s.failErr(w, err)
		return
	}
	var err error
	if req.Path != "" {
		err = s.Recorder.UseModel(req.Path)
	} else {
		err = s.Recorder.DownloadModel(req.Key)
	}
	if err != nil {
		s.recorderFailed(w, err)
		return
	}
	writeJSON(w, http.StatusOK, s.Recorder.Status())
}

func (s *server) recorderPrograms(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Whisper string `json:"whisper"`
	}
	if err := readJSON(w, r, &req); err != nil {
		s.failErr(w, err)
		return
	}
	if err := s.Recorder.SetWhisper(req.Whisper); err != nil {
		s.failErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, s.Recorder.Status())
}

func (s *server) transcribeAgain(w http.ResponseWriter, r *http.Request) {
	if err := s.Recorder.TranscribeAgain(r.PathValue("id"), r.URL.Query().Get("audio")); err != nil {
		s.recorderFailed(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, s.Recorder.Status())
}

func (s *server) recorderFailed(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, recorder.ErrRecording):
		fail(w, http.StatusConflict, "recording", "A recording is already going. Stop it first.")
	case errors.Is(err, recorder.ErrNotRecording):
		fail(w, http.StatusConflict, "not_recording", "Nothing is being recorded.")
	case errors.Is(err, recorder.ErrNoCapture):
		fail(w, http.StatusConflict, "no_capture", "Styli's recording program (styli-audio) isn't beside the app. Install Styli again to put it back.")
	case errors.Is(err, recorder.ErrNoCallAudio):
		fail(w, http.StatusConflict, "no_call_audio", "This computer's sound can't be recorded here yet. Record the microphone only.")
	case errors.As(err, new(*recorder.CaptureError)):
		fail(w, http.StatusConflict, "capture", "Styli couldn't record: "+err.Error()+".")
	case errors.Is(err, recorder.ErrNoSpeech):
		fail(w, http.StatusConflict, "no_speech", "Set up a speech model in Settings, Audire to transcribe.")
	case errors.Is(err, recorder.ErrBusy):
		fail(w, http.StatusConflict, "busy", "This recording is being transcribed already.")
	case errors.Is(err, recorder.ErrDownloading):
		fail(w, http.StatusConflict, "downloading", "A speech model is being downloaded already.")
	case errors.Is(err, recorder.ErrNoModel):
		fail(w, http.StatusNotFound, "no_model", "There's no such speech model.")
	case errors.Is(err, recorder.ErrNotAModel):
		fail(w, http.StatusBadRequest, "not_a_model", "That file isn't a whisper.cpp speech model.")
	case errors.Is(err, audire.ErrNotebook):
		fail(w, http.StatusConflict, "notebook", "Recording into a notebook comes with the tablet app. Record into a typed note.")
	default:
		s.audireFailed(w, err)
	}
}
