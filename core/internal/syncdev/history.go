package syncdev

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"regexp"

	"styli/core/internal/vault"
)

// A note's saved versions, kept on the atrium (see syncsrv/history.go). Nothing here is kept on the device or sent later.

// ErrChanged means the atrium's text moved on since this device last synced the note, so a restore was not made.
var ErrChanged = errors.New("the text changed on the atrium since this device last synced; sync, then try again")

var versionID = regexp.MustCompile(`^\d{13}$`)

// History is a note's saved versions, newest first, and whether new ones are kept: {"versions":[{"id","time"}],"enabled":bool}.
func (e *Engine) History(ctx context.Context, id string) ([]byte, error) {
	return e.ask(ctx, http.MethodGet, id, "/history", 1<<20)
}

// Version is the text of one saved version, as {"text":"..."}.
func (e *Engine) Version(ctx context.Context, id, vid string) ([]byte, error) {
	if !versionID.MatchString(vid) {
		return nil, errors.New("not a version: " + vid)
	}
	// shortcut: a version over 16 MiB comes back cut short and fails to parse; raise it if notes that long turn up.
	return e.ask(ctx, http.MethodGet, id, "/history/"+vid, 16<<20)
}

// SetHistory keeps older versions of a note ("on"), stops ("off", the saved ones stay) or follows the atrium's default
// ("default"). It answers as History.
func (e *Engine) SetHistory(ctx context.Context, id, to string) ([]byte, error) {
	switch to {
	case "on", "off", "default":
	default:
		return nil, errors.New("unknown history setting " + to)
	}
	return e.ask(ctx, http.MethodPost, id, "/history/"+to, 1<<20)
}

// Restore has the atrium make an old version the note's text again, over the text this device last synced. The device
// takes the result in through its next sync like any change from the atrium, so what it has not synced is merged, never
// lost. Answers {"version":"..."}.
func (e *Engine) Restore(ctx context.Context, id, vid string) ([]byte, error) {
	if !versionID.MatchString(vid) {
		return nil, errors.New("not a version: " + vid)
	}
	e.passMu.Lock() // read the base between passes, never half-written by one
	b, err := e.rec.base(id)
	e.passMu.Unlock()
	if err != nil {
		return nil, err
	}
	if b == nil {
		return nil, ErrNotThere
	}
	res, err := e.ask(ctx, http.MethodPost, id, "/history/"+vid+"/restore?base="+url.QueryEscape(textVersion(id, b)), 64<<10)
	var ae *apiError
	if errors.As(err, &ae) && ae.Code == "changed" {
		return nil, ErrChanged
	}
	return res, err
}

// textVersion is the version of the note's text in a base: a Markdown note's own, or a notebook's Markdown file ("" if
// it has none yet).
func textVersion(id string, b *Base) string {
	g := b.Group(id)
	if g.Dir == "" {
		if g.Note == nil {
			return ""
		}
		return g.Note.Version
	}
	for _, f := range g.Files {
		if g.Name(f) == vault.NoteMD {
			return f.Version
		}
	}
	return ""
}
