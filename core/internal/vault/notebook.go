package vault

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"
)

// A notebook is a folder the tablet app keeps, Name.ink/, and one group: a log
// per page, pictures/, the PDF it was made from, a cover and note.json. Its
// group has Dir set and no Note, and its files are matched by name. These stay
// on the device and are in no record, but always move with the folder:
// view.json, file.json, and anything hidden (.deleted/ holds deleted pages).

const inkExt = ".ink"

// restoringMark is put in a notebook's folder before a restore moves it out of
// the trash, so after a crash it is known for certain to be that notebook.
const restoringMark = ".styli-restoring"

// trivialLog is a size no page with anything in it is under: such files look
// alike in every notebook and say nothing about which one it is.
const trivialLog = 16

// SetNotebooks turns notebooks on: Rescan then makes each Name.ink folder one
// group. Only tests leave it off, to stand in for an older build. Call it once, before the vault is used.
func (v *Vault) SetNotebooks(on bool) { v.notebooks = on }

// Notebooks reports whether notebooks are on.
func (v *Vault) Notebooks() bool { return v.notebooks }

// notebookOf returns the notebook folder rel is inside ("" if none).
func notebookOf(rel string) string {
	parts := strings.Split(rel, "/")
	for i, d := range parts[:len(parts)-1] {
		if isInk(d) {
			return path.Join(parts[:i+1]...)
		}
	}
	return ""
}

func isInk(name string) bool {
	return strings.EqualFold(path.Ext(name), inkExt) && len(name) > len(inkExt)
}

// inNotebook says whether a file belongs to its notebook's group; name is its
// path inside the notebook.
func inNotebook(name string) bool {
	if strings.EqualFold(name, "view.json") || strings.EqualFold(name, "file.json") {
		return false
	}
	for _, p := range strings.Split(name, "/") {
		if ignored(p) {
			return false
		}
	}
	return true
}

func isPage(name string) bool { return strings.HasSuffix(name, ".stylog") }

// name is f's path inside the group's notebook folder.
func (g *Group) name(f File) string { return strings.TrimPrefix(f.Path, g.Dir+"/") }

func (g *Group) byName() map[string]File {
	out := make(map[string]File, len(g.Files))
	for _, f := range g.Files {
		out[g.name(f)] = f
	}
	return out
}

// folder is the folder the group is in.
func (g *Group) folder() string {
	if g.Dir != "" {
		return path.Dir(g.Dir)
	}
	return path.Dir(g.all()[0].Path)
}

// setDir gives a notebook another folder, its files with it.
func (g *Group) setDir(dir string) {
	files := make([]File, len(g.Files)) // the old list may be shared
	for i, f := range g.Files {
		files[i] = File{dir + "/" + g.name(f), f.Version}
	}
	var gone []File
	for _, f := range g.Gone {
		gone = append(gone, File{dir + "/" + g.name(f), f.Version})
	}
	g.Dir, g.Files, g.Gone = dir, files, gone
}

// InDir returns the notebook g as it would be in another folder.
func (g Group) InDir(dir string) Group {
	g.setDir(dir)
	return g
}

// ConflictPrefix begins the names of the logs a merge keeps beside a page that
// it could not merge (see "Ink and annotation logs" in DESIGN.md). Settling the
// conflict deletes them, as a page is deleted.
const ConflictPrefix = "conflict-"

// Contested reports whether a notebook still has such a log.
func (g Group) Contested() bool {
	for _, f := range g.Files {
		if g.Dir != "" && Deletable(g.name(f)) && strings.HasPrefix(g.name(f), ConflictPrefix) {
			return true
		}
	}
	return false
}

// Name is f's path inside the notebook g.
func (g Group) Name(f File) string { return g.name(f) }

func sortFiles(fs []File) { sort.Slice(fs, func(i, j int) bool { return fs[i].Path < fs[j].Path }) }

// strays says whether a path that is not a notebook's would be inside one.
func (v *Vault) strays(p string) bool { return v.notebooks && notebookOf(p) != "" }

