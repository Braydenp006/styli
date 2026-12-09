package syncdev

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"

	"styli/core/internal/atomicfile"
	"styli/core/internal/vault"
)

// Cached notes (step 4 of "Storage states in phase 5" in DESIGN.md): a note
// that is not on this device and is opened comes here as cached. When the
// cached copies here pass Engine.CacheLimit, the least recently opened are
// cleared again by Clear, so only a version the atrium confirms goes, never one
// with unsynced changes.

// cacheGrace is how long after it was opened a cached note is never cleared,
// so a note someone is reading or editing does not vanish under them.
const cacheGrace = time.Hour

// Open says the note id is being opened. A note that is not on this device is
// brought here as cached (as Download does, queued with ErrQueued if it cannot
// come now); a cached note already here is marked as opened now, for the order
// in which cached notes are cleared. Any other note is left as it is.
func (e *Engine) Open(ctx context.Context, id string) error {
	e.cacheMu.Lock()
	m, err := e.rec.cached()
	if err != nil {
		e.cacheMu.Unlock()
		return err
	}
	_, inCache := m[id]
	if _, err := e.v.Get(id); err == nil {
		if inCache {
			m[id] = time.Now().UTC()
			err = e.rec.saveCached(m)
		}
		e.cacheMu.Unlock()
		return err
	} else if !errors.Is(err, vault.ErrNotFound) {
		e.cacheMu.Unlock()
		return err
	}
	b, err := e.rec.base(id)
	if err != nil || b == nil || !b.Cleared {
		e.cacheMu.Unlock()
		if err == nil {
			err = vault.ErrNotFound
		}
		return err
	}
	if inCache || !b.Wanted { // a download already asked for keeps the note for good
		m[id] = time.Now().UTC()
		if err := e.rec.saveCached(m); err != nil {
			e.cacheMu.Unlock()
			return err
		}
	}
	// Wanted is saved under cacheMu, so trimCache never sees the entry
	// without it and drops it as stale.
	err = e.want(id)
	e.cacheMu.Unlock()
	if err != nil {
		return err
	}
	return e.fetchHere(ctx, id)
}

// SetCacheLimit sets how many bytes of cached notes (opened while not on this
// device, see Open) are kept here before the least recently opened are
// cleared; 0 is no limit. It applies from the next pass.
func (e *Engine) SetCacheLimit(n int64) {
	e.cacheMu.Lock()
	e.cacheLimit = n
	e.cacheMu.Unlock()
}

// uncache keeps the note id here for good: it is no longer cleared to make room.
func (e *Engine) uncache(id string) error {
	e.cacheMu.Lock()
	defer e.cacheMu.Unlock()
	m, err := e.rec.cached()
	if err != nil {
		return err
	}
	if _, ok := m[id]; !ok {
		return nil
	}
	delete(m, id)
	return e.rec.saveCached(m)
}

// trimCache clears the least recently opened cached notes until those here fit
// in CacheLimit. It never clears the one opened last, nor any opened within
// cacheGrace. A note Clear refuses (unsynced changes) is skipped; if the atrium
// cannot be reached it stops, and the next pass tries again. It runs between
// passes, never during one. Entries for notes no longer cached (deleted, or
// cleared by hand) are dropped.
func (e *Engine) trimCache(ctx context.Context) error {
	e.cacheMu.Lock()
	defer e.cacheMu.Unlock()
	if e.cacheLimit <= 0 {
		return nil
	}
	m, err := e.rec.cached()
	if err != nil {
		return err
	}
	type entry struct {
		id   string
		at   time.Time
		size int64
	}
	var here []entry
	var total int64
	changed := false
	for id, at := range m {
		b, err := e.rec.base(id)
		if err != nil {
			return err
		}
		if b == nil || b.Deleted != 0 || (b.Cleared && !b.Wanted) {
			delete(m, id)
			changed = true
			continue
		}
		g, err := e.v.Get(id)
		if err != nil {
			continue // on its way here, or in the trash and not synced yet
		}
		size := e.sizeOf(g)
		here = append(here, entry{id, at, size})
		total += size
	}
	slices.SortFunc(here, func(a, b entry) int { return a.at.Compare(b.at) })
	for i, c := range here {
		if total <= e.cacheLimit || i == len(here)-1 || time.Since(c.at) < cacheGrace {
			break
		}
		err := e.Clear(ctx, c.id)
		if err == nil {
			total -= c.size
			delete(m, c.id)
			changed = true
			continue
		}
		e.logf("sync: keeping a cached note for now: %v", err)
		if errors.Is(err, ErrUnreachable) || ctx.Err() != nil {
			break
		}
	}
	if changed {
		return e.rec.saveCached(m)
	}
	return nil
}

// sizeOf is how many bytes g takes here: a notebook's whole folder, or the
// note and its files. A file that cannot be read counts as nothing.
func (e *Engine) sizeOf(g vault.Group) int64 {
	root := e.v.Root()
	var n int64
	if g.Dir != "" {
		filepath.WalkDir(filepath.Join(root, filepath.FromSlash(g.Dir)), func(_ string, d fs.DirEntry, err error) error {
			if err == nil && d.Type().IsRegular() {
				if fi, err := d.Info(); err == nil {
					n += fi.Size()
				}
			}
			return nil
		})
		return n
	}
	files := g.Files
	if g.Note != nil {
		files = append([]vault.File{*g.Note}, files...)
	}
	for _, f := range files {
		if fi, err := os.Stat(filepath.Join(root, filepath.FromSlash(f.Path))); err == nil {
			n += fi.Size()
		}
	}
	return n
}

// cached returns the cached notes and when each was last opened.
func (r records) cached() (map[string]time.Time, error) {
	m := map[string]time.Time{}
	b, err := os.ReadFile(filepath.Join(r.dir, "cached"))
	if errors.Is(err, fs.ErrNotExist) {
		return m, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, &m); err != nil {
		// Only marks for making room: read as none, so nothing is cleared and
		// every note stays here; the next save writes a good list.
		return map[string]time.Time{}, nil
	}
	return m, nil
}

func (r records) saveCached(m map[string]time.Time) error {
	b, err := json.Marshal(m)
	if err != nil {
		return err
	}
	_, err = atomicfile.Write(filepath.Join(r.dir, "cached"), bytes.NewReader(b), true)
	return err
}
