// Package mdrender turns a note's Markdown into HTML for the web UI.
//
// Notes are untrusted text: they can come from a PDF, from the AI reader, or
// from any file dropped into the vault. So the renderer runs goldmark in its
// default safe mode: raw HTML in a note is dropped, and links with dangerous
// schemes (javascript:, vbscript:, file:, data: other than a few image types)
// are emptied. On top of that the page's Content-Security-Policy refuses
// inline scripts and any resource from outside the atrium.
//
// It understands CommonMark plus GitHub-style tables, strikethrough, task
// lists and bare-URL links, and $math$ (see math.go).
package mdrender

import (
	"bytes"
	"html"
	"runtime"
	"time"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
)

var md = goldmark.New(goldmark.WithExtensions(extension.GFM, Math))

// goldmark is slow on some Markdown (thousands of link definitions, quotes
// nested thousands deep): a hostile 1 MB note can take over a minute, and a
// render cannot be stopped once it starts. So a note that is too big or nested
// too deep is shown as plain text without trying, at most half the cores render
// at once, and a render that takes longer than Deadline is answered with plain
// text while it finishes in the background, still holding its place.
const (
	MaxSize  = 1 << 20 // bytes of Markdown that will be rendered
	MaxDepth = 64      // quote markers at the start of one line
)

// Deadline is how long Render waits for goldmark before showing plain text.
var Deadline = 3 * time.Second

var slots = make(chan struct{}, max(1, runtime.NumCPU()/2))

// Render converts Markdown to an HTML fragment. It is safe to call from many
// goroutines at once. A note it will not render in time comes back as plain
// text in a <pre>, never as an error.
func Render(src []byte) ([]byte, error) {
	if len(src) > MaxSize || tooDeep(src) {
		return plain(src), nil
	}
	timer := time.NewTimer(Deadline)
	defer timer.Stop()
	select {
	case slots <- struct{}{}:
	case <-timer.C:
		return plain(src), nil
	}
	type result struct {
		html []byte
		err  error
	}
	done := make(chan result, 1)
	go func() {
		defer func() { <-slots }()
		defer func() {
			if recover() != nil { // the note is shown as plain text, not the whole atrium taken down
				done <- result{html: plain(src)}
			}
		}()
		var out bytes.Buffer
		err := md.Convert(src, &out)
		done <- result{out.Bytes(), err}
	}()
	select {
	case r := <-done:
		if r.err != nil {
			return nil, r.err
		}
		return r.html, nil
	case <-timer.C:
		return plain(src), nil
	}
}

// plain shows Markdown as it is written, for a note too costly to render.
func plain(src []byte) []byte {
	return []byte(`<pre class="md-plain">` + html.EscapeString(string(src)) + "</pre>")
}

// tooDeep says whether any line starts with more than MaxDepth quote markers.
func tooDeep(src []byte) bool {
	depth, start := 0, true
	for _, c := range src {
		switch {
		case c == '\n':
			depth, start = 0, true
		case !start:
		case c == '>':
			if depth++; depth > MaxDepth {
				return true
			}
		case c != ' ' && c != '\t':
			start = false
		}
	}
	return false
}
