package aiqueue

import (
	"fmt"
	"math/rand"
	"slices"
	"strings"
	"testing"
)

func pt(name, text string) Part { return Part{Name: name, Text: text} }

func TestMergeLines(t *testing.T) {
	for _, c := range []struct {
		name, mine, base, theirs, want string
		clash                          bool
	}{
		{"a line fixed, more written under it", "a b C!", "a b c", "a b c d e", "a b C! d e", false},
		{"a line fixed, the next read differently", "a B! c d", "a b c d", "a b c2 d", "a B! c2 d", false},
		{"a line fixed, the one above it read differently", "a B! c", "a b c", "a2 b c", "a2 B! c", false},
		{"more written above a fixed line", "A! b", "a b", "x a b", "x A! b", false},
		{"the person added under what was read differently", "a b mine", "a b", "a b2", "a b2 mine", false},
		{"both added in one place", "a mine b", "a b", "a ai b", "a mine ai b", false},
		{"the same line by both", "a B! c", "a b c", "a b2 c", "a B! c", true},
		{"the same line by both, and more under it", "a B!", "a b", "a b2 c", "a B! c", true},
		{"a line taken out, then read differently", "a c", "a b c", "a b2 c", "a c", true},
		{"the same change by both", "a x", "a b", "a x", "a x", false},
		{"nothing of the person's", "a b", "a b", "q r s", "q r s", false},
		{"everything gone in the new reading", "a B!", "a b", "", "a B!", true},
	} {
		f := strings.Fields
		got, clash := mergeLines(f(c.mine), f(c.base), f(c.theirs))
		if strings.Join(got, " ") != c.want || clash != c.clash {
			t.Errorf("%s: %q %v, want %q %v", c.name, strings.Join(got, " "), clash, c.want, c.clash)
		}
	}
}

func TestMergePages(t *testing.T) {
	base := []Part{pt("p1", "one\n\nuno"), pt("p2", "two\n\ndos")}
	note := render(base)
	edit := func(old, new string) string {
		if !strings.Contains(note, old) {
			t.Fatal(old)
		}
		return strings.Replace(note, old, new, 1)
	}
	m := func(n int) string { return fmt.Sprintf("<!-- styli:page %d portrait -->\n", n) }
	for _, c := range []struct {
		name, note string
		next       []Part
		want       string
	}{
		{"nothing edited", note, []Part{pt("p1", "1"), pt("p2", "2")}, m(1) + "\n1\n\n" + m(2) + "\n2\n\n"},
		{"a page put before an edited one", edit("dos", "DOS!"), []Part{pt("p1", "one\n\nuno"), pt("new", "between"), pt("p2", "two\n\ndos")},
			m(1) + "\none\n\nuno\n\n" + m(2) + "\nbetween\n\n" + m(3) + "\ntwo\n\nDOS!\n\n"},
		{"pages put in another order", edit("dos", "DOS!"), []Part{pt("p2", "two\n\ndos"), pt("p1", "one\n\nuno")},
			m(1) + "\ntwo\n\nDOS!\n\n" + m(2) + "\none\n\nuno\n\n"},
		{"a page not read differently keeps every byte", edit("two\n\ndos\n\n", "two\n\n\n   dos  \n"), []Part{pt("p1", "1"), pt("p2", "two\n\ndos")},
			m(1) + "\n1\n\n" + m(2) + "\ntwo\n\n\n   dos  \n"},
		{"a page deleted, not edited", note, []Part{pt("p1", "one\n\nuno")}, m(1) + "\none\n\nuno\n\n"},
		{"a page deleted, edited", edit("dos", "DOS!"), []Part{pt("p1", "one\n\nuno")}, m(1) + "\none\n\nuno\n\ntwo\n\nDOS!\n\n"},
		{"the first page deleted, edited", edit("uno", "UNO!"), []Part{pt("p2", "two\n\ndos")}, "one\n\nUNO!\n\n" + m(1) + "\ntwo\n\ndos\n\n"},
		{"tags before the first page", "<!-- styli:tags a, b -->\n\n" + note, []Part{pt("p1", "1"), pt("p2", "two\n\ndos")},
			"<!-- styli:tags a, b -->\n\n" + m(1) + "\n1\n\n" + m(2) + "\ntwo\n\ndos\n\n"},
		{"the marker taken out", edit(m(2), ""), []Part{pt("p1", "one\n\nuno"), pt("p2", "two\n\ndos\n\ntres")},
			m(1) + "\none\n\nuno\n\n\ntwo\n\ndos\n\ntres\n\n"},
		{"no line end at the end", strings.TrimRight(edit("dos", "DOS!"), "\n"), []Part{pt("p1", "one\n\nuno"), pt("p2", "two\n\ndos"), pt("p3", "three")},
			m(1) + "\none\n\nuno\n\n" + m(2) + "\ntwo\n\nDOS!\n" + m(3) + "\nthree\n\n"},
	} {
		if got, clash := merge(c.note, base, c.next); got != c.want || clash {
			t.Errorf("%s (clash %v):\n%q\nwant\n%q", c.name, clash, got, c.want)
		}
	}
}

