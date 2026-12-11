package vault

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// A notebook's Markdown is one of its files. Records, sync, merges and journals
// always call it note.md; on disk it has the folder's name (Algebra.ink/Algebra.md).
// So renaming the folder changes nothing that syncs: only the file's name on
// disk follows. If the notebook has another file of that name, the note is
// note.md on disk too, so no two files ever share a place.

// NoteMD is the name of a notebook's Markdown in its record.
const NoteMD = "note.md"

// stemMD is the name the Markdown of the notebook folder dir has on disk.
func stemMD(dir string) string {
	base := path.Base(dir)
	return base[:len(base)-len(inkExt)] + ".md"
}

// noteDisk is the name of g's Markdown on disk, whether or not it has one.
func (g *Group) noteDisk() string {
	want := stemMD(g.Dir)
	for _, f := range g.Files {
		if n := g.name(f); n != NoteMD && strings.EqualFold(n, want) {
			return NoteMD
		}
	}
	return want
}

// onDisk is where a file of g is in the vault, given its path in the record.
func (g *Group) onDisk(p string) string {
	if g.Dir != "" && p == g.Dir+"/"+NoteMD {
		return g.Dir + "/" + g.noteDisk()
	}
	return p
}

// absOf is abs for a file of g.
func (v *Vault) absOf(g *Group, p string) (string, error) { return v.abs(g.onDisk(p)) }

func (g *Group) noteVersion() string {
	if g.Dir == "" {
		return ""
	}
	return g.byName()[NoteMD].Version
}

// renameIn renames a file in a folder, over nothing. One that is not there was
// renamed before an interruption.
func renameIn(dir, from, to string) error {
	if from == to {
		return nil
	}
	src, dst := filepath.Join(dir, from), filepath.Join(dir, to)
	si, err := os.Lstat(src)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if di, err := os.Lstat(dst); err == nil && !os.SameFile(si, di) { // the same file: only the case changes
		return ErrConflict
	} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return os.Rename(src, dst)
}

// stepAside gives a file in a folder a free name ("Algebra 2.md"), if it is there.
func stepAside(dir, name string) error {
	if _, err := os.Lstat(filepath.Join(dir, name)); errors.Is(err, fs.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	ext := path.Ext(name)
	for n := 2; ; n++ {
		to := fmt.Sprintf("%s %d%s", strings.TrimSuffix(name, ext), n, ext)
		if _, err := os.Lstat(filepath.Join(dir, to)); errors.Is(err, fs.ErrNotExist) {
			return renameIn(dir, name, to)
		} else if err != nil {
			return err
		}
	}
}

// tidyNote deals with a file that is really called note.md in the notebook g's
// folder while its Markdown should have the folder's name: from an older build,
// it is the Markdown; beside the Markdown, it is another file, which needs a
// name of its own. wait is true if the app has the notebook.
func (v *Vault) tidyNote(g *Group) (wait bool, err error) {
	want := g.noteDisk()
	if want == NoteMD {
		return false, nil
	}
	dir, err := v.abs(g.Dir)
	if err != nil {
		return false, err
	}
	ni, err := os.Lstat(filepath.Join(dir, NoteMD))
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil || !ni.Mode().IsRegular() {
		return false, err
	}
	wi, err := os.Lstat(filepath.Join(dir, want))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return false, err
	}
	there := err == nil
	if there && os.SameFile(ni, wi) {
		return false, nil // a file system that ignores case
	}
	release, err := v.take(g.Dir, "")
	if err != nil {
		return true, nil
	}
	defer release()
	if there {
		return false, stepAside(dir, NoteMD)
	}
	return false, renameIn(dir, NoteMD, want)
}

// noteFollows renames the Markdown in the folder of g, which had another name
// when g's Markdown was called old. Another file in its place steps aside. wait
// is true if the app has the notebook: then nothing is done.
func (v *Vault) noteFollows(g *Group, old string) (wait bool, err error) {
	want := g.noteDisk()
	if g.noteVersion() == "" || old == want {
		return false, nil
	}
	dir, err := v.abs(g.Dir)
	if err != nil {
		return false, err
	}
	oi, err := os.Lstat(filepath.Join(dir, old))
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil // it followed already, or is missing
	}
	if err != nil || !oi.Mode().IsRegular() {
		return false, err
	}
	release, err := v.take(g.Dir, "")
	if err != nil {
		return true, nil
	}
	defer release()
	if wi, err := os.Lstat(filepath.Join(dir, want)); err == nil && !os.SameFile(oi, wi) {
		if err := stepAside(dir, want); err != nil {
			return false, err
		}
	}
	return false, renameIn(dir, old, want)
}

// noteScanned saves the Markdown's new text as a version when a scan found it
// changed from was, and corrects the record to what was read.
func (v *Vault) noteScanned(g *Group, was string) error {
	ver := g.noteVersion()
	if ver == "" || ver == was {
		return nil
	}
	p, err := v.absOf(g, g.Dir+"/"+NoteMD)
	if err != nil {
		return err
	}
	b, err := v.readCapped(p)
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, ErrTooLarge) {
		return nil
	}
	if err != nil {
		return err
	}
	for i := range g.Files {
		if g.name(g.Files[i]) == NoteMD {
			g.Files[i].Version = hashBytes(b)
		}
	}
	return v.snapshot(*g, b, nil, false)
}

