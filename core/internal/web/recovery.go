package web

import (
	"context"
	"errors"
	"net"
	"net/http"
	"strings"
	"time"

	"styli/core/internal/pairing"
	"styli/core/internal/recovery"
)

// Replacing an atrium that is gone (see recovery). On the new atrium: the
// recovery report, which lists the notes devices know of that no machine sent
// back. On a device: the offer to follow a confirmed new atrium, which only
// the person's tap accepts, plus confirming a replacement atrium from the
// desktop window.

// Mover is a device's side of recovery (see app).
type Mover interface {
	Offer() *recovery.Offer
	LookNow(ctx context.Context) *recovery.Offer
	Follow() (*recovery.Offer, error)
}

// Confirmer is implemented by a Mover that can confirm a replacement atrium
// with magic words and emoji from the desktop window.
type Confirmer interface {
	Confirm(ctx context.Context, addr string, typed bool, words string, compare func([]pairing.Symbol) bool) (*recovery.Offer, error)
}

func (s *server) recoveryReport(w http.ResponseWriter, r *http.Request) {
	if s.Recovery == nil || !s.Recovery.Started() {
		fail(w, http.StatusNotFound, "not_recovering", "This atrium didn't replace a lost one.")
		return
	}
	var paired []recovery.KnownDevice
	if s.Devices != nil {
		paired = recovery.FromDevices(s.Devices.List())
	}
	has := func(id string) bool { // in its notes or its trash
		if _, err := s.Vault.Get(id); err == nil {
			return true
		}
		_, err := s.Vault.Trashed(id)
		return err == nil
	}
	writeJSON(w, http.StatusOK, s.Recovery.Report(has, paired))
}

func (s *server) closeRecoveryReport(w http.ResponseWriter, r *http.Request) {
	if s.Recovery == nil || !s.Recovery.Started() {
		fail(w, http.StatusNotFound, "not_recovering", "This atrium didn't replace a lost one.")
		return
	}
	switch err := s.Recovery.CloseReport(); {
	case errors.Is(err, recovery.ErrNotRecovering):
		fail(w, http.StatusConflict, "not_confirmed", "Confirm this atrium on one of your devices first.")
		return
	case err != nil:
		s.Logf("web: closing the recovery report: %v", err)
		fail(w, http.StatusInternalServerError, "internal", "Couldn't save that. Try again.")
		return
	}
	s.recoveryReport(w, r)
}

func (s *server) movedAtrium(w http.ResponseWriter, r *http.Request) {
	if s.Moved == nil {
		fail(w, http.StatusNotFound, "not_device", "This is the atrium; it doesn't sync with another one.")
		return
	}
	o := s.Moved.Offer()
	if r.Method == http.MethodPost { // look now, not at the next check
		ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		defer cancel()
		o = s.Moved.LookNow(ctx)
	}
	writeJSON(w, http.StatusOK, map[string]any{"moved": o})
}

