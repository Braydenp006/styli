package vault

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// Two notes in one folder must never have names that differ only in case
// ("t1.md" and "T1.md"): Android's shared storage, Windows and macOS keep them
// as one file. Every name the vault gives a file or a notebook's folder is
// checked here as well as against the disk, so no machine ever makes such a
// pair, even one whose own disk would hold both.

// twinOf returns the path of an entry in abs's folder whose name is abs's name
// in another case ("" if there is none). except is left out: the entry being
// renamed, so that changing only the case of its own name is allowed.
func twinOf(abs, except string) (string, error) {
	dir, name := filepath.Split(abs)
	es, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	for _, e := range es {
		if n := e.Name(); n != name && strings.EqualFold(n, name) {
			if p := filepath.Join(dir, n); p != except {
				return p, nil
			}
		}
	}
	return "", nil
}

// noTwin is ErrExists if abs has a twin (see twinOf).
func noTwin(abs, except string) error {
	t, err := twinOf(abs, except)
	if err != nil {
		return err
	}
	if t != "" {
		return ErrExists
	}
	return nil
}

// recased says whether from and to are one file whose name only changes case, on a disk that takes both names for it:
// then to is not in use by another file. Where the folder lists both names, they are two (or two links).
func recased(from, to string) bool {
	if from == to || !strings.EqualFold(from, to) || filepath.Dir(from) != filepath.Dir(to) {
		return false
	}
	a, err := os.Lstat(from)
	if err != nil {
		return false
	}
	b, err := os.Lstat(to)
	if err != nil || !os.SameFile(a, b) {
		return false
	}
	es, err := os.ReadDir(filepath.Dir(to))
	n := 0
	for _, e := range es {
		if strings.EqualFold(e.Name(), filepath.Base(to)) {
			n++
		}
	}
	return err == nil && n == 1
}

// exactNames caches each folder's exact entry names for one scan, so checking every
// recorded file reads each folder once.
type exactNames map[string]map[string]bool

// gone says whether nothing is at abs by its exact name. A name that only
// matches in another case, which a disk like Android's finds when asked for
// abs, is another note's file: abs is gone. An error other than "not there"
// counts as there, as before.
func (c exactNames) gone(abs string) bool {
	if _, err := os.Lstat(abs); errors.Is(err, fs.ErrNotExist) {
		return true
	} else if err != nil {
		return false
	}
	dir, name := filepath.Split(abs)
	m, ok := c[dir]
	if !ok {
		es, err := os.ReadDir(dir)
		if err != nil {
			return false
		}
		m = make(map[string]bool, len(es))
		for _, e := range es {
			m[e.Name()] = true
		}
		c[dir] = m
	}
	return !m[name]
}

// HasTwins says whether two files of a note have names that differ only in case.
func (g Group) HasTwins() bool {
	seen := map[string]bool{}
	for _, f := range g.all() {
		k := strings.ToLower(f.Path)
		if g.Dir == "" && seen[k] {
			return true
		}
		seen[k] = true
	}
	return false
}

// Twin is one rename RenameTwins made.
type Twin struct {
	ID       string
	From, To string
}

// RenameTwins repairs twins made before the vault refused them (or copied in
// from outside): of the notes in a folder (or the files of one note) whose names differ only in case, the
// one changed least recently keeps its name and each other one is renamed to
// the first free "Name-1.md", "Name-2.md" (a notebook "Name-1.ink"). Nothing
// else about a note changes: each rename is an Apply, so devices pull it as a
// rename. Only the atrium runs it, at start. A crash part way leaves notes
// renamed or not, never half; the next start finishes.
func (v *Vault) RenameTwins() ([]Twin, error) {
	gs, err := v.List()
	if err != nil {
		return nil, err
	}
	places := func(g Group) []string {
		if g.Dir != "" {
			return []string{g.Dir}
		}
		var out []string
		for _, f := range g.all() {
			out = append(out, f.Path)
		}
		return out
	}
	type place struct {
		group int
		path  string
	}
	byName := map[string][]place{} // folded name → the groups that have it
	taken := map[string]bool{}     // folded names in use
	for i, g := range gs {
		for _, p := range places(g) {
			k := strings.ToLower(p)
			taken[k] = true
			byName[k] = append(byName[k], place{i, p})
		}
	}
	keys := make([]string, 0, len(byName))
	for k, is := range byName {
		if len(is) > 1 {
			keys = append(keys, k)
		}
	}
	slices.Sort(keys)
	var done []Twin
	for _, k := range keys {
		is := byName[k]
		slices.SortStableFunc(is, func(a, b place) int {
			return cmp.Or(cmp.Compare(gs[a.group].Rev, gs[b.group].Rev), strings.Compare(gs[a.group].ID, gs[b.group].ID))
		})
		for _, at := range is[1:] {
			i, from := at.group, at.path
			g := gs[i]
			to, err := v.freeTwinName(from, taken)
			if err != nil {
				return done, err
			}
			var want Group
			if g.Dir != "" {
				want = g.InDir(to)
			} else {
				want = g
				want.Files = slices.Clone(g.Files)
				if g.Note != nil {
					n := *g.Note
					want.Note = &n
				}
				for _, f := range want.all() {
					if f.Path == from {
						f.Path = to
					}
				}
			}
			saved, err := v.Apply(g.ID, g.Rev, want)
			if err != nil {
				return done, fmt.Errorf("renaming %s to %s: %w", from, to, err)
			}
			taken[strings.ToLower(to)] = true
			gs[i] = saved
			done = append(done, Twin{g.ID, from, to})
		}
	}
	return done, nil
}

// freeTwinName is from with "-1", "-2"... before its extension: the first that
// no note has, in any case, and that is not on disk.
func (v *Vault) freeTwinName(from string, taken map[string]bool) (string, error) {
	ext := path.Ext(from)
	stem := strings.TrimSuffix(from, ext)
	for n := 1; n < 10000; n++ {
		to := fmt.Sprintf("%s-%d%s", stem, n, ext)
		if taken[strings.ToLower(to)] {
			continue
		}
		abs, err := v.abs(to)
		if err != nil {
			return "", err
		}
		if _, err := os.Lstat(abs); err == nil {
			continue
		}
		if t, err := twinOf(abs, ""); err != nil {
			return "", err
		} else if t != "" {
			continue
		}
		return to, nil
	}
	return "", errors.New("vault: no free name for a twin")
}
