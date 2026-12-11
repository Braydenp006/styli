package mobile

import (
	"context"
	"strings"
	"testing"

	"styli/core/internal/aiqueue"
	"styli/core/internal/syncsrv"
	"styli/core/internal/vault"
)

// A piece card on the tablet: the headings of a typed note, and the part under one, read from this tablet's copy.
func TestTabletReadsAPieceOfANote(t *testing.T) {
	c, _ := itinTablet(t, map[string]string{
		"bio.md": "# Cells\nIntro.\n## Krebs cycle\nMakes **ATP**.\n```\n# not a heading\n```\n## Glycolysis\nSplits glucose.\n",
	})
	id := idOf(t, c, "bio.md")
	js, err := c.NoteHeadingsJSON(id)
	if err != nil || js != `{"headings":[{"level":1,"text":"Cells"},{"level":2,"text":"Krebs cycle"},{"level":2,"text":"Glycolysis"}]}` {
		t.Fatalf("%s %v", js, err)
	}
	js, err = c.NoteSectionJSON(id, "krebs cycle")
	if err != nil || !strings.Contains(js, `"found":true`) || !strings.Contains(js, "Makes **ATP**.") || strings.Contains(js, "Splits") {
		t.Fatalf("%s %v", js, err)
	}
	if js, _ := c.NoteSectionJSON(id, "Gone"); js != `{"found":false}` {
		t.Fatal(js)
	}
	if _, err := c.NoteHeadingsJSON("nope"); err == nil {
		t.Fatal("an unknown note had headings")
	}
}

type tabletOverviews struct{ got []string }

func (f *tabletOverviews) Overview(_ context.Context, ids []string) (string, string, error) {
	f.got = ids
	if ids[0] == "locked" {
		return "", "", aiqueue.ErrLockedNote
	}
	return "Cells make energy.", "0123456789abcdef", nil
}

// An overview on the tablet is asked of the atrium, and a refusal comes back in words; an unpaired tablet says so.
func TestTabletAsksTheAtriumForAnOverview(t *testing.T) {
	f := &tabletOverviews{}
	atriumMore = func(d *syncsrv.Deps, v *vault.Vault) { d.Overviews = f }
	t.Cleanup(func() { atriumMore = nil })
	_, c, _ := pairedTablet(t, nil)
	js, err := c.ItinOverviewJSON(`["b","a"]`)
	if err != nil || !strings.Contains(js, `"text":"Cells make energy."`) || !strings.Contains(js, `"made":"0123456789abcdef"`) {
		t.Fatalf("%s %v", js, err)
	}
	if strings.Join(f.got, ",") != "b,a" {
		t.Fatalf("asked for %v", f.got)
	}
	if _, err := c.ItinOverviewJSON(`["locked"]`); err == nil || !strings.Contains(err.Error(), "locked from the AI") {
		t.Fatalf("locked: %v", err)
	}
	if _, err := c.ItinOverviewJSON(`[]`); err == nil {
		t.Fatal("an overview of no notes was asked for")
	}
	alone, _ := itinTablet(t, nil)
	if _, err := alone.ItinOverviewJSON(`["a"]`); err == nil || !strings.Contains(err.Error(), "pair this tablet") {
		t.Fatalf("unpaired: %v", err)
	}
}
