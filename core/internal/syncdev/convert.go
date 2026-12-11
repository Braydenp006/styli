package syncdev

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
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
	return e.ask(ctx, method, id, what, 64<<10)
}

// ask sends one call about a group to the atrium and reads at most limit bytes of the answer.
func (e *Engine) ask(ctx context.Context, method, id, what string, limit int64) ([]byte, error) {
	return e.askPath(ctx, method, "/sync/v1/groups/"+id+what, limit)
}

// askPath sends one call to the atrium and reads at most limit bytes of the answer.
func (e *Engine) askPath(ctx context.Context, method, p string, limit int64) ([]byte, error) {
	res, err := e.client().do(ctx, method, p, nil, 0)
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
	return io.ReadAll(io.LimitReader(res.Body, limit))
}

// Nexus is the atrium's Nexus map as JSON (see syncsrv/nexus.go): every note where the map settled it, the confirmed
// links and the topics. Read only for the notes; the atrium may save positions it worked out for new ones.
func (e *Engine) Nexus(ctx context.Context) ([]byte, error) {
	const limit = 32 << 20
	b, err := e.askPath(ctx, http.MethodGet, "/sync/v1/nexus", limit+1)
	if err == nil && len(b) > limit {
		return nil, errors.New("the Nexus map is too big to send")
	}
	return b, err
}

// Related is the notes the atrium's AI found to be about the same thing as a note, as JSON: {"related":[{"id","title",
// "folder","reason","score"}],"waiting":n}. Read only.
func (e *Engine) Related(ctx context.Context, id string) ([]byte, error) {
	return e.convert(ctx, http.MethodGet, id, "/related")
}

// AIFlags is the AI's switches on a notebook, as JSON: {"locked":bool,"pinned":bool}.
func (e *Engine) AIFlags(ctx context.Context, id string) ([]byte, error) {
	return e.convert(ctx, http.MethodGet, id, "/ai")
}

// SetAIFlag flips one of the AI's switches on a notebook ("lock", "unlock", "pin" or "unpin") and answers as AIFlags.
func (e *Engine) SetAIFlag(ctx context.Context, id, to string) ([]byte, error) {
	switch to {
	case "lock", "unlock", "pin", "unpin":
	default:
		return nil, errors.New("unknown switch " + to)
	}
	return e.convert(ctx, http.MethodPost, id, "/ai/"+to)
}

// DismissRelated tells the atrium never to suggest the two notes as related again.
func (e *Engine) DismissRelated(ctx context.Context, id, other string) error {
	_, err := e.convert(ctx, http.MethodPost, id, "/related/"+url.PathEscape(other)+"/dismiss")
	return err
}

// Suggested is the paths the atrium suggests, as JSON: {"suggested":[{"key","title","about","steps":[{"id","title",
// "path","note"}]}]}. Read only.
func (e *Engine) Suggested(ctx context.Context) ([]byte, error) {
	return e.askPath(ctx, http.MethodGet, "/sync/v1/itineraria/suggested", 4<<20)
}

// MarkSuggested tells the atrium a suggestion was put off ("dismissed") or made into a path here ("accepted").
func (e *Engine) MarkSuggested(ctx context.Context, key, state string) error {
	if state != "dismissed" && state != "accepted" {
		return errors.New("unknown state " + state)
	}
	verb := "dismiss"
	if state == "accepted" {
		verb = "accepted"
	}
	_, err := e.askPath(ctx, http.MethodPost, "/sync/v1/itineraria/suggested/"+url.PathEscape(key)+"/"+verb, 1<<10)
	return err
}

// PDFPresets is the atrium's PDF presets, as JSON: {"presets":[{"id","name","kind","folder","manual"}],"default":"id"}.
func (e *Engine) PDFPresets(ctx context.Context) ([]byte, error) {
	return e.askPath(ctx, http.MethodGet, "/sync/v1/pdf-presets", 1<<20)
}

// Overview has the atrium's chat reader sum up the notes ids, in order, for an overview card, as JSON: {"text","made"}.
// It fails with ErrNoReader, or the atrium's own answer for a locked note ("locked") or one not read yet ("no_text").
func (e *Engine) Overview(ctx context.Context, ids []string) ([]byte, error) {
	return e.askPath(ctx, http.MethodPost, "/sync/v1/itineraria/overview?notes="+url.QueryEscape(strings.Join(ids, ",")), 16<<10)
}

// Ending has the atrium's chat reader write the ending of a path whose stops are ids, in order, as JSON:
// {"text","made","skip"}. Locked notes and notebooks not read yet are left out, and listed in skip.
func (e *Engine) Ending(ctx context.Context, ids []string) ([]byte, error) {
	return e.askPath(ctx, http.MethodPost, "/sync/v1/itineraria/ending?notes="+url.QueryEscape(strings.Join(ids, ",")), 32<<10)
}

// Quiz has the atrium's chat reader write a quiz on the stops ids, in order, focus being the stop the person is at
// ("" at the ending), as JSON: {"questions":[{"question","choices","answer","why","note"}],"skip"}.
func (e *Engine) Quiz(ctx context.Context, ids []string, focus string) ([]byte, error) {
	q := url.Values{"notes": {strings.Join(ids, ",")}, "focus": {focus}}
	return e.askPath(ctx, http.MethodPost, "/sync/v1/itineraria/quiz?"+q.Encode(), 64<<10)
}

// OverviewRefusal is the atrium's code when it would not write an overview, an ending or a quiz ("locked",
// "no_text", "nothing_to_read" or "bad_quiz"), or "".
func OverviewRefusal(err error) string {
	var ae *apiError
	if errors.As(err, &ae) && (ae.Code == "locked" || ae.Code == "no_text" || ae.Code == "nothing_to_read" || ae.Code == "bad_quiz") {
		return ae.Code
	}
	return ""
}
