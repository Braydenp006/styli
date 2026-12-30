package aiqueue

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/epiclabs-io/diff3"
)

// Part is one page's share of a note, as the AI made it.
type Part struct {
	Name string `json:"name"` // the page's file: what it is known by, since its number changes when pages are added
	Wide bool   `json:"wide,omitempty"`
	Text string `json:"text"`
}

func marker(n int, wide bool) string {
	shape := "portrait"
	if wide {
		shape = "landscape"
	}
	return fmt.Sprintf("<!-- styli:page %d %s -->", n, shape)
}

// section is what follows a page's marker, for text the AI made.
func section(text string) string {
	if text == "" {
		return "\n"
	}
	return "\n" + text + "\n\n"
}

// render is the note the parts make.
func render(parts []Part) string {
	var b strings.Builder
	for i, p := range parts {
		b.WriteString(marker(i+1, p.Wide) + "\n" + section(p.Text))
	}
	return b.String()
}

var markerRe = regexp.MustCompile(`(?m)^<!-- styli:page (\d+) (?:portrait|landscape) -->[ \t]*(?:\n|$)`)

// split takes a note apart at its page markers: what is before the first, and what follows each. ok is false if the
// markers are not those of n pages in order, so that nothing can be said of which text is which page's.
func split(note string, n int) (before string, sections []string, ok bool) {
	at := markerRe.FindAllStringSubmatchIndex(note, -1)
	if len(at) != n || n == 0 {
		return "", nil, false
	}
	for i, m := range at {
		if num, _ := strconv.Atoi(note[m[2]:m[3]]); num != i+1 {
			return "", nil, false
		}
		end := len(note)
		if i+1 < n {
			end = at[i+1][0]
		}
		sections = append(sections, note[m[1]:end])
	}
	return note[:at[0][0]], sections, true
}

// merge is the note with the AI's new reading in it and the person's edits kept. base is what the AI last wrote, next
// what it makes now. Where both changed the same line the person's stays, and clash says that this happened.
func merge(note string, base, next []Part) (out string, clash bool) {
	before, sections, ok := split(note, len(base))
	if !ok { // the markers were edited: the note is one text
		lines, clash := mergeLines(strings.Split(note, "\n"), strings.Split(render(base), "\n"), strings.Split(render(next), "\n"))
		return strings.Join(lines, "\n"), clash
	}
	was := map[string]int{}
	for i, p := range base {
		was[p.Name] = i
	}
	stays := map[string]bool{}
	for _, p := range next {
		stays[p.Name] = true
	}
	// The text of a page that is gone goes with it, unless the person wrote in it: then it stays, after the page before.
	left := map[string]string{} // by the page it comes after
	lead, prev := before, ""
	for i, p := range base {
		if stays[p.Name] {
			prev = p.Name
			continue
		}
		if text := strings.Trim(sections[i], "\n"); text != p.Text && strings.TrimSpace(text) != "" {
			if prev == "" {
				lead = ended(lead) + text + "\n\n"
			} else {
				left[prev] += text + "\n\n"
			}
		}
	}
	var b strings.Builder
	b.WriteString(ended(lead))
	for i, p := range next {
		body := section(p.Text)
		if j, known := was[p.Name]; known {
			text := strings.Trim(sections[j], "\n")
			switch {
			case text == base[j].Text: // not edited
			case p.Text == base[j].Text: // not read differently: not a byte of it changes
				body = ended(sections[j])
			default:
				lines, hit := mergeLines(splitLines(text), splitLines(base[j].Text), splitLines(p.Text))
				clash = clash || hit
				body = section(strings.Join(lines, "\n"))
			}
		}
		b.WriteString(marker(i+1, p.Wide) + "\n" + body)
		if more := left[p.Name]; more != "" {
			b.WriteString(more)
		}
	}
	return b.String(), clash
}

// ended is s with a line end at its end, if it is anything.
func ended(s string) string {
	if s != "" && !strings.HasSuffix(s, "\n") {
		s += "\n"
	}
	return s
}

