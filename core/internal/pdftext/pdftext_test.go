package pdftext

import (
	"bytes"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"testing"
	"unicode/utf8"

	"styli/core/internal/inkdraw"
)

var black = inkdraw.Color{A: 255}

// makePDF builds a PDF with the repo's own writer, one page per drawn string.
func makePDF(pages ...[]string) []byte {
	p := inkdraw.NewPDF()
	for _, page := range pages {
		p.BeginPage(0, 0, 1000, 1400, inkdraw.Color{})
		for _, line := range page {
			p.Text(100, 200, line, 20, black, false, 0)
		}
		p.EndPage()
	}
	return p.Bytes()
}

func TestPages(t *testing.T) {
	for _, test := range []struct {
		data []byte
		want int
	}{
		{makePDF([]string{"one page"}), 1},
		{makePDF([]string{"first"}, []string{"second", "third"}), 2},
		{makePDF(nil, nil, nil), 3},
	} {
		got, err := Pages(test.data)
		if err != nil {
			t.Fatalf("Pages: %v", err)
		}
		if got != test.want {
			t.Errorf("Pages = %d, want %d", got, test.want)
		}
	}
}

func TestPageText(t *testing.T) {
	data := makePDF([]string{"Alpha beta"}, []string{"Gamma delta", "Epsilon"})
	got, err := Page(data, 1)
	if err != nil {
		t.Fatalf("Page 1: %v", err)
	}
	if got != "Alpha beta" {
		t.Errorf("page 1 text = %q, want %q", got, "Alpha beta")
	}
	got, err = Page(data, 2)
	if err != nil {
		t.Fatalf("Page 2: %v", err)
	}
	if got != "Gamma delta\nEpsilon" {
		t.Errorf("page 2 text = %q, want %q", got, "Gamma delta\nEpsilon")
	}
}

func TestPageEmpty(t *testing.T) {
	data := makePDF([]string{"a real line"}, nil)
	got, err := Page(data, 2)
	if err != nil {
		t.Fatalf("empty page: %v", err)
	}
	if got != "" {
		t.Errorf("empty page text = %q, want empty", got)
	}
}

func TestPageOutOfRange(t *testing.T) {
	data := makePDF([]string{"only one"})
	for _, n := range []int{0, 2, -1, 1000} {
		if got, err := Page(data, n); err == nil {
			t.Errorf("Page(%d) = %q, want error", n, got)
		}
	}
}

func TestGarbage(t *testing.T) {
	for _, data := range [][]byte{
		nil,
		[]byte("not a pdf at all"),
		[]byte("%PDF-1.4\ntruncated"),
		bytes.Repeat([]byte("%PDF-1.4\n"), 100),
	} {
		if _, err := Pages(data); err == nil {
			t.Errorf("Pages(%q) gave no error, want one", data)
		}
		if _, err := Page(data, 1); err == nil {
			t.Errorf("Page(%q) gave no error, want one", data)
		}
	}
}

func TestEncrypted(t *testing.T) {
	data := encryptedPDF(t)
	if _, err := Pages(data); !errors.Is(err, ErrEncrypted) {
		t.Errorf("Pages(encrypted) err = %v, want ErrEncrypted", err)
	}
	if _, err := Page(data, 1); !errors.Is(err, ErrEncrypted) {
		t.Errorf("Page(encrypted) err = %v, want ErrEncrypted", err)
	}
}

