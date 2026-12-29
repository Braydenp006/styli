package syncdev

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/epiclabs-io/diff3"

	"styli/core/internal/syncsrv"
	"styli/core/internal/vault"
)

// maxMerges caps merge-then-push rounds for one group in one pass. Each round
// means the atrium changed again while this device was merging.
const maxMerges = 5

// mergeGroup is the engine's Merge: it makes the local group the three-way
// merge of local, remote and the base (see "Merge happens on the device" in
// DESIGN.md). base is nil if the two sides never agreed.
//
// The order matters for crashes. The files, paths and flag are saved in one
// vault.Apply first; the note's text is written last, with the device's own
// text kept as a history version. A crash before the text write finds the
// text still unmerged and merges it again. (A crash after it, before the push,
// can merge the merged text a second time: nested markers, nothing lost.)
func (e *Engine) mergeGroup(ctx context.Context, id string, base *Base, local, remote vault.Group) error {
	if local.Dir != "" || remote.Dir != "" {
		return e.mergeNotebook(ctx, id, base, local, remote)
	}
	var b vault.Group
	if base != nil {
		b = base.Group(id)
	}

	// The note's text.
	var mine, merged []byte
	var ver string
	textConflict := false
	if local.Note != nil && remote.Note != nil {
		var err error
		if mine, ver, err = e.v.ReadNote(id); err != nil {
			return err
		}
		if ver != local.Note.Version {
			return held("changed on disk; waiting for the scan to catch up")
		}
		theirs := mine
		if remote.Note.Version != local.Note.Version {
			if theirs, err = e.fetch(ctx, id, -1, remote.Note.Version); err != nil {
				return err
			}
		}
		var baseText []byte
		if base != nil {
			baseText = base.Text
		}
		switch {
		case bytes.Equal(mine, theirs):
			merged = mine
		case base != nil && bytes.Equal(mine, baseText), base == nil && bytes.Equal(markedSide(theirs), mine):
			merged = theirs // the second: this device's text is in there already, as one side
		case base != nil && bytes.Equal(theirs, baseText):
			merged = mine
		default:
			merged, textConflict = merge3(mine, baseText, theirs)
		}
	}

	// Paths, attached files and the flag.
	want := vault.Group{ID: id, Note: local.Note, History: pick(b.History, local.History, remote.History, ptrEq)}
	dir := path.Dir(firstPath(local))
	if fs := allFiles(b); len(fs) > 0 {
		dir = pick(path.Dir(fs[0].Path), dir, path.Dir(firstPath(remote)), eq)
	} else {
		dir = path.Dir(firstPath(remote)) // never agreed: the atrium's choice wins
	}
	place := func(bp, lp, rp string) string {
		return path.Join(dir, pick(path.Base(bp), path.Base(lp), path.Base(rp), eq))
	}
	// A path missing on a side takes the other side's.
	basePath := func(f *vault.File) string {
		if f == nil {
			return ""
		}
		return f.Path
	}
	switch {
	case local.Note == nil && remote.Note != nil:
		if _, err := e.fetch(ctx, id, -1, remote.Note.Version); err != nil {
			return err
		}
		want.Note = &vault.File{Path: place(basePath(b.Note), remote.Note.Path, remote.Note.Path), Version: remote.Note.Version}
	case local.Note != nil && remote.Note != nil:
		want.Note = &vault.File{Path: place(basePath(b.Note), local.Note.Path, remote.Note.Path), Version: local.Note.Version}
	case local.Note != nil:
		want.Note = &vault.File{Path: place(basePath(b.Note), local.Note.Path, local.Note.Path), Version: local.Note.Version}
	}

	// Attached files keep their place in the list for good, so the ones both sides know are compared by place. What is
	// new since is not: two devices may each have added something there. The atrium's new files come first, as it has
	// them, then this device's.
	fileConflict := false
	var extra []vault.File // this device's version of a file changed on both sides
	known := min(len(b.Files), len(local.Files), len(remote.Files))
	theirName := map[string]int{} // the atrium's names, which a name chosen here gives way to
	for i, f := range remote.Files {
		theirName[fold(path.Base(f.Path))] = i
	}
	taken := map[string]bool{}
	if want.Note != nil {
		taken[fold(want.Note.Path)] = true
	}
	add := func(p, version string) {
		// The atrium refuses a name another of its files in this note still has.
		if k, ok := theirName[fold(path.Base(p))]; taken[fold(p)] || ok && k != len(want.Files) {
			p = e.freeName(p, taken)
		}
		taken[fold(p)] = true
		want.Files = append(want.Files, vault.File{Path: p, Version: version})
	}
	for i := range known {
		bf, lf, rf := b.Files[i], local.Files[i], remote.Files[i]
		p := place(bf.Path, lf.Path, rf.Path)
		if lf.Version == rf.Version || rf.Version == bf.Version {
			add(p, lf.Version)
			continue
		}
		if _, err := e.fetch(ctx, id, i, rf.Version); err != nil {
			return err
		}
		add(p, rf.Version)
		if lf.Version != bf.Version { // changed on both sides: keep both
			fileConflict = true
			if err := e.stageLocal(id, i, lf.Version); err != nil {
				return err
			}
			extra = append(extra, vault.File{Path: e.keptName(path.Join(dir, path.Base(lf.Path)), taken), Version: lf.Version})
		}
	}
	for i := known; i < len(remote.Files); i++ {
		rf := remote.Files[i]
		if i >= len(local.Files) || local.Files[i].Version != rf.Version {
			if _, err := e.fetch(ctx, id, i, rf.Version); err != nil {
				return err
			}
		}
		add(path.Join(dir, path.Base(rf.Path)), rf.Version)
	}
	for i := known; i < len(local.Files); i++ {
		lf := local.Files[i]
		p := path.Join(dir, path.Base(lf.Path))
		if slices.ContainsFunc(want.Files[known:], func(f vault.File) bool {
			return f.Version == lf.Version && (fold(f.Path) == fold(p) || fold(unnumbered(f.Path)) == fold(p))
		}) {
			continue // the same file, already there, maybe under the name another device's merge gave it
		}
		if len(want.Files) >= len(local.Files) || local.Files[len(want.Files)].Version != lf.Version { // it changes place
			if err := e.stageLocal(id, i, lf.Version); err != nil {
				return err
			}
		}
		fileConflict = fileConflict || taken[fold(p)] // a link to that name now shows the atrium's file
		add(p, lf.Version)
	}
	for _, f := range extra {
		// Unless another device that had it too has kept it there. The finished list says so: the atrium's own may
		// hold that content in a place this merge replaces.
		if !slices.ContainsFunc(want.Files, func(w vault.File) bool { return w.Version == f.Version }) {
			add(f.Path, f.Version)
		}
	}

	want.Conflict = pick(b.Conflict, local.Conflict, remote.Conflict, eq) || textConflict || fileConflict
	if !vault.SameState(local, want) {
		if err := e.makeRoom(id, &local, want); err != nil {
			return err
		}
		if _, err := e.v.Apply(id, local.Rev, want); err != nil {
			return err
		}
		e.refresh(id)
	}
	if merged != nil && !bytes.Equal(merged, mine) {
		if _, err := e.v.WriteNoteMerged(id, merged, ver, want.Conflict); err != nil {
			return err
		}
		e.refresh(id)
	}
	return nil
}

