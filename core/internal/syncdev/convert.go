package syncdev

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"

	"styli/core/internal/speak"
	"styli/core/internal/syncsrv"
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
	return e.askWith(ctx, method, p, nil, limit)
}

// askWith is askPath with a body.
func (e *Engine) askWith(ctx context.Context, method, p string, body []byte, limit int64) ([]byte, error) {
	var rd io.Reader // nil without a body, not a reader of nothing
	if body != nil {
		rd = bytes.NewReader(body)
	}
	res, err := e.client().do(ctx, method, p, rd, int64(len(body)))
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

// PathOverview has the atrium's chat reader write the overview of a path whose stops are ids, in order, as JSON:
// {"text","made","skip"}. Locked notes and notebooks not read yet are left out, and listed in skip. The route keeps
// its old name, so that an atrium of either age answers.
func (e *Engine) PathOverview(ctx context.Context, ids []string) ([]byte, error) {
	return e.askPath(ctx, http.MethodPost, "/sync/v1/itineraria/ending?notes="+url.QueryEscape(strings.Join(ids, ",")), 32<<10)
}

// OverviewRefusal is the atrium's code when it would not write a path's overview ("no_text" or "nothing_to_read"),
// or "".
func OverviewRefusal(err error) string {
	var ae *apiError
	if errors.As(err, &ae) && (ae.Code == "no_text" || ae.Code == "nothing_to_read") {
		return ae.Code
	}
	return ""
}

// AudireFill has the atrium fill out note id from its recordings' transcripts with its reader, writing the section
// into its copy of the note (the next sync brings it here), and answers {"made"}. force replaces a section the person
// edited. It fails with ErrNoReader, ErrNotThere, or the atrium's own answer (AudireRefusal).
func (e *Engine) AudireFill(ctx context.Context, id string, force bool) ([]byte, error) {
	q := url.Values{"note": {id}}
	if force {
		q.Set("force", "1")
	}
	return e.askPath(ctx, http.MethodPost, "/sync/v1/audire/fill?"+q.Encode(), 4<<10)
}

// AudireSpeak has the atrium's reader write what a person spoke into note id, for the place in it they were at, and
// answers the speak.Addition as JSON. The atrium keeps and changes nothing: the device puts it in the note. It fails as
// AudireFill does.
func (e *Engine) AudireSpeak(ctx context.Context, id, words string, place speak.Place) ([]byte, error) {
	b, err := json.Marshal(syncsrv.SpeakRequest{Note: id, Words: words, Place: place})
	if err != nil {
		return nil, err
	}
	return e.askWith(ctx, http.MethodPost, "/sync/v1/audire/speak", b, 1<<20)
}

// AudireRefusal is the atrium's code when it would not fill out a note ("locked", "edited", "no_transcript",
// "no_recording" or "notebook"), or "".
func AudireRefusal(err error) string {
	var ae *apiError
	if errors.As(err, &ae) {
		switch ae.Code {
		case "locked", "edited", "no_transcript", "no_recording", "notebook":
			return ae.Code
		}
	}
	return ""
}
