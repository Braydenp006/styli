package inkdraw

import (
	"errors"
	"math"
	"strconv"
	"strings"
	"unicode"
)

// formula is a formula in x, such as "sin(x) / x" or "2x^2 - 3", read and evaluated by hand (nothing is ever run as code);
// a port of Formula in ExprParser.kt. It knows + - * / ^ and brackets, a missing times sign ("2x", "2(x+1)"), the constants
// pi and e, and sin cos tan asin acos atan sinh cosh tanh sqrt abs ln log (base 10) log2 exp floor ceil round sign.
type formula func(x float64) float64

var functions = map[string]func(float64) float64{
	"sin": math.Sin, "cos": math.Cos, "tan": math.Tan, "asin": math.Asin, "acos": math.Acos, "atan": math.Atan,
	"sinh": math.Sinh, "cosh": math.Cosh, "tanh": math.Tanh, "sqrt": math.Sqrt, "abs": math.Abs, "ln": math.Log,
	"log": math.Log10, "log2": math.Log2, "exp": math.Exp, "floor": math.Floor, "ceil": math.Ceil,
	"round": math.RoundToEven, "sign": func(v float64) float64 {
		switch {
		case v > 0:
			return 1
		case v < 0:
			return -1
		}
		return v
	},
}

var errBad = errors.New("bad formula")

// parseFormula is the formula in text, or nil if it is empty or not a formula.
func parseFormula(text string) formula {
	var b strings.Builder
	for _, r := range strings.ToLower(text) {
		if !unicode.IsSpace(r) {
			b.WriteRune(r)
		}
	}
	if b.Len() > maxFormulaLen { // a long chain of terms nests as deep when it is worked out
		return nil
	}
	p := &parser{s: []rune(b.String())}
	f, err := p.expression()
	if err != nil || p.i < len(p.s) {
		return nil
	}
	return f
}

// A formula comes from a page that may come from another device. The parser calls itself once per bracket, and a
// stack overflow is not something Go can recover from, so nesting and length are capped well past any real formula.
const (
	maxFormulaDepth = 200
	maxFormulaLen   = 2000
)

type parser struct {
	s     []rune
	i     int
	depth int
}

func (p *parser) peek() rune {
	if p.i < len(p.s) {
		return p.s[p.i]
	}
	return 0
}

func (p *parser) expression() (formula, error) {
	if p.depth++; p.depth > maxFormulaDepth {
		return nil, errBad
	}
	defer func() { p.depth-- }()
	left, err := p.term()
	if err != nil {
		return nil, err
	}
	for p.peek() == '+' || p.peek() == '-' {
		plus := p.s[p.i] == '+'
		p.i++
		r, err := p.term()
		if err != nil {
			return nil, err
		}
		l := left
		if plus {
			left = func(x float64) float64 { return l(x) + r(x) }
		} else {
			left = func(x float64) float64 { return l(x) - r(x) }
		}
	}
	return left, nil
}

func (p *parser) startsFactor() bool {
	c := p.peek()
	return unicode.IsDigit(c) || c == '.' || unicode.IsLetter(c) || c == '('
}

func (p *parser) term() (formula, error) {
	left, err := p.unary()
	if err != nil {
		return nil, err
	}
	for {
		l := left
		switch c := p.peek(); {
		case c == '*' || c == '/':
			p.i++
			r, err := p.unary()
			if err != nil {
				return nil, err
			}
			if c == '*' {
				left = func(x float64) float64 { return l(x) * r(x) }
			} else {
				left = func(x float64) float64 { return l(x) / r(x) }
			}
		case p.startsFactor(): // "2x", "2(x+1)", "x(x-1)"
			r, err := p.power()
			if err != nil {
				return nil, err
			}
			left = func(x float64) float64 { return l(x) * r(x) }
		default:
			return left, nil
		}
	}
}

func (p *parser) unary() (formula, error) {
	switch p.peek() {
	case '-':
		p.i++
		u, err := p.unary()
		if err != nil {
			return nil, err
		}
		return func(x float64) float64 { return -u(x) }, nil
	case '+':
		p.i++
		return p.unary()
	}
	return p.power()
}

// power: ^ binds tighter than a minus in front, and to the right: -2^2 is -4 and 2^3^2 is 2^9.
func (p *parser) power() (formula, error) {
	base, err := p.atom()
	if err != nil {
		return nil, err
	}
	if p.peek() == '^' {
		p.i++
		e, err := p.unary()
		if err != nil {
			return nil, err
		}
		return func(x float64) float64 { return math.Pow(base(x), e(x)) }, nil
	}
	return base, nil
}

func (p *parser) atom() (formula, error) {
	c := p.peek()
	switch {
	case c == '(':
		p.i++
		e, err := p.expression()
		if err != nil || p.peek() != ')' {
			return nil, errBad
		}
		p.i++
		return e, nil
	case unicode.IsDigit(c) || c == '.':
		return p.number()
	case unicode.IsLetter(c):
		start := p.i
		for unicode.IsLetter(p.peek()) {
			p.i++
		}
		word := string(p.s[start:p.i])
		if unicode.IsDigit(p.peek()) { // log2
			j := p.i
			for j < len(p.s) && unicode.IsDigit(p.s[j]) {
				j++
			}
			if _, ok := functions[word+string(p.s[p.i:j])]; ok {
				word += string(p.s[p.i:j])
				p.i = j
			}
		}
		switch word {
		case "x":
			return func(x float64) float64 { return x }, nil
		case "pi":
			return func(float64) float64 { return math.Pi }, nil
		case "e":
			return func(float64) float64 { return math.E }, nil
		}
		f, ok := functions[word]
		if !ok { // "xpi", "2xe": letters run together are separate factors
			p.i = start
			return p.single()
		}
		if p.peek() != '(' {
			return nil, errBad
		}
		p.i++
		arg, err := p.expression()
		if err != nil || p.peek() != ')' {
			return nil, errBad
		}
		p.i++
		return func(x float64) float64 { return f(arg(x)) }, nil
	}
	return nil, errBad
}

// single is one letter that is x, or pi / e at the front of a run of letters.
func (p *parser) single() (formula, error) {
	if strings.HasPrefix(string(p.s[p.i:]), "pi") {
		p.i += 2
		return func(float64) float64 { return math.Pi }, nil
	}
	switch p.s[p.i] {
	case 'x':
		p.i++
		return func(x float64) float64 { return x }, nil
	case 'e':
		p.i++
		return func(float64) float64 { return math.E }, nil
	}
	return nil, errBad
}

func (p *parser) number() (formula, error) {
	start := p.i
	for unicode.IsDigit(p.peek()) || p.peek() == '.' {
		p.i++
	}
	at := func(k int) rune {
		if p.i+k < len(p.s) {
			return p.s[p.i+k]
		}
		return 0
	}
	// an exponent such as 1e-3, but not the constant e ("2e" is 2 times e)
	if p.peek() == 'e' && (unicode.IsDigit(at(1)) || (at(1) == '-' || at(1) == '+') && unicode.IsDigit(at(2))) {
		p.i += 2
		for unicode.IsDigit(p.peek()) {
			p.i++
		}
	}
	v, err := strconv.ParseFloat(string(p.s[start:p.i]), 64)
	if err != nil {
		return nil, errBad
	}
	return func(float64) float64 { return v }, nil
}
