package pdfink

import (
	"math"
	"strconv"
)

// A page's drawing commands ("content stream") are a list of operands
// followed by an operator: "1 0 0 RG 2 w 10 10 m 20 30 l S". Only what a
// line needs is understood here: where it goes (the transform, cm), how it
// is drawn (width, colour, dashes) and how it is painted (S strokes, f fills).
// Everything else is stepped over untouched.

// token is one word of a content stream: an operand (number, name, string,
// array, dict) or an operator, with where it starts and ends in the stream.
type token struct {
	start, end int
	op         string  // the operator, or "" for an operand
	num        float64 // the value of a number operand
	isNum      bool
	isArr      bool // an array operand: [...]
	empty      bool // an array with nothing in it
}

func isSpace(c byte) bool {
	return c == ' ' || c == '\n' || c == '\r' || c == '\t' || c == '\f' || c == 0
}

func isDelim(c byte) bool {
	switch c {
	case '(', ')', '<', '>', '[', ']', '{', '}', '/', '%':
		return true
	}
	return false
}

// tokens splits a content stream into tokens. A stream cut short ends the
// list where it stops; nothing here panics on bad input.
func tokens(b []byte) []token {
	var out []token
	i := 0
	for i < len(b) {
		c := b[i]
		switch {
		case isSpace(c):
			i++
		case c == '%': // a comment, to the end of the line
			for i < len(b) && b[i] != '\n' && b[i] != '\r' {
				i++
			}
		case c == '(':
			s := i
			i = skipString(b, i)
			out = append(out, token{start: s, end: i})
		case c == '<' && i+1 < len(b) && b[i+1] == '<':
			s := i
			i = skipNested(b, i)
			out = append(out, token{start: s, end: i})
		case c == '<': // a hex string
			s := i
			for i < len(b) && b[i] != '>' {
				i++
			}
			i = min(i+1, len(b))
			out = append(out, token{start: s, end: i})
		case c == '[':
			s := i
			i = skipNested(b, i)
			empty := true
			for _, x := range b[s+1 : max(s+1, i-1)] {
				if !isSpace(x) {
					empty = false
					break
				}
			}
			out = append(out, token{start: s, end: i, isArr: true, empty: empty})
		case c == '/':
			s := i
			i++
			for i < len(b) && !isSpace(b[i]) && !isDelim(b[i]) {
				i++
			}
			out = append(out, token{start: s, end: i})
		case c == ')' || c == '>' || c == ']' || c == '{' || c == '}':
			i++ // stray: not ours to judge
		default:
			s := i
			for i < len(b) && !isSpace(b[i]) && !isDelim(b[i]) {
				i++
			}
			w := string(b[s:i])
			if v, err := strconv.ParseFloat(w, 64); err == nil || (w != "" && (w[0] == '-' || w[0] == '+' || w[0] == '.' || (w[0] >= '0' && w[0] <= '9'))) {
				if err != nil {
					v = 0 // a malformed number ("--2") counts as 0, as readers do
				}
				out = append(out, token{start: s, end: i, num: v, isNum: true})
				continue
			}
			out = append(out, token{start: s, end: i, op: w})
			if w == "ID" { // an inline picture's raw bytes run to "EI"
				i = skipInlineImage(b, i)
			}
		}
	}
	return out
}

func skipString(b []byte, i int) int {
	depth := 0
	for i < len(b) {
		switch b[i] {
		case '\\':
			i++
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return i + 1
			}
		}
		i++
	}
	return len(b)
}

// skipNested steps over an array or dict, with strings and nesting inside.
func skipNested(b []byte, i int) int {
	depth := 0
	for i < len(b) {
		switch c := b[i]; {
		case c == '(':
			i = skipString(b, i)
			continue
		case c == '[' || (c == '<' && i+1 < len(b) && b[i+1] == '<'):
			depth++
			if c == '<' {
				i++
			}
		case c == ']' || (c == '>' && i+1 < len(b) && b[i+1] == '>'):
			depth--
			if c == '>' {
				i++
			}
			if depth == 0 {
				return i + 1
			}
		}
		i++
	}
	return len(b)
}

