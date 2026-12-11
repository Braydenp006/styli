package pairing

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestBeginningsReadAsTheirWord(t *testing.T) {
	for in, want := range map[string]string{
		"amb anch anv app":        "amber-anchor-anvil-apple",
		"Lant fig cop amphora":    "lantern-fig-copper-amphora",
		"bow bowl bow bowl":       "bow-bowl-bow-bowl", // a whole word is itself, even when another starts the same
		"amber anchor anvil appl": "amber-anchor-anvil-apple",
	} {
		if got, err := NormalizeWords(in); err != nil || got != want {
			t.Errorf("%q: %q %v", in, got, err)
		}
	}
	for _, in := range []string{"am anchor anvil apple", "arc anchor anvil apple", "bo anchor anvil apple"} {
		if _, err := NormalizeWords(in); !errors.Is(err, ErrBadWords) {
			t.Errorf("%q accepted", in)
		}
	}
}

// Every word reads as itself, and a beginning of it reads as another word
// only when that beginning is itself a word ("arch" of "archer").
func TestEveryWordHasABeginningThatReadsAsIt(t *testing.T) {
	for _, w := range words {
		got, ok := expand(w)
		if !ok || got != w {
			t.Fatalf("%q reads as %q", w, got)
		}
		for n := MinPrefix; n < len(w); n++ {
			if got, ok := expand(w[:n]); ok && got != w && !known[w[:n]] {
				t.Fatalf("%q reads as %q", w[:n], got)
			}
		}
	}
}

func TestReadAsTyped(t *testing.T) {
	cases := []struct {
		typed   string
		words   []string
		ready   bool
		problem string
		suggest []string
	}{
		{"", []string{}, false, "", []string{}},
		{"amb", []string{"amber"}, false, "", []string{"amber"}},
		{"bo", []string{""}, false, "", []string{"boar", "bough", "bow", "bowl"}},
		{"bow", []string{"bow"}, false, "", []string{"bow", "bowl"}},
		{"bow ", []string{"bow"}, false, "", []string{}},
		{"xyz ", []string{""}, false, "isn't one of the magic words", []string{}},
		{"xyz", []string{""}, false, "", []string{}}, // still being typed
		{"ar anchor", []string{"", "anchor"}, false, "too short", []string{}},
		{"arc, anch", []string{"", "anchor"}, false, "could be arch, archer", []string{"anchor"}},
		{"amber anchor anvil app", []string{"amber", "anchor", "anvil", "apple"}, true, "", []string{"apple"}},
		{"amber anchor anvil apple arch", []string{"amber", "anchor", "anvil", "apple", "arch"}, false, "That's 5 words", []string{"arch", "archer"}},
	}
	for _, c := range cases {
		r := Read(c.typed)
		if !reflect.DeepEqual(r.Words, c.words) || r.Ready != c.ready || !reflect.DeepEqual(r.Suggest, c.suggest) ||
			(c.problem == "") != (r.Problem == "") || !strings.Contains(r.Problem, c.problem) {
			t.Errorf("%q: %+v", c.typed, r)
		}
	}
	if s := Read("c").Suggest; len(s) != maxSuggest {
		t.Errorf("suggestions not capped: %v", s)
	}
}