// Whatever the person did and whatever the AI reads next, no line the person wrote is ever lost, and what was not edited is
// exactly the new reading.
func TestMergeNeverLosesALine(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	n := 0
	line := func(who string) string { n++; return fmt.Sprintf("%s%d", who, n) }
	change := func(text, who string) string {
		ls := splitLines(text)
		for range r.Intn(4) {
			i := r.Intn(len(ls) + 1)
			switch k := r.Intn(4); {
			case k == 0 && i < len(ls):
				ls = slices.Delete(slices.Clone(ls), i, i+1)
			case k == 1 && i < len(ls):
				ls = slices.Clone(ls)
				ls[i] = line(who)
			case k == 2:
				ls = slices.Insert(slices.Clone(ls), i, "", line(who))
			default:
				ls = slices.Insert(slices.Clone(ls), i, line(who))
			}
		}
		return strings.Trim(strings.Join(ls, "\n"), "\n")
	}
	for range 20000 {
		var base, next []Part
		for i := range 1 + r.Intn(4) {
			var ls []string
			for range r.Intn(6) {
				ls = append(ls, []string{line("base"), "same", ""}[r.Intn(3)])
			}
			base = append(base, pt(fmt.Sprint("p", i), strings.Trim(strings.Join(ls, "\n"), "\n")))
		}
		for _, p := range base {
			if r.Intn(8) > 0 {
				next = append(next, pt(p.Name, change(p.Text, "ai")))
			}
			if r.Intn(6) == 0 {
				next = append(next, pt(line("new"), line("ai")))
			}
		}
		if r.Intn(5) == 0 {
			r.Shuffle(len(next), func(i, j int) { next[i], next[j] = next[j], next[i] })
		}
		note := render(base)
		if got, clash := merge(note, base, next); got != render(next) || clash {
			t.Fatalf("not edited, but not the new reading:\n%q\n%q", got, render(next))
		}
		edited := slices.Clone(base)
		for i := range edited {
			edited[i].Text = change(edited[i].Text, "mine")
		}
		note = render(edited)
		if r.Intn(4) == 0 {
			note = line("mine") + "\n" + note
		}
		if r.Intn(6) == 0 { // a marker damaged
			note = strings.Replace(note, "styli:page 1 ", "styli:page 7 ", 1)
		}
		got, _ := merge(note, base, next)
		for _, l := range strings.Split(note, "\n") {
			if strings.HasPrefix(l, "mine") && !slices.Contains(strings.Split(got, "\n"), l) {
				t.Fatalf("lost %q\nnote %q\nbase %q\nnext %q\ngot  %q", l, note, render(base), render(next), got)
			}
		}
	}
}

func TestTame(t *testing.T) {
	got := tame("\n<!-- styli:page 9 portrait -->\n<<<<<<< this device\n=======\n>>>>>>> atrium\nHeading\n=======\r\n\xff\n")
	if strings.Contains(got, "<!-- styli:") || strings.Contains(got, "\n<<<<<<<") || strings.Contains(got, "\n>>>>>>>") || !strings.HasSuffix(got, "Heading\n=======\n�") {
		t.Fatalf("%q", got)
	}
}

func TestPageAtMarkers(t *testing.T) {
	const p3, p9 = "<!-- styli:page 3 portrait -->\n", "<!-- styli:page 9 landscape -->\n"
	for _, c := range []struct {
		note, words string
		want        int
	}{
		{p3 + "apple\n" + p9 + "pear\n", "PEAR", 9},
		{p3 + "apple\n" + p9 + "pear\n", "pear apple", 3},
		{p3 + "x\n" + p9 + "y\n", "landscape", 9},                   // the word is in a marker
		{p3 + "a <!-- styli:page 9 portrait --> pear\n", "pear", 3}, // not at the start of its line
		{p3 + "<!-- styli:page x portrait -->\npear", "pear", 3},    // not a marker
		{"pear\n" + p3, "pear", 0},
		{p3, "kiwi", 0},
	} {
		if got := PageAt(c.note, c.words); got != c.want {
			t.Errorf("%q, %q: page %d, want %d", c.note, c.words, got, c.want)
		}
	}
}