// nameTaken says whether another notebook's record, or an unfinished commit of
// one, has the folder dir, even if nothing is there on disk: a rename no scan
// has seen yet. Two records must never point at one folder.
func (v *Vault) nameTaken(id, dir string) (bool, error) {
	if checkIndexes {
		v.checkShapes()
	}
	for other, s := range v.shapes {
		if other != id && s.dir != "" && strings.EqualFold(s.dir, dir) {
			return true, nil
		}
	}
	own := ""
	if b, err := v.fsReadFile(v.pendingPath(id)); err == nil {
		var p pendingApply
		if json.Unmarshal(b, &p) == nil {
			own = p.Group.Dir
		}
	}
	return dir != own && v.pendingPaths()[dir], nil
}

// checkNotebook is checkShape for a notebook: every file is inside its folder,
// is one that belongs to the group, and nothing the current one has is dropped:
// a page leaves Files only for Gone, and Gone only for Files.
func (v *Vault) checkNotebook(cur, want Group) error {
	if want.Note != nil || !fs.ValidPath(want.Dir) || !isInk(path.Base(want.Dir)) || notebookOf(want.Dir) != "" ||
		cur.Dir == "" && len(cur.all()) > 0 { // a note stays one; a notebook may have no files left
		return ErrBadGroup
	}
	if _, err := v.abs(want.Dir); err != nil {
		if errors.Is(err, ErrNotPortable) {
			return err
		}
		return ErrBadPath
	}
	if hiddenPart(want.Dir) {
		return ErrBadPath
	}
	seen := map[string]bool{} // names as a file system that ignores case sees them
	pages := false
	for _, f := range want.Files {
		if !hashRe.MatchString(f.Version) {
			return ErrBadGroup
		}
		name, ok := strings.CutPrefix(f.Path, want.Dir+"/")
		if !ok || seen[strings.ToLower(name)] {
			return ErrBadGroup
		}
		if _, err := v.abs(f.Path); err != nil {
			if errors.Is(err, ErrNotPortable) {
				return err
			}
			return ErrBadPath
		}
		if !inNotebook(name) {
			return ErrBadPath
		}
		seen[strings.ToLower(name)] = true
		pages = pages || isPage(name)
	}
	for _, f := range want.Gone {
		name, ok := strings.CutPrefix(f.Path, want.Dir+"/")
		if !ok || seen[strings.ToLower(name)] || !hashRe.MatchString(f.Version) {
			return ErrBadGroup
		}
		if _, err := v.abs(f.Path); err != nil {
			if errors.Is(err, ErrNotPortable) {
				return err
			}
			return ErrBadPath
		}
		if !inNotebook(name) || !Deletable(name) {
			return ErrBadPath
		}
		seen[strings.ToLower(name)] = true
		pages = pages || isPage(name)
	}
	for name := range seen { // a file cannot also be a folder
		for d := path.Dir(name); d != "."; d = path.Dir(d) {
			if seen[d] {
				return ErrBadGroup
			}
		}
	}
	if !pages {
		return ErrBadGroup
	}
	have := want.byName()
	for _, f := range want.Gone {
		have[want.name(f)] = f
	}
	for _, f := range append(slices.Clone(cur.Files), cur.Gone...) {
		if _, ok := have[cur.name(f)]; !ok {
			return ErrBadGroup
		}
	}
	return nil
}

