package aiqueue

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"styli/core/internal/ink"
	"styli/core/internal/ink/inkpb"
	"styli/core/internal/inkdraw"
)

// Charts on a page are drawn by the app from typed numbers, so the reader is not asked to read them off the picture: it
// writes a marker, [CHART n], where each one is, and the marker is replaced by the chart's own data (a Mermaid block or a
// table, see inkdraw.ChartMarkdown). A chart whose marker the reader left out goes at the end of the page.

type pageChart struct {
	md    string
	title string
	where string // roughly where on the page, to help the reader match the marker to the picture
}

// pageCharts are the charts on a page, top to bottom, then left to right.
func pageCharts(pg *ink.Page) []pageChart {
	x0, y0, w, h := inkdraw.Frame(pg)
	type at struct {
		m    *inkpb.ChartSet
		x, y float64
	}
	var found []at
	for _, o := range pg.Layers {
		if m, ok := o.Msg.(*inkpb.ChartSet); ok && o.Kind == "chart" {
			found = append(found, at{m, float64(m.X) + float64(m.Width)/2, float64(m.Y) + float64(m.Height)/2})
		}
	}
	sort.SliceStable(found, func(i, j int) bool {
		if d := found[i].y - found[j].y; d < -float64(found[i].m.Height)/2 || d > float64(found[i].m.Height)/2 {
			return d < 0
		}
		return found[i].x < found[j].x
	})
	out := make([]pageChart, 0, len(found))
	for _, f := range found {
		where := []string{"top", "middle", "bottom"}[third(f.y-y0, h)] + " " + []string{"left", "centre", "right"}[third(f.x-x0, w)]
		out = append(out, pageChart{md: inkdraw.ChartMarkdown(f.m), title: strings.Join(strings.Fields(f.m.Title), " "), where: where})
	}
	return out
}

func third(v, of float64) int {
	if of <= 0 {
		return 1
	}
	return min(2, max(0, int(v/of*3)))
}

// chartPrompt is what the reader is told about the page's charts (empty for none).
func chartPrompt(cs []pageChart) string {
	if len(cs) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("This page also has charts that the app drew from typed numbers. Do not transcribe or describe them. " +
		"Where each chart is, write its marker alone on its own line, and nothing for its title, labels or numbers:\n")
	for i, c := range cs {
		fmt.Fprintf(&b, "- [CHART %d]: the chart at the %s of the page", i+1, c.where)
		if c.title != "" {
			fmt.Fprintf(&b, ", titled %q", c.title)
		}
		b.WriteString("\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

// placeCharts puts each chart's Markdown where the reader wrote its marker (as a paragraph of its own), and any chart
// whose marker is missing at the end. Markers are replaced from the highest number down, so [CHART 1] never eats [CHART 10].
func placeCharts(md string, cs []pageChart) string {
	var missing []string
	for i := len(cs) - 1; i >= 0; i-- {
		mark := regexp.MustCompile(fmt.Sprintf(`[ \t]*\n*[ \t]*\[CHART %d\][ \t]*\n*`, i+1))
		if mark.MatchString(md) {
			md = mark.ReplaceAllLiteralString(md, "\n\n"+cs[i].md+"\n\n")
		} else {
			missing = append([]string{cs[i].md}, missing...)
		}
	}
	md = strings.TrimSpace(md)
	for _, m := range missing {
		if md != "" {
			md += "\n\n"
		}
		md += m
	}
	return md
}
