package vault

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"regexp"
	"slices"

	"styli/core/internal/ink"
)

// Settling a notebook's conflicts. Every choice only adds a page, adds to the
// end of one, or moves logs to .deleted, so no page is written over. The one
// file that is replaced is the cover, whose name is fixed: its old version is
// kept in the history first.

// ClashChoice is what a person decided about one conflict copy.
type ClashChoice string

const (
	ClashAtrium ClashChoice = "atrium" // the page as it is; the copy goes to .deleted
	ClashDevice ClashChoice = "device" // the copy as a page; the page it is of goes to .deleted
	ClashBoth   ClashChoice = "both"   // the copy as a page beside it
	ClashMerge  ClashChoice = "merge"  // what only the copy has, added to the page
	ClashKeep   ClashChoice = "keep"   // deleted on one side: it stays
	ClashDelete ClashChoice = "delete" // deleted on one side: it goes everywhere
)

var (
	ErrBadChoice = errors.New("vault: that is not a choice for this conflict")
	// ErrCannotSettle means the logs cannot be read or put together.
	ErrCannotSettle = errors.New("vault: these two cannot be put together")
)

var (
	copyRe = regexp.MustCompile(`^` + ConflictPrefix + `(deleted-)?(.+)-([0-9a-f]{16})\.stylog$`)
	pageRe = regexp.MustCompile(`^(page-\d+)(?:-[0-9a-f]{16})?$`)
	// twiceRe is a picture or PDF kept twice: both stay, and a person marks it as seen.
	twiceRe = regexp.MustCompile(`-conflict-[0-9a-f]{16}(\.[^./]*)?$`)
)

// Clash is one conflict copy, waiting for a person.
type Clash struct {
	Copy, CopyVersion string
	Page, PageVersion string // the log it is a copy of; no version if that is not live
	Deleted           bool   // the page was deleted on one side and changed on the other
}

// Clashes lists what is left to settle in a notebook.
func (g Group) Clashes() []Clash {
	var out []Clash
	live := g.byName()
	for _, f := range g.Files {
		m := copyRe.FindStringSubmatch(g.name(f))
		if g.Dir == "" || m == nil {
			continue
		}
		page := m[2] + ".stylog"
		out = append(out, Clash{g.name(f), f.Version, page, live[page].Version, m[1] != ""})
	}
	return out
}

// Merged is what ClashMerge would make of the page, for a preview.
func (v *Vault) Merged(id string, c Clash) ([]byte, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	g, err := v.load(id)
	if err != nil {
		return nil, err
	}
	if !slices.Contains(g.Clashes(), c) {
		return nil, ErrConflict
	}
	return v.merged(g, c)
}

func (v *Vault) merged(g Group, c Clash) ([]byte, error) {
	if c.Deleted || c.Page == Cover || c.PageVersion == "" {
		return nil, ErrBadChoice
	}
	page, err := v.readLog(g, c.Page, c.PageVersion)
	if err != nil {
		return nil, err
	}
	dev, err := v.readLog(g, c.Copy, c.CopyVersion)
	if err != nil {
		return nil, err
	}
	out, why := ink.Union(page, dev)
	if why != "" {
		return nil, ErrCannotSettle
	}
	return out, nil
}

// readLog reads a notebook's log, if it is still the version ver on disk.
func (v *Vault) readLog(g Group, name, ver string) ([]byte, error) {
	p, err := v.abs(g.Dir + "/" + name)
	if err != nil {
		return nil, err
	}
	b, err := os.ReadFile(p)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, ErrMissingFile
	}
	if err == nil && hashBytes(b) != ver {
		return nil, ErrConflict // written on since the last scan
	}
	return b, err
}

