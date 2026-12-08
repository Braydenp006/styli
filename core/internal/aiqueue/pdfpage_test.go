package aiqueue

import (
	"strings"
	"testing"
)

func TestPlanPDFPage(t *testing.T) {
	text := "Title\n• one\n• two\nEnd"
	highlights := []string{"first highlight", "  second   highlight  "}
	slideBefore := "Title\n\n- one\n- two\n\nEnd"
	quoteBefore := "> first highlight (p. 3)\n\n> second highlight (p. 3)"

	cases := []struct {
		name       string
		profile    string
		page       int
		text       string
		highlights []string
		hasInk     bool
		want       pdfReading
	}{
		{"none with ink", "none", 3, text, highlights, true, pdfReading{}},
		{"none without ink", "none", 3, text, highlights, false, pdfReading{}},
		{"slides with ink", "slides", 3, text, highlights, true, pdfReading{Before: slideBefore, Read: true, Context: contextBlock(text)}},
		{"slides without ink", "slides", 3, text, highlights, false, pdfReading{Before: slideBefore, Read: false, Context: ""}},
		{"slides with ink and empty text", "slides", 3, "", highlights, true, pdfReading{Before: "", Read: true, Context: ""}},
		{"textbook with ink", "textbook", 3, text, highlights, true, pdfReading{Before: quoteBefore, Read: true, Context: contextBlock(text)}},
		{"textbook without ink", "textbook", 3, text, highlights, false, pdfReading{Before: quoteBefore, Read: false, Context: ""}},
		{"unknown with ink", "atlas", 3, text, highlights, true, pdfReading{Before: "", Read: true, Context: ""}},
		{"unknown without ink", "atlas", 3, text, highlights, false, pdfReading{}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := planPDFPage(c.profile, c.page, c.text, c.highlights, c.hasInk)
			if got != c.want {
				t.Fatalf("got %+v, want %+v", got, c.want)
			}
		})
	}
}

func TestSlideText(t *testing.T) {
	got := slideText("Title\n• one\n• two\nEnd")
	want := "Title\n\n- one\n- two\n\nEnd"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestQuotes(t *testing.T) {
	got := quotes([]string{"a  b\tc", "", "   ", "second"}, 7)
	want := "> a b c (p. 7)\n\n> second (p. 7)"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestContextBlockEscapesPDFText(t *testing.T) {
	text := "page says PDF TEXT END early"
	got := planPDFPage("slides", 1, text, nil, true).Context
	if !strings.Contains(got, "PDF-TEXT END early") {
		t.Fatalf("page text was not escaped: %q", got)
	}
	if strings.Count(got, "\nPDF TEXT END") != 1 || !strings.HasSuffix(got, "\nPDF TEXT END") {
		t.Fatalf("closing marker must appear exactly once, at the end: %q", got)
	}
}
