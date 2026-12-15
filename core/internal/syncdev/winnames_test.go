package syncdev

import (
	"os"
	"path/filepath"
	"testing"
)

// A device holding a note whose name Windows cannot use (created outside Styli or by an older build) has its push
// refused with the Windows-name reason, while other notes still sync. Once renamed (even offline across a restart),
// it syncs cleanly.
func TestWindowsNamesPushRefused(t *testing.T) {
	a := newAtrium(t)
	d := a.device(t)

	// Simulate an unportable file placed on disk outside Styli on the device.
	badPath := filepath.Join(d.v.Root(), "CON.md")
	if err := os.WriteFile(badPath, []byte("from device\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := d.v.Rescan(); err != nil {
		t.Fatal(err)
	}
	okNote, err := d.v.CreateNote("good.md", []byte("fine\n"))
	if err != nil {
		t.Fatal(err)
	}

	s := d.sync(t)
	if len(s.Waiting) != 1 || s.Waiting[0].Reason != "This note's name can't be used on Windows" {
		t.Fatalf("waiting: %+v", s.Waiting)
	}
	if _, err := a.v.Get(okNote.ID); err != nil {
		t.Fatalf("other note did not sync: %v", err)
	}
	if _, err := os.Stat(filepath.Join(a.v.Root(), "CON.md")); !os.IsNotExist(err) {
		t.Fatalf("atrium should not have CON.md: %v", err)
	}

	// Device restarts while offline, renames the file, and reconnects.
	d.build()
	if err := os.Rename(badPath, filepath.Join(d.v.Root(), "CON-1.md")); err != nil {
		t.Fatal(err)
	}
	if _, _, err := d.v.Rescan(); err != nil {
		t.Fatal(err)
	}
	if s := d.sync(t); len(s.Waiting) != 0 {
		t.Fatalf("still waiting after rename: %+v", s.Waiting)
	}
	if _, err := os.Stat(filepath.Join(a.v.Root(), "CON-1.md")); err != nil {
		t.Fatalf("renamed note did not reach atrium: %v", err)
	}
}

// A Windows device pulling a note with a name Windows cannot use (e.g. from an older atrium) never writes it and holds
// it with the Windows-name reason. Once the atrium renames it with RenameUnportable, the next pass pulls it cleanly.
func TestWindowsNamesPullHeldOnWindows(t *testing.T) {
	a := newAtrium(t)
	d := a.device(t)
	d.v.ActAsWindows()

	// Unportable note already on a Linux atrium, plus a normal note.
	if err := os.WriteFile(filepath.Join(a.v.Root(), "CON.md"), []byte("from atrium\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := a.v.Rescan(); err != nil {
		t.Fatal(err)
	}
	okNote, err := a.v.CreateNote("good.md", []byte("fine\n"))
	if err != nil {
		t.Fatal(err)
	}

	s := d.sync(t)
	if len(s.Waiting) != 1 || s.Waiting[0].Reason != "This note's name can't be used on Windows" {
		t.Fatalf("waiting: %+v", s.Waiting)
	}
	if _, err := d.v.Get(okNote.ID); err != nil {
		t.Fatalf("other note did not pull: %v", err)
	}
	if _, err := os.Stat(filepath.Join(d.v.Root(), "CON.md")); !os.IsNotExist(err) {
		t.Fatalf("Windows device wrote CON.md: %v", err)
	}

	// Atrium renames unportable notes; device pulls the renamed note on its next pass.
	renamed, err := a.v.RenameUnportable()
	if err != nil || len(renamed) != 1 {
		t.Fatalf("RenameUnportable: %v %+v", err, renamed)
	}
	if s := d.sync(t); len(s.Waiting) != 0 {
		t.Fatalf("still waiting after atrium rename: %+v", s.Waiting)
	}
	if got, err := os.ReadFile(filepath.Join(d.v.Root(), "CON-1.md")); err != nil || string(got) != "from atrium\n" {
		t.Fatalf("pulled note: %q err=%v", got, err)
	}
}