// encryptedPDF writes a small one-page PDF whose trailer says it is encrypted with
// a password (junk O and U entries, so the empty password never matches).
func encryptedPDF(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	b.WriteString("%PDF-1.4\n")
	offsets := []int64{0}
	begin := func(n int) {
		for len(offsets) <= n {
			offsets = append(offsets, 0)
		}
		offsets[n] = int64(b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n", n)
	}
	begin(1)
	b.WriteString("<< /Type /Catalog /Pages 2 0 R >>\nendobj\n")
	begin(2)
	b.WriteString("<< /Type /Pages /Count 1 /Kids [3 0 R] >>\nendobj\n")
	begin(3)
	b.WriteString("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 200 200] >>\nendobj\n")
	begin(4)
	fmt.Fprintf(&b, "<< /Filter /Standard /V 1 /R 2 /Length 40 /P -4 /O <%s> /U <%s> >>\nendobj\n",
		strings.Repeat("ab", 32), strings.Repeat("cd", 32))
	xref := int64(b.Len())
	fmt.Fprintf(&b, "xref\n0 5\n0000000000 65535 f \n")
	for _, o := range offsets[1:] {
		fmt.Fprintf(&b, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size 5 /Root 1 0 R /Encrypt 4 0 R /ID [<%s> <%s>] >>\nstartxref\n%d\n%%%%EOF\n",
		strings.Repeat("0123456789abcdef", 2), strings.Repeat("0123456789abcdef", 2), xref)
	return b.Bytes()
}

func TestPageTextCap(t *testing.T) {
	long := strings.Repeat("word ", 6000) // 30 KB of ASCII text on one page
	data := makePDF([]string{long})
	got, err := Page(data, 1)
	if err != nil {
		t.Fatalf("Page: %v", err)
	}
	if len(got) > maxText {
		t.Errorf("text is %d bytes, want at most %d", len(got), maxText)
	}
	if !utf8.ValidString(got) {
		t.Error("capped text is not valid UTF-8")
	}
	if !strings.HasPrefix(got, "word word") {
		t.Errorf("capped text starts with %q", got[:20])
	}
}

// One changed number in a valid PDF made the library ask for 128 GB, which Go
// cannot recover from. Such a file is now refused before the library sees it.
func TestHugeSizeIsRefused(t *testing.T) {
	good := makePDF([]string{"hello"})
	if !bytes.Contains(good, []byte("/Size ")) {
		t.Fatalf("test PDF has no /Size: %q", good)
	}
	for name, bad := range map[string][]byte{
		"trailer size": regexpReplace(good, `/Size \d+`, "/Size 16000000000"),
		"xref part":    regexpReplace(good, `(?m)^xref\r?\n0 (\d+)`, "xref\n0 99999999"),
		"index":        append(append([]byte(nil), good...), []byte("\n<< /Type /XRef /Index [0 4000000000] >>\n")...),
		// The library reads tokens, not lines: a header on the same line as an
		// entry, a sign, a #-spelled name or a comment must not hide a size.
		"xref header on an entry's line": regexpReplace(good, `(?m)^xref\r?\n0 (\d+)\r?\n0000000000 65535 f ?\r?\n`, "xref\n0 1 0000000000 65535 f \n3000000000 1 0000000000 00000 n \n0 $1\n0000000000 65535 f \n"),
		"signed size":                    regexpReplace(good, `/Size \d+`, "/Size +16000000000"),
		"escaped name":                   regexpReplace(good, `/Size \d+`, "/S#69ze 16000000000"),
		"comment":                        regexpReplace(good, `/Size \d+`, "/Size %note\n16000000000"),
		"negative index":                 append(append([]byte(nil), good...), []byte("\n<< /Type /XRef /Index [0 -5] >>\n")...),
	} {
		if _, err := Pages(bad); !errors.Is(err, ErrTooBig) {
			t.Errorf("%s: Pages gave %v, want ErrTooBig", name, err)
		}
		if _, err := Page(bad, 1); !errors.Is(err, ErrTooBig) {
			t.Errorf("%s: Page gave %v, want ErrTooBig", name, err)
		}
	}
	if n, err := Pages(good); err != nil || n != 1 {
		t.Fatalf("a good PDF: %d, %v", n, err)
	}
	// The word "xref" in a page's text is not a table.
	if n, err := Pages(makePDF([]string{"see xref tables here"})); err != nil || n != 1 {
		t.Fatalf("a PDF that says xref: %d, %v", n, err)
	}
}

func regexpReplace(b []byte, re, with string) []byte {
	return regexp.MustCompile(re).ReplaceAll(b, []byte(with))
}
