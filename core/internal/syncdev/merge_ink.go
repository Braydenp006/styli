package syncdev

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"styli/core/internal/notecards"

	"styli/core/internal/ink"
	"styli/core/internal/syncsrv"
	"styli/core/internal/vault"
)

// noteJSON is the file that holds what belongs to the notebook (its title, ...).
const noteJSON = "note.json"

// inkSide is one side of a notebook's merge: what it has of each file, by name.
type inkSide struct {
	live, gone map[string]string // name -> version
	at         map[string]int    // where a live one is in the group's files
}

func inkSideOf(g vault.Group) inkSide {
	s := inkSide{map[string]string{}, map[string]string{}, map[string]int{}}
	for i, f := range g.Files {
		s.live[g.Name(f)], s.at[g.Name(f)] = f.Version, i
	}
	for _, f := range g.Gone {
		s.gone[g.Name(f)] = f.Version
	}
	return s
}

// fileState is what one side has of one file. The zero one is nothing at all.
type fileState struct {
	ver  string
	gone bool
}

func (s inkSide) state(name string) fileState {
	if v, ok := s.live[name]; ok {
		return fileState{v, false}
	}
	v, ok := s.gone[name]
	return fileState{v, ok}
}

// inkMerge is the work of merging one notebook.
type inkMerge struct {
	e          *Engine
	ctx        context.Context
	g          vault.Group // the one here
	base       *Base       // nil if the sides never agreed
	b, l, r    inkSide     // base, this device, the atrium
	live, gone map[string]string
	contested  bool // something was kept twice, for a person to settle
}

// mergeNotebook makes the local notebook the merge of local, remote and the
// base, file by file (see "Ink and annotation logs" in DESIGN.md). It is all one
// commit, so a crash leaves the notebook as it was or merged. Merging it again,
// because it was not pushed yet, comes to the same: a log that is the start of
// the other's adds nothing, and a conflict copy is named by its content.
func (e *Engine) mergeNotebook(ctx context.Context, id string, base *Base, local, remote vault.Group) error {
	if local.Dir == "" || remote.Dir == "" {
		return held("a notebook here and a note on the atrium have the same ID")
	}
	var b vault.Group
	dir := remote.Dir
	if base != nil {
		b = base.Group(id)
		dir = path.Join(pick(path.Dir(b.Dir), path.Dir(local.Dir), path.Dir(remote.Dir), eq),
			pick(path.Base(b.Dir), path.Base(local.Dir), path.Base(remote.Dir), eq))
	}
	m := &inkMerge{e: e, ctx: ctx, g: local, base: base, b: inkSideOf(b), l: inkSideOf(local), r: inkSideOf(remote),
		live: map[string]string{}, gone: map[string]string{}}
	names := map[string]bool{}
	for _, s := range []inkSide{m.l, m.r} {
		for _, has := range []map[string]string{s.live, s.gone} {
			for name := range has {
				names[name] = true
			}
		}
	}
	for _, name := range slices.Sorted(maps.Keys(names)) {
		if err := m.file(name); err != nil {
			return err
		}
	}

	want := vault.Group{ID: id, Dir: dir, Files: []vault.File{}, History: pick(b.History, local.History, remote.History, ptrEq)}
	for _, name := range slices.Sorted(maps.Keys(m.live)) {
		want.Files = append(want.Files, vault.File{Path: dir + "/" + name, Version: m.live[name]})
	}
	for _, name := range slices.Sorted(maps.Keys(m.gone)) {
		if _, ok := m.live[name]; !ok { // a copy settled before may be live again
			want.Gone = append(want.Gone, vault.File{Path: dir + "/" + name, Version: m.gone[name]})
		}
	}
	want.Conflict = pick(b.Conflict, local.Conflict, remote.Conflict, eq) || m.contested || want.Contested()
	if vault.SameState(local, want) {
		return nil
	}
	if _, err := e.v.ApplyKeeping(id, local.Rev, want); err != nil {
		return err
	}
	e.refresh(id)
	return nil
}

// file decides what becomes of one file.
func (m *inkMerge) file(name string) error {
	b, l, r := m.b.state(name), m.l.state(name), m.r.state(name)
	none := fileState{}
	switch {
	case l == r, r == none, l != none && r == b:
		return m.take(name, l)
	case l == none, l == b:
		return m.take(name, r)
	case l.gone && r.gone:
		return m.take(name, r) // each device keeps its own log in .deleted
	case l.gone || r.gone:
		return m.deletedAndChanged(name, b, l, r)
	case name == noteJSON:
		return m.fields(name)
	case name == vault.NoteMD:
		return m.text(name, b, l, r)
	case name == notecards.NotebookFile:
		return m.cards(name, b, l, r)
	case vault.Deletable(name) && name != vault.Cover:
		return m.page(name, b, l, r)
	}
	return m.both(name, l, r)
}

// take makes the result's file this state, which one of the sides has.
func (m *inkMerge) take(name string, s fileState) error {
	if s.gone {
		m.gone[name] = s.ver
		return nil
	}
	m.live[name] = s.ver
	if m.l.live[name] == s.ver {
		return nil
	}
	return m.e.download(m.ctx, m.g.ID, m.r.at[name], s.ver)
}

