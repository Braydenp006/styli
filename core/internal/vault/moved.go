package vault

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// A note and its attached files live in one folder. follower finds where files that are gone from their place went
// (another program moved or renamed them), and keeps each group together:
//
//   - The group's folder is where its Markdown is; without one, where its first file is (Move starts with it too).
//   - A note that moved takes along what was left behind. If a name is taken there, the note is not followed: it is
//     listed as missing, and the moved text becomes a note of its own.
//   - An attached file that moved away alone is missing from its note, and the moved one becomes a file of its own.
//
// A program moves files one at a time, so a note whose files are not all there yet gets Settle to arrive.
type follower struct {
	v      *Vault
	owner  map[string]*File    // the files in records
	byHash map[string][]string // files in no record, in the order of the scan
	hashes map[string]string   // the same, path to hash
	fresh  map[string]bool     // too new to read
	used   map[string]bool     // files in no record that are someone's now, or may be soon
	apart  map[string]time.Time
	exact  exactNames
}

func (s *follower) onDisk(p string) bool { return !s.exact.gone(s.v.osPath(p)) }

// best is the file without a record that f most likely became: the same content and kind, best with the rest of its
// group around it, then of the same name. "" if there is none. An empty file looks like any other: never a guess.
func (s *follower) best(g *Group, f *File, in string) string {
	best, most := "", -1
	if f.Version == emptyHash {
		return ""
	}
	for _, c := range s.byHash[f.Version] {
		if s.used[c] || isMD(c) != isMD(f.Path) || in != "" && path.Dir(c) != in {
			continue
		}
		n := 0
		for _, o := range g.all() {
			if o != f && s.hashes[path.Join(path.Dir(c), path.Base(o.Path))] == o.Version {
				n += 2
			}
		}
		if path.Base(c) == path.Base(f.Path) {
			n++
		}
		if n > most {
			best, most = c, n
		}
	}
	return best
}

// follow updates g's paths to where its files are now, and reports whether that changed any, or that it is waiting
// for the rest of them.
func (s *follower) follow(g *Group) (moved, wait bool, err error) {
	all := g.all()
	lost := map[*File]bool{}
	split := false
	for _, f := range all {
		lost[f] = !s.onDisk(f.Path)
		split = split || path.Dir(f.Path) != path.Dir(all[0].Path)
	}
	if !split && !slices.ContainsFunc(all, func(f *File) bool { return lost[f] }) {
		return false, false, nil
	}

	// The file the others follow, and where it is.
	lead, to := all[0], map[*File]string{all[0]: all[0].Path}
	for _, f := range all {
		p := f.Path
		if lost[f] {
			p = s.best(g, f, "")
		}
		if p != "" {
			lead, to = f, map[*File]string{f: p}
		}
		if p != "" || g.Note != nil {
			break
		}
	}
	home := path.Dir(to[lead])
	arrived := to[lead] != lead.Path && home != path.Dir(lead.Path)

	claimed := map[string]bool{to[lead]: true}
	bring := map[*File]bool{}
	for _, f := range all {
		if f == lead {
			continue
		}
		in := path.Dir(f.Path) == home
		if in && !lost[f] {
			to[f] = f.Path
		} else if c := s.best(g, f, home); c != "" && !claimed[c] && (lost[f] || path.Base(c) == path.Base(f.Path)) {
			to[f] = c // moved too, or copied and the first one still to be removed
		} else if in || lost[lead] && !arrived && to[lead] == lead.Path {
			to[f] = f.Path // missing where it was; or the lead itself is, and nothing says where to go
		} else {
			bring[f] = true
			continue
		}
		claimed[to[f]] = true
	}
	for _, f := range all {
		if !bring[f] {
			continue
		}
		p := path.Join(home, path.Base(f.Path))
		if s.fresh[p] && arrived {
			return false, s.hold(g, to), nil // it is arriving
		}
		for n := 2; claimed[p] || !s.free(p); n++ {
			if arrived {
				return false, false, nil // not followed
			}
			ext := path.Ext(f.Path)
			p = path.Join(home, fmt.Sprintf("%s %d%s", strings.TrimSuffix(path.Base(f.Path), ext), n, ext))
		}
		to[f], claimed[p] = p, true
	}
	if first, ok := s.v.apart[g.ID]; arrived && len(bring) > 0 && Settle > 0 && (!ok || time.Since(first) < Settle) {
		return false, s.hold(g, to), nil
	}
	for f := range bring {
		if lost[f] {
			continue
		}
		src, dst := s.v.osPath(f.Path), s.v.osPath(to[f])
		if err := s.v.fsRename(src, dst); err != nil {
			return false, false, err // the next scan finds what did move, and goes on
		}
	}
	for _, f := range all {
		moved = moved || f.Path != to[f]
		s.used[to[f]] = true
		f.Path = to[f]
	}
	return moved, false, nil
}

// hold leaves g as it is until a later scan, with what was found for it kept from becoming notes of their own.
func (s *follower) hold(g *Group, to map[*File]string) bool {
	first, ok := s.v.apart[g.ID]
	if !ok {
		first = time.Now()
	}
	s.apart[g.ID] = first
	for _, p := range to {
		s.used[p] = true
	}
	return true
}

// free reports whether nothing is or was at p, as far as the records and the disk say.
func (s *follower) free(p string) bool {
	dst, err := s.v.abs(p)
	if err != nil || s.owner[p] != nil || s.v.strays(p) {
		return false
	}
	_, err = os.Lstat(dst)
	return errors.Is(err, fs.ErrNotExist) && noTwin(dst, "") == nil
}

func (v *Vault) osPath(p string) string { return filepath.Join(v.root, filepath.FromSlash(p)) }
