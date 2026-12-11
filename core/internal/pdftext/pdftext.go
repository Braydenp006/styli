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
	return d.Page(n)
}

// Doc is an opened PDF, so that many of its pages can be read without parsing
// the file again for each. One Doc is not for use by two goroutines at once.
type Doc struct{ r *pdf.Reader }

// Open parses a PDF for Doc.Page.
func Open(data []byte) (*Doc, error) {
	r, err := open(data)
	if err != nil {
		return nil, err
	}
	return &Doc{r}, nil
}

// Page is as the function Page, for an opened PDF.
func (d *Doc) Page(n int) (string, error) {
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

var (
	sizeRe  = regexp.MustCompile(`/Size\s+(\d+)`)
	indexRe = regexp.MustCompile(`/Index\s*\[([\d\s]*)\]`)
	// A line of exactly two numbers is the header of a part of an xref table:
	// the first object number and how many follow.
	subRe = regexp.MustCompile(`(?m)^[ \t]*(\d+)[ \t]+(\d+)[ \t]*\r?$`)
)

// tooBig reports whether the PDF's cross-reference sizes are bigger than the
// file could hold. The PDF library makes a table that big before reading it,
// and running out of memory is not something Go can recover from, so one
// changed number in a small file would take the whole hub down.
func tooBig(data []byte) bool {
	limit := uint64(len(data))
	over := func(s []byte) bool {
		n, err := strconv.ParseUint(string(s), 10, 64)
		return err != nil || n > limit
	}
	for _, m := range sizeRe.FindAllSubmatch(data, -1) {
		if over(m[1]) {
			return true
		}
	}
	for _, m := range indexRe.FindAllSubmatch(data, -1) {
		var sum uint64
		for _, f := range bytes.Fields(m[1]) {
			if over(f) {
				return true
			}
			n, _ := strconv.ParseUint(string(f), 10, 64)
			if sum += n; sum > 2*limit {
				return true
			}
		}
	}
	for _, m := range subRe.FindAllSubmatch(data, -1) {
		if over(m[1]) || over(m[2]) {
			return true
		}
		a, _ := strconv.ParseUint(string(m[1]), 10, 64)
		b, _ := strconv.ParseUint(string(m[2]), 10, 64)
		if a+b > limit {
			return true
		}
	}
	return false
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
