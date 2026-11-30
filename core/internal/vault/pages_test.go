package vault

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// logOf is a page log with these records, framed as the app frames them.
func logOf(records ...string) string {
	var b []byte
	for _, r := range records {
		b = append(binary.AppendUvarint(b, uint64(len(r))), r...)
	}
	return string(b)
}

var (
	logA = logOf("header of page A", "a first stroke")
	logB = logOf("header of page B", "another stroke", strings.Repeat("long ", 60))
	logC = logOf("header of page C", "a third stroke")
)

// three puts a notebook of three pages and returns its group.
func three(t *testing.T) (*nb, Group) {
	n := newNb(t)
	n.put("N.ink/page-001.stylog", logA)
	n.put("N.ink/page-002.stylog", logB)
	n.put("N.ink/page-003.stylog", logC)
	n.put("N.ink/view.json", "view")
	n.scan()
	return n, n.only()
}

func (n *nb) get(id string) Group {
	n.t.Helper()
	g, err := n.Get(id)
	if err != nil {
		n.t.Fatal(err)
	}
	return g
}

func goneNames(g Group) string {
	var out []string
	for _, f := range g.Gone {
		out = append(out, g.name(f))
	}
	return strings.Join(out, " ")
}

// is checks a group's live and deleted pages.
func (n *nb) is(id, live, gone string) Group {
	n.t.Helper()
	g := n.get(id)
	if names(g) != live || goneNames(g) != gone {
		n.t.Fatalf("live %q, deleted %q; want %q and %q", names(g), goneNames(g), live, gone)
	}
	return g
}

const (
	p1, p2, p3 = "page-001.stylog", "page-002.stylog", "page-003.stylog"
	d2         = "N.ink/.deleted/page-002.stylog"
	l2         = "N.ink/page-002.stylog"
)

func TestPageCountsAsDeletedOnlyFromDeleted(t *testing.T) {
	n, g := three(t)
	os.MkdirAll(n.p("N.ink/.deleted"), 0o755)
	n.rename(l2, d2)
	if ch := n.scan(); len(ch) != 1 || ch[0] != (Change{Modified, g.ID}) {
		t.Fatal(ch)
	}
	got := n.is(g.ID, p1+" "+p3, p2)
	if got.Gone[0] != (File{l2, hashBytes([]byte(logB))}) {
		t.Fatal(got.Gone)
	}
	if m, _ := n.Missing(); len(m) != 0 {
		t.Fatal("a deleted page is missing:", m)
	}
	if _, err := n.Verify(g.ID); err != nil {
		t.Fatal(err)
	}
	if ch := n.scan(); len(ch) != 0 {
		t.Fatal("again:", ch)
	}
	// The app's undo moves it back.
	n.rename(d2, l2)
	n.scan()
	n.is(g.ID, strings.Join([]string{p1, p2, p3}, " "), "")
}

func TestPageNotReallyDeleted(t *testing.T) {
	all := strings.Join([]string{p1, p2, p3}, " ")
	for name, c := range map[string]struct {
		do  func(n *nb)
		del bool
	}{
		"just not there":        {func(n *nb) { os.Remove(n.p(l2)) }, false},
		"an older log":          {func(n *nb) { os.Remove(n.p(l2)); n.put(d2, logOf("header of page B")) }, false},
		"another log":           {func(n *nb) { os.Remove(n.p(l2)); n.put(d2, logC) }, false},
		"an empty log":          {func(n *nb) { os.Remove(n.p(l2)); n.put(d2, "") }, false},
		"half of it":            {func(n *nb) { os.Remove(n.p(l2)); n.put(d2, logB[:len(logB)-9]) }, false},
		"a folder of that name": {func(n *nb) { os.Remove(n.p(l2)); os.MkdirAll(n.p(d2), 0o755) }, false},
		"a link": {func(n *nb) {
			n.put("else", logB)
			os.Remove(n.p(l2))
			os.MkdirAll(n.p("N.ink/.deleted"), 0o755)
			os.Symlink(n.p("else"), n.p(d2))
		}, false},
		"another name":      {func(n *nb) { os.Remove(n.p(l2)); n.put(d2+".1", logB) }, false},
		"both places":       {func(n *nb) { n.put(d2, logB) }, false},
		"the same":          {func(n *nb) { os.Remove(n.p(l2)); n.put(d2, logB) }, true},
		"written on since":  {func(n *nb) { os.Remove(n.p(l2)); n.put(d2, logB+logOf("one more")) }, true},
		"with a cut record": {func(n *nb) { os.Remove(n.p(l2)); n.put(d2, logB+logOf("one more")[:4]) }, true},
	} {
		t.Run(name, func(t *testing.T) {
			n, g := three(t)
			c.do(n)
			for i := 0; i < 2; i++ { // and a later scan thinks the same
				n.scan()
				if c.del {
					got := n.is(g.ID, p1+" "+p3, p2)
					if h, _ := hashFile(n.p(d2)); got.Gone[0].Version != h {
						t.Fatal("not the version deleted")
					}
				} else {
					n.is(g.ID, all, "")
				}
			}
		})
	}
}