// makeRoom renames each attached file whose name another one is about to take, as a vault never writes over a name in
// use. It is a step of its own: a stop right after it leaves nothing but a renamed file.
func (e *Engine) makeRoom(id string, local *vault.Group, want vault.Group) error {
	taken := map[string]bool{}
	for _, f := range slices.Concat(local.Files, want.Files) {
		taken[fold(f.Path)] = true
	}
	next := *local
	next.Files = slices.Clone(local.Files)
	moved := false
	for i, f := range local.Files {
		if at := slices.IndexFunc(want.Files, func(w vault.File) bool { return fold(w.Path) == fold(f.Path) }); at < 0 || at == i {
			continue
		}
		next.Files[i].Path = e.freeName(f.Path, taken)
		taken[fold(next.Files[i].Path)] = true
		moved = true
	}
	if !moved {
		return nil
	}
	g, err := e.v.Apply(id, local.Rev, next)
	if err != nil {
		return err
	}
	*local = g
	return nil
}

// fetch downloads one file of the atrium's group and returns its content.
func (e *Engine) fetch(ctx context.Context, id string, index int, version string) ([]byte, error) {
	if err := e.download(ctx, id, index, version); err != nil {
		return nil, err
	}
	// Through the engine's own download, so a dropped reply hits it too; the
	// vault checked the hash when it staged the file.
	return os.ReadFile(filepath.Join(e.v.Root(), ".ids", "sync", "blobs", version))
}

