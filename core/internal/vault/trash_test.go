package vault

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func exists(root, rel string) bool {
	_, err := os.Lstat(filepath.Join(root, filepath.FromSlash(rel)))
	return err == nil
}

func group(t *testing.T, v *Vault) Group {
	t.Helper()
	g := must(v.CreateNote("a/n.md", []byte("# Note\nsample")))
	return must(v.AddFile(g.ID, "src.pdf", strings.NewReader("%PDF-sample")))
}

func TestTrashMovesWholeGroupAndRestoreBringsItBack(t *testing.T) {
	v, root := open(t)
	g := group(t, v)
	if err := v.Trash(g.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := v.Get(g.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("still live: %v", err)
	}
	if len(must(v.List())) != 0 {
		t.Fatal("trashed group still listed")
	}
	if exists(root, "a/n.md") || exists(root, "a/src.pdf") {
		t.Fatal("files left in the vault")
	}
	tr := must(v.ListTrash())
	if len(tr) != 1 || tr[0].Group.ID != g.ID || tr[0].Folder != "a" || tr[0].DeletedAt.IsZero() {
		t.Fatalf("trash: %+v", tr)
	}
	if err := v.Restore(g.ID, ""); err != nil {
		t.Fatal(err)
	}
	b, _, err := v.ReadNote(g.ID)
	if err != nil || string(b) != "# Note\nsample" {
		t.Fatalf("restored note: %q %v", b, err)
	}
	if pdf, _ := os.ReadFile(filepath.Join(root, "a/src.pdf")); string(pdf) != "%PDF-sample" {
		t.Fatal("pdf content changed")
	}
	if len(must(v.ListTrash())) != 0 {
		t.Fatal("restored entry still in trash")
	}
}

func TestRestoreToAnotherFolder(t *testing.T) {
	v, root := open(t)
	g := group(t, v)
	v.Trash(g.ID)
	if err := v.Restore(g.ID, "elsewhere/deep"); err != nil {
		t.Fatal(err)
	}
	got := must(v.Get(g.ID))
	if got.Note.Path != "elsewhere/deep/n.md" || got.Files[0].Path != "elsewhere/deep/src.pdf" || !exists(root, "elsewhere/deep/src.pdf") {
		t.Fatalf("%+v", got)
	}
}

func TestScanAfterTrashSeesNothing(t *testing.T) {
	v, _ := open(t)
	g := group(t, v)
	v.Trash(g.ID)
	if c := rescan(t, v); len(c) != 0 {
		t.Fatalf("got %+v", c)
	}
	if m := must(v.Missing()); len(m) != 0 {
		t.Fatalf("missing: %+v", m)
	}
}

func TestRestoreCollisionMovesNothing(t *testing.T) {
	v, root := open(t)
	g := group(t, v)
	v.Trash(g.ID)
	must(v.ImportFile("a/src.pdf", strings.NewReader("someone else's")))
	if err := v.Restore(g.ID, ""); !errors.Is(err, ErrExists) {
		t.Fatalf("want ErrExists, got %v", err)
	}
	if exists(root, "a/n.md") {
		t.Fatal("note restored although the restore was refused")
	}
	if len(must(v.ListTrash())) != 1 {
		t.Fatal("entry left the trash")
	}
}

func TestTrashGroupWithMissingFile(t *testing.T) {
	v, root := open(t)
	g := group(t, v)
	os.Remove(filepath.Join(root, "a/src.pdf"))
	if err := v.Trash(g.ID); err != nil {
		t.Fatal(err)
	}
	if tr := must(v.ListTrash()); len(tr) != 1 || len(tr[0].Group.Files) != 1 {
		t.Fatalf("record lost the missing file: %+v", tr)
	}
	if err := v.Restore(g.ID, ""); err != nil {
		t.Fatal(err)
	}
	m := must(v.Missing())
	if len(m) != 1 || m[0].Paths[0] != "a/src.pdf" || !exists(root, "a/n.md") {
		t.Fatalf("missing: %+v", m)
	}
}

func TestTrashPDFFirstGroup(t *testing.T) {
	v, root := open(t)
	g := must(v.ImportFile("p/slides.pdf", strings.NewReader("pdf")))
	if err := v.Trash(g.ID); err != nil {
		t.Fatal(err)
	}
	if exists(root, "p/slides.pdf") {
		t.Fatal("pdf left behind")
	}
	if err := v.Restore(g.ID, ""); err != nil || !exists(root, "p/slides.pdf") {
		t.Fatalf("restore: %v", err)
	}
}

func TestInterruptedTrashIsRestorableAndRetryable(t *testing.T) {
	v, root := open(t)
	g := group(t, v)
	// Crash after the PDF moved into trash but before the live record went.
	fdir := filepath.Join(v.trashPath(g.ID), "files")
	os.MkdirAll(fdir, 0o755)
	os.Rename(filepath.Join(root, "a/src.pdf"), filepath.Join(fdir, "src.pdf"))
	if err := v.Trash(g.ID); err != nil { // the retry finishes the job
		t.Fatal(err)
	}
	if err := v.Restore(g.ID, ""); err != nil {
		t.Fatal(err)
	}
	if !exists(root, "a/n.md") || !exists(root, "a/src.pdf") {
		t.Fatal("something was lost across the interrupted trash")
	}
}

func TestRestoreWorksWhenLiveRecordStillExists(t *testing.T) {
	v, root := open(t)
	g := group(t, v)
	v.Trash(g.ID)
	rec, _ := v.readTrash(g.ID)
	v.save(&rec.Group) // the "crashed before removing the live record" state
	if err := v.Restore(g.ID, ""); err != nil {
		t.Fatal(err)
	}
	if _, _, err := v.ReadNote(g.ID); err != nil || !exists(root, "a/src.pdf") {
		t.Fatalf("restore: %v", err)
	}
}

func age(t *testing.T, v *Vault, id string, by time.Duration) {
	t.Helper()
	p := filepath.Join(v.trashPath(id), "record.json")
	var m map[string]any
	if err := json.Unmarshal(must(os.ReadFile(p)), &m); err != nil {
		t.Fatal(err)
	}
	m["deleted_at"] = time.Now().Add(-by).UTC().Format(time.RFC3339Nano)
	if err := os.WriteFile(p, must(json.Marshal(m)), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestPurgeRemovesOnlyOldEntries(t *testing.T) {
	v, root := open(t)
	old := group(t, v)
	fresh := must(v.CreateNote("b/keep.md", []byte("fresh")))
	live := must(v.CreateNote("c/live.md", []byte("live")))
	v.Trash(old.ID)
	v.Trash(fresh.ID)
	age(t, v, old.ID, 40*24*time.Hour)

	n, err := purge(v, time.Now().Add(-30*24*time.Hour))
	if err != nil || n != 1 {
		t.Fatalf("purged %d, %v", n, err)
	}
	tr := must(v.ListTrash())
	if len(tr) != 1 || tr[0].Group.ID != fresh.ID {
		t.Fatalf("trash: %+v", tr)
	}
	if _, err := os.Stat(v.trashPath(old.ID)); !os.IsNotExist(err) {
		t.Fatal("purged entry still on disk")
	}
	if b, _, err := v.ReadNote(live.ID); err != nil || string(b) != "live" || !exists(root, "c/live.md") {
		t.Fatal("purge touched the live vault")
	}
	if n, _ := purge(v, time.Now().Add(-30*24*time.Hour)); n != 0 {
		t.Fatalf("second purge removed %d", n)
	}
}

func TestPurgeSkipsEntryThatIsAlsoLive(t *testing.T) {
	v, root := open(t)
	g := group(t, v)
	v.Trash(g.ID)
	rec, _ := v.readTrash(g.ID)
	v.save(&rec.Group) // interrupted Trash: live record plus trash entry
	age(t, v, g.ID, 90*24*time.Hour)
	if n, err := purge(v, time.Now()); n != 0 || err != nil {
		t.Fatalf("purged %d, %v", n, err)
	}
	if err := v.Restore(g.ID, ""); err != nil || !exists(root, "a/n.md") {
		t.Fatalf("data was purged: %v", err)
	}
}

func TestTrashBadIDsAndStrayFolders(t *testing.T) {
	v, root := open(t)
	for _, id := range []string{"", "../x", "trash", strings.Repeat("a", 26)} {
		if err := v.Trash(id); !errors.Is(err, ErrNotFound) {
			t.Errorf("Trash %q: %v", id, err)
		}
		if err := v.Restore(id, ""); !errors.Is(err, ErrNotFound) {
			t.Errorf("Restore %q: %v", id, err)
		}
	}
	os.MkdirAll(filepath.Join(root, ".ids/trash/not-an-id/files"), 0o755)
	os.MkdirAll(filepath.Join(root, ".ids/trash", strings.Repeat("b", 26)), 0o755) // no record
	if tr, err := v.ListTrash(); err != nil || len(tr) != 0 {
		t.Fatalf("%+v %v", tr, err)
	}
	if n, err := purge(v, time.Now()); err != nil || n != 0 {
		t.Fatalf("%d %v", n, err)
	}
	if !exists(root, ".ids/trash/not-an-id/files") {
		t.Fatal("purge deleted a folder that is not a trash entry")
	}
}

// purge and prune keep the older (count, error) shape for these tests.
func purge(v *Vault, before time.Time) (int, error) {
	ids, _, err := v.Purge(before, false)
	return len(ids), err
}

func prune(v *Vault, dryRun bool) (int, error) {
	n, _, err := v.PruneHistory(v.now(), dryRun)
	return n, err
}

func TestPurgeDryRunAndTotals(t *testing.T) {
	v, _ := open(t)
	a := must(v.CreateNote("a.md", []byte("a")))
	b := must(v.CreateNote("b.md", []byte("b")))
	c := must(v.CreateNote("c.md", []byte("c")))
	for _, g := range []Group{a, b, c} {
		v.Trash(g.ID)
	}
	age(t, v, a.ID, 40*24*time.Hour)
	age(t, v, b.ID, 40*24*time.Hour)
	cutoff := time.Now().Add(-30 * 24 * time.Hour)

	ids, total, err := v.Purge(cutoff, true)
	if len(ids) != 2 || total != 3 || err != nil {
		t.Fatalf("dry run: %v of %d, %v", ids, total, err)
	}
	if len(must(v.ListTrash())) != 3 {
		t.Fatal("dry run deleted something")
	}
	got, total, _ := v.Purge(cutoff, false)
	if !reflect.DeepEqual(got, ids) || total != 3 {
		t.Fatalf("purged %v of %d, dry run said %v", got, total, ids)
	}
	if tr := must(v.ListTrash()); len(tr) != 1 || tr[0].Group.ID != c.ID {
		t.Fatalf("left: %+v", tr)
	}
}

func TestDeleteForeverRemovesOneEntryAndItsHistory(t *testing.T) {
	v, root := open(t)
	a := group(t, v)
	b := must(v.CreateNote("b.md", []byte("keep in trash")))
	live := must(v.CreateNote("live.md", []byte("live")))
	v.Trash(a.ID)
	v.Trash(b.ID)
	if err := v.DeleteForever(a.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(v.trashPath(a.ID)); !os.IsNotExist(err) {
		t.Fatal("entry still on disk")
	}
	if _, err := os.Stat(v.historyPath(a.ID)); !os.IsNotExist(err) {
		t.Fatal("history still on disk")
	}
	if tr := must(v.ListTrash()); len(tr) != 1 || tr[0].Group.ID != b.ID {
		t.Fatalf("other entry affected: %+v", tr)
	}
	if _, _, err := v.ReadNote(live.ID); err != nil || !exists(root, "live.md") {
		t.Fatal("live note affected")
	}
	if err := v.DeleteForever(a.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second delete: %v", err)
	}
	for _, id := range []string{"", "../x", "trash"} {
		if err := v.DeleteForever(id); !errors.Is(err, ErrNotFound) {
			t.Errorf("%q: %v", id, err)
		}
	}
}

func TestDeleteForeverRefusesAnEntryThatIsAlsoLive(t *testing.T) {
	v, root := open(t)
	g := group(t, v)
	v.Trash(g.ID)
	rec, _ := v.readTrash(g.ID)
	v.save(&rec.Group) // interrupted Trash: live record plus trash entry
	if err := v.DeleteForever(g.ID); !errors.Is(err, ErrExists) {
		t.Fatalf("got %v", err)
	}
	if err := v.Restore(g.ID, ""); err != nil || !exists(root, "a/n.md") {
		t.Fatalf("data was lost: %v", err)
	}
}

// A crash at any step of a restore is finished on open: the note comes back
// once, under its own ID, and the scan never takes its files for a new note.
func TestInterruptedRestoreIsFinishedOnOpen(t *testing.T) {
	for _, folder := range []string{"", "b"} {
		for crashAt := 1; ; crashAt++ {
			v, root := open(t)
			g := group(t, v)
			must(0, v.Trash(g.ID))
			crashed := attempt(crashAt, func() { v.Restore(g.ID, folder) })
			v2 := must(Open(root))
			if _, _, err := v2.Rescan(); err != nil {
				t.Fatal(err)
			}
			if !crashed {
				break
			}
			gs := must(v2.List())
			dir := "a"
			if folder != "" {
				dir = folder
			}
			if tr := must(v2.ListTrash()); len(tr) == 1 && len(gs) == 0 {
				if exists(root, dir+"/n.md") || exists(root, dir+"/src.pdf") {
					t.Fatalf("folder %q, crash at step %d: half restored", folder, crashAt)
				}
				continue // crashed before anything moved: still in the trash
			}
			if len(gs) != 1 || gs[0].ID != g.ID || gs[0].Note.Path != dir+"/n.md" || len(must(v2.ListTrash())) != 0 {
				t.Fatalf("folder %q, crash at step %d: %+v", folder, crashAt, gs)
			}
			if !exists(root, dir+"/n.md") || !exists(root, dir+"/src.pdf") {
				t.Fatalf("folder %q, crash at step %d: files missing", folder, crashAt)
			}
		}
	}
}

// A file already gone when its note was trashed is not restored onto a name
// another note now uses: two records never claim one file.
func TestRestoreRefusesATakenNameForAMissingFile(t *testing.T) {
	v, root := open(t)
	g := must(v.CreateNote("n.md", []byte("one")))
	os.Remove(filepath.Join(root, "n.md"))
	must(0, v.Trash(g.ID))
	other := must(v.CreateNote("n.md", []byte("other")))
	if err := v.Restore(g.ID, ""); !errors.Is(err, ErrExists) {
		t.Fatalf("restore over another note: %v", err)
	}
	if gs := must(v.List()); len(gs) != 1 || gs[0].ID != other.ID {
		t.Fatalf("%+v", gs)
	}
	if tr := must(v.Trashed(g.ID)); tr.Group.ID != g.ID {
		t.Fatal("trash entry lost")
	}
}

func TestTrashedTextReadsTheStartOfTheNote(t *testing.T) {
	v, _ := open(t)
	g := group(t, v)
	if _, err := v.TrashedText(g.ID, 100); !errors.Is(err, ErrNotFound) {
		t.Fatalf("live note: %v", err)
	}
	if err := v.Trash(g.ID); err != nil {
		t.Fatal(err)
	}
	if b, err := v.TrashedText(g.ID, 100); err != nil || string(b) != "# Note\nsample" {
		t.Fatalf("whole: %q %v", b, err)
	}
	if b, _ := v.TrashedText(g.ID, 6); string(b) != "# Note" {
		t.Fatalf("cut: %q", b)
	}
	if _, err := v.TrashedText("nope", 10); !errors.Is(err, ErrNotFound) {
		t.Fatalf("bad id: %v", err)
	}
}

// An edit made outside the app and not scanned yet must not go to the trash
// under the old version's name: the delete it meets was of other content.
func TestTrashIfNoticesAnEditNotScannedYet(t *testing.T) {
	v, root := open(t)
	g := must(v.CreateNote("a.md", []byte("old")))
	g = must(v.AddFile(g.ID, "doc.pdf", strings.NewReader("old pdf")))
	for _, name := range []string{"a.md", "doc.pdf"} {
		was := read(t, root, name)
		if err := os.WriteFile(filepath.Join(root, name), []byte("edited outside"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := v.TrashIf(g.ID, g.Rev); !errors.Is(err, ErrConflict) {
			t.Fatalf("%s: %v", name, err)
		}
		if read(t, root, name) != "edited outside" {
			t.Fatal("moved")
		}
		if err := os.WriteFile(filepath.Join(root, name), []byte(was), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := v.TrashIf(g.ID, g.Rev); err != nil {
		t.Fatal(err)
	}
}

// A crash at any step of a delete leaves the note whole on one side after the next open: live with its files, or in
// the trash, never both.
func TestInterruptedTrashIsSettledOnOpen(t *testing.T) {
	for crashAt := 1; ; crashAt++ {
		v, root := open(t)
		g := group(t, v)
		before := v.Seq()
		crashed := attempt(crashAt, func() { v.Trash(g.ID) })
		read := must(Open(root)).Seq() // what a device may have read up to
		v2 := must(Open(root))
		if _, _, err := v2.Rescan(); err != nil {
			t.Fatal(err)
		}
		gs, tr := must(v2.List()), must(v2.ListTrash())
		here := exists(root, "a/n.md") && exists(root, "a/src.pdf")
		if len(gs)+len(tr) != 1 || here != (len(gs) == 1) || len(must(v2.Missing())) != 0 {
			t.Fatalf("crash at step %d: live %+v, trash %+v, files in place %v", crashAt, gs, tr, here)
		}
		if len(tr) == 1 {
			if tr[0].DeletedRev <= before || tr[0].DeletedRev > read {
				t.Fatalf("crash at step %d: the delete is number %d, after %d", crashAt, tr[0].DeletedRev, before)
			}
			if err := v2.Restore(g.ID, ""); err != nil || !exists(root, "a/n.md") || !exists(root, "a/src.pdf") {
				t.Fatalf("crash at step %d: restore: %v", crashAt, err)
			}
		}
		if !crashed {
			return
		}
	}
}

// halfTrashed is a note whose delete stopped before its live record went.
func halfTrashed(t *testing.T) (*Vault, string, Group) {
	v, root := open(t)
	g := group(t, v)
	rec := filepath.Join(root, idsDir, g.ID)
	b := must(os.ReadFile(rec))
	must(0, v.Trash(g.ID))
	must(0, os.WriteFile(rec, b, 0o600))
	return v, root, g
}

// The delete a crash cut short gets a number of its own when it is finished: a device that read past the old one must
// still hear of it.
func TestFinishedTrashIsNewToDevices(t *testing.T) {
	v, root, g := halfTrashed(t)
	other := must(v.CreateNote("other.md", nil))
	v2 := must(Open(root))
	if tr := must(v2.Trashed(g.ID)); tr.DeletedRev <= other.Rev {
		t.Fatalf("the delete is number %d, not after %d", tr.DeletedRev, other.Rev)
	}
}

// Something new at a deleted file's name is never written over, nor is the deleted file dropped.
func TestInterruptedTrashWithANewFileAtItsName(t *testing.T) {
	_, root, g := halfTrashed(t)
	must(0, os.WriteFile(filepath.Join(root, "a/n.md"), []byte("new"), 0o600))
	v := must(Open(root))
	if _, err := v.Get(g.ID); err != nil {
		t.Fatal(err)
	}
	old := must(os.ReadFile(filepath.Join(v.trashPath(g.ID), "files", "n.md")))
	if s := must(os.ReadFile(filepath.Join(root, "a/n.md"))); string(s) != "new" || string(old) != "# Note\nsample" {
		t.Fatalf("in place %q, in the trash %q", s, old)
	}
}

// A restore to other names, stopped before any step: after the next open the note is whole, there or in the trash.
func TestInterruptedRestoreAs(t *testing.T) {
	for crashAt := 1; ; crashAt++ {
		v, root := open(t)
		g := group(t, v)
		must(0, v.Trash(g.ID))
		must(v.CreateNote("a/n.md", []byte("another")))
		want := g
		want.Note = &File{"b/m.md", g.Note.Version}
		want.Files = []File{{"b/two.pdf", g.Files[0].Version}}
		crashed := attempt(crashAt, func() { must(0, v.RestoreAs(g.ID, want)) })
		v2 := must(Open(root))
		rescan(t, v2)
		if len(must(v2.List())) == 1 { // still in the trash
			must(0, v2.RestoreAs(g.ID, want))
		}
		got := must(v2.Get(g.ID))
		if got.Note.Path != "b/m.md" || got.Files[0].Path != "b/two.pdf" || !exists(root, "b/m.md") || !exists(root, "b/two.pdf") ||
			len(must(v2.List())) != 2 || len(must(v2.ListTrash())) != 0 {
			t.Fatalf("step %d: %+v", crashAt, got)
		}
		if !crashed {
			return
		}
	}
}
