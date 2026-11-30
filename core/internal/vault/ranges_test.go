package vault

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func handed(v *Vault, n uint64) bool { return Handed(v.Ranges(), n, "") }

// startRanges opens the vault at root as an atrium does.
func startRanges(t *testing.T, root string) *Vault {
	t.Helper()
	v := must(Open(root))
	if err := v.StartRanges(); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestNoRangesOnADevice(t *testing.T) {
	v, root := open(t)
	must(v.CreateNote("a.md", nil))
	if v2 := must(Open(root)); v2.Ranges() != nil || v2.Seq() != v.Seq() {
		t.Fatal("a device's numbers jumped")
	}
}

// Every start jumps ahead, the numbers of every start stay known, and no other
// number is.
func TestRangesOverManyStarts(t *testing.T) {
	_, root := open(t)
	var real []uint64
	gaps := []uint64{}
	for i := 0; i < 30; i++ {
		v := startRanges(t, root)
		if n := len(real); n > 0 {
			if v.Seq() <= real[n-1] {
				t.Fatal("it did not jump")
			}
			gaps = append(gaps, real[n-1]+1, v.Seq()-1)
		}
		g := must(v.CreateNote(filepath.Join(string(rune('a'+i))+".md"), nil))
		real = append(real, g.Rev)
		for _, n := range real {
			if !handed(v, n) {
				t.Fatalf("%d is forgotten: %+v", n, v.Ranges())
			}
		}
		for _, n := range append(gaps, v.Seq()+1) {
			if handed(v, n) && n > v.Seq() || n < real[len(real)-1] && n > 1 && handed(v, n) && !isEdge(v, n) {
				t.Fatalf("%d was never handed out: %+v", n, v.Ranges())
			}
		}
	}
}

func isEdge(v *Vault, n uint64) bool {
	for _, r := range v.Ranges() {
		if n == r.From || n == r.To {
			return true
		}
	}
	return false
}

// All of it is put back to before: the numbers given since are known no more,
// even once new ones have been handed out, and those before still are.
func TestRolledBackNumbersAreNotKnown(t *testing.T) {
	_, root := open(t)
	v := startRanges(t, root)
	kept := must(v.CreateNote("kept.md", nil)).Rev
	snap := filepath.Join(t.TempDir(), "snap")
	must(0, os.CopyFS(snap, os.DirFS(root)))
	lost := must(v.CreateNote("lost.md", nil)).Rev
	lost2 := must(startRanges(t, root).CreateNote("lost2.md", nil)).Rev // and it started again since
	r := startRanges(t, snap)
	for i := 0; i < 50; i++ {
		if n := must(r.CreateNote(filepath.Join(string(rune('a'+i%26))+string(rune('a'+i/26))+".md"), nil)).Rev; n == lost || n == lost2 {
			t.Fatal("a number was handed out twice")
		}
	}
	if !handed(r, kept) || handed(r, lost) || handed(r, lost2) {
		t.Fatalf("%v %v %v", handed(r, kept), handed(r, lost), handed(r, lost2))
	}
}

// An interrupted commit is finished at Open: its number must be past the jump.
func TestOpenJumpsBeforeItNumbers(t *testing.T) {
	_, root := open(t)
	v := startRanges(t, root)
	g := must(v.CreateNote("a.md", []byte("one")))
	before := v.Seq()
	h := hashBytes([]byte("two"))
	must(0, v.StageBlob(h, strings.NewReader("two"), 100))
	j := must(json.Marshal(pendingApply{ID: g.ID, Group: Group{ID: g.ID, Note: &File{"a.md", h}, Files: []File{}},
		Steps: []applyStep{{Src: "a.md", Dst: "a.md", Ver: h, Content: true, Was: g.Note.Version}}}))
	must(writeAtomic(v.pendingPath(g.ID), bytes.NewReader(j), true))
	r := must(Open(root))
	got := must(r.Get(g.ID))
	if got.Note.Version != h || got.Rev <= before+1 || !handed(r, got.Rev) || handed(r, before+1) {
		t.Fatalf("%+v before %d %+v", got, before, r.Ranges())
	}
}

// The list is written before the counter. A crash in between is as if the start
// had not been.
func TestCrashBetweenRangesAndCounter(t *testing.T) {
	_, root := open(t)
	v := startRanges(t, root)
	n := must(v.CreateNote("a.md", nil)).Rev
	seq := filepath.Join(root, ".ids", "sync", "seq")
	old := must(os.ReadFile(seq))
	must(Open(root))
	must(0, os.WriteFile(seq, old, 0o600))
	r := must(Open(root))
	if len(r.Ranges()) != 3 || !handed(r, n) || handed(r, n+1) {
		t.Fatalf("%+v", r.Ranges())
	}
}

// Only the vault is put back: the counter's copy says so, as it did, and what
// was numbered in between is not known.
func TestRangesAndTheMirror(t *testing.T) {
	for _, first := range []bool{false, true} { // first: this build never ran here before
		_, root := open(t)
		mirror := filepath.Join(t.TempDir(), "seq")
		v := must(Open(root))
		if !first {
			must(0, v.StartRanges())
		}
		must(v.SetSeqMirror(mirror))
		kept := must(v.CreateNote("kept.md", nil)).Rev
		snap := filepath.Join(t.TempDir(), "snap")
		must(0, os.CopyFS(snap, os.DirFS(root)))
		lost := must(v.CreateNote("lost.md", nil)).Rev
		epoch := v.Epoch()
		r := startRanges(t, snap)
		if !must(r.SetSeqMirror(mirror)) || r.Epoch() == epoch {
			t.Fatal("the rollback was not seen")
		}
		must(r.CreateNote("more.md", nil))
		if !Handed(r.Ranges(), kept, epoch) || handed(r, lost) {
			t.Fatalf("kept %d lost %d %+v", kept, lost, r.Ranges())
		}
		again := startRanges(t, snap)
		if must(again.SetSeqMirror(mirror)) {
			t.Fatal("seen twice")
		}
		if Handed(again.Ranges(), again.Seq(), epoch) {
			t.Fatal("a number of a later epoch passed for one of the first")
		}
		if handed(again, kept) != true || Handed(again.Ranges(), kept, "another vault's") {
			t.Fatal("epochs")
		}
	}
}

// The counter's copy is past the jump: numbers up to it belong to another time.
func TestMirrorPastTheJump(t *testing.T) {
	_, root := open(t)
	v := startRanges(t, root)
	must(v.CreateNote("a.md", nil))
	mirror := filepath.Join(t.TempDir(), "seq")
	lost := v.Seq() + 1<<40
	must(0, writeSeq(mirror, lost))
	r := startRanges(t, root)
	if !must(r.SetSeqMirror(mirror)) || handed(r, lost) || handed(r, lost-1) || r.Seq() <= lost {
		t.Fatalf("%+v", r.Ranges())
	}
}

func TestRangesAreCapped(t *testing.T) {
	_, root := open(t)
	v := startRanges(t, root)
	first := v.Seq()
	for i := 0; i < maxJumps+5; i++ {
		v.seq++
		must(0, v.jump(0))
	}
	rs := v.Ranges()
	if len(rs) != maxJumps+1 || handed(v, first) || !handed(v, v.Seq()) || !handed(v, rs[0].From) {
		t.Fatalf("%d ranges", len(rs))
	}
}

func TestRollbackReports(t *testing.T) {
	v, root := open(t)
	var told []string
	v.SetObserver(func(k, _ string) { told = append(told, k) })
	must(0, v.ReportRollback("a", Differs{}))
	if len(told) != 0 {
		t.Fatal(told)
	}
	must(0, v.ReportRollback("a", Differs{Newer: 2}))
	must(0, v.ReportRollback("b", Differs{Only: 1}))
	must(0, v.ReportRollback("a", Differs{Newer: 2}))
	if len(told) != 1 || told[0] != "rollback" {
		t.Fatal(told)
	}
	if err := v.ReportRollback("a", Differs{Newer: -1}); err == nil {
		t.Fatal("nonsense accepted")
	}
	got := must(must(Open(root)).Rollbacks())
	if got["a"].Newer != 2 || got["b"].Only != 1 {
		t.Fatalf("%+v", got)
	}
	must(0, v.ReportRollback("a", Differs{}))
	if got := must(v.Rollbacks()); len(got) != 1 {
		t.Fatalf("%+v", got)
	}
}

func TestDamagedRangesIsAnError(t *testing.T) {
	_, root := open(t)
	v := startRanges(t, root)
	must(0, os.WriteFile(v.rangesPath(), []byte("{"), 0o600))
	if _, err := Open(root); err == nil {
		t.Fatal("opened, and would hand out numbers again")
	}
}