// page merges a page's log changed on both sides. If that cannot be, the page
// shows the atrium's and this device's is kept beside it.
func (m *inkMerge) page(name string, b, l, r fileState) error {
	mine, err := m.mine(name)
	if err != nil {
		return err
	}
	theirs, err := m.theirs(name)
	if err != nil {
		return err
	}
	if _, ok := startOf(theirs, l.ver); ok {
		return m.take(name, r) // the atrium's is this one with more added
	}
	if _, ok := startOf(mine, r.ver); ok {
		return m.take(name, l)
	}
	if was, ok := startOf(mine, b.ver); ok {
		if merged, why := ink.Merge(was, theirs, mine); why == "" {
			return m.stage(name, merged)
		}
	}
	return m.both(name, l, r)
}

// both keeps the atrium's file under its name, and this device's beside it.
func (m *inkMerge) both(name string, l, r fileState) error {
	if err := m.take(name, r); err != nil {
		return err
	}
	m.contested = true
	copyName := conflictName(name, l.ver)
	if !vault.Deletable(name) { // a picture or the PDF
		ext := path.Ext(name)
		copyName = fmt.Sprintf("%s-conflict-%s%s", strings.TrimSuffix(name, ext), l.ver[:16], ext)
	}
	f, err := m.open(name)
	if err != nil {
		return err
	}
	defer f.Close()
	return m.keep(copyName, l.ver, f)
}

// deletedAndChanged handles a page deleted on one side and changed on the
// other: it stays, and the log that was deleted is kept as a conflict copy.
func (m *inkMerge) deletedAndChanged(name string, b, l, r fileState) error {
	stays, deleted := l, r
	log, err := []byte(nil), error(nil)
	if l.gone {
		stays, deleted = r, l
		if log, err = m.theirs(name); err != nil {
			return err
		}
	} else if log, err = m.mine(name); err != nil {
		return err
	}
	if err := m.take(name, stays); err != nil {
		return err
	}
	m.contested = true
	// The log that was deleted, if this device has it in .deleted. The
	// atrium does not give one out, but this page may begin with it, or with what
	// both had. If there is nothing better, the copy is the page as it stays: it
	// says that there is something to settle.
	was := m.aside(name, deleted.ver)
	if was == nil {
		was = log
		for _, ver := range []string{deleted.ver, b.ver} {
			if start, ok := startOf(log, ver); ok {
				was = start
				break
			}
		}
	}
	h := hash(was)
	return m.keep(conflictName("deleted-"+name, h), h, bytes.NewReader(was))
}

// conflictName names the copy of a page kept in a conflict. The content is in
// the name, so the same copy is never kept twice.
func conflictName(page, ver string) string {
	return vault.ConflictPrefix + strings.TrimSuffix(page, ".stylog") + "-" + ver[:16] + ".stylog"
}

// keep adds a conflict copy to the result.
func (m *inkMerge) keep(name, ver string, content io.Reader) error {
	if _, set := m.live[name]; set && strings.HasPrefix(name, vault.ConflictPrefix) {
		return nil // kept already; if it was written on since, that stays
	}
	m.live[name] = ver
	if m.l.live[name] == ver {
		return nil
	}
	return m.e.v.StageBlob(ver, content, syncsrv.MaxBlob)
}

func (m *inkMerge) stage(name string, content []byte) error {
	return m.keep(name, hash(content), bytes.NewReader(content))
}

// aside is this device's log of a page it deleted, if it is still there.
func (m *inkMerge) aside(name, ver string) []byte {
	in := filepath.Join(m.e.v.Root(), filepath.FromSlash(m.g.Dir), ".deleted")
	logs := []string{name}
	ents, _ := os.ReadDir(in)
	for _, d := range ents { // a cover, or a page another log has taken the name of
		if strings.HasPrefix(d.Name(), strings.TrimSuffix(name, ".stylog")) {
			logs = append(logs, d.Name())
		}
	}
	for _, n := range logs {
		p := filepath.Join(in, n)
		if fi, err := os.Lstat(p); err != nil || !fi.Mode().IsRegular() {
			continue
		}
		if b, err := os.ReadFile(p); err == nil && hash(b) == ver {
			return b
		}
	}
	return nil
}

// open opens this device's file, for reading the version its record has.
func (m *inkMerge) open(name string) (*os.File, error) {
	f, _, err := m.e.v.OpenFile(m.g.ID, m.l.at[name])
	if errors.Is(err, vault.ErrNotFound) {
		return nil, vault.ErrMissingFile
	}
	return f, err
}

func (m *inkMerge) mine(name string) ([]byte, error) {
	f, err := m.open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(f)
	if err == nil && hash(b) != m.l.live[name] {
		return nil, held("changed on disk; waiting for the scan to catch up")
	}
	return b, err
}

func (m *inkMerge) theirs(name string) ([]byte, error) {
	return m.e.fetch(m.ctx, m.g.ID, m.r.at[name], m.r.live[name])
}

