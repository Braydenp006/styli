// Package mobile is the small public surface of the Go core for the Android app, built into an AAR with gomobile
// (see android/README or the Makefile target). gomobile can only bind packages outside internal/, so this wraps the
// pieces the app needs and nothing more; everything it calls stays in internal/. Only simple types cross the
// boundary (strings, numbers, errors), which is what gomobile supports.
package mobile

import (
	"runtime"
	"time"

	"styli/core/internal/aiqueue"
	"styli/core/internal/legal"
	"styli/core/internal/mdrender"
	"styli/core/internal/tour"
)

// Version says which core is inside the app, for the Settings screen and bug reports.
func Version() string {
	return "styli core 0.1 (" + runtime.Version() + " " + runtime.GOOS + "/" + runtime.GOARCH + ")"
}

// TourSample is the first-run tour's sample as JSON (see internal/tour.Sample): a small library, its trash, two
// recordings and a large made-up Nexus map with a path. None of it is a real note.
func TourSample() string {
	b, _ := tour.Sample(time.Now()) // only fixed data: it cannot fail
	return string(b)
}

// PageDescription is what a screen reader says for page n (1 = the first, in grid order) of count pages of a
// handwritten note, from the note's converted Markdown md: the page's text, or that it has none yet.
func PageDescription(md string, n, count int) string { return aiqueue.PageDescription(md, n, count) }

// Legal is the text of one of the documents under Settings, About: "privacy", "accessibility" or "licences" ("" for
// any other name). They are Markdown-like plain text: "# " and "## " lines are headings, blank lines part paragraphs.
func Legal(name string) string { return legal.Text(name) }

// RenderMarkdown turns a note's Markdown into a safe HTML fragment, the same renderer the atrium's web UI uses
// (CommonMark, tables, task lists, strikethrough and $math$; raw HTML in the note is dropped).
func RenderMarkdown(text string) (string, error) {
	out, err := mdrender.Render([]byte(text))
	return string(out), err
}