// A log in .deleted is read only once it is still, and a page whose log is back
// but too fresh to read stays as it was.
func TestPageDeletedWhileFresh(t *testing.T) {
	defer func(s time.Duration) { Settle = s }(Settle)
	Settle = time.Minute
	n, g := three(t)
	os.Remove(n.p(l2))
	n.put(d2, logB)
	now := time.Now()
	os.Chtimes(n.p(d2), now, now)
	_, pending, err := n.Rescan()
	if err != nil || !pending {
		t.Fatal("not asked to scan again", err)
	}
	n.is(g.ID, strings.Join([]string{p1, p2, p3}, " "), "")
	n.put(d2, logB)
	n.scan()
	n.is(g.ID, p1+" "+p3, p2)
	n.rename(d2, l2)
	os.Chtimes(n.p(l2), now, now)
	n.scan()
	n.is(g.ID, p1+" "+p3, p2)
	n.put(l2, logB)
	n.scan()
	n.is(g.ID, strings.Join([]string{p1, p2, p3}, " "), "")
}

// All its pages deleted, or most of them and the folder renamed: still the same notebook.
func TestNotebookIsItselfAfterDeletes(t *testing.T) {
	n, g := three(t)
	for _, p := range []string{p1, p2} {
		n.rename("N.ink/"+p, "N.ink/.deleted/"+p)
	}
	n.rename("N.ink", "M.ink")
	n.scan()
	if got := n.is(g.ID, p3, p1+" "+p2); got.Dir != "M.ink" || got.Gone[0].Path != "M.ink/"+p1 {
		t.Fatalf("%+v", got)
	}
	n.only()
	// The last one too, with a new page since: the folder is not taken for another.
	n.rename("M.ink/"+p3, "M.ink/.deleted/"+p3)
	n.put("M.ink/page-004.stylog", logOf("a new page", "its stroke"))
	n.scan()
	n.is(g.ID, "page-004.stylog", strings.Join([]string{p1, p2, p3}, " "))
	// None left at all: it stays a notebook that can be moved, trashed, restored.
	n.rename("M.ink/page-004.stylog", "M.ink/.deleted/page-004.stylog")
	n.scan()
	n.is(g.ID, "", strings.Join([]string{p1, p2, p3, "page-004.stylog"}, " "))
	if err := n.Move(g.ID, "Sub"); err != nil {
		t.Fatal(err)
	}
	if err := n.Trash(g.ID); err != nil {
		t.Fatal(err)
	}
	if err := n.Restore(g.ID, ""); err != nil {
		t.Fatal(err)
	}
	if got := n.get(g.ID); got.Dir != "Sub/M.ink" || len(got.Gone) != 4 || got.Gone[0].Path != "Sub/M.ink/"+p1 {
		t.Fatalf("%+v", got)
	}
	n.put("Sub/M.ink/page-005.stylog", logA)
	n.scan()
	if got := n.only(); got.ID != g.ID || names(got) != "page-005.stylog" {
		t.Fatalf("%+v", got)
	}
}

