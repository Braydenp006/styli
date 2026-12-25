package speak

import (
	"regexp"
	"slices"
	"strings"
	"time"
)

// Place is where in an open note the person speaks: in a table (its head line), in a list, or in the text.
type Place struct {
	Head  string `json:"head"`
	List  bool   `json:"list"`
	Empty bool   `json:"empty"` // the note says nothing yet
}

// Addition is what goes there. Text is always the whole addition as Markdown that stands on its own, for when the table
// or the list is no longer there; Rows are the table's new lines and Items the list's, without their markers.
type Addition struct {
	Text  string   `json:"text"`
	Rows  []string `json:"rows,omitempty"`
	Items []string `json:"items,omitempty"`
	Why   string   `json:"why,omitempty"` // why these are only the words as they were said, for the person
}

// Template is what the reader fills in for a table or a list, or false for the text, which any template can fit. A table
// with the columns of one of Styli's templates gets its worked example.
func (p Place) Template() (Template, bool) {
	if p.List {
		return Template{Name: "List", Spoken: "um we need to call the plumber and then get two bags of salt", Text: "- Call the plumber\n- Get two bags of salt"}, true
	}
	if p.Head == "" {
		return Template{}, false
	}
	want := asked(cells(p.Head))
	for _, t := range Templates() {
		for _, l := range strings.Split(t.Text, "\n") {
			if strings.HasPrefix(l, "|") && !isRule(l) {
				if slices.EqualFunc(cells(l), want, strings.EqualFold) {
					return t, true
				}
				break
			}
		}
	}
	return Template{Name: "Table", Text: row(want) + "\n|" + strings.Repeat(" --- |", len(want))}, true
}

// asked is the columns the reader fills in: not a time sheet's Total, which is worked out here.
func asked(head []string) []string {
	if s := sheetOf(head); s.total >= 0 {
		return slices.Delete(slices.Clone(head), s.total, s.total+1)
	}
	return head
}

// Read is the reader's answer as the table's rows or the list's items, or false when it holds none. words is
// what was said.
func (p Place) Read(answer, words string, now time.Time) (Addition, bool) {
	lines := strings.Split(clean(answer), "\n")
	var a Addition
	if p.List {
		for _, l := range lines {
			if m := itemRe.FindStringSubmatch(l); m != nil {
				a.Items = append(a.Items, strings.TrimSpace(m[1]))
			}
		}
		a.Text = "- " + strings.Join(a.Items, "\n- ") + "\n"
		return a, len(a.Items) > 0
	}
	from := slices.IndexFunc(lines, isRule)
	if from < 1 {
		return a, false
	}
	to := from + 1
	for to < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[to]), "|") {
		to++
	}
	if to == from+1 {
		return a, false
	}
	head := cells(p.Head)
	got := table(lines[from-1:to], words, now)
	names := cells(got[0])
	for _, l := range got[2:] {
		if !strings.HasPrefix(l, "|") {
			break // the total under it
		}
		from, r, said := cells(l), make([]string, len(head)), false
		for i, h := range head {
			at := slices.IndexFunc(names, func(n string) bool { return strings.EqualFold(n, h) })
			if at < 0 {
				r[i] = "?"
				continue
			}
			r[i] = from[at]
			said = said || r[i] != "?" && r[i] != ""
		}
		if said {
			a.Rows = append(a.Rows, row(r))
		}
	}
	a.Text = row(head) + "\n|" + strings.Repeat(" --- |", len(head)) + "\n" + strings.Join(a.Rows, "\n") + "\n"
	return a, len(a.Rows) > 0
}

// Inside is a whole note, written in the template used, made to sit in the middle of another: a plain one without its
// title, and any other with its headings one level down.
func Inside(note, used string) string {
	lines := strings.Split(note, "\n")
	if used == Plain && strings.HasPrefix(lines[0], "# ") {
		return strings.TrimLeft(strings.Join(lines[1:], "\n"), "\n")
	}
	for i, l := range lines {
		if strings.HasPrefix(l, "#") {
			lines[i] = "#" + l
		}
	}
	return strings.Join(lines, "\n")
}

// itemRe is a list's line: a bullet or a number, and a checkbox if it has one.
var itemRe = regexp.MustCompile(`^\s*(?:[-*+]|\d+[.)])\s+(?:\[[ xX]\]\s+)?(\S.*)$`)

// unknown is a total that can't be worked out, because a row has a time or an amount that can't be read.
const unknown = "**Total: ?**"

// AddRows is the Markdown table block with rows after its last one. Nothing in it changes but the total line Styli wrote
// under it, which is worked out again; one the person changed is left as it is.
func AddRows(block string, rows []string) string {
	lines := strings.Split(strings.TrimRight(block, "\n"), "\n")
	last := 0
	for i, l := range lines {
		if strings.HasPrefix(strings.TrimSpace(l), "|") {
			last = i
		}
	}
	if last < 1 {
		return block
	}
	old := lines[2:max(last+1, 2)]
	out := slices.Concat(lines[:last+1], rows, lines[last+1:])
	if end := len(out) - 1; last < len(lines)-1 {
		if was := strings.TrimSpace(out[end]); was == unknown || was != "" && was == totalLine(lines[0], old) {
			if out[end] = totalLine(lines[0], slices.Concat(old, rows)); out[end] == "" {
				out[end] = unknown
			}
		}
	}
	return strings.Join(out, "\n")
}

// totalLine is the total Styli writes under a table with this head and these rows, or "" when it has none.
func totalLine(head string, lines []string) string {
	h := cells(head)
	rows := make([][]string, len(lines))
	for i, l := range lines {
		r := cells(l)
		for len(r) < len(h) {
			r = append(r, "?")
		}
		rows[i] = r
	}
	s := sheetOf(h)
	if s.total < 0 {
		if a := slices.IndexFunc(h, func(n string) bool { return strings.EqualFold(n, "amount") }); a >= 0 {
			return amounts(rows, a)
		}
		return ""
	}
	sum := 0.0
	for _, r := range rows {
		n, ok := hours(r[s.start], r[s.end], r[s.pause])
		if !ok || r[s.total] != number(n) { // a total the person changed is not ours to add up
			return ""
		}
		sum += n
	}
	return "**Total: " + number(sum) + " hours**"
}

// sheet is where a time sheet's columns are; total is -1 when the head isn't one with a total.
type sheet struct{ start, end, pause, total int }

func sheetOf(head []string) sheet {
	at := func(name string) int {
		return slices.IndexFunc(head, func(n string) bool { return strings.EqualFold(n, name) })
	}
	s := sheet{at("start"), at("end"), at("break"), at("total")}
	if s.start < 0 || s.end < 0 || s.pause < 0 {
		s.total = -1
	}
	return s
}
