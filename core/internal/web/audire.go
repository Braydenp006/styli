package web

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"styli/core/internal/aiqueue"
	"styli/core/internal/audire"
	"styli/core/internal/reader"
	"styli/core/internal/settings"
	"styli/core/internal/syncdev"
)

// Audire (docs/audire-and-nexus-paths-plan.md, Part 4): recordings in notes, their transcripts and the notes filled
// out from them. The apps record and transcribe on their own device and hand the files here; the files are the note's
// attached files, so they sync like any other.
//
//	GET  /api/audire                          every recording, newest first, and the Audire settings
//	GET  /api/audire/kinds                    what a recording can be written up as: [{"name","example","own"}]
//	POST /api/audire                          ?as=KIND, a new recording's note in the Audire folder, written up as KIND if given
//	POST /api/audire/folders                  {"name", "parent"}: a folder inside the Audire folder (or parent, one of its folders); recordings move with POST /api/notes/{id}/move
//	GET  /api/notes/{id}/audire               the note's recordings: transcripts, speakers, the filled-out section
//	POST /api/notes/{id}/audire               body: an .opus; attaches it as a new recording
//	PUT  /api/notes/{id}/audire/transcript    ?audio=NAME, body: WebVTT; fills out by itself unless "Only when I tap"
//	PUT  /api/notes/{id}/audire/speakers      {"audio","names":{"1":"Dana","you":"…"}}
//	POST /api/notes/{id}/audire/fill          {"force":bool,"as":KIND} writes it up now; with as ("" lets the reader pick), as that kind
//	PUT  /api/audire/settings                 {"tap_only":bool,"here":bool,"reader":{"server","model"}}

// fillTimeout bounds one filling out: a long meeting on a local model is slow, but not forever.
const fillTimeout = 20 * time.Minute

func (s *server) audireRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/audire", s.listRecordings)
	mux.HandleFunc("GET /api/audire/kinds", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, aiqueue.Kinds(s.Vault))
	})
	mux.HandleFunc("POST /api/audire", s.newRecordingNote)
	mux.HandleFunc("POST /api/audire/folders", s.newAudireFolder)
	mux.HandleFunc("PUT /api/audire/settings", s.audireSettings)
	mux.HandleFunc("GET /api/notes/{id}/audire", s.noteRecordings)
	mux.HandleFunc("POST /api/notes/{id}/audire", s.addRecording)
	mux.HandleFunc("PUT /api/notes/{id}/audire/transcript", s.putTranscript)
	mux.HandleFunc("PUT /api/notes/{id}/audire/speakers", s.putSpeakers)
	mux.HandleFunc("POST /api/notes/{id}/audire/fill", s.fillNow)
}

func (s *server) audireSettingsDTO() map[string]any {
	out := map[string]any{"tap_only": s.Settings.Hub().AI.AudireTapOnly, "here": false, "reader": nil, "device": s.AI == nil}
	if s.AI == nil {
		d := s.Settings.Device()
		out["here"] = d.AudireHere
		if d.AudireReader != nil {
			out["reader"] = map[string]string{"server": d.AudireReader.Server, "model": d.AudireReader.Model}
		}
	}
	return out
}

func (s *server) listRecordings(w http.ResponseWriter, r *http.Request) {
	out, err := audire.ListAll(s.Vault, s.isFilling)
	if err != nil {
		s.failErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"recordings": out, "settings": s.audireSettingsDTO(), "folders": audire.Folders(s.Vault.Root())})
}

// newAudireFolder makes a folder inside the Audire folder: {"name": "Meetings"} answers {"path": "Audire/Meetings"}.
func (s *server) newAudireFolder(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name   string `json:"name"`
		Parent string `json:"parent"`
	}
	if err := readJSON(w, r, &req); err != nil {
		s.failErr(w, err)
		return
	}
	p, err := audire.MakeFolder(s.Vault.Root(), req.Parent, req.Name)
	if errors.Is(err, audire.ErrBadFolder) {
		fail(w, http.StatusBadRequest, "bad_name", "That name can't be used: leave out slashes, colons, < > \" | ? * and a dot at the start or end.")
		return
	} else if errors.Is(err, audire.ErrFolderExists) {
		fail(w, http.StatusConflict, "exists", fmt.Sprintf("%q already exists. Try another name.", strings.TrimSpace(req.Name)))
		return
	} else if err != nil {
		s.failErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"path": p})
}

func (s *server) newRecordingNote(w http.ResponseWriter, r *http.Request) {
	g, err := audire.NewNote(s.Vault, time.Now(), audire.MarkAs(r.URL.Query().Get("as")))
	if err != nil {
		s.failErr(w, err)
		return
	}
	s.reindex(g.ID)
	writeJSON(w, http.StatusCreated, map[string]string{"id": g.ID, "path": g.Note.Path, "version": g.Note.Version})
}