// SettleClash carries out a person's choice about c, as they were shown it: if the
// copy or its page has changed since, nothing is done and it is ErrConflict.
// It is one commit, so a crash leaves the conflict as it was or settled.
func (v *Vault) SettleClash(id string, c Clash, choice ClashChoice) (Group, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if err := v.finishPending(id); err != nil {
		return Group{}, err
	}
	g, err := v.load(id)
	if err != nil {
		return Group{}, err
	}
	if !slices.Contains(g.Clashes(), c) {
		return g, ErrConflict
	}
	if ok := choice == ClashKeep || choice == ClashDelete; ok != c.Deleted {
		return g, ErrBadChoice
	}

	live, gone := g.byName(), map[string]File{}
	for _, f := range g.Gone {
		gone[g.name(f)] = f
	}
	// Only what is really there is put aside: a missing page is never deleted.
	aside := func(name string) error {
		f, ok := live[name]
		if !ok {
			return nil
		}
		if _, err := v.readLog(g, name, f.Version); err != nil {
			return err
		}
		delete(live, name)
		gone[name] = f
		return nil
	}
	write := func(name string, b []byte) error {
		ver := hashBytes(b)
		if live[name].Version == ver {
			return nil
		}
		if err := v.StageBlob(ver, bytes.NewReader(b), int64(len(b))); err != nil {
			return err
		}
		delete(gone, name)
		live[name] = File{g.Dir + "/" + name, ver}
		return nil
	}

	switch choice {
	case ClashAtrium, ClashKeep:
		if choice == ClashAtrium && c.PageVersion == "" {
			break // it was deleted meanwhile, and stays so
		}
		// The copy may be the only other version there is: it goes only if the page is there.
		if c.PageVersion == "" {
			return g, ErrBadChoice
		}
		if _, err := v.readLog(g, c.Page, c.PageVersion); err != nil {
			return g, err
		}
	case ClashDelete:
		if err := aside(c.Page); err != nil {
			return g, err
		}
	case ClashDevice, ClashBoth:
		b, err := v.readLog(g, c.Copy, c.CopyVersion)
		if err != nil {
			return g, err
		}
		// A log the app cannot read would close the whole notebook to it.
		if l, err := ink.Parse(bytes.NewReader(b)); err != nil || l.Valid == 0 {
			return g, ErrCannotSettle
		}
		if c.Page == Cover {
			if choice == ClashBoth {
				return g, ErrBadChoice
			}
			if err := write(Cover, b); err != nil {
				return g, err
			}
			break
		}
		name, err := pageOfCopy(c)
		if err != nil {
			return g, err
		}
		if choice == ClashDevice {
			if err := aside(c.Page); err != nil {
				return g, err
			}
		}
		if _, there := live[name]; there {
			break // another device settled it so, and it may be written on since
		}
		if err := write(name, b); err != nil {
			return g, err
		}
	case ClashMerge:
		b, err := v.merged(g, c)
		if err != nil {
			return g, err
		}
		if err := write(c.Page, b); err != nil {
			return g, err
		}
	default:
		return g, ErrBadChoice
	}
	if err := aside(c.Copy); err != nil {
		return g, err
	}

	want := g
	want.Files, want.Gone = []File{}, nil
	for _, f := range live {
		want.Files = append(want.Files, f)
	}
	for _, f := range gone {
		want.Gone = append(want.Gone, f)
	}
	sortFiles(want.Files)
	sortFiles(want.Gone)
	want.Conflict = want.Contested() || v.marked(&g) || slices.ContainsFunc(want.Files, func(f File) bool { return twiceRe.MatchString(want.name(f)) })
	return v.apply(id, g.Rev, want, true)
}

// pageOfCopy names the page a copy becomes. It comes from the copy's own name,
// so devices that settle it the same way while apart make the same page. The
// added 9 sorts it after the page it is a copy of, which keeps its place in the
// grid: the app moves the later of two pages in one cell.
func pageOfCopy(c Clash) (string, error) {
	m := copyRe.FindStringSubmatch(c.Copy)
	p := pageRe.FindStringSubmatch(c.Page[:len(c.Page)-len(".stylog")])
	if m == nil || p == nil {
		return "", ErrCannotSettle
	}
	return p[1] + "9-" + m[3] + ".stylog", nil
}
