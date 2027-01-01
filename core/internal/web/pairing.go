package web

import (
	"context"
	"errors"
	"net/http"
	"time"

	"styli/core/internal/activity"
	"styli/core/internal/syncdev"

	"styli/core/internal/devices"
)

// Pairing a new device, from the atrium's Settings screen. The device side
// talks to the sync port (see the pairing and syncsrv packages); these let the
// person start a pairing, see the words and then the emoji, and approve.

// pairingOff answers for the pairing calls when this isn't an atrium. On a device (the desktop app paired with an
// atrium) they go on to the atrium instead (pairOther), which allows them only if this device can pair new devices.
func (s *server) pairingOff(w http.ResponseWriter, r *http.Request, step string) bool {
	if s.Pairing == nil && s.Sync != nil {
		s.pairOther(w, r, step)
		return true
	}
	if s.Pairing == nil {
		fail(w, http.StatusNotFound, "sync_off", "Sync is off on this atrium, so devices can't pair. Start it with a sync address.")
		return true
	}
	return false
}

func (s *server) getPairing(w http.ResponseWriter, r *http.Request) {
	if s.pairingOff(w, r, "") {
		return
	}
	writeJSON(w, http.StatusOK, s.Pairing.Status())
}

func (s *server) openPairing(w http.ResponseWriter, r *http.Request) {
	if s.pairingOff(w, r, "open") {
		return
	}
	writeJSON(w, http.StatusOK, s.Pairing.Open())
}

func (s *server) approvePairing(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Admin bool `json:"admin"` // "Can pair new devices" for the new device
	}
	if err := readJSON(w, r, &req); err != nil {
		s.failErr(w, err)
		return
	}
	if s.pairingOff(w, r, "approve") { // from a device, the switch is the atrium's alone to give: req.Admin is not sent on
		return
	}
	st, err := s.Pairing.ApproveAtrium(req.Admin, "")
	if err != nil {
		s.Logf("web: pairing approve: %v", err)
	}
	writeJSON(w, http.StatusOK, st) // the status says what happened
}

func (s *server) cancelPairing(w http.ResponseWriter, r *http.Request) {
	if s.pairingOff(w, r, "cancel") {
		return
	}
	s.Pairing.Cancel("")
	writeJSON(w, http.StatusOK, s.Pairing.Status())
}

// pairOther runs a pairing step on the atrium from this device (syncdev.Engine.PairOther) and passes its answer on.
func (s *server) pairOther(w http.ResponseWriter, r *http.Request, step string) {
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	b, err := s.Sync.PairOther(ctx, step)
	switch {
	case errors.Is(err, syncdev.ErrNotAdmin):
		fail(w, http.StatusForbidden, "not_admin", "This device can't pair new devices. Turn on Can pair new devices for it in the atrium's device list.")
	case errors.Is(err, syncdev.ErrOldAtrium):
		fail(w, http.StatusNotFound, "old_atrium", "Your atrium is too old to pair from here. Update Styli on it.")
	case errors.Is(err, syncdev.ErrUnreachable):
		fail(w, http.StatusBadGateway, "unreachable", "Your atrium can't be reached right now.")
	case err != nil:
		fail(w, http.StatusBadGateway, "atrium", err.Error())
	default:
		w.Header().Set("Content-Type", "application/json")
		w.Write(b)
	}
}

// The device list on Settings: who is paired, and revoking or restoring one.
// Revoking cuts the device off at once (see devices and syncsrv); restoring
// only lifts that, it never re-pairs anything.

func (s *server) devicesOff(w http.ResponseWriter) bool {
	if s.Devices == nil {
		fail(w, http.StatusNotFound, "sync_off", "Sync is off on this atrium, so there are no devices.")
		return true
	}
	return false
}

// deviceDTO is a device with what undoing its changes to the AI's addresses would put back, one line each.
type deviceDTO struct {
	devices.Device
	AIUndo []string `json:"ai_undo,omitempty"`
}

func (s *server) deviceList() []deviceDTO {
	removed := func(id string) bool { return !s.Devices.Trusted(id) }
	out := []deviceDTO{}
	for _, d := range s.Devices.List() {
		dto := deviceDTO{Device: d}
		if s.Settings != nil {
			back, err := s.Settings.AIUndo(d.ID, removed)
			if err != nil {
				s.Logf("web: changes to the AI's addresses: %v", err)
			}
			for _, c := range back {
				dto.AIUndo = append(dto.AIUndo, c.BackText())
			}
		}
		out = append(out, dto)
	}
	return out
}