// applyNotebook is apply's work for a notebook, after the version checks: cur
// (empty for a new one) becomes want. keep also saves the replaced version of
// every file when history is off, or when the new content only adds to it.
func (v *Vault) applyNotebook(cur, want Group, keep bool) (Group, error) {
	if err := v.checkNotebook(cur, want); err != nil {
		return Group{}, err
	}
	release, err := v.take(cur.Dir, want.Dir)
	if err != nil {
		return Group{}, err
	}
	defer release()
	want.Files = append([]File(nil), want.Files...)
	want.Gone = append([]File(nil), want.Gone...)
	sortFiles(want.Files)
	sortFiles(want.Gone)
	from, err := v.abs(want.Dir)
	if err != nil {
		return Group{}, err
	}
	if cur.Dir == "" || cur.Dir != want.Dir {
		// Never join or overwrite a folder that is there already.
		if taken, err := v.nameTaken(want.ID, want.Dir); err != nil {
			return Group{}, err
		} else if taken {
			return Group{}, ErrExists
		}
		dst := from
		if cur.Dir != "" {
			if from, err = v.abs(cur.Dir); err != nil {
				return Group{}, err
			}
		}
		if di, err := os.Lstat(dst); err == nil {
			si, serr := os.Lstat(from)
			if cur.Dir == "" || serr != nil || !os.SameFile(di, si) { // the same folder: only the case of its name changes
				return Group{}, ErrExists
			}
		} else if !errors.Is(err, fs.ErrNotExist) {
			return Group{}, err
		} else if err := v.portableAbs(dst); err != nil {
			return Group{}, err
		} else if err := noTwin(dst, from); err != nil {
			return Group{}, err
		}
		if cur.Dir != "" {
			if _, err := os.Lstat(from); errors.Is(err, fs.ErrNotExist) {
				if len(cur.Files) > 0 {
					return Group{}, ErrMissingFile
				}
			} else if err != nil {
				return Group{}, err
			}
		}
	}
	p := pendingApply{ID: want.ID, Group: want, Steps: []applyStep{}, DirFrom: cur.Dir}
	if cur.noteVersion() != "" {
		p.NoteFrom = cur.noteDisk()
		if to := want.noteDisk(); to != p.NoteFrom { // its name follows the folder's, over nothing
			si, serr := os.Lstat(filepath.Join(from, p.NoteFrom))
			if di, err := os.Lstat(filepath.Join(from, to)); err == nil && (serr != nil || !os.SameFile(si, di)) {
				return Group{}, ErrExists
			}
		}
	}
	old := cur.byName()
	wasGone := map[string]bool{}
	for _, f := range cur.Gone {
		wasGone[cur.name(f)] = true
	}
	for _, f := range want.Files {
		name := want.name(f)
		have, known := old[name]
		if known && have.Version == f.Version {
			continue
		}
		if _, err := os.Stat(v.blobPath(f.Version)); errors.Is(err, fs.ErrNotExist) {
			return Group{}, ErrMissingBlob
		} else if err != nil {
			return Group{}, err
		}
		on := filepath.Join(from, filepath.FromSlash(name))
		if name == NoteMD {
			on = filepath.Join(from, want.noteDisk())
			if known {
				on = filepath.Join(from, cur.noteDisk())
			}
		}
		if known {
			// Only replace what the record says is there (see apply).
			fi, err := os.Lstat(on)
			switch {
			case errors.Is(err, fs.ErrNotExist):
				return Group{}, ErrMissingFile
			case err != nil:
				return Group{}, err
			case !fi.Mode().IsRegular():
				return Group{}, ErrBadPath
			}
			h, err := hashFile(on)
			if err != nil {
				return Group{}, err
			}
			if h != have.Version {
				return cur, ErrConflict
			}
		} else if _, err := os.Lstat(on); err == nil {
			return Group{}, ErrExists
		} else if !errors.Is(err, fs.ErrNotExist) {
			return Group{}, err
		}
		p.Steps = append(p.Steps, applyStep{Dst: f.Path, Ver: f.Version, Content: true, Was: have.Version, Back: wasGone[name]})
	}
	for _, f := range want.Gone {
		have, live := old[want.name(f)]
		if !live {
			continue // deleted here too, or never here
		}
		h, err := hashFile(filepath.Join(from, filepath.FromSlash(want.name(f))))
		if err == nil && h != have.Version {
			return cur, ErrConflict // written on since the last scan: it stays
		} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return Group{}, err
		}
		p.Steps = append(p.Steps, applyStep{Dst: f.Path, Ver: have.Version, Was: have.Version, Gone: true})
	}
	// What is replaced is kept before anything changes.
	for _, s := range p.Steps {
		name := strings.TrimPrefix(s.Dst, want.Dir+"/")
		if _, known := old[name]; known && s.Content {
			if name == NoteMD {
				continue // below, a new one too
			}
			if err := v.keepReplaced(want, name, filepath.Join(from, filepath.FromSlash(name)), v.blobPath(s.Ver), keep); err != nil {
				return Group{}, err
			}
		}
	}
	for _, s := range p.Steps {
		if s.Dst != want.Dir+"/"+NoteMD {
			continue
		}
		old := want.noteDisk()
		if p.NoteFrom != "" {
			old = p.NoteFrom
		}
		if err := v.keepNote(want, filepath.Join(from, old), v.blobPath(s.Ver), keep); err != nil {
			return Group{}, err
		}
	}
	b, err := json.Marshal(p)
	if err != nil {
		return Group{}, err
	}
	if _, err := v.writeAtomic(v.pendingPath(want.ID), bytes.NewReader(b), true); err != nil {
		return Group{}, err
	}
	if err := v.carryOut(p); err != nil {
		return cur, err // the journal stays, unless set aside; the next Apply or Open finishes it
	}
	return v.load(want.ID)
}