func skipInlineImage(b []byte, i int) int {
	for j := i + 1; j+2 < len(b); j++ {
		if isSpace(b[j]) && b[j+1] == 'E' && b[j+2] == 'I' && (j+3 == len(b) || isSpace(b[j+3])) {
			return j + 3
		}
	}
	return len(b)
}

// matrix is a PDF transform [a b c d e f]: x' = a*x + c*y + e, y' = b*x + d*y + f.
type matrix [6]float64

var identity = matrix{1, 0, 0, 1, 0, 0}

// then is m followed by n (m applied first).
func (m matrix) then(n matrix) matrix {
	return matrix{
		m[0]*n[0] + m[1]*n[2], m[0]*n[1] + m[1]*n[3],
		m[2]*n[0] + m[3]*n[2], m[2]*n[1] + m[3]*n[3],
		m[4]*n[0] + m[5]*n[2] + n[4], m[4]*n[1] + m[5]*n[3] + n[5],
	}
}

func (m matrix) apply(x, y float64) (float64, float64) {
	return m[0]*x + m[2]*y + m[4], m[1]*x + m[3]*y + m[5]
}

// scale is how much m stretches a length, on average over directions.
func (m matrix) scale() float64 { return math.Sqrt(math.Abs(m[0]*m[3] - m[1]*m[2])) }

type gstate struct {
	ctm    matrix
	width  float64
	color  uint32 // stroke colour, 0xRRGGBB
	plain  bool   // the stroke colour is a plain one (not a pattern or an unknown space)
	fill   uint32 // fill colour, 0xRRGGBB
	fplain bool   // the fill colour is a plain one
	dashed bool
	ext    string // the graphics state last set by name (gs), where the stroke's see-through-ness is
}

// pt is a point in page space (PDF points, from the page's bottom left).
type pt struct{ x, y float64 }

// path is one painted path, with where it is written in the stream.
type path struct {
	start, end int      // its bytes, from the first operand of its first part to its painting operator
	spans      [][2]int // the bytes of each piece, when pieces were joined (see chains)
	varied     bool     // joined pieces of different widths: a pressure pen
	subs       [][]pt
	pieces     []int // how many lines and curves make each of subs (before curves are cut into straight pieces)
	curves     int   // curve segments in it
	box        bool  // it has a rectangle (re)
	paint      string
	gs         gstate
}