func (s *server) followAtrium(w http.ResponseWriter, r *http.Request) {
	if s.Moved == nil {
		fail(w, http.StatusNotFound, "not_device", "This is the atrium; it doesn't sync with another one.")
		return
	}
	o, err := s.Moved.Follow()
	if err != nil {
		s.Logf("web: following a new atrium: %v", err)
		fail(w, http.StatusConflict, "nothing_to_follow", "No new atrium to follow was found. Try looking again.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"followed": o})
}

// ---- Confirming a replacement atrium from a desktop device's window ----

func (s *server) confirmState(w http.ResponseWriter, r *http.Request) {
	s.confirmMu.Lock()
	defer s.confirmMu.Unlock()
	if s.confirm == nil {
		writeJSON(w, http.StatusOK, map[string]any{"confirm": nil})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"confirm": *s.confirm})
}

func (s *server) startConfirm(w http.ResponseWriter, r *http.Request) {
	cf, ok := s.Moved.(Confirmer)
	if !ok {
		fail(w, http.StatusNotFound, "not_device", "This computer can't confirm a replacement atrium.")
		return
	}
	var req struct {
		Addr  string `json:"addr"`
		Typed bool   `json:"typed"`
		Words string `json:"words"`
	}
	if err := readJSON(w, r, &req); err != nil {
		s.failErr(w, err)
		return
	}
	words, err := pairing.NormalizeWords(req.Words)
	if err != nil {
		fail(w, http.StatusBadRequest, "bad_words", "Those aren't four of the magic words. Check them and try again (they have not been used up).")
		return
	}
	addr := strings.TrimSpace(req.Addr)
	if _, _, err := net.SplitHostPort(addr); err != nil {
		addr = net.JoinHostPort(strings.Trim(addr, "[]"), SyncPort)
	}
	if h, _, _ := net.SplitHostPort(addr); h == "" {
		fail(w, http.StatusBadRequest, "bad_addr", "Give the new atrium's address.")
		return
	}

	s.confirmMu.Lock()
	defer s.confirmMu.Unlock()
	if s.confirm != nil && (s.confirm.State == "connecting" || s.confirm.State == "emoji") {
		fail(w, http.StatusConflict, "busy", "A confirmation is already in progress.")
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*pairing.Window)
	answer := make(chan bool, 1)
	js := &joinSession{State: "connecting"}
	s.confirm, s.confirmAns, s.confirmCancel = js, answer, cancel
	go s.runConfirm(ctx, cancel, cf, js, answer, addr, req.Typed, words)
	writeJSON(w, http.StatusAccepted, *js)
}

func (s *server) runConfirm(ctx context.Context, cancel context.CancelFunc, cf Confirmer, js *joinSession, answer chan bool, addr string, typed bool, words string) {
	defer cancel()
	compare := func(row []pairing.Symbol) bool {
		s.confirmMu.Lock()
		if s.confirm == js {
			js.State, js.Emoji = "emoji", row
		}
		s.confirmMu.Unlock()
		select {
		case ok := <-answer:
			return ok
		case <-ctx.Done():
			return false
		}
	}
	_, err := cf.Confirm(ctx, addr, typed, words, compare)
	s.confirmMu.Lock()
	defer s.confirmMu.Unlock()
	if s.confirm != js {
		return
	}
	if err != nil {
		js.State = "failed"
		js.Code, js.Message = confirmError(err)
		return
	}
	js.State = "done"
}

func (s *server) answerConfirm(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Match bool `json:"match"`
	}
	if err := readJSON(w, r, &req); err != nil {
		s.failErr(w, err)
		return
	}
	s.confirmMu.Lock()
	defer s.confirmMu.Unlock()
	if s.confirm == nil || s.confirm.State != "emoji" {
		fail(w, http.StatusConflict, "no_emoji", "There are no emoji waiting for an answer.")
		return
	}
	select {
	case s.confirmAns <- req.Match:
	default:
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *server) cancelConfirm(w http.ResponseWriter, r *http.Request) {
	s.confirmMu.Lock()
	if s.confirmCancel != nil {
		s.confirmCancel()
	}
	s.confirm, s.confirmAns, s.confirmCancel = nil, nil, nil
	s.confirmMu.Unlock()
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func confirmError(err error) (code, msg string) {
	switch {
	case errors.Is(err, pairing.ErrSameAtrium):
		return "same_atrium", "That is the atrium this computer already syncs with, not a new one."
	case errors.Is(err, pairing.ErrNotRecovering):
		return "not_recovering", "That atrium isn't waiting to be confirmed. Start the new atrium in recovery mode first."
	case errors.Is(err, pairing.ErrRevokedKey):
		return "revoked_key", "This computer was removed from your atrium, so it can't confirm a new one. Use another of your devices."
	case errors.Is(err, pairing.ErrClock):
		return "clock", "This computer's clock is more than a day ahead of the new atrium's. Set both clocks right, then start again with new words."
	case errors.Is(err, pairing.ErrNotAdmin):
		return "not_admin", "Confirm the new atrium from a device that can pair new devices. Your other devices only follow one of those."
	case errors.Is(err, pairing.ErrWrongWords):
		return "wrong_words", "Those words didn't match. Open a new set on the atrium and try again."
	case errors.Is(err, pairing.ErrCancelled):
		return "cancelled", "Confirmation cancelled."
	case errors.Is(err, pairing.ErrNoPairing):
		return "no_pairing", "No pairing is open on that atrium. Open Settings, Devices, Pair new device there first."
	case errors.Is(err, context.Canceled):
		return "cancelled", "Confirmation cancelled."
	case errors.Is(err, context.DeadlineExceeded):
		return "timeout", "Timed out waiting for the new atrium."
	default:
		return "failed", err.Error()
	}
}
