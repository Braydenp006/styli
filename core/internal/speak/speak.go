// Package speak turns what a person said out loud into a written note, in the shape of a template. The reader first
// picks a template from their one-line descriptions, then gets only that one, with a worked example: a small on-device
// model copes with that far better than with all of them at once. Dates and sums are worked out here, never by the reader.
package speak

import (
	"embed"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
)

//go:embed templates/*.md
var files embed.FS

// Template is a common way to write a note.
type Template struct {
	Name   string
	About  string // what it is for, in a line: what the reader picks by
	Spoken string // an example of what is said
	Text   string // the note that example makes
}

// names is every template, in the order the reader is shown them. Plain, the last, is for what fits no other.
var names = []string{"To-do list", "Shopping or packing list", "Hours", "Expenses", "Journal", "Idea", "Study notes", "Job log", "Steps or recipe", Plain}

// Plain is the template used when no other fits.
const Plain = "Plain note"

// MaxWords is the most speech, in bytes, one note is written from: about a quarter of an hour. With the prompt and the
// answer it fits the 8,192 tokens an on-device model is given (native/llama/styli_llama.cpp).
const MaxWords = 16000

var fileRe = regexp.MustCompile(`(?s)^<!-- about: (.*?) -->\r?\n<!-- spoken: (.*?) -->\r?\n(.*)$`)

// Templates is every template Styli comes with.
func Templates() []Template {
	out := make([]Template, len(names))
	for i, n := range names {
		b, err := files.ReadFile("templates/" + n + ".md")
		m := fileRe.FindStringSubmatch(string(b))
		if err != nil || m == nil {
			panic("speak: template " + n + " is missing or has no about and spoken lines") // built in, so a test sees it first
		}
		out[i] = Template{Name: n, About: m[1], Spoken: m[2], Text: strings.TrimSpace(m[3])}
	}
	return out
}

// PickAsk asks which of ts fits words.
func PickAsk(ts []Template, words string) string {
	var kinds, examples strings.Builder
	for _, t := range ts {
		fmt.Fprintf(&kinds, "%s: %s\n", t.Name, t.About)
		fmt.Fprintf(&examples, "%q is %s\n", t.Spoken, t.Name)
	}
	return "KINDS:\n" + kinds.String() + "\nEXAMPLES:\n" + examples.String() + "\n" + quoted(words) +
		"\nWhich kind of note is this? Answer with its name only."
}

// Picked is the template the reader's answer names, or the plain one.
func Picked(ts []Template, answer string) Template {
	a := strings.ToLower(strings.Trim(strings.TrimSpace(answer), "\"'*`"))
	var plain Template
	for _, t := range ts {
		if strings.HasPrefix(a, strings.ToLower(t.Name)) {
			return t
		}
		if t.Name == Plain {
			plain = t
		}
	}
	return plain
}

// WriteAsk asks for words written as t.
func WriteAsk(t Template, words string, now time.Time) string {
	return "TEMPLATE, " + t.Name + ", for example when this is said:\n<<<\n" + t.Spoken + "\n>>>\nthis is the note:\n" +
		strings.ReplaceAll(t.Text, "{{date}}", now.Format(time.DateOnly)) + "\n\n" + quoted(words) + "\nWrite the note for SPOKEN."
}

func quoted(words string) string {
	return "SPOKEN:\n<<<\n" + strings.NewReplacer("<<<", "", ">>>", "").Replace(words) + "\n>>>\n"
}

var linkRe = regexp.MustCompile(`!?\[([^\]\n]*)\]\([^)\n]*\)`)

// Finish makes the reader's answer into the note: no code fence, comments, HTML or links of its own, the days of a
// table's Date column as dates, and the hours or the money added up. An answer with nothing in it gives the words as
// they were said, so a poor reader never loses them.
func Finish(answer, words string, now time.Time) string {
	a := strings.TrimSpace(strings.ReplaceAll(answer, "\r\n", "\n"))
	if strings.HasPrefix(a, "```") {
		_, a, _ = strings.Cut(a, "\n")
		a = strings.TrimSuffix(strings.TrimSpace(a), "```")
	}
	a = linkRe.ReplaceAllString(a, "$1")
	a = strings.TrimSpace(strings.ReplaceAll(a, "<", "&lt;"))
	if a == "" {
		return strings.TrimSpace(strings.ReplaceAll(words, "<", "&lt;")) + "\n"
	}
	var out []string
	lines := strings.Split(a, "\n")
	for i := 0; i < len(lines); {
		j := i
		for j < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[j]), "|") {
			j++
		}
		if j-i < 3 { // not a table with a row in it
			out = append(out, lines[i])
			i++
			continue
		}
		out = append(out, table(lines[i:j], now)...)
		i = j
	}
	return strings.Join(out, "\n") + "\n"
}

// table fills in one Markdown table: dates, then the hours, or the money and the miles.
func table(lines []string, now time.Time) []string {
	head := cells(lines[0])
	col := map[string]int{}
	for i, h := range head {
		col[strings.ToLower(h)] = i
	}
	rows := make([][]string, 0, len(lines)-2)
	for _, l := range lines[2:] {
		r := cells(l)
		for len(r) < len(head) {
			r = append(r, "?")
		}
		r = r[:len(head)]
		if d, ok := col["date"]; ok {
			r[d] = date(r[d], now)
		}
		rows = append(rows, r)
	}
	total := ""
	start, hasStart := col["start"]
	end, hasEnd := col["end"]
	pause, hasPause := col["break"]
	if _, there := col["total"]; hasStart && hasEnd && hasPause && !there {
		head = append(head, "Total")
		sum, whole := 0.0, true
		for i, r := range rows {
			h, ok := hours(r[start], r[end], r[pause])
			if whole = whole && ok; !ok {
				rows[i] = append(r, "?")
				continue
			}
			sum += h
			rows[i] = append(r, number(h))
		}
		if whole {
			total = "**Total: " + number(sum) + " hours**"
		}
	} else if a, ok := col["amount"]; ok {
		total = amounts(rows, a)
	}
	out := []string{row(head), "|" + strings.Repeat(" --- |", len(head))}
	for _, r := range rows {
		out = append(out, row(r))
	}
	if total != "" {
		out = append(out, "", total)
	}
	return out
}