// keepNote keeps the Markdown's old text in the note's history before the blob
// next replaces it (see snapshot). Notes of both kinds keep their text there.
func (v *Vault) keepNote(g Group, old, next string, always bool) error {
	text, err := v.readCapped(next)
	if err != nil {
		return err
	}
	var seed *historySeed
	if fi, err := os.Stat(old); err == nil {
		was, err := v.readCapped(old)
		if err != nil {
			return err
		}
		seed = &historySeed{was, fi.ModTime()}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if always {
		on := true
		g.History = &on
	}
	return v.snapshot(g, text, seed, always)
}

// NotebookNote returns a notebook's Markdown and its version, as they are on
// disk. ErrNoNote means it has none.
func (v *Vault) NotebookNote(id string) ([]byte, string, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	g, err := v.load(id)
	if err != nil {
		return nil, "", err
	}
	return v.notebookNote(&g)
}

func (v *Vault) notebookNote(g *Group) ([]byte, string, error) {
	if g.noteVersion() == "" {
		return nil, "", ErrNoNote
	}
	p, err := v.absOf(g, g.Dir+"/"+NoteMD)
	if err != nil {
		return nil, "", err
	}
	b, err := v.readCapped(p)
	if err != nil {
		return nil, "", err
	}
	return b, hashBytes(b), nil
}

// WriteNotebookNote replaces a notebook's Markdown, or makes it if base is "".
// base is the version the caller last read: if it is another now, on disk or in
// the record, it is ErrConflict. A file already in a new note's place is
// ErrExists, and a notebook the app has open ErrInUse. Nothing is written then.
func (v *Vault) WriteNotebookNote(id string, content []byte, base string) (string, error) {
	return v.writeNotebookFile(id, NoteMD, content, base, false, nil)
}

// WriteNotebookNoteKeeping is WriteNotebookNote, with the text it replaces kept
// as a version even when history is off. So is also, if it is not nil: a text
// that was not chosen.
func (v *Vault) WriteNotebookNoteKeeping(id string, content []byte, base string, also []byte) (string, error) {
	return v.writeNotebookFile(id, NoteMD, content, base, true, also)
}

// PutNotebookFile is WriteNotebookNote for a file beside the Markdown, by its
// name in the notebook. It is not for pages.
func (v *Vault) PutNotebookFile(id, name string, content []byte, base string) (string, error) {
	if !inNotebook(name) || Deletable(name) || name == NoteMD || name == "note.json" {
		return "", ErrBadPath
	}
	return v.writeNotebookFile(id, name, content, base, false, nil)
}

func (v *Vault) writeNotebookFile(id, name string, content []byte, base string, keep bool, also []byte) (string, error) {
	if int64(len(content)) > MaxNoteSize {
		return "", ErrTooLarge
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if err := v.finishPending(id); err != nil {
		return "", err
	}
	g, err := v.load(id)
	if err != nil {
		return "", err
	}
	if g.Dir == "" {
		return "", ErrBadGroup
	}
	if g.byName()[name].Version != base {
		return "", ErrConflict
	}
	if base != "" { // also when the content is the same, and apply has nothing to do
		p, err := v.absOf(&g, g.Dir+"/"+name)
		if err != nil {
			return "", err
		}
		if h, err := hashFile(p); errors.Is(err, fs.ErrNotExist) {
			return "", ErrMissingFile
		} else if err != nil {
			return "", err
		} else if h != base {
			return "", ErrConflict
		}
	}
	if also != nil {
		hg, on := g, true
		hg.History = &on
		if err := v.snapshot(hg, also, nil, true); err != nil {
			return "", err
		}
	}
	ver := hashBytes(content)
	if ver == base {
		return ver, nil
	}
	want := g
	want.Files = []File{{g.Dir + "/" + name, ver}}
	for _, f := range g.Files {
		if g.name(f) != name {
			want.Files = append(want.Files, f)
		}
	}
	sortFiles(want.Files)
	if err := v.StageBlob(ver, bytes.NewReader(content), int64(len(content))); err != nil {
		return "", err
	}
	if _, err := v.apply(id, g.Rev, want, keep); err != nil {
		return "", err
	}
	if keep {
		v.seal(id)
	}
	return ver, nil
}

// marked reports whether a merge's conflict markers are left in the Markdown.
// One that cannot be read may have some.
func (v *Vault) marked(g *Group) bool {
	if g.noteVersion() == "" {
		return false
	}
	b, _, err := v.notebookNote(g)
	if err != nil {
		return !errors.Is(err, fs.ErrNotExist) // a missing one would keep the flag for ever
	}
	return Marked(b)
}

// Marked reports whether a text has a merge's conflict markers in it.
func Marked(text []byte) bool {
	marks := []string{"<<<<<<< this device", "=======", ">>>>>>> atrium"}
	at := 0
	for _, l := range strings.Split(string(text), "\n") {
		if l == marks[at] {
			if at++; at == len(marks) {
				return true
			}
		}
	}
	return false
}

// stranger reports whether a file really called note.md lies in g's folder
// beside its Markdown: no scan has given it a name of its own yet.
func (v *Vault) stranger(g *Group) bool {
	want := g.noteDisk()
	if want == NoteMD {
		return false
	}
	dir, err := v.abs(g.Dir)
	if err != nil {
		return false
	}
	ni, err := os.Lstat(filepath.Join(dir, NoteMD))
	if err != nil {
		return false
	}
	wi, err := os.Lstat(filepath.Join(dir, want))
	return err != nil || !os.SameFile(ni, wi)
}
