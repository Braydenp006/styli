package mobile

import (
	"encoding/json"
	"errors"
	"strings"

	"styli/core/internal/vault"
)

// Settling a notebook's conflicts (DESIGN.md, Settling a conflict). The app draws the two logs of each from the
// notebook's folder, and says which versions it was told of when the person chooses.

type clashJS struct {
	Copy        string `json:"copy"`
	CopyVersion string `json:"copy_version"`
	Page        string `json:"page"`
	PageVersion string `json:"page_version"` // "" if the page is not there any more
	Deleted     bool   `json:"deleted"`      // the page was deleted on one side and changed on the other
	Cover       bool   `json:"cover"`
	CanMerge    bool   `json:"can_merge"`
}

// ClashesJSON is what is left to settle in the notebook whose folder is rel:
// {"id","flagged","clashes":[...]}. Flagged with no clashes is a picture or PDF kept twice.
func (c *Core) ClashesJSON(rel string) (string, error) {
	id, err := c.IDForPath(rel)
	if err != nil {
		return "", err
	}
	if id == "" {
		return "", errors.New("the sync has no record of this note")
	}
	g, err := c.v.Get(id)
	if err != nil {
		return "", err
	}
	out := struct {
		ID      string    `json:"id"`
		Flagged bool      `json:"flagged"`
		Clashes []clashJS `json:"clashes"`
	}{id, g.Conflict, []clashJS{}}
	for _, cl := range g.Clashes() {
		_, err := c.v.Merged(id, cl)
		out.Clashes = append(out.Clashes, clashJS{cl.Copy, cl.CopyVersion, cl.Page, cl.PageVersion, cl.Deleted, cl.Page == vault.Cover, err == nil})
	}
	b, err := json.Marshal(out)
	return string(b), err
}

func clashOf(copyName, copyVersion, page, pageVersion string) vault.Clash {
	return vault.Clash{Copy: copyName, CopyVersion: copyVersion, Page: page, PageVersion: pageVersion,
		Deleted: strings.HasPrefix(copyName, vault.ConflictPrefix+"deleted-")}
}

// MergedPage is the log "merge together" would make, for a preview.
func (c *Core) MergedPage(id, copyName, copyVersion, page, pageVersion string) ([]byte, error) {
	b, err := c.v.Merged(id, clashOf(copyName, copyVersion, page, pageVersion))
	return b, plain(err)
}

// SettleClash carries out a choice: "atrium", "device", "both" or "merge", or for a page deleted on one side "keep" or
// "delete". If what the person was shown has changed since, nothing is done.
func (c *Core) SettleClash(id, copyName, copyVersion, page, pageVersion, choice string) error {
	_, err := c.v.SettleClash(id, clashOf(copyName, copyVersion, page, pageVersion), vault.ClashChoice(choice))
	switch {
	case errors.Is(err, vault.ErrConflict):
		return errors.New("it changed since; look at it again")
	case errors.Is(err, vault.ErrMissingFile):
		return errors.New("a file of it is missing from the note's folder")
	case errors.Is(err, vault.ErrCannotSettle):
		return errors.New("one of the two cannot be read, so only the other choices are possible")
	case errors.Is(err, vault.ErrBadChoice):
		return errors.New("that choice is not possible for this one")
	}
	return plain(err)
}

// MarkSettled clears the flag left by a picture or PDF kept twice.
func (c *Core) MarkSettled(id string) error { return c.v.SetConflict(id, false) }