// fields merges note.json field by field: a side that changed one wins, the
// atrium if both did. One that cannot be read is kept beside the other.
func (m *inkMerge) fields(name string) error {
	mine, err := m.mine(name)
	if err != nil {
		return err
	}
	theirs, err := m.theirs(name)
	if err != nil {
		return err
	}
	l, lok := jsonFields(mine)
	r, rok := jsonFields(theirs)
	if !lok || !rok {
		return m.both(name, m.l.state(name), m.r.state(name))
	}
	var b map[string]string
	if m.base != nil {
		b, _ = jsonFields(m.base.Text)
	}
	out := map[string]string{}
	for _, side := range []map[string]string{l, r} {
		for k := range side {
			if v := pick(b[k], l[k], r[k], eq); v != "" { // "" is a field that is not there
				out[k] = v
			}
		}
	}
	switch {
	case maps.Equal(out, r):
		return m.take(name, m.r.state(name))
	case maps.Equal(out, l):
		return m.take(name, m.l.state(name))
	}
	raw := map[string]json.RawMessage{}
	for k, v := range out {
		raw[k] = json.RawMessage(v)
	}
	text, err := json.Marshal(raw)
	if err != nil {
		return err
	}
	return m.stage(name, text)
}

// text merges the notebook's Markdown as a note's text is merged (see
// mergeGroup). Without the text both sides had, all of both is kept, marked.
func (m *inkMerge) text(name string, b, l, r fileState) error {
	mine, err := m.mine(name)
	if err != nil {
		return err
	}
	theirs, err := m.theirs(name)
	if err != nil {
		return err
	}
	if max(len(mine), len(theirs)) > int(vault.MaxNoteSize) {
		return m.both(name, l, r)
	}
	var base []byte
	if m.base != nil && hash(m.base.NoteText) == b.ver {
		base = m.base.NoteText
	} else if bytes.Equal(markedSide(theirs), mine) {
		return m.take(name, r) // this device's text is in there already, as one side
	}
	merged, clash := merge3(mine, base, theirs)
	m.contested = m.contested || clash
	return m.stage(name, merged)
}

// cards merges the notebook's cards card by card (notecards.Merge): a card
// changed on both sides is kept twice, so the note is not marked as a conflict
// for it. Without the file both sides had, every card of both is kept.
func (m *inkMerge) cards(name string, b, l, r fileState) error {
	mine, err := m.mine(name)
	if err != nil {
		return err
	}
	theirs, err := m.theirs(name)
	if err != nil {
		return err
	}
	if max(len(mine), len(theirs)) > int(vault.MaxNoteSize) {
		return m.both(name, l, r)
	}
	var base []byte
	if m.base != nil && m.base.CardsText != nil && hash(m.base.CardsText) == b.ver {
		base = m.base.CardsText
	} else if b.ver != "" && b.ver == hash(nil) {
		base = []byte{}
	}
	merged, _ := notecards.Merge(mine, base, theirs)
	return m.stage(name, merged)
}

// jsonFields is a JSON object's fields, each as compact JSON.
func jsonFields(text []byte) (map[string]string, bool) {
	var raw map[string]json.RawMessage
	if json.Unmarshal(text, &raw) != nil || raw == nil {
		return nil, false
	}
	out := map[string]string{}
	for k, v := range raw {
		var c bytes.Buffer
		if json.Compact(&c, v) != nil {
			return nil, false
		}
		out[k] = c.String()
	}
	return out, true
}

// startOf is the part of a log that is the version ver: all of it, or up to the
// end of some record. A log only grows, so this is how an older one is found.
func startOf(log []byte, ver string) ([]byte, bool) {
	h := sha256.New()
	for at := 0; at < len(log); {
		n, k := binary.Uvarint(log[at:])
		if k <= 0 || n > uint64(len(log)-at-k) {
			break // cut off
		}
		end := at + k + int(n)
		h.Write(log[at:end])
		at = end
		if hex.EncodeToString(h.Sum(nil)) == ver { // Sum leaves h as it is
			return log[:at], true
		}
	}
	return log, hash(log) == ver
}

func hash(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

// noteText is the notebook's note.json as it is here, if that is g's version: a
// merge needs the one both sides had. Without it, the atrium's fields win.
func (e *Engine) noteText(g vault.Group) []byte { return e.fileText(g, noteJSON) }

// fileText is a small file of the notebook as it is here, if that is g's version.
func (e *Engine) fileText(g vault.Group, name string) []byte {
	here, err := e.v.Get(g.ID)
	if err != nil {
		return nil
	}
	ver := ""
	for _, f := range g.Files {
		if g.Name(f) == name {
			ver = f.Version
		}
	}
	for i, f := range here.Files {
		if here.Name(f) != name {
			continue
		}
		r, _, err := e.v.OpenFile(g.ID, i)
		if err != nil {
			return nil
		}
		defer r.Close()
		if b, err := io.ReadAll(io.LimitReader(r, vault.MaxNoteSize)); err == nil && hash(b) == ver {
			return b
		}
	}
	return nil
}