// moveNotebook is runApply's step that gives a notebook its new folder.
func (v *Vault) moveNotebook(from, to string) error {
	if from == "" || from == to {
		return nil
	}
	src, err := v.abs(from)
	if err != nil {
		return err
	}
	dst, err := v.abs(to)
	if err != nil {
		return err
	}
	si, err := os.Lstat(src)
	if errors.Is(err, fs.ErrNotExist) {
		return nil // moved before an interruption
	}
	if err != nil {
		return err
	}
	if di, err := os.Lstat(dst); err == nil && !os.SameFile(si, di) {
		return ErrExists
	}
	if err := v.mkdirs(filepath.Dir(dst)); err != nil {
		return err
	}
	return v.fsRename(src, dst)
}

// filesOnDisk lists the files in a notebook's folder that belong to its group,
// by name. A folder that is not there has none.
func (v *Vault) filesOnDisk(g *Group) (map[string]fs.FileInfo, error) {
	out := map[string]fs.FileInfo{}
	root, err := v.abs(g.Dir)
	if err != nil {
		return nil, err
	}
	note := g.noteDisk()
	err = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if p == root {
			return nil
		}
		if d.IsDir() {
			if strings.HasPrefix(d.Name(), ".") {
				return fs.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		name := filepath.ToSlash(rel)
		if !d.Type().IsRegular() || !inNotebook(name) {
			return nil
		}
		if WindowsShortcut(name) && g.ID != "" && !slices.ContainsFunc(g.Files, func(f File) bool { return g.name(f) == name }) {
			return nil // never synced (see checkShortcuts); it stays where it is
		}
		switch name {
		case note:
			name = NoteMD
		case NoteMD:
			return nil // until a scan gives it a name of its own (see tidyNote)
		}
		fi, err := d.Info()
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		out[name] = fi
		return nil
	})
	return out, err
}

// scanned is one notebook folder as Rescan finds it.
type scanned struct {
	files map[string]string // hashes by name; a file too fresh to read is not here
	sizes map[string]int64
	on    map[string]bool // every file there, the fresh ones too
	fresh bool            // some file was too fresh
}

// readNotebook hashes the files in g's folder, using and filling the scan's cache.
func (v *Vault) readNotebook(g *Group, now time.Time, seen map[string]cached) (scanned, error) {
	s := scanned{files: map[string]string{}, sizes: map[string]int64{}, on: map[string]bool{}}
	infos, err := v.filesOnDisk(g)
	if err != nil {
		return s, err
	}
	for name, fi := range infos {
		s.on[name] = true
		if d := now.Sub(fi.ModTime()); d >= 0 && d < Settle {
			s.fresh = true
			continue
		}
		rel := g.onDisk(g.Dir + "/" + name)
		c, hit := v.seen[rel]
		if !hit || !same(c.fi, fi) {
			h, err := hashFile(filepath.Join(v.root, filepath.FromSlash(rel)))
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			if err != nil {
				return s, err
			}
			c = cached{fi, h}
		}
		seen[rel] = c
		s.files[name], s.sizes[name] = c.hash, c.fi.Size()
	}
	return s, nil
}