func cells(line string) []string {
	line = strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(line), "|"), "|")
	out := strings.Split(strings.ReplaceAll(line, `\|`, "\x00"), "|")
	for i, c := range out {
		out[i] = strings.TrimSpace(strings.ReplaceAll(c, "\x00", `\|`))
	}
	return out
}

func row(c []string) string { return "| " + strings.Join(c, " | ") + " |" }

// number writes n with at most two decimals.
func number(n float64) string { return strconv.FormatFloat(math.Round(n*100)/100, 'f', -1, 64) }

// date is the day said as a date: "today", "yesterday", or the last day of that name, today included, since hours and
// money are written down after the fact. Anything else stays as it was said.
func date(said string, now time.Time) string {
	s := strings.TrimPrefix(strings.ToLower(said), "last ")
	back := -1
	switch s {
	case "today", "tonight", "this morning":
		back = 0
	case "yesterday", "last night":
		back = 1
	default:
		for d := time.Sunday; d <= time.Saturday; d++ {
			if s == strings.ToLower(d.String()) {
				back = int(now.Weekday()-d+7) % 7
			}
		}
	}
	if back < 0 {
		return said
	}
	return now.AddDate(0, 0, -back).Format(time.DateOnly)
}

// hours is the time worked, or false when a time can't be read. A break that wasn't said ("?") counts as none, and an
// end before the start is the next day.
func hours(start, end, pause string) (float64, bool) {
	a, ok1 := clock(start)
	b, ok2 := clock(end)
	p, ok3 := minutes(pause)
	if !ok1 || !ok2 || !ok3 {
		return 0, false
	}
	if b < a {
		b += 24 * 60
	}
	n := b - a - p
	return float64(n) / 60, n > 0 && n <= 16*60 // longer is a time heard wrong, such as an AM that was a PM
}

var clockRe = regexp.MustCompile(`(?i)^(\d{1,2})(?::(\d{2}))?\s*([ap])?\.?(?:m\.?)?$`)

// clock reads "8:00 AM", "8 am" or "16:30" as minutes after midnight.
func clock(s string) (int, bool) {
	m := clockRe.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return 0, false
	}
	h, _ := strconv.Atoi(m[1])
	min, _ := strconv.Atoi(m[2])
	if m[3] != "" {
		if h < 1 || h > 12 {
			return 0, false
		}
		h %= 12
		if strings.EqualFold(m[3], "p") {
			h += 12
		}
	}
	return h*60 + min, h < 24 && min < 60 && (m[2] != "" || m[3] != "")
}

var pauseRe = regexp.MustCompile(`(?i)^(\d+(?:\.\d+)?)\s*(m|min|mins|minutes?|h|hr|hrs|hours?)?$`)

// minutes reads a break: "30 min", "1 hour", "1:00", "0", "none" or "?".
func minutes(s string) (int, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	switch s {
	case "", "?", "-", "no", "none":
		return 0, true
	}
	if h, m, ok := strings.Cut(s, ":"); ok {
		a, err1 := strconv.Atoi(h)
		b, err2 := strconv.Atoi(m)
		return a*60 + b, err1 == nil && err2 == nil && a >= 0 && b >= 0 && b < 60
	}
	m := pauseRe.FindStringSubmatch(s)
	if m == nil {
		return 0, false
	}
	n, _ := strconv.ParseFloat(m[1], 64)
	if strings.HasPrefix(m[2], "h") {
		n *= 60
	} else if m[2] == "" && n > 0 && n < 5 {
		return 0, false // "1" may be an hour
	}
	return int(math.Round(n)), true
}

var amountRe = regexp.MustCompile(`(?i)^([$€£]?)\s*(\d+(?:,\d{3})*(?:\.\d+)?)\s*(miles?|km)?$`)

// amounts adds up a column of money and distances ("**Total: $160.50, 48 miles**"), or is "" when one can't be read:
// no total is better than a wrong one. A bare number is money when the others are in one currency.
func amounts(rows [][]string, col int) string {
	sums := map[string]float64{}
	var order []string
	money := ""
	for _, r := range rows {
		m := amountRe.FindStringSubmatch(r[col])
		if m == nil {
			return ""
		}
		n, err := strconv.ParseFloat(strings.ReplaceAll(m[2], ",", ""), 64)
		if err != nil {
			return ""
		}
		unit := m[1]
		if d := strings.ToLower(m[3]); d != "" {
			unit = strings.TrimSuffix(d, "s")
		} else if unit != "" {
			if money != "" && money != unit {
				return ""
			}
			money = unit
		}
		if _, seen := sums[unit]; !seen {
			order = append(order, unit)
		}
		sums[unit] += n
	}
	if bare, ok := sums[""]; ok && money != "" {
		sums[money] += bare
		delete(sums, "")
	}
	var parts []string
	for _, u := range order {
		n, ok := sums[u]
		switch {
		case !ok:
		case u == "mile" && n != 1:
			parts = append(parts, number(n)+" miles")
		case u == "mile", u == "km":
			parts = append(parts, number(n)+" "+u)
		default:
			parts = append(parts, u+strconv.FormatFloat(n, 'f', 2, 64))
		}
	}
	return "**Total: " + strings.Join(parts, ", ") + "**"
}