func TestCoverTakenOff(t *testing.T) {
	// The folder's name holds characters a glob would read.
	n := newNb(t)
	n.put("[a]*.ink/"+p1, logA)
	n.put("[a]*.ink/cover.stylog", logB)
	n.put("[a]*.ink/.deleted/cover-111.stylog", logC) // an earlier one
	n.scan()
	g := n.only()
	n.rename("[a]*.ink/cover.stylog", "[a]*.ink/cover-away") // vanished: only the earlier one is in .deleted
	n.scan()
	n.is(g.ID, "cover-away cover.stylog "+p1, "")
	n.rename("[a]*.ink/cover-away", "[a]*.ink/.deleted/cover-222.stylog")
	n.scan()
	if got := n.get(g.ID); goneNames(got) != "cover.stylog" {
		t.Fatalf("%+v", got)
	}
	n.put("[a]*.ink/cover.stylog", logOf("a new cover", "drawn since"))
	n.scan()
	if got := n.get(g.ID); goneNames(got) != "" {
		t.Fatalf("%+v", got)
	}
}

// without is g with a page moved from Files to Gone.
func without(g Group, name string) Group {
	w := g
	w.Files, w.Gone = nil, append([]File(nil), g.Gone...)
	for _, f := range g.Files {
		if g.name(f) == name {
			w.Gone = append(w.Gone, f)
		} else {
			w.Files = append(w.Files, f)
		}
	}
	return w
}

// with is g with a deleted page live again, as content.
func (n *nb) with(g Group, name, content string) Group {
	n.stage(content)
	w := g
	w.Files, w.Gone = append([]File(nil), g.Files...), nil
	for _, f := range g.Gone {
		if g.name(f) == name {
			w.Files = append(w.Files, File{f.Path, hashBytes([]byte(content))})
		} else {
			w.Gone = append(w.Gone, f)
		}
	}
	sortFiles(w.Files)
	return w
}

func (n *nb) apply(g, want Group) Group {
	n.t.Helper()
	got, err := n.Apply(g.ID, g.Rev, want)
	if err != nil {
		n.t.Fatal(err)
	}
	if !SameState(got, want) {
		n.t.Fatalf("got %+v\nwant %+v", got, want)
	}
	if ch := n.scan(); len(ch) != 0 {
		n.t.Fatal("the scan disagrees:", ch)
	}
	return got
}

// A delete and an undo made on another device.
func TestApplyDeletesAndBringsBack(t *testing.T) {
	n, g := three(t)
	before := n.tree()
	g = n.apply(g, without(g, p2))
	if _, ok := n.tree()[l2]; ok || n.tree()[d2] != logB {
		t.Fatal(n.tree())
	}
	g = n.apply(g, n.with(g, p2, logB)) // undo: the log itself moves back
	n.shows(before)

	// Deleted here, then brought back with more on it: the older log is kept
	// under another name, so the page never looks deleted from it.
	g = n.apply(g, without(g, p2))
	g = n.apply(g, n.with(g, p2, logB+logOf("more")))
	if n.tree()[l2] != logB+logOf("more") || n.tree()[d2+".1"] != logB || n.tree()[d2] != "" {
		t.Fatal(n.tree())
	}
	// Deleted again, over a log already in .deleted: both are kept.
	n.put(d2, "left by someone")
	g = n.apply(g, without(g, p2))
	if n.tree()[d2] != logB+logOf("more") || n.tree()[d2+".2"] != "left by someone" || n.tree()[d2+".1"] != logB {
		t.Fatal(n.tree())
	}
	// A delete, a new page, a change and a new folder at once.
	w := without(g, p1)
	n.stage(logC+logOf("on three"), logA)
	w.Files = []File{{"N.ink/" + p3, hashBytes([]byte(logC + logOf("on three")))}, {"N.ink/page-009.stylog", hashBytes([]byte(logA))}}
	w = w.InDir("Sub/New.ink")
	sortFiles(w.Gone)
	g = n.apply(g, w)
	n.shows(map[string]string{
		"Sub/New.ink/page-003.stylog": logC + logOf("on three"), "Sub/New.ink/page-009.stylog": logA, "Sub/New.ink/view.json": "view",
		"Sub/New.ink/.deleted/page-001.stylog": logA, "Sub/New.ink/.deleted/page-002.stylog": logB + logOf("more"),
		"Sub/New.ink/.deleted/page-002.stylog.1": logB, "Sub/New.ink/.deleted/page-002.stylog.2": "left by someone",
	})
}

