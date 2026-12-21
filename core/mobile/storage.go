package mobile

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"styli/core/internal/settings"
	"styli/core/internal/syncdev"
)

// Storage states: notes that are on the atrium but not on this tablet, bringing them here, the storage and maid
// settings, and searching the atrium. See "Storage states in phase 5" in DESIGN.md.

// NotHereJSON lists the notes on the atrium that are not on this tablet, as a JSON array of
// {"id","path","kind","downloading"}: path is a notebook's folder (Name.ink) or the file's path, kind is "markdown",
// "ink" or "pdf", and downloading says it was asked for and is not here yet. An unpaired tablet has none.
func (c *Core) NotHereJSON() (string, error) {
	e := c.eng()
	if e == nil {
		return "[]", nil
	}
	l, err := e.NotHereList()
	if err != nil {
		return "", err
	}
	b, err := json.Marshal(l)
	return string(b), err
}

// Download brings a note that is not on this tablet here, to keep for good. False with no error means it could not
// come now (the atrium is out of reach or busy) and comes at a later sync. It must not be called on the UI thread.
func (c *Core) Download(id string) (bool, error) {
	return c.fetch(id, (*syncdev.Engine).Download)
}

// OpenNote says the app is opening a note. One that is not on this tablet comes here as cached: it may be cleared
// again when cached notes take more than the room set for them. False with no error means it is queued, as Download.
// A note already here is only marked as opened now. It must not be called on the UI thread.
func (c *Core) OpenNote(id string) (bool, error) {
	return c.fetch(id, (*syncdev.Engine).Open)
}

func (c *Core) fetch(id string, do func(*syncdev.Engine, context.Context, string) error) (bool, error) {
	e := c.eng()
	if e == nil {
		return false, errors.New("this device is not paired with an atrium yet")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	err := do(e, ctx, id)
	if errors.Is(err, syncdev.ErrQueued) {
		return false, nil
	}
	return err == nil, plain(err)
}

// storageJS is what the Storage settings show and save. The atrium_ fields are only shown (what "use the atrium's"
// means) and are ignored when saving.
type storageJS struct {
	OnlineOnly         []string          `json:"online_only"`                 // kinds kept on the atrium only: none is Full sync
	CacheLimitMB       int               `json:"cache_limit_mb"`              // 0: no limit
	MaidOff            bool              `json:"maid_off"`                    // the maid deletes nothing on this tablet
	TrashRetentionDays *int              `json:"trash_retention_days"`        // null: the atrium's
	History            *settings.History `json:"history"`                     // null: the atrium's
	AtriumTrashDays    int               `json:"atrium_trash_retention_days"` // shown only
	AtriumHistory      settings.History  `json:"atrium_history"`              // shown only
	FullSyncPending    bool              `json:"full_sync_pending"`           // shown only: a switch to Full sync did not finish
}

// StorageJSON is this tablet's storage and maid settings:
// {"online_only":["markdown","ink","pdf"],"cache_limit_mb":0,"maid_off":false,"trash_retention_days":null or n,
// "history":null or {"on","window_minutes","max_versions","max_age_days","per_period","period"},
// "atrium_trash_retention_days":n,"atrium_history":{...},"full_sync_pending":false}.
func (c *Core) StorageJSON() (string, error) {
	d, h := c.set.Device(), c.set.Hub()
	b, err := json.Marshal(storageJS{OnlineOnly: orEmpty(d.OnlineOnly), CacheLimitMB: d.CacheLimitMB, MaidOff: d.MaidOff,
		TrashRetentionDays: d.TrashRetentionDays, History: d.History, AtriumTrashDays: h.TrashRetentionDays, AtriumHistory: h.History,
		FullSyncPending: d.FullSyncPending && len(d.OnlineOnly) == 0})
	return string(b), err
}

func orEmpty(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// SetStorage saves the settings StorageJSON shows (the atrium_ fields are ignored) and applies them at once. Choosing
// Full sync (no online_only kinds) downloads every note not on this tablet, starting now. An invalid value changes
// nothing and the error says why.
func (c *Core) SetStorage(js string) error {
	var in storageJS
	if err := json.Unmarshal([]byte(js), &in); err != nil {
		return errors.New("the storage settings could not be read")
	}
	d := c.set.Device()
	wasFull := len(d.OnlineOnly) == 0
	d.OnlineOnly, d.CacheLimitMB, d.MaidOff, d.TrashRetentionDays, d.History = in.OnlineOnly, in.CacheLimitMB, in.MaidOff, in.TrashRetentionDays, in.History
	toFull := len(d.OnlineOnly) == 0 && !wasFull && c.eng() != nil // unpaired: nothing to download
	if len(d.OnlineOnly) != 0 {
		d.FullSyncPending = false // nothing left to finish
	} else if toFull {
		d.FullSyncPending = true // saved with the switch: if the app stops before the downloads are queued, the next start says so
	}
	if err := c.set.SetDevice(d); err != nil {
		return err
	}
	if err := c.set.ApplyTo(c.v); err != nil {
		return err
	}
	e := c.eng()
	if e == nil {
		return nil
	}
	e.SetCacheLimit(int64(d.CacheLimitMB) << 20)
	e.SetOnlineOnly(c.set.Device().OnlineOnlyKinds())
	if toFull {
		return c.ContinueFullSync()
	}
	return nil
}

// ContinueFullSync queues every note not on this tablet to download, starts a sync to bring them, and then clears
// full_sync_pending (see StorageJSON). The app offers it when a switch to Full sync did not finish. It must not be
// called on the UI thread.
func (c *Core) ContinueFullSync() error {
	e := c.eng()
	if e == nil {
		return errors.New("this device is not paired with an atrium yet")
	}
	if err := e.WantAll(); err != nil {
		return err
	}
	if d := c.set.Device(); d.FullSyncPending {
		d.FullSyncPending = false
		if err := c.set.SetDevice(d); err != nil {
			return err
		}
	}
	go func() {
		if err := c.SyncNow(); err != nil {
			c.logf("sync: downloading every note for Full sync: %v", err)
		}
	}()
	return nil
}

// SearchAtrium asks the atrium's search, so notes not on this tablet are found too: {"hits":[{"id","title","path",
// "snippet"}]}, each match in the snippet between \u0001 and \u0002. An error (offline, an older atrium) means only
// what is here can be searched. It must not be called on the UI thread.
func (c *Core) SearchAtrium(q string) (string, error) {
	return c.asks(func(e *syncdev.Engine, ctx context.Context) ([]byte, error) { return e.Search(ctx, q) })
}

// SearchMeaning asks the atrium for the notes closest in meaning to q, best first, in SearchAtrium's shape (with no
// snippet). An error that starts with "no_reader:" means the atrium has no linking reader to search by meaning with.
// It must not be called on the UI thread.
func (c *Core) SearchMeaning(q string) (string, error) {
	if c.linksOn() && !c.Paired() {
		return c.searchHere(q)
	}
	out, err := c.asks(func(e *syncdev.Engine, ctx context.Context) ([]byte, error) { return e.SearchMeaning(ctx, q) })
	if err != nil && c.linksOn() { // no linking reader on the atrium, or it can't be reached: found here instead
		return c.searchHere(q)
	}
	if syncdev.NoMeaning(err) {
		err = errors.New("no_reader: searching by meaning needs a linking reader on the atrium")
	}
	return out, err
}

func (c *Core) eng() *syncdev.Engine {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.engine
}
