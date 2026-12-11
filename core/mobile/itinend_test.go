package mobile

import (
	"context"
	"strings"
	"testing"

	"styli/core/internal/aiqueue"
	"styli/core/internal/syncsrv"
	"styli/core/internal/vault"
)

type tabletEnds struct {
	got   []string
	focus string
}

func (f *tabletEnds) Ending(_ context.Context, ids []string) (string, string, []string, error) {
	f.got = ids
	if ids[0] == "locked" {
		return "", "", ids, aiqueue.ErrNothingToRead
	}
	return "The whole path.", "0123456789abcdef", []string{}, nil
}

func (f *tabletEnds) Quiz(_ context.Context, ids []string, focus string) ([]aiqueue.QuizQuestion, []string, error) {
	f.got, f.focus = ids, focus
	if focus == "bad" {
		return nil, nil, aiqueue.ErrBadQuiz
	}
	return []aiqueue.QuizQuestion{{Question: "Q?", Choices: []string{"a", "b", "c", "d"}, Answer: 1}}, []string{}, nil
}

// The tablet asks the atrium for a path's ending and a quiz; refusals come back in words, and an unpaired tablet says so.
func TestTabletAsksTheAtriumForAnEndingAndAQuiz(t *testing.T) {
	f := &tabletEnds{}
	atriumMore = func(d *syncsrv.Deps, v *vault.Vault) { d.PathEnds = f }
	t.Cleanup(func() { atriumMore = nil })
	_, c, _ := pairedTablet(t, nil)
	js, err := c.ItinEndingJSON(`["b","a"]`)
	if err != nil || !strings.Contains(js, `"text":"The whole path."`) || !strings.Contains(js, `"made":"0123456789abcdef"`) {
		t.Fatalf("%s %v", js, err)
	}
	if strings.Join(f.got, ",") != "b,a" {
		t.Fatalf("asked for %v", f.got)
	}
	js, err = c.ItinQuizJSON(`["a","b"]`, "b")
	if err != nil || !strings.Contains(js, `"answer":1`) || f.focus != "b" {
		t.Fatalf("%s %v (focus %q)", js, err, f.focus)
	}
	if _, err := c.ItinEndingJSON(`["locked"]`); err == nil || !strings.Contains(err.Error(), "locked from the AI") {
		t.Fatalf("locked: %v", err)
	}
	if _, err := c.ItinQuizJSON(`["a"]`, "bad"); err == nil || !strings.Contains(err.Error(), "couldn't be made into a quiz") {
		t.Fatalf("bad quiz: %v", err)
	}
	if _, err := c.ItinQuizJSON(`[]`, ""); err == nil {
		t.Fatal("a quiz of no notes was asked for")
	}
	alone, _ := itinTablet(t, nil)
	if _, err := alone.ItinEndingJSON(`["a"]`); err == nil || !strings.Contains(err.Error(), "pair this tablet") {
		t.Fatalf("unpaired: %v", err)
	}
}