func TestApplyDeleteRefused(t *testing.T) {
	n, g := three(t)
	var dropped Group
	n.apply(g, without(g, p2))
	n.put("N.ink/pictures/aa.jpg", "pic")
	n.scan()
	g = n.get(g.ID)
	forgot := g
	forgot.Gone = nil
	both := g
	both.Files = append([]File{{l2, g.Gone[0].Version}}, g.Files...)
	dropped = g
	dropped.Files = append([]File(nil), g.Files[1:]...)
	mk := func(p, ver string) Group {
		w := g
		w.Gone = append([]File{{p, ver}}, g.Gone...)
		return w
	}
	ver := g.Gone[0].Version
	for name, w := range map[string]Group{
		"a page dropped with no record of it": dropped,
		"a deleted page forgotten":            forgot,
		"a page both live and deleted":        both,
		"a picture deleted":                   without(g, "pictures/aa.jpg"),
		"outside the notebook":                mk("M.ink/page-008.stylog", ver),
		"above it":                            mk("N.ink/../page-008.stylog", ver),
		"in a subfolder":                      mk("N.ink/x/page-008.stylog", ver),
		"hidden":                              mk("N.ink/.deleted/page-008.stylog", ver),
		"a hidden log":                        mk("N.ink/.x.stylog", ver),
		"not a page":                          mk("N.ink/note.json", ver),
		"no version":                          mk("N.ink/page-008.stylog", ""),
		"differing only in case":              mk("N.ink/PAGE-001.stylog", ver),
	} {
		if _, err := n.Apply(g.ID, g.Rev, w); !errors.Is(err, ErrBadGroup) && !errors.Is(err, ErrBadPath) {
			t.Errorf("%s: %v", name, err)
		}
	}
	// Written on since the last scan: it stays, whatever was asked.
	n.put("N.ink/"+p1, logA+logOf("not scanned yet"))
	if _, err := n.Apply(g.ID, g.Rev, without(g, p1)); !errors.Is(err, ErrConflict) {
		t.Error("deleted a page with writing no one has seen:", err)
	}
	if n.tree()["N.ink/"+p1] != logA+logOf("not scanned yet") {
		t.Error("moved")
	}
	// .deleted is a link out of the vault: nothing is moved through it.
	n2, g2 := three(t)
	os.Symlink(t.TempDir(), n2.p("N.ink/.deleted"))
	if _, err := n2.Apply(g2.ID, g2.Rev, without(g2, p1)); err == nil {
		t.Error("moved a page through a link")
	}
	if n2.tree()["N.ink/"+p1] != logA {
		t.Error("the page left the vault")
	}
}

// A page that is not here to be moved is recorded as deleted all the same, and
// is live again if its file turns up.
func TestApplyDeletesAMissingPage(t *testing.T) {
	n, g := three(t)
	os.Remove(n.p(l2))
	g = n.apply(g, without(g, p2))
	if m, _ := n.Missing(); len(m) != 0 {
		t.Fatal(m)
	}
	n.put(l2, logB)
	n.scan()
	n.is(g.ID, strings.Join([]string{p1, p2, p3}, " "), "")
}

// Every log ever here, by content, wherever it is now.
func (n *nb) logs() map[string]bool {
	out := map[string]bool{}
	for p, c := range n.tree() {
		if strings.Contains(p, ".stylog") {
			out[c] = true
		}
	}
	return out
}