func splitLines(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

// mergeLines is a three-way merge of lines that never drops a line the person wrote. A plain one calls it a conflict when
// the changes only touch (a line corrected, and more written under it), which is what happens most, so it looks closer.
func mergeLines(mine, base, theirs []string) (out []string, clash bool) {
	for _, r := range diff3.Diff3MergeWithOptions(mine, base, theirs, myers) {
		if r.Conflict == nil {
			out = append(out, r.Ok...)
			continue
		}
		lines, hit := resolve(r.Conflict.A, r.Conflict.O, r.Conflict.B)
		out, clash = append(out, lines...), clash || hit
	}
	return out, clash
}

func resolve(a, o, b []string) (out []string, clash bool) {
	n := len(o)
	starts := func(s []string) bool { return len(s) >= n && slices.Equal(s[:n], o) }
	ends := func(s []string) bool { return len(s) >= n && slices.Equal(s[len(s)-n:], o) }
	switch {
	case slices.Equal(a, b), slices.Equal(b, o):
		return a, false
	case slices.Equal(a, o):
		return b, false
	case n == 0: // both added here
		return slices.Concat(a, b), false
	case starts(b): // the AI only has more under it
		return slices.Concat(a, b[n:]), false
	case ends(b):
		return slices.Concat(b[:len(b)-n], a), false
	case starts(a): // the person only wrote more under it
		return slices.Concat(b, a[n:]), false
	case ends(a):
		return slices.Concat(a[:len(a)-n], b), false
	case len(a) == n && len(b) >= n: // line by line, and what the AI has more of stays under it
		for i := range o {
			switch {
			case a[i] == o[i]:
				out = append(out, b[i])
			default:
				clash = clash || b[i] != o[i] && b[i] != a[i]
				out = append(out, a[i])
			}
		}
		return append(out, b[n:]...), clash
	}
	return a, true
}

// tame makes a reading safe to put in a note: nothing in it can pass for a page marker, the note's tags or a sync
// conflict, whatever was written on the page.
func tame(md string) string {
	lines := strings.Split(strings.ReplaceAll(strings.ToValidUTF8(md, "�"), "\r\n", "\n"), "\n")
	for i, l := range lines {
		l = strings.ReplaceAll(l, "<!-- styli:", "&lt;!-- styli:")
		if strings.HasPrefix(l, "<<<<<<< ") || strings.HasPrefix(l, ">>>>>>> ") {
			l = `\` + l
		}
		lines[i] = l
	}
	return strings.Trim(strings.Join(lines, "\n"), "\n")
}

// myers is the merge's diff: the library's default (a longest common subsequence) grows with the square of the note's
// length and more on repeated lines; an 8000-line note took seconds, against milliseconds this way.
var myers = diff3.MergeOptions{Algorithm: diff3.DiffAlgorithmMyers, ExcludeFalseConflicts: true}

// PageText is page n's text (1 = the first page, in grid order) in a notebook's Markdown: what follows its marker, up to
// the next, with any other styli markers taken out. "" when the page has no text, or the note has no marker for it.
func PageText(note string, n int) string { return PageTexts(note)[n] }

// PageTexts is every page's PageText in one pass over the note.
func PageTexts(note string) map[int]string {
	at := markerRe.FindAllStringSubmatchIndex(note, -1)
	out := make(map[int]string, len(at))
	for i, m := range at {
		num, _ := strconv.Atoi(note[m[2]:m[3]])
		if _, twice := out[num]; twice {
			continue // the first marker of a page counts
		}
		end := len(note)
		if i+1 < len(at) {
			end = at[i+1][0]
		}
		out[num] = strings.TrimSpace(otherMarkerRe.ReplaceAllString(note[m[1]:end], ""))
	}
	return out
}

var otherMarkerRe = regexp.MustCompile(`(?m)^[ \t]*<!-- styli:[^>]*-->[ \t]*(?:\n|$)`)

// PageDescription is what a screen reader says for page n of count of a handwritten note: its converted text, or that it
// has none yet.
func PageDescription(note string, n, count int) string {
	head := "Handwritten page"
	if count > 1 {
		head = fmt.Sprintf("Page %d of %d", n, count)
	}
	if t := PageText(note, n); t != "" {
		return head + ": " + t
	}
	return head + ", not turned into text yet"
}

// line is s up to and with its first line break.
func line(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i+1]
	}
	return s
}

// PageAt is the page of a notebook's Markdown note where the first of words is found (any case), from the page marker
// before it, so a search can open the notebook there. 0 when no word is found or the note has no page markers.
func PageAt(note, words string) int {
	low := strings.ToLower(note)
	at := -1
	for _, w := range strings.Fields(strings.ToLower(words)) {
		if i := strings.Index(low, w); i >= 0 && (at < 0 || i < at) {
			at = i
		}
	}
	if at < 0 {
		return 0
	}
	const marker = "<!-- styli:page "
	for end := min(at+len(marker), len(note)); ; { // back from the word, a line that looks like a marker at a time: the whole note is slow to go through for every hit
		i := strings.LastIndex(note[:end], marker)
		if i < 0 {
			return 0
		}
		if i == 0 || note[i-1] == '\n' {
			if m := markerRe.FindStringSubmatch(line(note[i:])); m != nil {
				page, _ := strconv.Atoi(m[1])
				return page
			}
		}
		end = i
	}
}