func (s *server) audireSettings(w http.ResponseWriter, r *http.Request) {
	var req struct {
		TapOnly *bool `json:"tap_only"`
		Here    *bool `json:"here"`
		Reader  *struct {
			Server string `json:"server"`
			Model  string `json:"model"`
		} `json:"reader"`
	}
	if err := readJSON(w, r, &req); err != nil {
		s.failErr(w, err)
		return
	}
	if req.TapOnly != nil {
		h := s.Settings.Hub()
		h.AI.AudireTapOnly = *req.TapOnly
		if err := s.Settings.SetHub(h); err != nil {
			s.failErr(w, err)
			return
		}
	}
	if req.Here != nil || req.Reader != nil {
		if s.AI != nil {
			s.failErr(w, badRequest("the atrium fills out with its own reader"))
			return
		}
		d := s.Settings.Device()
		if req.Here != nil {
			d.AudireHere = *req.Here
		}
		if req.Reader != nil {
			d.AudireReader = nil
			if req.Reader.Server != "" {
				d.AudireReader = &settings.Reader{Server: req.Reader.Server, Model: req.Reader.Model}
			}
		}
		if err := s.Settings.SetDevice(d); err != nil {
			s.failErr(w, err)
			return
		}
	}
	writeJSON(w, http.StatusOK, s.audireSettingsDTO())
}

func (s *server) noteRecordings(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	st, err := audire.State(s.Vault, id, s.isFilling(id))
	if err != nil {
		s.failErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (s *server) addRecording(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	br := bufio.NewReader(http.MaxBytesReader(w, r.Body, audire.MaxAudio))
	head, _ := br.Peek(64)
	if !audire.IsOpus(head) {
		s.failErr(w, badRequest("a recording is an Ogg Opus audio file (.opus)"))
		return
	}
	name, err := audire.AddAudio(s.Vault, id, br)
	if err != nil {
		s.audireFailed(w, err)
		return
	}
	s.reindex(id)
	writeJSON(w, http.StatusCreated, map[string]string{"audio": name})
}

func (s *server) putTranscript(w http.ResponseWriter, r *http.Request) {
	id, audio := r.PathValue("id"), r.URL.Query().Get("audio")
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, audire.MaxTranscript))
	if err != nil {
		s.failErr(w, err)
		return
	}
	if err := audire.PutTranscript(s.Vault, id, audio, b); err != nil {
		s.audireFailed(w, err)
		return
	}
	s.reindex(id)
	writeJSON(w, http.StatusOK, map[string]any{"filling": s.transcribed(id)})
}

// transcribed fills out note id in the background once a transcript is in it, unless the person fills out only when
// they tap or it was filled out already (audire.WriteUp). It says whether that started.
func (s *server) transcribed(id string) bool {
	note, _, err := s.Vault.ReadNote(id)
	if err != nil || !audire.WriteUp(note, s.Settings.Hub().AI.AudireTapOnly) {
		return false
	}
	return s.fillInBackground(id)
}

func (s *server) putSpeakers(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Audio string       `json:"audio"`
		Names audire.Names `json:"names"`
	}
	if err := readJSON(w, r, &req); err != nil {
		s.failErr(w, err)
		return
	}
	if !audire.IsAudio(req.Audio) {
		s.failErr(w, badRequest("no recording given"))
		return
	}
	if err := audire.SetNoteNames(s.Vault, r.PathValue("id"), req.Audio, req.Names); err != nil {
		s.audireFailed(w, err)
		return
	}
	s.reindex(r.PathValue("id"))
	writeJSON(w, http.StatusOK, map[string]any{"names": req.Names})
}

func (s *server) fillNow(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Force bool    `json:"force"`
		As    *string `json:"as"`
	}
	if err := readJSON(w, r, &req); err != nil {
		s.failErr(w, err)
		return
	}
	id := r.PathValue("id")
	if !s.startFilling(id) {
		fail(w, http.StatusConflict, "busy", "These notes are being filled out already.")
		return
	}
	defer s.doneFilling(id)
	ctx, stop := context.WithTimeout(r.Context(), fillTimeout)
	defer stop()
	undo := func() error { return nil }
	if req.As != nil {
		var err error
		if undo, err = aiqueue.MarkKind(s.Vault, id, *req.As, req.Force); err != nil {
			s.audireFailed(w, err)
			return
		}
	}
	made, err := s.fillOut(ctx, id, req.Force)
	if err != nil {
		if uerr := undo(); uerr != nil {
			s.Logf("web: audire: putting back %s: %v", id, uerr)
		}
		s.reindex(id)
		s.audireFailed(w, err)
		return
	}
	s.nameSpoken(id)
	s.reindex(id)
	writeJSON(w, http.StatusOK, map[string]string{"made": made})
}