// A crash at every write and between every two renames of a commit that
// deletes, brings back, changes, adds and moves: finished at the next start,
// with every log still there.
func TestPageDeletesSurviveCrashes(t *testing.T) {
	more := logB + logOf("more")
	build := func(t *testing.T) (*nb, Group, Group) {
		n, g := three(t)
		g = n.apply(g, without(g, p2))
		w := n.with(without(g, p1), p2, more)
		n.stage(logC + logOf("x"))
		for i := range w.Files {
			if w.name(w.Files[i]) == p3 {
				w.Files[i].Version = hashBytes([]byte(logC + logOf("x")))
			}
		}
		return n, g, w.InDir("Sub/New.ink")
	}
	check := func(t *testing.T, n *nb, g, w Group, at string) {
		n2 := openNb(t, n.root)
		n2.scan()
		if got := n2.get(g.ID); !SameState(got, w) && !SameState(got, g) {
			t.Fatalf("%s: neither before nor after: %+v", at, got)
		}
		n2.only()
		have := n2.logs()
		for _, l := range []string{logA, logB} {
			if !have[l] {
				t.Fatalf("%s: a log is gone: %v", at, n2.tree())
			}
		}
		n2.stage(more, logC+logOf("x")) // the device sends it again
		cur := n2.get(g.ID)
		n2.apply(cur, w)
		if tr := n2.tree(); tr["Sub/New.ink/"+p2] != more || tr["Sub/New.ink/.deleted/"+p1] != logA || tr["Sub/New.ink/"+p3] != logC+logOf("x") {
			t.Fatalf("%s: %v", at, tr)
		}
	}
	for i := 1; ; i++ {
		n, g, w := build(t)
		if !crashApply(n.root, i, func() { n.Apply(g.ID, g.Rev, w) }) {
			if i < 5 {
				t.Fatal("too few writes", i)
			}
			break
		}
		check(t, n, g, w, fmt.Sprint("write ", i))
	}
	for k := 0; k <= 4; k++ { // after k steps, before the record
		n, g, w := build(t)
		n.Vault.mu.Lock()
		p := pendingApply{ID: g.ID, Group: w, DirFrom: g.Dir, Steps: []applyStep{
			{Dst: "Sub/New.ink/" + p2, Ver: hashBytes([]byte(more)), Content: true, Back: true},
			{Dst: "Sub/New.ink/" + p3, Ver: hashBytes([]byte(logC + logOf("x"))), Was: hashBytes([]byte(logC)), Content: true},
			{Dst: "Sub/New.ink/" + p1, Ver: hashBytes([]byte(logA)), Was: hashBytes([]byte(logA)), Gone: true},
		}}
		writeJSONFile(t, n.pendingPath(g.ID), p)
		if k > 0 {
			n.moveNotebook(g.Dir, w.Dir)
		}
		if k > 1 {
			n.bringPageBack(n.p(p.Steps[0].Dst), p.Steps[0].Ver) // moved aside, not yet written
		}
		if k > 2 {
			os.WriteFile(n.p(p.Steps[0].Dst), []byte(more), 0o644)
		}
		if k > 3 {
			n.setPageAside(n.p(p.Steps[2].Dst), p.Steps[2].Was)
		}
		n.Vault.mu.Unlock()
		check(t, n, g, w, fmt.Sprint("after step ", k))
	}
}

// The page is written on between the crash and the next start: it stays.
func TestResumedPageDeleteKeepsWriting(t *testing.T) {
	n, g := three(t)
	w := without(g, p2)
	v := hashBytes([]byte(logB))
	writeJSONFile(t, n.pendingPath(g.ID), pendingApply{ID: g.ID, Group: w, DirFrom: g.Dir, Steps: []applyStep{{Dst: l2, Ver: v, Was: v, Gone: true}}})
	n.put(l2, logB+logOf("since"))
	n2 := openNb(t, n.root)
	n2.scan()
	n2.is(g.ID, strings.Join([]string{p1, p2, p3}, " "), "")
	if n2.tree()[l2] != logB+logOf("since") {
		t.Fatal(n2.tree())
	}
}

// A candidate restored over a live notebook deletes none of its pages, and
// brings its own back.
func TestRestoredCandidateAndDeletedPages(t *testing.T) {
	n, g := three(t)
	cand := without(g, p1) // has page 2, deleted page 1
	n.stage(logB, logC)
	if err := n.Trash(g.ID); err != nil {
		t.Fatal(err)
	}
	c, err := n.AddCandidate(g.ID, cand, "dev", EditedAfterDelete)
	if err != nil {
		t.Fatal(err)
	}
	if err := n.Restore(g.ID, ""); err != nil {
		t.Fatal(err)
	}
	cur := n.get(g.ID)
	n.apply(cur, without(cur, p2)) // here page 2 was deleted instead
	if _, err := n.RestoreCandidate(c.Key, ""); err != nil {
		t.Fatal(err)
	}
	n.is(g.ID, strings.Join([]string{p1, p2, p3}, " "), "")
	n.scan()
	n.is(g.ID, strings.Join([]string{p1, p2, p3}, " "), "")
	if n.tree()[l2] != logB || n.tree()["N.ink/"+p1] != logA {
		t.Fatal(n.tree())
	}
}

