// Package pdftext reads the text out of PDF pages.
package pdftext

import (
	"bytes"
	"errors"
	"fmt"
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
	r, err := open(data)
	if err != nil {
		return "", err
	}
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

func open(data []byte) (*pdf.Reader, error) {
	r, err := pdf.NewReader(bytes.NewReader(data), int64(len(data)))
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