// stageLocal copies a local attached file into the staging area, so the
// device's version can be written back under a second name.
func (e *Engine) stageLocal(id string, index int, version string) error {
	f, _, err := e.v.OpenFile(id, index)
	if err != nil {
		return err
	}
	defer f.Close()
	return e.v.StageBlob(version, f, syncsrv.MaxBlob)
}

// keptName turns "dir/Name.png" into "dir/Name (device name).png", numbered if
// that is taken in the group or on disk.
func (e *Engine) keptName(p string, taken map[string]bool) string {
	dev := strings.NewReplacer("/", "-", "\\", "-").Replace(e.DeviceName)
	if dev == "" {
		dev = "this device"
	}
	ext := path.Ext(p)
	stem := strings.TrimSuffix(p, ext)
	cand := fmt.Sprintf("%s (%s)%s", stem, dev, ext)
	for n := 2; taken[fold(cand)] || exists(e.v.Root(), cand); n++ {
		cand = fmt.Sprintf("%s (%s %d)%s", stem, dev, n, ext)
	}
	return cand
}

// freeName turns "dir/Name.png" into "dir/Name 2.png", or the next number not taken in the group or on disk.
func (e *Engine) freeName(p string, taken map[string]bool) string {
	for n := 2; ; n++ {
		if c := numbered(p, n); !taken[fold(c)] && !exists(e.v.Root(), c) {
			return c
		}
	}
}

// unnumbered is p without the number freeName adds.
func unnumbered(p string) string {
	ext := path.Ext(p)
	return trailingNumber.ReplaceAllString(strings.TrimSuffix(p, ext), "") + ext
}

var trailingNumber = regexp.MustCompile(` [0-9]+$`)

// merge3 is a line-based three-way merge. Lines both sides changed in
// different ways are written between conflict markers, this device's first.
func merge3(mine, base, theirs []byte) ([]byte, bool) {
	var out []string
	conflict := false
	for _, r := range diff3.Diff3MergeWithOptions(lines(mine), lines(base), lines(theirs), myers) {
		if r.Conflict == nil {
			out = append(out, r.Ok...)
			continue
		}
		conflict = true
		out = append(out, "<<<<<<< this device")
		out = append(out, r.Conflict.A...)
		out = append(out, "=======")
		out = append(out, r.Conflict.B...)
		out = append(out, ">>>>>>> atrium")
	}
	s := strings.Join(out, "\n")
	if len(out) > 0 && bytes.HasSuffix(mine, []byte("\n")) {
		s += "\n"
	}
	return []byte(s), conflict
}

// markedSide is a text merge3 left markers in, with only the device's side of
// each clash kept.
func markedSide(text []byte) []byte {
	var out []string
	skip := false
	for _, l := range lines(text) {
		switch l {
		case "<<<<<<< this device":
		case "=======":
			skip = true
		case ">>>>>>> atrium":
			skip = false
		default:
			if !skip {
				out = append(out, l)
			}
		}
	}
	s := strings.Join(out, "\n")
	if bytes.HasSuffix(text, []byte("\n")) {
		s += "\n"
	}
	return []byte(s)
}

// lines splits text into lines without the final newline's empty last line.
func lines(b []byte) []string {
	s := strings.TrimSuffix(string(b), "\n")
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

// pick is a three-way choice of one field: a side that changed it wins, and
// if both changed it differently the atrium's (remote) value wins.
func pick[T any](base, local, remote T, same func(a, b T) bool) T {
	switch {
	case same(local, remote):
		return local
	case same(local, base):
		return remote
	case same(remote, base):
		return local
	}
	return remote
}

func eq[T comparable](a, b T) bool { return a == b }

func ptrEq(a, b *bool) bool { return (a == nil) == (b == nil) && (a == nil || *a == *b) }

// myers is the merge's diff: the library's default (a longest common subsequence) grows with the square of the note's
// length and more on repeated lines; an 8000-line note took seconds, against milliseconds this way.
var myers = diff3.MergeOptions{Algorithm: diff3.DiffAlgorithmMyers, ExcludeFalseConflicts: true}
