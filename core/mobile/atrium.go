package mobile

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"styli/core/internal/app"
	"styli/core/internal/pairing"
)

// Android as the atrium (docs/ANDROID-ATRIUM.md, step 2): the tablet runs the
// atrium inside the same Styli app, sharing the one Vault (and its Keeper) so
// the person can keep writing while other devices sync into this vault.

const atriumModeFile = "atrium-mode"

// IsAtrium reports whether this device is configured to run as the atrium.
func (c *Core) IsAtrium() bool {
	if c.set.Device().Atrium != nil {
		return false
	}
	_, err := os.Stat(filepath.Join(c.configDir, atriumModeFile))
	return err == nil
}

// SetAtriumMode turns atrium mode on or off. Refuses to enable if this device
// is already paired with another atrium.
func (c *Core) SetAtriumMode(on bool) error {
	p := filepath.Join(c.configDir, atriumModeFile)
	if !on {
		c.StopAtrium()
		if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	if c.set.Device().Atrium != nil {
		return errors.New("this device is already paired with an atrium")
	}
	return os.WriteFile(p, []byte("atrium\n"), 0o600)
}

// StartAtrium runs this device as the atrium over its already-open vault,
// listening for paired devices on syncAddr (default ":7879"). cacheDir holds
// the search index (use Android's cacheDir). No web UI or Go mDNS announcer
// is started; Android announces via NsdManager using AtriumPort/AtriumKeyID.
func (c *Core) StartAtrium(cacheDir, syncAddr string) error {
	c.mu.Lock()
	if c.atriumCancel != nil {
		c.mu.Unlock()
		return nil // already running
	}
	if c.set.Device().Atrium != nil {
		c.mu.Unlock()
		return errors.New("this device is already paired with an atrium")
	}
	if syncAddr == "" {
		syncAddr = app.DefaultSyncAddr
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	ready := make(chan app.AtriumHandles, 1)
	runErr := make(chan error, 1)
	c.atriumCancel = cancel
	c.atriumDone = done
	c.mu.Unlock()

	go func() {
		defer close(done)
		err := app.Run(ctx, app.Config{
			Vault:        c.v.Root(),
			OpenVault:    c.v,
			OpenSettings: c.set,
			ConfigDir:    c.configDir,
			DataDir:      cacheDir,
			SyncAddr:     syncAddr,
			NoWeb:        true,
			NoAnnounce:   true,
			Logf:         c.logf,
			AtriumReady: func(h app.AtriumHandles) {
				select {
				case ready <- h:
				default:
				}
			},
		})
		runErr <- err
	}()

	select {
	case h := <-ready:
		c.mu.Lock()
		c.atrium = &h
		c.mu.Unlock()
		return nil
	case err := <-runErr:
		cancel()
		<-done
		c.mu.Lock()
		c.atriumCancel, c.atriumDone, c.atrium = nil, nil, nil
		c.mu.Unlock()
		if err == nil {
			return errors.New("atrium stopped before becoming ready")
		}
		return err
	}
}

// StopAtrium stops the running atrium server, if any, and waits for shutdown.
func (c *Core) StopAtrium() {
	c.mu.Lock()
	cancel, done := c.atriumCancel, c.atriumDone
	c.atriumCancel, c.atriumDone, c.atrium = nil, nil, nil
	c.mu.Unlock()
	if cancel != nil {
		cancel()
		<-done
	}
}

// AtriumRunning reports whether the atrium server is currently running.
func (c *Core) AtriumRunning() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.atrium != nil
}

// AtriumPort returns the TCP port the atrium sync server is listening on (0 if stopped).
func (c *Core) AtriumPort() int {
	c.mu.Lock()
	h := c.atrium
	c.mu.Unlock()
	if h == nil {
		return 0
	}
	_, portStr, err := net.SplitHostPort(h.SyncAddr)
	if err != nil {
		return 0
	}
	p, _ := strconv.Atoi(portStr)
	return p
}

// AtriumKeyID returns this atrium's device key ID (for NsdManager TXT record).
func (c *Core) AtriumKeyID() string { return c.key.ID }

// AtriumName returns this atrium's display name (for NsdManager TXT record).
func (c *Core) AtriumName() string {
	if n := c.set.Device().Name; n != "" {
		return n
	}
	return "Styli"
}

// ---- Native pairing & device management on a tablet atrium (step 6) ----

func (c *Core) atriumPair() *pairing.Atrium {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.atrium == nil {
		return nil
	}
	return c.atrium.Pairing
}

// AtriumOpenPairing opens a new pairing session and returns its JSON status.
func (c *Core) AtriumOpenPairing() (string, error) {
	p := c.atriumPair()
	if p == nil {
		return "", errors.New("atrium is not running")
	}
	b, err := json.Marshal(p.Open())
	return string(b), err
}

// AtriumPairingStatus returns the current pairing session's JSON status.
func (c *Core) AtriumPairingStatus() string {
	p := c.atriumPair()
	if p == nil {
		return `{"phase":"idle"}`
	}
	b, _ := json.Marshal(p.Status())
	return string(b)
}

// AtriumApprovePairing approves (match=true) or rejects (match=false) the emoji on the atrium.
func (c *Core) AtriumApprovePairing(match bool) (string, error) {
	p := c.atriumPair()
	if p == nil {
		return "", errors.New("atrium is not running")
	}
	if !match {
		p.Cancel("")
		return c.AtriumPairingStatus(), nil
	}
	st, err := p.Approve("")
	if err != nil {
		return "", err
	}
	b, err := json.Marshal(st)
	return string(b), err
}

// AtriumCancelPairing cancels the open pairing session, if any.
func (c *Core) AtriumCancelPairing() {
	if p := c.atriumPair(); p != nil {
		p.Cancel("")
	}
}

// AtriumDevicesJSON returns the list of paired devices as JSON.
func (c *Core) AtriumDevicesJSON() string {
	c.mu.Lock()
	h := c.atrium
	c.mu.Unlock()
	if h == nil || h.Devices == nil {
		return `{"devices":[]}`
	}
	type item struct {
		ID       string `json:"id"`
		Name     string `json:"name"`
		LastSeen string `json:"last_seen,omitempty"`
		Revoked  bool   `json:"revoked"`
		Pending  bool   `json:"pending,omitempty"` // came with the folder; can't sync until AtriumTrustDevice
		// AIUndo is what undoing this device's changes to the AI's addresses would do, "" for nothing (AtriumUndoAI).
		AIUndo string `json:"ai_undo,omitempty"`
	}
	list := h.Devices.List()
	out := make([]item, 0, len(list))
	for _, d := range list {
		ls := ""
		if !d.LastSeen.IsZero() {
			ls = d.LastSeen.UTC().Format(time.RFC3339)
		}
		it := item{ID: d.ID, Name: d.Name, LastSeen: ls, Revoked: d.RevokedAt != nil, Pending: d.Pending}
		if back, err := c.set.AIUndo(d.ID, func(id string) bool { return !h.Devices.Trusted(id) }); err == nil {
			for i, b := range back {
				if i > 0 {
					it.AIUndo += ", and "
				}
				it.AIUndo += b.BackText()
			}
		}
		out = append(out, it)
	}
	b, _ := json.Marshal(map[string]any{"devices": out})
	return string(b)
}

// AtriumRevokeDevice revokes a paired device by ID.
func (c *Core) AtriumRevokeDevice(id string) error {
	c.mu.Lock()
	h := c.atrium
	c.mu.Unlock()
	if h == nil || h.Devices == nil {
		return errors.New("atrium is not running")
	}
	return h.Devices.Revoke(id)
}

// AtriumTrustDevice lets a device the notes folder brought sync. Saying no to it is AtriumRevokeDevice.
func (c *Core) AtriumTrustDevice(id string) error {
	c.mu.Lock()
	h := c.atrium
	c.mu.Unlock()
	if h == nil || h.Devices == nil {
		return errors.New("atrium is not running")
	}
	return h.Devices.Accept(id)
}

// AtriumUndoAI puts back the AI addresses a device changed, offered when it is revoked.
func (c *Core) AtriumUndoAI(id string) error {
	c.mu.Lock()
	h := c.atrium
	c.mu.Unlock()
	if h == nil || h.Devices == nil {
		return errors.New("atrium is not running")
	}
	_, err := c.set.UndoAI(id, func(id string) bool { return !h.Devices.Trusted(id) })
	return err
}

// AtriumUnrevokeDevice unrevokes a device by ID.
func (c *Core) AtriumUnrevokeDevice(id string) error {
	c.mu.Lock()
	h := c.atrium
	c.mu.Unlock()
	if h == nil || h.Devices == nil {
		return errors.New("atrium is not running")
	}
	return h.Devices.Unrevoke(id)
}