// scanNotebooks is Rescan's part for notebooks. dirs are the notebook folders
// on disk, loose those holding a file that already has a record of its own
// (from before notebooks were groups): they are left alone and listed by
// LooseNotebooks. It saves what changed.
func (v *Vault) scanNotebooks(groups []Group, dirs map[string]bool, loose map[string]bool, inCommit map[string]bool, now time.Time, seen map[string]cached) (changes []Change, pending bool, err error) {
	found := map[string]scanned{}
	for dir := range dirs {
		if loose[dir] {
			continue
		}
		g := &Group{Dir: dir}
		for i := range groups {
			if groups[i].Dir == dir {
				g = &groups[i]
			}
		}
		if !inCommit[dir] && g.ID != "" { // one with no record may be a renamed one, matched below
			wait, err := v.tidyNote(g)
			if err != nil {
				return nil, false, err
			}
			pending = pending || wait
		}
		s, err := v.readNotebook(g, now, seen)
		if err != nil {
			return nil, false, err
		}
		found[dir] = s
		pending = pending || s.fresh
	}
	owned := map[string]bool{}
	var lost []*Group // not in their folder any more
	for i := range groups {
		g := &groups[i]
		if g.Dir == "" {
			continue
		}
		s, ok := found[g.Dir]
		if loose[g.Dir] || inCommit[g.Dir] {
			owned[g.Dir] = true
			continue
		}
		if !ok {
			lost = append(lost, g)
			continue
		}
		gone, fresh, err := v.deletedPages(g, g.Dir, s, now)
		if err != nil {
			return nil, false, err
		}
		pending = pending || fresh
		lookalike := func() (bool, error) { // whether it is clearly another notebook
			for j := range groups {
				if h := &groups[j]; h.ID != g.ID && h.Dir != "" {
					gone, _, err := v.deletedPages(h, g.Dir, s, now)
					if err != nil {
						return false, err
					}
					if same, err := v.alike(h, g.Dir, s, gone); err != nil || same {
						return same, err
					}
				}
			}
			return false, nil
		}
		other := false
		same := true
		if len(s.files) > 0 && !s.fresh && !fresh {
			if same, err = v.alike(g, g.Dir, s, gone); err != nil {
				return nil, false, err
			}
		}
		if !same {
			if other = !v.holds(g, s, gone); !other {
				if other, err = lookalike(); err != nil {
					return nil, false, err
				}
			}
		}
		if other {
			lost = append(lost, g) // another notebook has taken its name
			continue
		}
		owned[g.Dir] = true
		was := g.noteVersion()
		if update(g, s, gone) {
			if err := v.noteScanned(g, was); err != nil {
				return nil, false, err
			}
			if err := v.save(g); err != nil {
				return nil, false, err
			}
			changes = append(changes, Change{Modified, g.ID})
		}
	}

	// A renamed or moved folder keeps its group, if it can be no other.
	type pair struct {
		g   *Group
		dir string
	}
	goneIn := map[pair]map[string]string{}
	matches := map[string][]*Group{} // folder without a group -> the lost groups it could be
	taken := map[*Group][]string{}
	var free []string
	for dir, s := range found {
		if owned[dir] || inCommit[dir] {
			continue
		}
		if s.fresh {
			continue // half copied, perhaps: decide when it is still
		}
		free = append(free, dir)
		for _, g := range lost {
			gone, fresh, err := v.deletedPages(g, dir, s, now)
			if err != nil {
				return nil, false, err
			}
			pending = pending || fresh
			same, err := v.alike(g, dir, s, gone)
			if err != nil {
				return nil, false, err
			}
			if same {
				goneIn[pair{g, dir}] = gone
				matches[dir] = append(matches[dir], g)
				taken[g] = append(taken[g], dir)
			}
		}
	}
	sort.Strings(free)
	// Two records must never point at one folder, not even for a moment (a crash
	// could keep it so): a group moves only to a folder no record names. B renamed
	// to C and A to B take two rounds. Two that swapped names wait, as missing.
	claimed := map[string]bool{}
	for i := range groups {
		claimed[groups[i].Dir] = true
	}
	for again := true; again; {
		again = false
		for _, dir := range free {
			if m := matches[dir]; len(m) == 1 && len(taken[m[0]]) == 1 && !owned[dir] && !claimed[dir] {
				g := m[0]
				old, was, named := g.Dir, g.noteVersion(), g.noteDisk()
				g.setDir(dir)
				wait, err := v.noteFollows(g, named)
				if err != nil {
					return nil, false, err
				}
				if wait { // the app has it: as it was, until a scan finds it closed
					g.setDir(old)
					pending, owned[dir] = true, true
					continue
				}
				delete(claimed, old)
				s, err := v.readNotebook(g, now, seen) // the Markdown's name is known only now
				if err != nil {
					return nil, false, err
				}
				pending = pending || s.fresh
				update(g, s, goneIn[pair{g, dir}])
				if err := v.noteScanned(g, was); err != nil {
					return nil, false, err
				}
				if err := v.save(g); err != nil {
					return nil, false, err
				}
				changes = append(changes, Change{Moved, g.ID})
				owned[dir], claimed[dir], again = true, true, true
			}
		}
	}
	for _, dir := range free {
		if owned[dir] || claimed[dir] {
			continue
		}
		g := Group{ID: newID(), Dir: dir, Files: []File{}}
		pages := false
		for name := range found[dir].files {
			pages = pages || isPage(name)
		}
		update(&g, found[dir], nil)
		if !pages {
			continue // nothing in it yet
		}
		if v.checkNotebook(Group{}, g) != nil {
			loose[dir] = true // two names that differ only in case, for example
			continue
		}
		pending = pending || v.stranger(&g) // the next scan sees to it
		if err := v.noteScanned(&g, ""); err != nil {
			return nil, false, err
		}
		if err := v.save(&g); err != nil {
			return nil, false, err
		}
		changes = append(changes, Change{Added, g.ID})
	}
	return changes, pending, nil
}