// Taking the atrium's ID keeps both sides' deleted pages.
func TestAdoptWithDeletedPages(t *testing.T) {
	n, g := three(t)
	want := g
	want.Gone = []File{{"N.ink/page-000.stylog", hashBytes([]byte(logA))}}
	got, err := n.Adopt(g.ID, atriumID, want) // the atrium's notebook had one more page, deleted
	if err != nil || goneNames(got) != "page-000.stylog" {
		t.Fatal(err, got)
	}
	n2, g2 := three(t)
	g2 = n2.apply(g2, without(g2, p2))
	w := g2
	w.Gone = nil
	w.Gone = want.Gone
	if got, err := n2.Adopt(g2.ID, atriumID, w); err != nil || goneNames(got) != "page-000.stylog "+p2 {
		t.Fatal("a delete was forgotten:", err, goneNames(got))
	}
	n3, g3 := three(t)
	w3 := without(g3, p2) // a page live here that the atrium deleted: not the same notebook state
	if _, err := n3.Adopt(g3.ID, atriumID, w3); !errors.Is(err, ErrConflict) {
		t.Fatal(err)
	}
}

func TestGrewFrom(t *testing.T) {
	p := filepath.Join(t.TempDir(), "log")
	full := logOf("one", "two", "three")
	os.WriteFile(p, []byte(full), 0o600)
	for n := 0; n <= len(full); n++ {
		h, start, err := grewFrom(p, hashBytes([]byte(full[:n])))
		ok := start >= 0
		// Only whole records count: the cuts after each one.
		want := n == len(logOf("one")) || n == len(logOf("one", "two")) || n == len(full)
		if err != nil || h != hashBytes([]byte(full)) || ok != want {
			t.Errorf("first %d bytes: %v %v", n, ok, err)
		}
	}
	if _, _, err := grewFrom(p+"x", "y"); !errors.Is(err, fs.ErrNotExist) {
		t.Error(err)
	}
	os.WriteFile(p, []byte("\xff\xff\xff\xff\xff\xff\xff\xff\x7f"), 0o600) // an absurd length
	if _, start, err := grewFrom(p, hashBytes(nil)); start >= 0 || err != nil {
		t.Error(start, err)
	}
}

// Only pages can be deleted: a picture that is gone is missing, even with one
// of its name in .deleted.
func TestOnlyPagesAreDeleted(t *testing.T) {
	n, g := three(t)
	n.put("N.ink/pictures/aa.jpg", "a picture")
	n.put("N.ink/sub/page-007.stylog", logA)
	n.scan()
	n.rename("N.ink/pictures/aa.jpg", "N.ink/.deleted/pictures/aa.jpg")
	n.rename("N.ink/sub/page-007.stylog", "N.ink/.deleted/sub/page-007.stylog")
	n.scan()
	n.is(g.ID, strings.Join([]string{p1, p2, p3, "pictures/aa.jpg", "sub/page-007.stylog"}, " "), "")
	if m, _ := n.Missing(); len(m) != 1 || len(m[0].Paths) != 2 {
		t.Fatal(m)
	}
}

// A page whose last record a crash cut, deleted as it is.
func TestCutPageDeleted(t *testing.T) {
	n, g := three(t)
	n.put(l2, logB+logOf("cut short")[:4])
	n.scan()
	n.rename(l2, n.mk(d2))
	n.scan()
	n.is(g.ID, p1+" "+p3, p2)
}

func (n *nb) mk(rel string) string {
	os.MkdirAll(filepath.Dir(n.p(rel)), 0o755)
	return rel
}

// A page written on after a commit's check: the writing wins.
func TestSetPageAsideChecksTheVersion(t *testing.T) {
	n, _ := three(t)
	if err := n.setPageAside(n.p(l2), hashBytes([]byte("older"))); !errors.Is(err, ErrConflict) {
		t.Fatal(err)
	}
	if n.tree()[l2] != logB {
		t.Fatal("moved")
	}
}

func TestApplyKeepsDeletedPagesSorted(t *testing.T) {
	n, g := three(t)
	w := without(without(g, p2), p1)
	got, err := n.Apply(g.ID, g.Rev, w)
	if err != nil || goneNames(got) != p1+" "+p2 {
		t.Fatal(err, goneNames(got))
	}
	n.apply(got, without(got, p3)) // the last page of all
	n.is(g.ID, "", strings.Join([]string{p1, p2, p3}, " "))
}

