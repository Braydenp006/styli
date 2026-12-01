package aiqueue

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// ---- the rig, for the filer ----

// file is one pass of the filer.
func (w *wrig) file() {
	w.t.Helper()
	if err := w.q.file(context.Background()); err != nil {
		w.t.Fatal(err)
	}
}

// filer turns the filer on or off.
func (w *wrig) filer(on bool) {
	w.t.Helper()
	h := w.set.Hub()
	h.AI.FilerOn = on
	if err := w.set.SetHub(h); err != nil {
		w.t.Fatal(err)
	}
}

// groupID finds a group by its notebook folder or its note's path.
func (w *wrig) groupID(rel string) string {
	w.t.Helper()
	gs, err := w.v.List()
	if err != nil {
		w.t.Fatal(err)
	}
	for _, g := range gs {
		if g.Dir == rel || g.Note != nil && g.Note.Path == rel {
			return g.ID
		}
	}
	w.t.Fatalf("no group %s", rel)
	return ""
}

// there is a file at rel, or the test ends.
func (w *wrig) at(rel string) {
	w.t.Helper()
	if _, err := os.Stat(filepath.Join(w.root, filepath.FromSlash(rel))); err != nil {
		w.t.Fatal(err)
	}
}

// ---- the filer ----

func TestFilerOffByDefault(t *testing.T) {
	w := newWrig(t, "NEW: Recipes")
	w.put("Inbox/Note.md", "how to make bread\n")
	w.advance(24 * time.Hour)
	w.file()
	w.at("Inbox/Note.md")
	if w.hits.Load() != 0 || len(w.feed) != 0 {
		t.Fatalf("the filer ran: %d calls, feed %q", w.hits.Load(), w.feed)
	}
}

func TestFilerFilesAnInboxNote(t *testing.T) {
	w := newWrig(t, "Maths")
	w.filer(true)
	w.put("Maths/Other.md", "an old note\n") // the folder has a note, so it is in the list
	w.put("Inbox/Note.md", "about maths\n")
	w.file() // the first look starts the clock
	w.advance(21 * time.Minute)
	w.file()
	w.at("Maths/Note.md")
	if w.fed("Moved “Note.md” from Inbox to Maths") != 1 {
		t.Fatal(w.feed)
	}
	// The note is where the AI put it, so it is not looked at again.
	w.file()
	w.file()
	if w.hits.Load() != 1 {
		t.Fatalf("asked %d times", w.hits.Load())
	}
}

func TestFilerMakesANewFolder(t *testing.T) {
	w := newWrig(t, "NEW: Recipes")
	w.filer(true)
	w.put("Inbox/Note.md", "how to make bread\n")
	w.file()
	w.advance(21 * time.Minute)
	w.file()
	// The move makes the folder itself: the filer never does.
	w.at("Recipes/Note.md")
}

func TestFilerLeavesTheNoteOnAnUnusableAnswer(t *testing.T) {
	for name, answer := range map[string]string{
		"a parent path":            "../x",
		"a path of two folders":    "a/b",
		"no folder":                "NONE",
		"a folder not in the list": "Work",
	} {
		t.Run(name, func(t *testing.T) {
			w := newWrig(t, answer)
			w.filer(true)
			w.put("Inbox/Note.md", "something\n")
			w.file()
			w.advance(21 * time.Minute)
			w.file()
			w.at("Inbox/Note.md")
			if w.fed("Left “Note.md” where it is") != 1 {
				t.Fatal(w.feed)
			}
		})
	}
}

func TestFilerLeavesPinnedAndLockedNotes(t *testing.T) {
	w := newWrig(t, "NEW: Recipes")
	w.filer(true)
	w.put("Inbox/Pinned.md", "p\n")
	w.put("Inbox/Locked.md", "l\n")
	w.q.SetPinned(w.groupID("Inbox/Pinned.md"), true)
	w.q.SetLocked(w.groupID("Inbox/Locked.md"), true)
	w.advance(21 * time.Minute)
	w.file()
	w.at("Inbox/Pinned.md")
	w.at("Inbox/Locked.md")
	if w.hits.Load() != 0 {
		t.Fatal("the reader was asked about a pinned or locked note")
	}
}

func TestFilerAsksAnUnchangedNoteOnce(t *testing.T) {
	w := newWrig(t, "NONE")
	w.filer(true)
	w.put("Inbox/Note.md", "something\n")
	w.file() // the clock starts
	w.advance(21 * time.Minute)
	w.file() // asked
	w.file() // not again
	w.advance(time.Hour)
	w.file()
	if w.hits.Load() != 1 || w.fed("Left “Note.md” where it is") != 1 {
		t.Fatalf("%d calls, feed %q", w.hits.Load(), w.feed)
	}
}

func TestFilerAsksAgainWhenTheNoteChanged(t *testing.T) {
	w := newWrig(t, "NONE", "NEW: Recipes")
	w.filer(true)
	w.put("Inbox/Note.md", "first\n")
	w.file()
	w.advance(21 * time.Minute)
	w.file() // asked, no folder
	w.put("Inbox/Note.md", "second\n")
	w.file() // the clock starts again
	w.advance(21 * time.Minute)
	w.file() // asked again, and filed
	w.at("Recipes/Note.md")
	if w.hits.Load() != 2 {
		t.Fatalf("asked %d times", w.hits.Load())
	}
}

// A new handwritten note is filed once its Markdown is written, and then left alone: the reader is not asked about it
// again, however much the Markdown changes afterwards.
func TestFilerFilesANewNotebookOnce(t *testing.T) {
	w := newWrig(t, "NEW: Ideas")
	w.filer(true)
	w.file() // the first pass records what is there (nothing), so a notebook made after it is new
	w.put(page, pageLog(t, false, 1))
	w.put(mdFile, "the reading\n") // the AI wrote the Markdown
	w.file()                       // asked at once: the reading already waited for the notebook to be left alone
	w.at("Ideas/N.ink/N.md")
	w.put("Ideas/N.ink/N.md", "the reading, again\n")
	w.file()
	w.file()
	if w.hits.Load() != 1 {
		t.Fatalf("asked %d times", w.hits.Load())
	}

	// And a notebook the reader gave no folder for is left at the top level, and not asked about again either.
	e := newWrig(t, "NONE")
	e.filer(true)
	e.file()
	e.put(page, pageLog(t, false, 1))
	e.put(mdFile, "the reading\n")
	e.file()
	e.at("N.ink/N.md")
	e.put(mdFile, "the reading, changed\n")
	e.file()
	e.file()
	if e.hits.Load() != 1 {
		t.Fatalf("asked %d times", e.hits.Load())
	}
}

// Turning the filer on does not move the notebooks that were already at the top level.
func TestFilerLeavesExistingNotebooks(t *testing.T) {
	w := newWrig(t, "text")
	w.put(page, pageLog(t, false, 1))
	w.advance(20 * time.Minute)
	w.drain() // N.ink now has its Markdown
	h := w.set.Hub()
	h.AI.FilerOn = true
	w.set.SetHub(h)
	if err := w.q.file(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(w.root, "N.ink")); err != nil {
		t.Fatal("moved:", err)
	}
	ms, _ := w.q.Moves(5)
	if len(ms) != 0 {
		t.Fatal(ms)
	}
}