// holds reports whether a folder has any page the group's record names, the
// deleted ones included.
func (v *Vault) holds(g *Group, s scanned, gone map[string]string) bool {
	if len(gone) > 0 || len(g.Files) == 0 {
		return true // the second: it has nothing that could be missing
	}
	for _, f := range g.Gone {
		if p, err := v.abs(g.Dir + "/" + deletedDir + "/" + g.name(f)); err == nil {
			if _, err := os.Lstat(p); err == nil {
				return true
			}
		}
	}
	for _, f := range g.Files {
		if _, ok := s.files[g.name(f)]; ok && isPage(f.Path) {
			return true
		}
	}
	return false
}

// alike reports whether a folder is clearly the notebook g: more than half of
// g's pages are in it under their names with the content they had, perhaps with
// more added since (written on and renamed before any scan), or deleted.
func (v *Vault) alike(g *Group, dir string, s scanned, gone map[string]string) (bool, error) {
	pages, same := 0, 0
	for _, f := range g.Files {
		name := g.name(f)
		if !isPage(name) {
			continue
		}
		pages++
		if s.files[name] == f.Version && s.sizes[name] >= trivialLog || gone[name] != "" {
			same++
		} else if h, there := s.files[name]; there && h != f.Version && s.sizes[name] > trivialLog {
			p, err := v.abs(dir + "/" + name)
			if err != nil {
				return false, err
			}
			_, start, err := grewFrom(p, f.Version)
			if err != nil && !errors.Is(err, fs.ErrNotExist) {
				return false, err
			}
			if start >= trivialLog {
				same++
			}
		}
	}
	return same*2 > pages, nil
}

// update makes the record match what was found: content that changed and files
// that are new, pages deleted (gone) and pages brought back. Any other file that is
// not there stays in the record (see Missing).
func update(g *Group, s scanned, gone map[string]string) bool {
	changed := len(gone) > 0
	live := g.Files
	g.Files = make([]File, 0, len(live))
	for _, f := range live {
		if h := gone[g.name(f)]; h != "" {
			g.Gone = append(g.Gone, File{f.Path, h})
		} else {
			g.Files = append(g.Files, f)
		}
	}
	g.Gone = slices.DeleteFunc(g.Gone, func(f File) bool { // its file is back: added below
		_, back := s.files[g.name(f)]
		return back
	})
	sortFiles(g.Gone)
	have := map[string]bool{}
	for i := range g.Files {
		name := g.name(g.Files[i])
		have[name] = true
		if h, ok := s.files[name]; ok && h != g.Files[i].Version {
			g.Files[i].Version, changed = h, true
		}
	}
	for name, h := range s.files {
		if !have[name] {
			g.Files, changed = append(g.Files, File{g.Dir + "/" + name, h}), true
		}
	}
	sortFiles(g.Files)
	return changed
}

// LooseNotebooks lists the notebook folders the last Rescan left ungrouped,
// because a file in them already has a record of its own or has a name that
// cannot sync.
func (v *Vault) LooseNotebooks() []string {
	v.mu.Lock()
	defer v.mu.Unlock()
	return append([]string(nil), v.loose...)
}

// verifyNotebook is verify for a notebook: its files on disk are exactly the record's.
func (v *Vault) verifyNotebook(g Group) error {
	disk, err := v.filesOnDisk(&g)
	if err != nil {
		return err
	}
	if len(disk) != len(g.Files) || v.stranger(&g) {
		return ErrConflict
	}
	return nil // verify compares each file's content
}

