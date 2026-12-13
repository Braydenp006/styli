package mobile

import (
	"context"
	"strings"
	"testing"

	"styli/core/internal/aiqueue"
	"styli/core/internal/syncsrv"
	"styli/core/internal/vault"
)

type tabletOverviews struct{ got []string }

func (f *tabletOverviews) PathOverview(_ context.Context, ids []string) (string, string, []string, error) {
	f.got = ids
	if ids[0] == "locked" {
		return "", "", ids, aiqueue.ErrNothingToRead
	}
	return "The whole path.", "0123456789abcdef", []string{}, nil
}

// The tablet asks the atrium for a path's overview; refusals come back in words, and an unpaired tablet says so.
func TestTabletAsksTheAtriumForAPathOverview(t *testing.T) {
	f := &tabletOverviews{}
	atriumMore = func(d *syncsrv.Deps, v *vault.Vault) { d.PathOverviews = f }
	t.Cleanup(func() { atriumMore = nil })
	_, c, _ := pairedTablet(t, nil)
	js, err := c.PathOverviewJSON(`["b","a"]`)
	if err != nil || !strings.Contains(js, `"text":"The whole path."`) || !strings.Contains(js, `"made":"0123456789abcdef"`) {
		t.Fatalf("%s %v", js, err)
	}
	if strings.Join(f.got, ",") != "b,a" {
		t.Fatalf("asked for %v", f.got)
	}
	if _, err := c.PathOverviewJSON(`["locked"]`); err == nil || !strings.Contains(err.Error(), "locked from the AI") {
		t.Fatalf("locked: %v", err)
	}
	if _, err := c.PathOverviewJSON(`[]`); err == nil {
		t.Fatal("an overview of no notes was asked for")
	}
	alone, _ := pathTablet(t, nil)
	if _, err := alone.PathOverviewJSON(`["a"]`); err == nil || !strings.Contains(err.Error(), "pair this device") {
		t.Fatalf("unpaired: %v", err)
	}
}
