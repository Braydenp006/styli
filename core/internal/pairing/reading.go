package pairing

import (
	"fmt"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// MinPrefix is how many letters of a word are enough, once they fit only one
// word on the list: "lan" reads as "lantern". A whole word always reads as
// itself, so "bow" is "bow" even though "bowl" starts the same way. This only
// saves typing: the PAKE still runs on the four full words.
const MinPrefix = 3

// sorted is the list in order, for finding the words a beginning fits.
var sorted = func() []string {
	s := append([]string(nil), words...)
	sort.Strings(s)
	return s
}()

// startingWith is every word on the list that starts with p, in order.
func startingWith(p string) []string {
	i := sort.SearchStrings(sorted, p)
	var out []string
	for ; i < len(sorted) && strings.HasPrefix(sorted[i], p); i++ {
		out = append(out, sorted[i])
	}
	return out
}

// expand is the word w stands for: itself if it is on the list, or the one
// word it begins. ok is false when it fits none, or several.
func expand(w string) (word string, ok bool) {
	if known[w] {
		return w, true
	}
	if len(w) < MinPrefix {
		return "", false
	}
	if fits := startingWith(w); len(fits) == 1 {
		return fits[0], true
	}
	return "", false
}

// splitWords cuts what was typed into words the way NormalizeWords does, and
// says whether the last one is still being typed (nothing after it).
func splitWords(typed string) (ws []string, typing bool) {
	sep := func(r rune) bool { return unicode.IsSpace(r) || r == '-' || r == ',' || r == '.' }
	lower := strings.ToLower(typed)
	ws = strings.FieldsFunc(lower, sep)
	if len(ws) > 0 {
		last, _ := utf8.DecodeLastRuneInString(lower)
		typing = !sep(last)
	}
	return ws, typing
}

// Reading is how the magic words being typed read so far, for the screens
// that ask for them: the desktop app's join screen and the tablet's.
type Reading struct {
	// Words is each word typed, as it reads: the full word, or "" where it
	// fits no word or several.
	Words []string `json:"words"`
	// Ready says there are four words and each reads as one word, so Pair
	// can be pressed.
	Ready bool `json:"ready"`
	// Problem is what is wrong with the words finished so far, in a sentence
	// for the screen. Empty while nothing is wrong yet, and when Ready.
	Problem string `json:"problem"`
	// Suggest is up to six words the word being typed could become, for the
	// screen to offer. Empty once a separator follows the last word.
	Suggest []string `json:"suggest"`
}

const maxSuggest = 6

// Read reads the magic words as they are typed. It never says more than
// whether each typed word is on the list, which the list itself says.
func Read(typed string) Reading {
	ws, typing := splitWords(typed)
	r := Reading{Words: make([]string, len(ws)), Suggest: []string{}}
	all := true
	for i, w := range ws {
		full, ok := expand(w)
		r.Words[i] = full
		if !ok {
			all = false
			if r.Problem == "" && !(typing && i == len(ws)-1) {
				r.Problem = problemWith(w)
			}
		}
	}
	if typing {
		last := ws[len(ws)-1]
		if fits := startingWith(last); len(fits) > 1 || (len(fits) == 1 && fits[0] != last) {
			if len(fits) > maxSuggest {
				fits = fits[:maxSuggest]
			}
			r.Suggest = fits
		}
	}
	switch {
	case len(ws) > WordCount && r.Problem == "":
		r.Problem = fmt.Sprintf("That's %d words. The atrium shows %d.", len(ws), WordCount)
	case len(ws) == WordCount && all:
		r.Ready = true
	}
	return r
}

// problemWith says why w reads as no word.
func problemWith(w string) string {
	fits := startingWith(w)
	switch {
	case len(fits) == 0:
		return fmt.Sprintf("“%s” isn't one of the magic words. Check its spelling.", w)
	case len(w) < MinPrefix && len(fits) > 0:
		return fmt.Sprintf("“%s” is too short. Type at least %d letters, or the whole word.", w, MinPrefix)
	default:
		if len(fits) > 3 {
			fits = append(fits[:3:3], "…")
		}
		return fmt.Sprintf("“%s” could be %s. Type more of it.", w, strings.Join(fits, ", "))
	}
}
