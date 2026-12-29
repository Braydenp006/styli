package vault

import (
	"strings"
	"testing"
	"time"
)

// A replaced PDF or picture is kept for recovery, like a note's old text in
// history: one bad sync must not lose it. Only the newest few are kept.
func TestReplacedAttachmentIsKeptForRecovery(t *testing.T) {
	v, root := open(t)
	g := must(v.CreateNote("a.md", []byte("note")))
	g = must(v.AddFile(g.ID, "doc.pdf", strings.NewReader("pdf 0")))

	for i := 1; i <= keptAttachmentCopies+2; i++ {
		body := "pdf " + string(rune('0'+i))
		h := stage(t, v, body)
		var err error
		g, err = v.Apply(g.ID, g.Rev, Group{Note: g.Note, Files: []File{{"doc.pdf", h}}})
		if err != nil {
			t.Fatal(err)
		}
		if read(t, root, "doc.pdf") != body {
			t.Fatal("not replaced")
		}
	}
	cs := must(v.ListCandidates())
	if len(cs) != keptAttachmentCopies {
		t.Fatalf("%d copies kept, want %d", len(cs), keptAttachmentCopies)
	}
	// The newest copy holds the PDF just before the last change, and restores.
	last := cs[len(cs)-1]
	if last.Why != AttachmentReplaced || last.Group.Files[0].Version != hashBytes([]byte("pdf 6")) {
		t.Fatalf("newest copy %+v", last)
	}
	if _, err := v.RestoreCandidate(last.Key, ""); err != nil {
		t.Fatal(err)
	}
	if read(t, root, "doc.pdf") != "pdf 6" || read(t, root, "a.md") != "note" {
		t.Fatal("restore didn't bring the PDF back")
	}

	// A text-only edit keeps no copy.
	n := len(must(v.ListCandidates()))
	g = must(v.load(g.ID))
	_, ver, _ := v.ReadNote(g.ID)
	must(v.WriteNote(g.ID, []byte("note 2"), ver))
	if got := len(must(v.ListCandidates())); got != n {
		t.Fatalf("text edit made a copy: %d -> %d", n, got)
	}

	// Copies older than the history policy's MaxAge go at the next prune.
	if err := v.SetHistoryPolicy(HistoryPolicy{MaxAge: time.Hour}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := v.PruneHistory(time.Now().Add(2*time.Hour), false); err != nil {
		t.Fatal(err)
	}
	if got := len(must(v.ListCandidates())); got != 0 {
		t.Fatalf("%d old copies left", got)
	}
}

// With history off for the note, nothing is kept.
func TestReplacedAttachmentWithHistoryOff(t *testing.T) {
	v, _ := open(t)
	g := must(v.CreateNote("a.md", []byte("note")))
	g = must(v.AddFile(g.ID, "pic.png", strings.NewReader("png 0")))
	off := false
	if err := v.SetHistory(g.ID, &off); err != nil {
		t.Fatal(err)
	}
	g = must(v.load(g.ID))
	h := stage(t, v, "png 1")
	if _, err := v.Apply(g.ID, g.Rev, Group{Note: g.Note, Files: []File{{"pic.png", h}}}); err != nil {
		t.Fatal(err)
	}
	if cs := must(v.ListCandidates()); len(cs) != 0 {
		t.Fatalf("%d copies with history off", len(cs))
	}
}

// Only the prune, which checks the clock first, removes copies for their age:
// a jump of the clock during a sync must not.
func TestSyncDoesNotRemoveCopiesForTheirAge(t *testing.T) {
	v, _ := open(t)
	if err := v.SetHistoryPolicy(HistoryPolicy{MaxAge: time.Hour}); err != nil {
		t.Fatal(err)
	}
	g := must(v.CreateNote("a.md", []byte("note")))
	g = must(v.AddFile(g.ID, "doc.pdf", strings.NewReader("pdf 0")))
	g = must(v.Apply(g.ID, g.Rev, Group{Note: g.Note, Files: []File{{"doc.pdf", stage(t, v, "pdf 1")}}}))
	v.now = func() time.Time { return time.Now().Add(1000 * time.Hour) }
	must(v.Apply(g.ID, g.Rev, Group{Note: g.Note, Files: []File{{"doc.pdf", stage(t, v, "pdf 2")}}}))
	if got := len(must(v.ListCandidates())); got != 2 {
		t.Fatalf("%d copies kept, want 2", got)
	}
}
