package syncdev

import (
	"fmt"
	"math/rand"
	"strings"
	"testing"
	"time"
)

// Random edits on both sides, merged: a line either side wrote is never lost, a side that changed nothing takes the
// other's text, and the same edit on both sides is no conflict. The diff behind the merge was changed for speed, so a
// clash may be drawn over slightly different lines than before, but these must hold for every merge.
func TestMergeOfRandomEditsLosesNothing(t *testing.T) {
	r := rand.New(rand.NewSource(7))
	join := func(x []string) []byte {
		if len(x) == 0 {
			return nil
		}
		return []byte(strings.Join(x, "\n") + "\n")
	}
	count := func(x []string) map[string]int {
		m := map[string]int{}
		for _, l := range x {
			m[l]++
		}
		return m
	}
	for c := 0; c < 3000; c++ {
		var base []string
		for i := 0; i < r.Intn(40); i++ {
			base = append(base, fmt.Sprint("l", r.Intn(6))) // few distinct lines: repeats are the hard case
		}
		edit := func() []string {
			out := append([]string(nil), base...)
			for k := 0; k < r.Intn(6); k++ {
				i := r.Intn(len(out) + 1)
				switch r.Intn(3) {
				case 0:
					out = append(out[:i], append([]string{fmt.Sprint("n", r.Intn(4))}, out[i:]...)...)
				case 1:
					if i < len(out) {
						out = append(out[:i], out[i+1:]...)
					}
				default:
					if i < len(out) {
						out[i] = fmt.Sprint("c", r.Intn(4))
					}
				}
			}
			return out
		}
		a, b := edit(), edit()
		got, clash := merge3(join(a), join(base), join(b))
		out, bm := count(lines(got)), count(base)
		for _, side := range [][]string{a, b} {
			for l, k := range count(side) {
				if k > bm[l] && out[l] < k-bm[l] {
					t.Fatalf("case %d lost %q\nbase %q\nmine %q\ntheirs %q\ngot %q", c, l, base, a, b, got)
				}
			}
		}
		switch {
		case strings.Join(a, "\n") == strings.Join(base, "\n"):
			if clash || strings.Join(lines(got), "\n") != strings.Join(b, "\n") {
				t.Fatalf("case %d: mine unchanged, got %q", c, got)
			}
		case strings.Join(b, "\n") == strings.Join(base, "\n"), strings.Join(a, "\n") == strings.Join(b, "\n"):
			if clash || strings.Join(lines(got), "\n") != strings.Join(a, "\n") {
				t.Fatalf("case %d: theirs unchanged or the same, got %q", c, got)
			}
		}
	}
}

// A long note of repeated lines merges in well under a second (it took 26 seconds with the old diff).
func TestMergeOfALongRepetitiveNoteIsQuick(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	var base []string
	for i := 0; i < 8000; i++ {
		base = append(base, fmt.Sprint("line ", r.Intn(20)))
	}
	edit := func() []byte {
		out := append([]string(nil), base...)
		for k := 0; k < 200; k++ {
			out[r.Intn(len(out))] = fmt.Sprint("x", r.Intn(30))
		}
		return []byte(strings.Join(out, "\n") + "\n")
	}
	a, b := edit(), edit()
	start := time.Now()
	merge3(a, []byte(strings.Join(base, "\n")+"\n"), b)
	if d := time.Since(start); d > 2*time.Second {
		t.Fatalf("took %v", d)
	}
}
