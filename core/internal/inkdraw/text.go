package inkdraw

import (
	"strings"
	"unicode/utf8"
)

// Text is Helvetica (which every PDF reader has and which Arial and Liberation Sans match), measured from its widths, so a
// line breaks in the same place on the screen and in the PDF.

// helvetica is the width of each character from space to ~, in thousandths of the size.
var helvetica = [95]uint16{
	278, 278, 355, 556, 556, 889, 667, 191, 333, 333, 389, 584, 278, 333, 278, 278,
	556, 556, 556, 556, 556, 556, 556, 556, 556, 556, 278, 278, 584, 584, 584, 556,
	1015, 667, 667, 722, 722, 667, 611, 778, 722, 278, 500, 667, 556, 833, 722, 778,
	667, 778, 722, 667, 611, 722, 667, 944, 667, 667, 611, 278, 278, 278, 469, 556,
	333, 556, 556, 500, 556, 556, 278, 556, 556, 222, 222, 500, 222, 833, 556, 556,
	556, 556, 333, 500, 278, 556, 500, 722, 500, 500, 500, 334, 260, 334, 584,
}

const (
	boldWider = 1.06  // shortcut: bold is Helvetica's widths a little wider, not Helvetica-Bold's own table
	lineH     = 1.17  // a line's height as a fraction of the size (Android's sans-serif)
	ascent    = 0.93  // the baseline's distance below the top of a line
	average   = 556.0 // a character that is not in the table (anything past ASCII) is as wide as a digit
)

// Width is how wide s is at size.
func Width(s string, size float64, bold bool) float64 {
	w := 0.0
	for _, r := range s {
		if r >= ' ' && r <= '~' {
			w += float64(helvetica[r-' '])
		} else {
			w += average
		}
	}
	if bold {
		w *= boldWider
	}
	return w * size / 1000
}

// Wrap breaks text into lines no wider than width: at spaces, and inside a word that is wider than a line by itself.
func Wrap(text string, width, size float64, bold bool) []string {
	var out []string
	for _, para := range strings.Split(strings.ReplaceAll(text, "\r", ""), "\n") {
		line := ""
		for _, word := range strings.SplitAfter(para, " ") {
			for Width(strings.TrimRight(word, " "), size, bold) > width && utf8.RuneCountInString(word) > 1 { // a word longer than a line
				cut := 1
				rs := []rune(word)
				for cut < len(rs) && Width(string(rs[:cut+1]), size, bold) <= width {
					cut++
				}
				if line != "" {
					out = append(out, strings.TrimRight(line, " "))
					line = ""
				}
				out = append(out, string(rs[:cut]))
				word = string(rs[cut:])
			}
			if line != "" && Width(strings.TrimRight(line+word, " "), size, bold) > width {
				out = append(out, strings.TrimRight(line, " "))
				line = ""
			}
			line += word
		}
		out = append(out, strings.TrimRight(line, " "))
	}
	return out
}

// Block draws text wrapped to width with its top left at (0, 0) (the canvas is moved there), and gives its height.
func Block(c Canvas, lines []string, width, size float64, col Color, bold bool, align int) {
	for i, l := range lines {
		x := 0.0
		switch align {
		case 1:
			x = width / 2
		case 2:
			x = width
		}
		if l != "" {
			c.Text(x, float64(i)*size*lineH+size*ascent, l, size, col, bold, align)
		}
	}
}

// Height is how tall n lines are.
func Height(n int, size float64) float64 { return float64(n) * size * lineH }