// trashNotebook moves a notebook's whole folder to fdir, if it is there.
func (v *Vault) trashNotebook(g Group, fdir string) error {
	src, err := v.abs(g.Dir)
	if err != nil {
		return err
	}
	dst := filepath.Join(fdir, path.Base(g.Dir))
	if _, err := os.Lstat(src); errors.Is(err, fs.ErrNotExist) {
		return nil // already gone, or moved by an earlier interrupted Trash
	} else if err != nil {
		return err
	}
	if _, err := os.Lstat(dst); err == nil {
		return ErrExists
	}
	return v.fsRename(src, dst)
}

// restoreNotebook moves a trashed notebook's folder back, into folder ("" for
// where it was), and returns the group as it is then. See restore.
func (v *Vault) restoreNotebook(rec trashRecord, folder string) (Group, error) {
	g := rec.Group
	dir := rec.targets(folder)[0]
	dst, err := v.abs(dir)
	if err != nil {
		return g, err
	}
	if notebookOf(dir) != "" {
		return g, ErrBadPath // not inside another notebook
	}
	if taken, err := v.nameTaken(g.ID, dir); err != nil {
		return g, err
	} else if taken && rec.Restoring == nil {
		return g, ErrExists
	}
	src := filepath.Join(v.trashPath(g.ID), "files", path.Base(g.Dir))
	_, serr := os.Lstat(src)
	if serr != nil && !errors.Is(serr, fs.ErrNotExist) {
		return g, serr
	}
	_, derr := os.Lstat(dst)
	if derr != nil && !errors.Is(derr, fs.ErrNotExist) {
		return g, derr
	}
	mark := func(d string) string { return filepath.Join(d, restoringMark) }
	switch {
	case serr == nil && derr == nil:
		return g, ErrExists
	case derr == nil: // gone from the trash: moved by an interrupted restore, or a stranger at its name
		if b, err := v.fsReadFile(mark(dst)); err != nil || string(b) != g.ID {
			return g, ErrExists
		}
	}
	if rec.Restoring == nil {
		nr := rec
		nr.Restoring = &folder
		if err := v.writeTrashRecord(g.ID, nr); err != nil {
			return g, err
		}
	}
	if serr == nil {
		err := v.mkdirs(filepath.Dir(dst))
		if err == nil {
			_, err = v.writeAtomic(mark(src), strings.NewReader(g.ID), true)
		}
		if err == nil {
			err = v.fsRename(src, dst)
		}
		if err != nil {
			if rec.Restoring == nil {
				rec.RestoringAs = nil
				v.writeTrashRecord(g.ID, rec)
			}
			return g, err
		}
	}
	g.setDir(dir)
	return g, nil
}

// unmark removes the restoring mark once the restored record is saved.
func (v *Vault) unmark(g Group) {
	if dir, err := v.abs(g.Dir); err == nil {
		v.fsRemove(filepath.Join(dir, restoringMark))
	}
}

// Versions of a notebook's files follow the same rules as a note's text (the
// same switch, limits and end), counted per file:
//
//	<root>/.ids/history/<id>/<first 32 hex digits of the sha256 of the file's name>/
//	    name                       the file's name in the notebook
//	    <unix milliseconds>.gz     a version
//
// A log only grows, so every earlier state is in the newest and ordinary
// writing makes no version. One is saved when content is replaced by something
// that does not begin with it.

func (v *Vault) fileHistory(id, name string) string {
	s := sha256.Sum256([]byte(name))
	return filepath.Join(v.historyPath(id), hex.EncodeToString(s[:16]))
}

// keepReplaced saves the file old as a version of name before next replaces it.
func (v *Vault) keepReplaced(g Group, name, old, next string, always bool) error {
	if name == "note.json" || !always && !v.historyFor(g) {
		return nil // note.json is a few fields, merged one by one
	}
	if !always {
		grown, err := startsWith(next, old)
		if err != nil || grown {
			return err
		}
	}
	dir := v.fileHistory(g.ID, name)
	vs, err := listVersions(dir)
	if err != nil {
		return err
	}
	ms := v.now().UnixMilli()
	if n := len(vs); n > 0 {
		if same, err := sameAsGz(filepath.Join(dir, vs[n-1].ID+".gz"), old); err != nil || same {
			return err // saved by an attempt that was interrupted
		}
		ms = max(ms, vs[n-1].Time.UnixMilli()+1)
	}
	if _, err := v.writeAtomic(filepath.Join(dir, "name"), strings.NewReader(name), true); err != nil {
		return err
	}
	f, err := v.fsOpen(old)
	if err != nil {
		return err
	}
	defer f.Close()
	// Through a pipe: a PDF is too large to compress in memory.
	pr, pw := io.Pipe()
	go func() {
		zw := gzip.NewWriter(pw)
		_, err := io.Copy(zw, f)
		pw.CloseWithError(errors.Join(err, zw.Close()))
	}()
	_, err = v.writeAtomic(filepath.Join(dir, versionName(ms)), pr, false)
	pr.CloseWithError(errors.Join(err, io.ErrClosedPipe))
	if err != nil {
		return err
	}
	if v.historyFor(g) && v.historyPolicy.MaxVersions > 0 {
		v.pruneDir(dir, HistoryPolicy{MaxVersions: v.historyPolicy.MaxVersions}, v.now(), false)
	}
	return nil
}