// paths reads the painted paths of a content stream, outside text and in
// the stream's own drawing only (forms and pictures it calls are not opened).
func paths(b []byte) []path {
	toks := tokens(b)
	var out []path
	gs := gstate{ctm: identity, width: 1, plain: true, fplain: true}
	var stack []gstate
	var cur *path
	var sub []pt
	subPieces := 0
	var at pt // the current point, in the stream's own space
	operands := 0
	inText := false
	closeSub := func() {
		if len(sub) > 0 && cur != nil {
			cur.subs = append(cur.subs, sub)
			cur.pieces = append(cur.pieces, subPieces)
		}
		sub, subPieces = nil, 0
	}
	num := func(i, k int) (float64, bool) { // the k-th of n operands before token i
		j := i - operands + k
		if j < 0 || j >= i || !toks[j].isNum {
			return 0, false
		}
		return toks[j].num, true
	}
	nums := func(i, n int) ([]float64, bool) {
		if operands != n {
			return nil, false
		}
		v := make([]float64, n)
		for k := range v {
			var ok bool
			if v[k], ok = num(i, k); !ok {
				return nil, false
			}
		}
		return v, true
	}
	begin := func(i int) {
		if cur == nil {
			cur = &path{start: toks[i-operands].start, gs: gs}
		}
	}
	add := func(x, y float64) {
		px, py := gs.ctm.apply(x, y)
		sub = append(sub, pt{px, py})
		at = pt{x, y}
	}
	for i, t := range toks {
		if t.op == "" {
			operands++
			continue
		}
		switch t.op {
		case "BT":
			inText = true
		case "ET":
			inText = false
		case "q":
			if len(stack) < 64 {
				stack = append(stack, gs)
			}
		case "Q":
			if n := len(stack); n > 0 {
				gs, stack = stack[n-1], stack[:n-1]
			}
		case "cm":
			if v, ok := nums(i, 6); ok {
				gs.ctm = matrix{v[0], v[1], v[2], v[3], v[4], v[5]}.then(gs.ctm)
			}
		case "w":
			if v, ok := nums(i, 1); ok {
				gs.width = v[0]
			}
		case "d":
			gs.dashed = operands == 2 && toks[i-2].isArr && !toks[i-2].empty
		case "G", "RG", "K":
			if c, ok := colorOf(toks[i-operands : i]); ok {
				gs.color, gs.plain = c, true
			}
		case "SC", "SCN":
			c, ok := colorOf(toks[i-operands : i])
			gs.color, gs.plain = c, ok
		case "g", "rg", "k":
			if c, ok := colorOf(toks[i-operands : i]); ok {
				gs.fill, gs.fplain = c, true
			}
		case "sc", "scn":
			c, ok := colorOf(toks[i-operands : i])
			gs.fill, gs.fplain = c, ok
		case "cs":
			gs.fplain = false
		case "gs":
			if operands == 1 {
				gs.ext = string(b[toks[i-1].start+1 : toks[i-1].end])
			}
		case "CS":
			gs.plain = false // a colour space by name: its colours are not known here until SC
		case "m":
			if v, ok := nums(i, 2); ok && !inText {
				begin(i)
				closeSub()
				add(v[0], v[1])
			}
		case "l":
			if v, ok := nums(i, 2); ok && cur != nil {
				add(v[0], v[1])
				subPieces++
			}
		case "c", "v", "y":
			n := 6
			if t.op != "c" {
				n = 4
			}
			v, ok := nums(i, n)
			if !ok || cur == nil {
				break
			}
			var x1, y1, x2, y2, x3, y3 float64
			switch t.op {
			case "c":
				x1, y1, x2, y2, x3, y3 = v[0], v[1], v[2], v[3], v[4], v[5]
			case "v":
				x1, y1, x2, y2, x3, y3 = at.x, at.y, v[0], v[1], v[2], v[3]
			case "y":
				x1, y1, x2, y2, x3, y3 = v[0], v[1], v[2], v[3], v[2], v[3]
			}
			x0, y0 := at.x, at.y
			for k := 1; k <= 8; k++ { // a curve, as eight straight pieces
				s := float64(k) / 8
				u := 1 - s
				add(u*u*u*x0+3*u*u*s*x1+3*u*s*s*x2+s*s*s*x3, u*u*u*y0+3*u*u*s*y1+3*u*s*s*y2+s*s*s*y3)
			}
			cur.curves++
			subPieces++
		case "h":
			if cur != nil && len(sub) > 0 {
				sub = append(sub, sub[0])
			}
		case "re":
			if _, ok := nums(i, 4); ok && !inText {
				begin(i)
				closeSub()
				cur.box = true
			}
		case "S", "s", "f", "F", "f*", "B", "B*", "b", "b*", "n":
			if cur != nil {
				if t.op == "s" && len(sub) > 0 {
					sub = append(sub, sub[0])
				}
				closeSub()
				cur.end, cur.paint = t.end, t.op
				out = append(out, *cur)
			}
			cur, sub = nil, nil
		case "W", "W*":
			// a clip: the path it is made from is painted by the "n" that follows, never lifted
		default:
			if cur != nil { // anything else inside a path is not one we understand: leave the whole path
				cur.paint = "?"
			}
		}
		operands = 0
	}
	return out
}

// colorOf reads a colour from its operands: one number is grey, three RGB,
// four CMYK. A pattern (a name among them) is not a plain colour.
func colorOf(ops []token) (uint32, bool) {
	v := make([]float64, 0, 4)
	for _, t := range ops {
		if !t.isNum {
			return 0, false
		}
		v = append(v, math.Max(0, math.Min(1, t.num)))
	}
	var r, g, b float64
	switch len(v) {
	case 1:
		r, g, b = v[0], v[0], v[0]
	case 3:
		r, g, b = v[0], v[1], v[2]
	case 4:
		k := 1 - v[3]
		r, g, b = (1-v[0])*k, (1-v[1])*k, (1-v[2])*k
	default:
		return 0, false
	}
	return uint32(math.Round(r*255))<<16 | uint32(math.Round(g*255))<<8 | uint32(math.Round(b*255)), true
}
