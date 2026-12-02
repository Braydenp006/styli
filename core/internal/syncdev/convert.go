package syncdev

import (
	"context"
	"errors"
	"io"
	"net/http"
)

// Why the atrium could not be asked to convert a note.
var (
	ErrNoReader  = errors.New("no reader is set up on the atrium")
	ErrOldAtrium = errors.New("the atrium is too old for this; update Styli on it")
	ErrNotThere  = errors.New("the atrium doesn't have this notebook yet")
)

// Convert has the atrium read a notebook now, as it has it: sync first. It answers how far it is, as JSON (see
// aiqueue.Progress), as the other two do.
func (e *Engine) Convert(ctx context.Context, id string) ([]byte, error) {
	return e.convert(ctx, http.MethodPost, id, "/convert")
}

// Conversion is how far the atrium's reading of a notebook is.
func (e *Engine) Conversion(ctx context.Context, id string) ([]byte, error) {
	return e.convert(ctx, http.MethodGet, id, "/convert")
}

// ConvertLater has the atrium stop reading a notebook, and come back when it has been left alone.
func (e *Engine) ConvertLater(ctx context.Context, id string) ([]byte, error) {
	return e.convert(ctx, http.MethodPost, id, "/convert/later")
}

func (e *Engine) convert(ctx context.Context, method, id, what string) ([]byte, error) {
	res, err := e.c.do(ctx, method, "/sync/v1/groups/"+id+what, nil, 0)
	var ae *apiError
	switch {
	case errors.As(err, &ae) && ae.Code == "no_reader":
		return nil, ErrNoReader
	case errors.As(err, &ae) && ae.Code == "not_found":
		return nil, ErrNotThere
	case errors.As(err, &ae) && (ae.Status == http.StatusNotFound || ae.Status == http.StatusMethodNotAllowed):
		return nil, ErrOldAtrium
	case errors.As(err, &ae):
		return nil, err
	case err != nil:
		return nil, errors.Join(ErrUnreachable, err)
	}
	defer res.Body.Close()
	return io.ReadAll(io.LimitReader(res.Body, 64<<10))
}

// Related is the notes the atrium's AI found to be about the same thing as a note, as JSON: {"related":[{"id","title",
// "folder","reason","score"}],"waiting":n}. Read only.
func (e *Engine) Related(ctx context.Context, id string) ([]byte, error) {
	return e.convert(ctx, http.MethodGet, id, "/related")
}
