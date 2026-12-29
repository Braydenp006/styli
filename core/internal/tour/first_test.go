package tour

import (
	"errors"
	"testing"

	"styli/core/internal/paths"
	"styli/core/internal/vault"
)

func TestFirstNotesAreRealNotesAndJoinIntoAPath(t *testing.T) {
	v, err := vault.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []First{{}, {Subject: "Lisbon"}, {Know: "trams"}, {Subject: " ", Do: "x"}, {Subject: "Lisbon", Do: " \n "}} {
		if _, _, err := MakeFirst(v, f); !errors.Is(err, ErrBlank) {
			t.Errorf("%+v: %v", f, err)
		}
	}
	folder, made, err := MakeFirst(v, First{Subject: "Lisbon: trip?", Know: "The trams are old.", Do: "book the train\n\n  find the tile museum ", Wonder: "  "})
	if err != nil {
		t.Fatal(err)
	}
	if folder != "Lisbon trip" || len(made) != 2 {
		t.Fatalf("%s %+v", folder, made)
	}
	b, _, err := v.ReadNote(made[1].ID)
	if err != nil || string(b) != "# What to do\n\n- [ ] book the train\n- [ ] find the tile museum\n" {
		t.Fatalf("%q %v", b, err)
	}
	g, err := Join(v, "Lisbon trip", []string{made[1].Path, "gone.md", made[0].Path})
	if err != nil {
		t.Fatal(err)
	}
	b, _, _ = v.ReadNote(g.ID)
	p, ok := paths.Parse(string(b))
	if !ok || len(p.Entries) != 2 || p.Entries[0].ID != made[1].ID {
		t.Fatalf("%s", b)
	}
	again, _, err := MakeFirst(v, First{Subject: "lisbon trip", Wonder: "is it warm in May?"})
	if err != nil || again != "lisbon trip (2)" {
		t.Fatalf("a folder already there is left alone: %s %v", again, err)
	}
}
