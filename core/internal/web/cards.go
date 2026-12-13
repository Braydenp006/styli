package web

import (
	"errors"
	"net/http"

	"styli/core/internal/notecards"
	"styli/core/internal/vault"
)

// A note's cards (DESIGN.md, Nexus paths): sticky notes and to-do lists that belong to the note, shown wherever the
// note is. A change is one card at a time, so a card changed in the Nexus and text typed in the note never undo each
// other.

// getCards: GET /api/notes/{id}/cards gives {"cards","version","readonly","open"}.
func (s *server) getCards(w http.ResponseWriter, r *http.Request) {
	out, err := notecards.Load(s.Vault, r.PathValue("id"))
	if err != nil {
		s.failErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// changeCards: POST /api/notes/{id}/cards {"card":{"id","kind","text","items"},"at":n} puts one card (no id: a new one,
// at index at, or at the end when at is left out), or {"remove":"id"} takes one away. It answers as getCards does.
func (s *server) changeCards(w http.ResponseWriter, r *http.Request) {
	req := struct {
		Card   *notecards.Card `json:"card"`
		At     *int            `json:"at"`
		Remove string          `json:"remove"`
	}{}
	if err := readJSON(w, r, &req); err != nil {
		s.failErr(w, err)
		return
	}
	if (req.Card == nil) == (req.Remove == "") {
		fail(w, http.StatusBadRequest, "bad_request", "Send one card to put, or the card to take away.")
		return
	}
	at := -1
	if req.At != nil {
		at = *req.At
	}
	id := r.PathValue("id")
	out, err := notecards.Change(s.Vault, id, req.Card, at, req.Remove)
	switch {
	case errors.Is(err, notecards.ErrContested):
		fail(w, http.StatusConflict, "contested", "This note was changed on two devices. Settle it in the editor first.")
	case errors.Is(err, notecards.ErrInvalid):
		fail(w, http.StatusBadRequest, "bad_card", sentence(err.Error()))
	case errors.Is(err, vault.ErrInUse):
		fail(w, http.StatusConflict, "in_use", "This notebook is open on the tablet. Close it there, then try again.")
	case err != nil:
		s.failErr(w, err)
	default:
		s.reindex(id)
		writeJSON(w, http.StatusOK, out)
	}
}