// historyDirs is where a group's versions are: its own folder, and one for each file that has any.
func (v *Vault) historyDirs(id string) ([]string, error) {
	dir := v.historyPath(id)
	out := []string{dir}
	ents, err := v.fsReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return out, nil
	}
	for _, e := range ents {
		if e.IsDir() {
			out = append(out, filepath.Join(dir, e.Name()))
		}
	}
	return out, err
}

// FileHistory lists the saved versions of one of a notebook's files, newest
// first. name is its path in the notebook.
func (v *Vault) FileHistory(id, name string) ([]Version, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if _, err := v.load(id); err != nil {
		return nil, err
	}
	vs, err := listVersions(v.fileHistory(id, name))
	for i, j := 0, len(vs)-1; i < j; i, j = i+1, j-1 {
		vs[i], vs[j] = vs[j], vs[i]
	}
	return vs, err
}

// ReadFileVersion returns one of them.
func (v *Vault) ReadFileVersion(id, name, versionID string) ([]byte, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if _, err := v.load(id); err != nil {
		return nil, err
	}
	if !versionRe.MatchString(versionID) {
		return nil, ErrNotFound
	}
	b, err := readGz(filepath.Join(v.fileHistory(id, name), versionID+".gz"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, ErrNotFound
	}
	return b, err
}

// startsWith reports whether the file p begins with all of the file start.
func startsWith(p, start string) (bool, error) {
	a, err := os.Open(p)
	if err != nil {
		return false, err
	}
	defer a.Close()
	b, err := os.Open(start)
	if err != nil {
		return false, err
	}
	defer b.Close()
	return begins(a, b)
}

// begins reports whether a's content begins with all of b's.
func begins(a, b io.Reader) (bool, error) {
	x, y := make([]byte, 64<<10), make([]byte, 64<<10)
	for {
		n, err := io.ReadFull(b, y)
		if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
			return false, err
		}
		m, aerr := io.ReadFull(a, x[:n])
		if aerr != nil && !errors.Is(aerr, io.EOF) && !errors.Is(aerr, io.ErrUnexpectedEOF) {
			return false, aerr
		}
		if m < n || !bytes.Equal(x[:n], y[:n]) {
			return false, nil
		}
		if err != nil {
			return true, nil
		}
	}
}

// sameAsGz reports whether the gzip file holds exactly the content of p.
func sameAsGz(gz, p string) (bool, error) {
	b, err := os.Open(gz)
	if err != nil {
		return false, err
	}
	defer b.Close()
	zr, err := gzip.NewReader(b)
	if err != nil {
		return false, err
	}
	a, err := os.Open(p)
	if err != nil {
		return false, err
	}
	defer a.Close()
	if ok, err := begins(a, zr); err != nil || !ok {
		return false, err
	}
	n, err := a.Read(make([]byte, 1)) // and nothing after it
	if err != nil && !errors.Is(err, io.EOF) {
		return false, err
	}
	return n == 0, nil
}

// checkIndexes makes the vault check its in-memory indexes against the
// records on disk; tests turn it on.
var checkIndexes bool

func (v *Vault) checkShapes() {
	groups, err := v.list()
	if err != nil {
		return
	}
	want := map[string]shape{}
	for _, g := range groups {
		want[g.ID] = shapeOf(g)
	}
	if !maps.Equal(want, v.shapes) {
		panic(fmt.Sprintf("vault: notes in memory %v, records say %v", v.shapes, want))
	}
}
