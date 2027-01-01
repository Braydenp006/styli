// Package pdftext reads the text out of PDF pages.
package pdftext

import (
	"bytes"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/ledongthuc/pdf"
)

// ErrEncrypted is returned for a PDF that needs a password to open.
var ErrEncrypted = errors.New("encrypted PDF")

// maxText caps the text one page may give.
const maxText = 20000

// Pages returns the number of pages in a PDF.
func Pages(data []byte) (int, error) {
	r, err := open(data)
	if err != nil {
		return 0, err
	}
	n := 0
	if err := safe(func() error { n = r.NumPage(); return nil }); err != nil {
		return 0, err
	}
	return n, nil
}

// Page returns the text of page n (1-based): the lines in reading order joined with "\n".
// A page with no text gives "" and no error. n out of range, or data that is not a PDF, is an error.
func Page(data []byte, n int) (string, error) {
	d, err := Open(data)
	if err != nil {
		return "", err
	}
	defer d.Close()
	return d.Page(n)
}

// Doc is an opened PDF, so that many of its pages can be read without parsing
// the file again for each. One Doc is not for use by two goroutines at once.
type Doc struct {
	r     *pdf.Reader
	apart *process // set when another process reads it, and then r is not
}

// Open parses a PDF for Doc.Page, in a process of its own where that is possible (see Main). Close it after.
func Open(data []byte) (*Doc, error) {
	if apart {
		return openApart(data)
	}
	return openHere(data)
}

// Close lets go of the PDF.
func (d *Doc) Close() {
	if d != nil && d.apart != nil {
		d.apart.close()
	}
}

func openHere(data []byte) (*Doc, error) {
	r, err := open(data)
	if err != nil {
		return nil, err
	}
	return &Doc{r: r}, nil
}

// Page is as the function Page, for an opened PDF.
func (d *Doc) Page(n int) (string, error) {
	if d.apart != nil {
		return d.apart.page(n)
	}
	r := d.r
	text := ""
	if err := safe(func() error {
		pages := r.NumPage()
		if n < 1 || n > pages {
			return fmt.Errorf("page %d out of range: the file has %d pages", n, pages)
		}
		t, err := r.Page(n).GetPlainText(nil)
		if err != nil {
			return err
		}
		text = t
		return nil
	}); err != nil {
		return "", err
	}
	return clip(lines(text)), nil
}

// ErrTooBig means the PDF claims more objects than its bytes could hold.
var ErrTooBig = errors.New("malformed PDF: it claims more objects than the file could hold")

// A name may spell letters as #xx ("/S#69ze"), and a comment or a sign may sit
// before the number: the PDF library reads all of those, so the check must too.
const (
	numAfter = `(?:[\x00\t\n\f\r ]|%[^\r\n]*)*([+-]?\d+)`
	sizeName = `/(?:S|#53)(?:i|#69)(?:z|#7[aA])(?:e|#65)`
	idxName  = `/(?:I|#49)(?:n|#6[eE])(?:d|#64)(?:e|#65)(?:x|#78)`
)

var (
	sizeRe  = regexp.MustCompile(sizeName + numAfter)
	indexRe = regexp.MustCompile(idxName + `(?:[\x00\t\n\f\r ]|%[^\r\n]*)*\[([^\]]*)\]`)
	xrefRe  = regexp.MustCompile(`(?:^|[\x00\t\n\f\r ])xref(?:[\x00\t\n\f\r ]|%)`)
)

