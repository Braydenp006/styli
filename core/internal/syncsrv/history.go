package syncsrv

import (
	"errors"
	"net/http"
	"time"

	"styli/core/internal/vault"
)

// A note's saved versions, from a device: the same history the web shows (vault/history.go), kept on the atrium. A
// version of a notebook is its Markdown (the converted text); its pages are never versioned here.
//
//	GET  /sync/v1/groups/{id}/history                          {"versions":[{"id","time"}],"enabled":bool}, newest first
//	GET  /sync/v1/groups/{id}/history/{vid}                    {"text":"..."}
//	POST /sync/v1/groups/{id}/history/{on|off|default}         keep older versions or not; answers as the list
//	POST /sync/v1/groups/{id}/history/{vid}/restore?base=<v>   {"version":"<the text's new version>"}
//
// A restore is a normal write on the atrium: base is the version of the text the device last synced, and if the
// atrium's has moved on since, nothing changes (409 "changed"). It always adds a version, so the text it replaces stays
// in the history. The device takes the restored text in through its next sync, merging it like any change from the
// atrium, so an edit it has not synced yet is never lost.

type versionJSON struct {
	ID   string    `json:"id"`
	Time time.Time `json:"time"`
}

func (s *server) historyRoutes(mux *http.ServeMux) {
	list := func(w http.ResponseWriter, id string) {
		vs, err := s.Vault.History(id)
		var on bool
		if err == nil {
			on, err = s.Vault.HistoryEnabled(id)
		}
		if err != nil {
			s.failErr(w, err)
			return
		}
		out := make([]versionJSON, 0, len(vs))
		for _, v := range vs {
			out = append(out, versionJSON{v.ID, v.Time})
		}
		writeJSON(w, http.StatusOK, map[string]any{"versions": out, "enabled": on})
	}
	mux.HandleFunc("GET /sync/v1/groups/{id}/history", s.known(func(w http.ResponseWriter, r *http.Request) {
		list(w, r.PathValue("id"))
	}))
	mux.HandleFunc("GET /sync/v1/groups/{id}/history/{vid}", s.known(func(w http.ResponseWriter, r *http.Request) {
		b, err := s.Vault.ReadVersion(r.PathValue("id"), r.PathValue("vid"))
		if err != nil {
			s.failErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"text": string(b)})
	}))
	set := func(on *bool) http.HandlerFunc {
		return s.known(func(w http.ResponseWriter, r *http.Request) {
			id := r.PathValue("id")
			if err := s.Vault.SetHistory(id, on); err != nil {
				s.failErr(w, err)
				return
			}
			list(w, id)
		})
	}
	yes, no := true, false
	mux.HandleFunc("POST /sync/v1/groups/{id}/history/on", set(&yes))
	mux.HandleFunc("POST /sync/v1/groups/{id}/history/off", set(&no))
	mux.HandleFunc("POST /sync/v1/groups/{id}/history/default", set(nil))
	mux.HandleFunc("POST /sync/v1/groups/{id}/history/{vid}/restore", s.known(func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Vault.RestoreVersion(r.PathValue("id"), r.PathValue("vid"), r.URL.Query().Get("base"))
		switch {
		case errors.Is(err, vault.ErrConflict):
			fail(w, http.StatusConflict, "changed", "the text changed on the atrium since this device last synced")
		case errors.Is(err, vault.ErrInUse):
			fail(w, http.StatusConflict, "in_use", "the notebook is open on the atrium")
		case err != nil:
			s.failErr(w, err)
		default:
			s.Logf("sync: a device restored version %s of %s", r.PathValue("vid"), r.PathValue("id"))
			writeJSON(w, http.StatusOK, map[string]string{"version": v})
		}
	}))
}
