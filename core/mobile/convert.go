package mobile

import (
	"context"
	"errors"
	"time"

	"styli/core/internal/syncdev"
)

// Converting a notebook: the atrium's reader does it, and the Markdown comes back by sync, into the notebook's folder under
// the folder's name. A notebook that is open gets it once it is closed.

func (c *Core) asks(do func(e *syncdev.Engine, ctx context.Context) ([]byte, error)) (string, error) {
	c.mu.Lock()
	e := c.engine
	c.mu.Unlock()
	if e == nil {
		return "", errors.New("this device is not paired with an atrium yet")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	b, err := do(e, ctx)
	if errors.Is(err, syncdev.ErrUnreachable) {
		err = errors.New("the atrium couldn't be reached")
	}
	return string(b), err
}

// ConvertNow syncs, so that the atrium has the newest strokes, and has it read the notebook now. Like the other two it
// returns {"reader":bool,"converting":bool,"waiting":bool,"done":n,"total":n,"failed":n}. It must not be called on the UI thread.
func (c *Core) ConvertNow(id string) (string, error) {
	if err := c.settle(); err != nil {
		return "", err
	}
	if err := c.SyncNow(); err != nil {
		return "", errors.New("the newest strokes could not be sent to the atrium; try again in a moment")
	}
	return c.asks(func(e *syncdev.Engine, ctx context.Context) ([]byte, error) { return e.Convert(ctx, id) })
}

// Conversion is how far the reading of the notebook is.
func (c *Core) Conversion(id string) (string, error) {
	return c.asks(func(e *syncdev.Engine, ctx context.Context) ([]byte, error) { return e.Conversion(ctx, id) })
}

// ConvertLater stops the reading of the notebook; the reader comes back once it has been left alone.
func (c *Core) ConvertLater(id string) (string, error) {
	return c.asks(func(e *syncdev.Engine, ctx context.Context) ([]byte, error) { return e.ConvertLater(ctx, id) })
}

// Related is what the atrium's AI found to be about the same thing as the note: {"related":[{"id","title","folder",
// "reason","score"}],"waiting":n}. Read only. It must not be called on the UI thread.
func (c *Core) Related(id string) (string, error) {
	return c.asks(func(e *syncdev.Engine, ctx context.Context) ([]byte, error) { return e.Related(ctx, id) })
}