// fillOut fills out note id where the settings say: on the atrium with its conversion reader; on a device, with this
// device's own reader when "Fill out notes on" is This device, else on the atrium's after sending it the newest copy
// (and fetching the section back).
func (s *server) fillOut(ctx context.Context, id string, force bool) (string, error) {
	if s.AI != nil {
		return s.AI.FillOut(ctx, id, force)
	}
	d := s.Settings.Device()
	if d.AudireHere {
		if d.AudireReader == nil || d.AudireReader.Server == "" {
			return "", aiqueue.ErrNoReader
		}
		g, err := s.Vault.Get(id)
		if err != nil {
			return "", err
		}
		if g.Dir != "" {
			return "", audire.ErrNotebook // a notebook's lock lives on the atrium: it goes to the atrium's reader
		}
		cfg := reader.Config{Server: d.AudireReader.Server, Model: d.AudireReader.Model}
		return aiqueue.FillOut(ctx, s.Vault, reader.Client{}, cfg, id, force, nil)
	}
	if s.Sync == nil {
		return "", aiqueue.ErrNoReader
	}
	if err := s.Sync.Sync(ctx); err != nil {
		return "", errors.Join(syncdev.ErrUnreachable, err)
	}
	b, err := s.Sync.AudireFill(ctx, id, force)
	if err != nil {
		return "", err
	}
	var ans struct{ Made string }
	if json.Unmarshal(b, &ans) != nil {
		return "", errors.New("the atrium's answer could not be read")
	}
	if err := s.Sync.Sync(ctx); err != nil { // bring the section here; the next round would anyway
		s.Logf("web: audire: fetching the filled-out notes: %v", err)
	}
	return ans.Made, nil
}

// nameSpoken names a note just written up by its title; one that can't be named is still written up.
func (s *server) nameSpoken(id string) {
	if err := aiqueue.NameSpoken(s.Vault, id); err != nil {
		s.Logf("web: audire: naming %s: %v", id, err)
	}
}

// The notes being filled out now, so one note is never filled out twice at once and the screens can say so.
func (s *server) startFilling(id string) bool {
	_, busy := s.filling.LoadOrStore(id, true)
	return !busy
}

func (s *server) doneFilling(id string) { s.filling.Delete(id) }

func (s *server) isFilling(id string) bool {
	_, ok := s.filling.Load(id)
	return ok
}

// fillInBackground fills out note id by itself, as Granola does when a call ends. A failure is only logged: the
// screens show "Fill out my notes" for the person to try again.
func (s *server) fillInBackground(id string) bool {
	if !s.startFilling(id) {
		return false
	}
	go func() {
		defer s.doneFilling(id)
		ctx, stop := context.WithTimeout(context.Background(), fillTimeout)
		defer stop()
		if _, err := s.fillOut(ctx, id, false); err != nil {
			s.Logf("web: audire: filling out %s: %v", id, err)
			return
		}
		s.nameSpoken(id)
		s.reindex(id)
	}()
	return true
}

func (s *server) audireFailed(w http.ResponseWriter, err error) {
	refusal := syncdev.AudireRefusal(err)
	switch {
	case errors.Is(err, aiqueue.ErrNoReader), errors.Is(err, syncdev.ErrNoReader):
		fail(w, http.StatusConflict, "no_reader", "Set up a reader in Settings, AI to fill out notes.")
	case errors.Is(err, aiqueue.ErrEdited), refusal == "edited":
		fail(w, http.StatusConflict, "edited", "You've edited the filled-out notes. Filling out again replaces them; your edited version is kept in history.")
	case errors.Is(err, aiqueue.ErrLockedNote), refusal == "locked":
		fail(w, http.StatusConflict, "locked", "This note is kept from the AI.")
	case errors.Is(err, audire.ErrNoTranscript), refusal == "no_transcript":
		fail(w, http.StatusConflict, "no_transcript", "This recording hasn't been transcribed yet.")
	case errors.Is(err, audire.ErrNoRecording), refusal == "no_recording":
		fail(w, http.StatusNotFound, "no_recording", "This note has no such recording.")
	case errors.Is(err, audire.ErrNotebook), refusal == "notebook":
		fail(w, http.StatusConflict, "notebook", "Recording into a notebook comes with the tablet app.")
	case errors.Is(err, audire.ErrNotVTT):
		fail(w, http.StatusBadRequest, "bad_transcript", "That transcript isn't a WebVTT file.")
	case errors.Is(err, syncdev.ErrOldAtrium):
		fail(w, http.StatusConflict, "old_atrium", "Update Styli on the atrium to fill out notes from here.")
	case errors.Is(err, syncdev.ErrUnreachable):
		fail(w, http.StatusServiceUnavailable, "atrium_unreachable", "Can't reach the atrium. Try again when it's on.")
	case errors.Is(err, context.DeadlineExceeded):
		fail(w, http.StatusGatewayTimeout, "slow_reader", "The reader took too long. Try again.")
	default:
		s.failErr(w, err)
	}
}
