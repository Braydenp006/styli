package mobile

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"styli/core/internal/settings"
	"styli/core/internal/syncdev"
)

// The atrium's settings from this device (Settings, Atrium): read and changed on the atrium itself, never queued. Each
// answer the atrium gives is also kept here, so the screens can show the last values, greyed, while it can't be
// reached, and the features that read them on this device (Audire's "Fill out notes") follow the atrium.
//
// Every function answers {"hub","reader_keys","ask_password","confirmed","offline"}, or {"need_password":true} when
// the atrium wants its password first (ConfirmAtriumPassword, then send the change again). None may run on the UI thread.

// AtriumSettingsJSON is the atrium's settings; when it can't be reached, the ones kept here with "offline":true.
func (c *Core) AtriumSettingsJSON() (string, error) {
	out, err := c.atriumSettings(func(e *syncdev.Engine, ctx context.Context) ([]byte, error) { return e.AtriumSettings(ctx) })
	if errors.Is(err, syncdev.ErrUnreachable) {
		b, err := json.Marshal(map[string]any{"hub": c.set.Hub(), "reader_keys": map[string]bool{}, "ask_password": false, "confirmed": false, "offline": true})
		return string(b), err
	}
	return out, err
}

// SetAtriumSettings changes the settings in patch, a part of the hub's JSON such as {"ai":{"filer_on":true}}.
func (c *Core) SetAtriumSettings(patch string) (string, error) {
	return c.atriumSettings(func(e *syncdev.Engine, ctx context.Context) ([]byte, error) {
		return e.SetAtriumSettings(ctx, []byte(patch))
	})
}

// SetAtriumReaderKey sets (or, with "", forgets) the API key of the atrium's "conversion", "filing" or "linking" reader.
func (c *Core) SetAtriumReaderKey(task, key string) (string, error) {
	return c.atriumSettings(func(e *syncdev.Engine, ctx context.Context) ([]byte, error) {
		return e.SetAtriumReaderKey(ctx, task, key)
	})
}

// ConfirmAtriumPassword gives the atrium its password, so this device may change its settings for the next ten minutes.
// A wrong one is an error saying so; it is never kept on this device.
func (c *Core) ConfirmAtriumPassword(password string) (string, error) {
	return c.atriumSettings(func(e *syncdev.Engine, ctx context.Context) ([]byte, error) {
		return e.ConfirmAtriumPassword(ctx, password)
	})
}

func (c *Core) atriumSettings(do func(e *syncdev.Engine, ctx context.Context) ([]byte, error)) (string, error) {
	c.mu.Lock()
	e := c.engine
	c.mu.Unlock()
	if e == nil {
		return "", errors.New("this device is not paired with an atrium yet")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	b, err := do(e, ctx)
	switch {
	case errors.Is(err, syncdev.ErrConfirmPassword):
		return `{"need_password":true}`, nil
	case errors.Is(err, syncdev.ErrUnreachable):
		return "", errors.Join(errors.New("the atrium couldn't be reached"), err)
	case err != nil:
		return "", err
	}
	var got struct {
		Hub *settings.Hub `json:"hub"`
	}
	if json.Unmarshal(b, &got) == nil && got.Hub != nil {
		c.set.SetHub(*got.Hub) // only a copy: if this device can't keep it, the atrium still has the change
	}
	var out map[string]any
	if err := json.Unmarshal(b, &out); err != nil {
		return "", err
	}
	out["offline"] = false
	b, err = json.Marshal(out)
	return string(b), err
}