// tooBig reports whether the PDF's cross-reference sizes are bigger than the
// file could hold. The PDF library makes a table that big before reading it,
// and running out of memory is not something Go can recover from, so one
// changed number in a small file would take the whole hub down.
func tooBig(data []byte) bool {
	limit := uint64(len(data))
	// over says a number is not one a real file of this size could hold: too big,
	// negative or not a number at all.
	over := func(s []byte) bool {
		n, err := strconv.ParseInt(string(s), 10, 64)
		return err != nil || n < 0 || uint64(n) > limit
	}
	for _, m := range sizeRe.FindAllSubmatch(data, -1) {
		if over(m[1]) {
			return true
		}
	}
	for _, m := range indexRe.FindAllSubmatch(data, -1) {
		var sum uint64
		for _, f := range pdfTokens(m[1]) {
			if over(f) {
				return true
			}
			n, _ := strconv.ParseInt(string(f), 10, 64)
			if sum += uint64(n); sum > 2*limit {
				return true
			}
		}
	}
	// Each xref table: pairs of "first count" headers, each followed by count
	// three-token entries, up to "trailer". Read by token, as the library reads
	// it, so line breaks (or none) can't hide a header. A run that isn't
	// numbers is not a table (the word "xref" in a page's text, say).
	for _, loc := range xrefRe.FindAllIndex(data, -1) {
		next := tokenizer(data[loc[1]-1:])
		for {
			first, count := next(), next()
			x, err1 := strconv.ParseInt(string(first), 10, 64)
			n, err2 := strconv.ParseInt(string(count), 10, 64)
			if err1 != nil || err2 != nil {
				break
			}
			if x < 0 || n < 0 || uint64(x)+uint64(n) > limit {
				return true
			}
			for k := int64(0); k < 3*n; k++ {
				if next() == nil {
					break
				}
			}
		}
	}
	return false
}

// pdfTokens is every token of b (see tokenizer).
func pdfTokens(b []byte) [][]byte {
	var out [][]byte
	for next, t := tokenizer(b), []byte(nil); ; {
		if t = next(); t == nil {
			return out
		}
		out = append(out, t)
	}
}

// tokenizer returns the tokens of b one at a time, split at PDF white space
// and comments; nil at the end. Only what tooBig needs: numbers and words.
func tokenizer(b []byte) func() []byte {
	i := 0
	return func() []byte {
		for i < len(b) {
			switch c := b[i]; {
			case c == 0 || c == '\t' || c == '\n' || c == '\f' || c == '\r' || c == ' ':
				i++
			case c == '%':
				for i < len(b) && b[i] != '\r' && b[i] != '\n' {
					i++
				}
			default:
				j := i
				for j < len(b) && !bytes.ContainsRune([]byte("\x00\t\n\f\r %"), rune(b[j])) {
					j++
				}
				t := b[i:j]
				i = j
				return t
			}
		}
		return nil
	}
}

func open(data []byte) (r *pdf.Reader, err error) {
	if tooBig(data) {
		return nil, ErrTooBig
	}
	err = safe(func() error {
		var e error
		r, e = pdf.NewReader(bytes.NewReader(data), int64(len(data)))
		return e
	})
	if err != nil {
		if errors.Is(err, pdf.ErrInvalidPassword) {
			return nil, ErrEncrypted
		}
		return nil, err
	}
	return r, nil
}

// safe runs f, turning a panic from the library into an error: it panics on some bad input.
func safe(f func() error) (err error) {
	defer func() {
		if x := recover(); x != nil {
			if e, ok := x.(error); ok {
				err = fmt.Errorf("malformed PDF: %w", e)
			} else {
				err = fmt.Errorf("malformed PDF: %v", x)
			}
		}
	}()
	return f()
}

// lines turns the extractor's raw output into one line per text line: trailing spaces trimmed, blank lines dropped.
func lines(text string) string {
	var out []string
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimRight(line, " \t\r")
		if line != "" {
			out = append(out, line)
		}
	}
	return strings.Join(out, "\n")
}

// clip caps text at maxText bytes, cutting on a rune boundary.
func clip(text string) string {
	if len(text) <= maxText {
		return text
	}
	cut := maxText
	for cut > 0 && !utf8.RuneStart(text[cut]) {
		cut--
	}
	return text[:cut]
}
