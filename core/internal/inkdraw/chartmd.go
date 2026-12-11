package inkdraw

import (
	"fmt"
	"math"
	"strings"
	"time"

	"styli/core/internal/ink/inkpb"
)

// ChartMarkdown is a chart written out from its own data, for the AI's Markdown of a page: a chart is drawn from typed
// numbers, so they are copied exactly rather than read back off the picture. Kinds Mermaid draws well become a ```mermaid
// block (a pie or donut, a bar or line chart of one series, a Sankey, a Gantt with dates, a timeline); the rest a table.
// The title, if any, comes first in bold. Long tables stop after maxRows rows with a line saying how many were left out.
func ChartMarkdown(m *inkpb.ChartSet) string {
	c := newChart(m)
	var b strings.Builder
	if t := oneLine(c.title); t != "" {
		b.WriteString("**" + t + "**\n\n")
	}
	if mm := chartMermaid(c); mm != "" {
		b.WriteString("```mermaid\n" + mm + "```\n")
	} else if c.kind == kFunction {
		for _, s := range c.series {
			if trimSpace(s.expr) == "" {
				continue
			}
			fmt.Fprintf(&b, "- %s: y = %s\n", mdCell(nameOr(s.name, "y")), oneLine(s.expr))
		}
		x0, x1 := -10.0, 10.0
		if c.xMax > c.xMin {
			x0, x1 = float64(c.xMin)/1000, float64(c.xMax)/1000
		}
		fmt.Fprintf(&b, "\nDrawn for x from %s to %s.\n", formatNum(x0), formatNum(x1))
	} else {
		if c.kind == kMap {
			b.WriteString("A map of " + mapTitle(c.mapName) + ", each region shaded by its value.\n\n")
		}
		b.WriteString(chartTable(c))
	}
	return strings.TrimRight(b.String(), "\n")
}

const maxRows = 200

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

func nameOr(s, or string) string {
	if t := oneLine(s); t != "" {
		return t
	}
	return or
}

// mdCell is text safe in a Markdown table cell.
func mdCell(s string) string { return strings.ReplaceAll(oneLine(s), "|", `\|`) }

// mq is text safe inside a Mermaid quoted string.
func mq(s string) string { return strings.ReplaceAll(oneLine(s), `"`, "'") }

// dayText is a day number (days since 1970-01-01) as 2026-12-01.
func dayText(days float64) string {
	return time.Unix(int64(math.Floor(days))*86400, 0).UTC().Format("2006-01-02")
}

// cell is series s's value in row i as the table shows it ("" when blank); dates where the chart's axis is dates.
func (c *cht) cell(si, i int) string {
	v, ok := c.series[si].at(i)
	if !ok {
		return ""
	}
	if c.dateAxis && si < 2 && (c.kind == kGantt || c.kind == kTimeline) {
		return dayText(v)
	}
	return formatNum(v)
}

func chartMermaid(c *cht) string {
	n := len(c.categories)
	var b strings.Builder
	title := func(indent string) {
		if t := oneLine(c.title); t != "" {
			b.WriteString(indent + "title " + mq(t) + "\n")
		}
	}
	switch c.kind {
	case kPie, kDonut:
		if len(c.series) == 0 {
			return ""
		}
		b.WriteString("pie\n")
		title("    ")
		any := false
		for i, name := range c.categories {
			if v, ok := c.series[0].at(i); ok && v > 0 {
				fmt.Fprintf(&b, "    \"%s\" : %s\n", mq(nameOr(name, fmt.Sprintf("Slice %d", i+1))), formatNum(v))
				any = true
			}
		}
		if !any {
			return ""
		}
	case kBar, kLine:
		// One series only: Mermaid's xychart has no legend, so several series could not be told apart (they become a table).
		if len(c.series) != 1 || n == 0 || c.stacked || c.percent || c.pyramid {
			return ""
		}
		s := c.series[0]
		vals := make([]string, n)
		for i := range n {
			v, ok := s.at(i)
			if !ok {
				return "" // xychart has no gaps
			}
			vals[i] = formatNum(v)
		}
		cats := make([]string, n)
		for i, name := range c.categories {
			cats[i] = `"` + mq(nameOr(name, fmt.Sprint(i+1))) + `"`
		}
		b.WriteString("xychart-beta")
		if c.horizontal && c.kind == kBar {
			b.WriteString(" horizontal")
		}
		b.WriteString("\n")
		title("    ")
		b.WriteString("    x-axis")
		if t := oneLine(c.xLabel); t != "" {
			b.WriteString(` "` + mq(t) + `"`)
		}
		b.WriteString(" [" + strings.Join(cats, ", ") + "]\n")
		if t := oneLine(c.yLabel); t != "" {
			b.WriteString(`    y-axis "` + mq(t) + "\"\n")
		}
		kind := "bar"
		if c.kind == kLine {
			kind = "line"
		}
		b.WriteString("    " + kind + " [" + strings.Join(vals, ", ") + "]\n")
	case kSankey:
		if len(c.series) == 0 {
			return ""
		}
		b.WriteString("sankey-beta\n")
		any := false
		for i, from := range c.categories {
			to := ""
			if i < len(c.groups) {
				to = c.groups[i]
			}
			v, ok := c.series[0].at(i)
			if !ok || v <= 0 || trimSpace(from) == "" || trimSpace(to) == "" || oneLine(from) == oneLine(to) {
				continue
			}
			fmt.Fprintf(&b, "%s,%s,%s\n", csv(from), csv(to), formatNum(v))
			any = true
		}
		if !any {
			return ""
		}
	case kGantt:
		if !c.dateAxis || len(c.series) < 2 {
			return ""
		}
		b.WriteString("gantt\n")
		title("    ")
		b.WriteString("    dateFormat YYYY-MM-DD\n")
		any := false
		for i, name := range c.categories {
			a, ok1 := c.series[0].at(i)
			e, ok2 := c.series[1].at(i)
			if !ok1 || !ok2 {
				continue
			}
			if e < a {
				a, e = e, a
			}
			task := strings.NewReplacer(":", " ", "#", " ", ";", " ").Replace(nameOr(name, fmt.Sprintf("Task %d", i+1)))
			fmt.Fprintf(&b, "    %s : %s, %s\n", oneLine(task), dayText(a), dayText(e))
			any = true
		}
		if !any {
			return ""
		}
	case kTimeline:
		if len(c.series) == 0 {
			return ""
		}
		b.WriteString("timeline\n")
		title("    ")
		any := false
		for i, name := range c.categories {
			when := c.cell(0, i)
			if when == "" {
				continue
			}
			if len(c.series) > 1 {
				if end := c.cell(1, i); end != "" {
					when += " to " + end
				}
			}
			fmt.Fprintf(&b, "    %s : %s\n", strings.ReplaceAll(when, ":", " "), strings.ReplaceAll(nameOr(name, fmt.Sprintf("Event %d", i+1)), ":", " "))
			any = true
		}
		if !any {
			return ""
		}
	default:
		return ""
	}
	return b.String()
}