// undoDeviceAI puts back the AI addresses a device changed, offered when it is revoked.
func (s *server) undoDeviceAI(w http.ResponseWriter, r *http.Request) {
	s.changeDevice(w, r, func(id string) error {
		back, err := s.Settings.UndoAI(id, func(id string) bool { return !s.Devices.Trusted(id) })
		if err == nil && len(back) > 0 {
			s.Activity.Add(activity.AIAddress, "An AI address a device had changed was put back.")
		}
		return err
	})
}

func (s *server) listDevices(w http.ResponseWriter, r *http.Request) {
	if s.devicesOff(w) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"devices": s.deviceList()})
}

func (s *server) changeDevice(w http.ResponseWriter, r *http.Request, do func(string) error) {
	if s.devicesOff(w) {
		return
	}
	switch err := do(r.PathValue("id")); {
	case errors.Is(err, devices.ErrNotFound):
		fail(w, http.StatusNotFound, "not_found", "That device isn't paired with this atrium.")
	case err != nil:
		s.Logf("web: device change: %v", err)
		fail(w, http.StatusInternalServerError, "internal", "Couldn't save the device list. Nothing was changed.")
	default:
		writeJSON(w, http.StatusOK, map[string]any{"devices": s.deviceList()})
	}
}

func (s *server) revokeDevice(w http.ResponseWriter, r *http.Request) {
	s.changeDevice(w, r, func(id string) error { return s.noteDevice(id, "was revoked", s.Devices.Revoke) })
}

// trustDevice lets a device the notes folder brought sync (devices.Device.Pending); saying no to it is revoking it.
func (s *server) trustDevice(w http.ResponseWriter, r *http.Request) {
	s.changeDevice(w, r, func(id string) error {
		return s.noteDevice(id, "came with the notes folder and was trusted", s.Devices.Accept)
	})
}

// setDeviceAdmin turns a device's "Can pair new devices" switch on or off.
func (s *server) setDeviceAdmin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		On bool `json:"on"`
	}
	if err := readJSON(w, r, &req); err != nil {
		s.failErr(w, err)
		return
	}
	if s.devicesOff(w) {
		return
	}
	verb := "can no longer pair new devices"
	if req.On {
		verb = "can now pair new devices"
	}
	switch err := s.noteDevice(r.PathValue("id"), verb, func(id string) error { return s.Devices.SetAdmin(id, req.On) }); {
	case errors.Is(err, devices.ErrNotFound):
		fail(w, http.StatusNotFound, "not_found", "That device isn't paired with this atrium.")
	case errors.Is(err, devices.ErrRevoked):
		fail(w, http.StatusConflict, "revoked", "Restore the device's access first.")
	case err != nil:
		s.Logf("web: device change: %v", err)
		fail(w, http.StatusInternalServerError, "internal", "Couldn't save the device list. Nothing was changed.")
	default:
		writeJSON(w, http.StatusOK, map[string]any{"devices": s.deviceList()})
	}
}

func (s *server) unrevokeDevice(w http.ResponseWriter, r *http.Request) {
	s.changeDevice(w, r, func(id string) error { return s.noteDevice(id, "was restored", s.Devices.Unrevoke) })
}

// noteDevice runs a device change and, if it worked, adds it to the feed.
func (s *server) noteDevice(id, what string, do func(string) error) error {
	name := "A device"
	for _, d := range s.Devices.List() {
		if d.ID == id {
			name = "“" + d.Name + "”"
		}
	}
	err := do(id)
	if err == nil {
		s.Activity.Add(activity.Device, name+" "+what+".")
	}
	return err
}

// syncStatus is how this device's sync with its atrium is going (404 on an
// atrium, which syncs nothing itself).
func (s *server) syncStatus(w http.ResponseWriter, r *http.Request) {
	if s.Sync == nil {
		fail(w, http.StatusNotFound, "not_device", "This is the atrium; it doesn't sync with another one.")
		return
	}
	writeJSON(w, http.StatusOK, s.Sync.Status())
}