// Most pages replaced and one deleted, all between two scans: the deleted page
// shows it is the same notebook.
func TestDeletedPageShowsWhichNotebookItIs(t *testing.T) {
	n, g := three(t)
	n.rename(l2, n.mk(d2))
	n.rename("N.ink/"+p1, "N.ink/.deleted/x1")
	n.rename("N.ink/"+p3, "N.ink/.deleted/x3")
	n.put("N.ink/page-004.stylog", logOf("a new page", "its stroke"))
	n.scan()
	if got := n.only(); got.ID != g.ID || goneNames(got) != p2 {
		t.Fatalf("%+v", got)
	}
}

// Deleted a moment ago: too fresh to read, so nothing is decided yet.
func TestFreshDeletesDoNotLoseTheNotebook(t *testing.T) {
	defer func(s time.Duration) { Settle = s }(Settle)
	Settle = time.Minute
	n, g := three(t)
	now := time.Now()
	for _, p := range []string{p1, p2, p3} {
		n.rename("N.ink/"+p, n.mk("N.ink/.deleted/"+p))
		os.Chtimes(n.p("N.ink/.deleted/"+p), now, now)
	}
	n.put("N.ink/page-004.stylog", logOf("a new page", "its stroke"))
	if ch := n.scan(); len(ch) != 2 && len(ch) != 1 {
		t.Fatal(ch)
	}
	if got := n.only(); got.ID != g.ID || !strings.Contains(names(got), "page-004") {
		t.Fatalf("%+v", got)
	}
}

// A notebook whose only file was deleted is still that notebook: the delete can
// be undone, a page made, the notebook moved and changed by a commit.
func TestNotebookWithNoFilesLeft(t *testing.T) {
	for _, what := range []string{"undo", "new page", "commit", "move", "its folder is gone"} {
		t.Run(what, func(t *testing.T) {
			n := newNb(t)
			n.put("N.ink/page-001.stylog", logA)
			n.scan()
			id := n.only().ID
			os.MkdirAll(n.p("N.ink/.deleted"), 0o755)
			os.Rename(n.p("N.ink/page-001.stylog"), n.p("N.ink/.deleted/page-001.stylog"))
			n.scan()
			g := n.is(id, "", "page-001.stylog")
			switch what {
			case "undo":
				os.Rename(n.p("N.ink/.deleted/page-001.stylog"), n.p("N.ink/page-001.stylog"))
				n.scan()
				n.is(id, "page-001.stylog", "")
			case "new page":
				n.put("N.ink/page-002.stylog", logB)
				os.RemoveAll(n.p("N.ink/.deleted"))
				n.scan()
				n.is(id, "page-002.stylog", "page-001.stylog")
			case "commit":
				h := hashBytes([]byte(logB))
				if err := n.StageBlob(h, strings.NewReader(logB), 1<<20); err != nil {
					t.Fatal(err)
				}
				g.Files = []File{{"N.ink/page-002.stylog", h}}
				if _, err := n.Apply(id, g.Rev, g); err != nil {
					t.Fatal(err)
				}
				n.is(id, "page-002.stylog", "page-001.stylog")
			case "move", "its folder is gone":
				if what != "move" {
					os.RemoveAll(n.p("N.ink"))
				}
				if _, err := n.Apply(id, g.Rev, g.InDir("M.ink")); err != nil {
					t.Fatal(err)
				}
				if fi, err := os.Stat(n.p("M.ink")); err != nil || !fi.IsDir() {
					t.Fatal(err)
				}
			}
			n.only()
		})
	}
}

// A conflict is settled only once no copy of a page is left.
func TestSettlingANotebooksConflict(t *testing.T) {
	n, g := three(t)
	n.put("N.ink/conflict-page-001-0123456789abcdef.stylog", logA)
	n.scan()
	if err := n.SetConflict(g.ID, true); err != nil {
		t.Fatal(err)
	}
	if err := n.SetConflict(g.ID, false); !errors.Is(err, ErrContested) || !n.get(g.ID).Conflict {
		t.Fatal(err)
	}
	os.MkdirAll(n.p("N.ink/.deleted"), 0o755)
	os.Rename(n.p("N.ink/conflict-page-001-0123456789abcdef.stylog"), n.p("N.ink/.deleted/conflict-page-001-0123456789abcdef.stylog"))
	n.scan()
	if err := n.SetConflict(g.ID, false); err != nil || n.get(g.ID).Conflict {
		t.Fatal(err)
	}
}