// csv is a name as a Mermaid Sankey cell (quoted when it holds a comma or a quote).
func csv(s string) string {
	s = oneLine(s)
	if strings.ContainsAny(s, `,"`) {
		return `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
	}
	return s
}

// chartTable is the chart's data as a Markdown table: a row per category, a column per series (scatter and bubble sets
// give each set X, Y and Size columns), with a Group or To column and a Total mark where the kind has them.
func chartTable(c *cht) string {
	var head []string
	var right []bool
	first := nameOr(c.xLabel, "")
	switch c.kind {
	case kMap:
		first = "Region"
	case kCalendar:
		first = "Date"
	case kSankey:
		first = "From"
	case kHist, kBox:
		first = ""
	}
	rowNames := c.kind != kHist && c.kind != kBox
	if rowNames {
		head, right = append(head, nameOr(first, "Category")), append(right, false)
	}
	xy := c.kind == kScatter || c.kind == kBubble
	shown := len(c.series)
	switch c.kind {
	case kHist, kSankey, kSun, kCalendar, kTree, kMap:
		shown = min(shown, 1)
	case kGantt:
		shown = min(shown, 3)
	case kTimeline:
		shown = min(shown, 2)
	}
	for si := range shown {
		name := nameOr(c.series[si].name, fmt.Sprintf("Series %d", si+1))
		if xy {
			head = append(head, name+" X", name+" Y")
			right = append(right, true, true)
			if c.kind == kBubble {
				head, right = append(head, name+" size"), append(right, true)
			}
		} else {
			head, right = append(head, name), append(right, true)
		}
		if len(c.series[si].errors) > 0 {
			head, right = append(head, name+" ±"), append(right, true)
		}
	}
	groupCol := (c.kind == kTree || c.kind == kSankey) && len(c.groups) > 0
	if groupCol {
		g := "Group"
		if c.kind == kSankey {
			g = "To"
		}
		head, right = append(head, g), append(right, false)
	}
	totals := c.kind == kWaterfall && len(c.totals) > 0
	if totals {
		head, right = append(head, "Total"), append(right, false)
	}
	if len(head) == 0 {
		return ""
	}
	rows := len(c.categories)
	for _, s := range c.series[:shown] {
		rows = max(rows, len(s.values))
	}
	var b strings.Builder
	cells := make([]string, len(head))
	for i, h := range head {
		cells[i] = mdCell(h)
	}
	b.WriteString("| " + strings.Join(cells, " | ") + " |\n|")
	for _, r := range right {
		if r {
			b.WriteString(" ---: |")
		} else {
			b.WriteString(" --- |")
		}
	}
	b.WriteString("\n")
	for i := range min(rows, maxRows) {
		cells = cells[:0]
		if rowNames {
			name := ""
			if i < len(c.categories) {
				name = c.categories[i]
			}
			cells = append(cells, mdCell(name))
		}
		for si := range shown {
			s := c.series[si]
			if xy {
				x, okx := s.xAt(i)
				y, oky := s.at(i)
				if okx && oky {
					cells = append(cells, formatNum(x), formatNum(y))
				} else {
					cells = append(cells, "", "")
				}
				if c.kind == kBubble {
					if z, ok := s.sizeAt(i); ok && okx && oky {
						cells = append(cells, formatNum(z))
					} else {
						cells = append(cells, "")
					}
				}
			} else {
				cells = append(cells, c.cell(si, i))
			}
			if len(s.errors) > 0 {
				if e := s.errAt(i); e > 0 {
					cells = append(cells, formatNum(e))
				} else {
					cells = append(cells, "")
				}
			}
		}
		if groupCol {
			g := ""
			if i < len(c.groups) {
				g = c.groups[i]
			}
			cells = append(cells, mdCell(g))
		}
		if totals {
			if c.totals[i] {
				cells = append(cells, "yes")
			} else {
				cells = append(cells, "")
			}
		}
		b.WriteString("| " + strings.Join(cells, " | ") + " |\n")
	}
	if rows > maxRows {
		fmt.Fprintf(&b, "\n(%d more rows not shown)\n", rows-maxRows)
	}
	return b.String()
}
