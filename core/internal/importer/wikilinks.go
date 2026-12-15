package importer

import "strings"

// Notes imported from Obsidian write links the Obsidian way: [[Note]],
// [[Note|shown]], ![[pic.png]]. Markdown apps know nothing about those, so they
// are rewritten into ordinary relative links at import time. A link whose
// target the importer cannot find is left exactly as written, so nothing is
// silently lost and the note can be fixed by hand later.

// RewriteWikilinks turns the wikilinks of one note into relative Markdown
// links. resolve is given the target as written, without alias, heading or
// size, and returns the plain path of the file it points at, relative to the
// note, or false when the target is unknown. The returned count is how many
// wikilinks were left as written because resolve did not know their target.
//
// Links inside inline code and inside a fenced code block are code, not links,
// and are left untouched.
func RewriteWikilinks(md string, resolve func(target string) (string, bool)) (string, int) {
	var b strings.Builder
	b.Grow(len(md))

	left := 0
	inFence := false
	var fence byte
	fenceLen := 0

	for len(md) > 0 {
		line := md
		rest := ""
		if i := strings.IndexByte(md, '\n'); i >= 0 {
			line, rest = md[:i+1], md[i+1:]
		}
		md = rest

		text := strings.TrimRight(line, "\r\n")
		tail := line[len(text):]

		if n, c := fenceRun(text); n >= 3 {
			if !inFence {
				inFence, fence, fenceLen = true, c, n
				b.WriteString(line)
				continue
			}
			if c == fence && n >= fenceLen {
				inFence = false
				b.WriteString(line)
				continue
			}
		}
		if inFence {
			b.WriteString(line)
			continue
		}

		out, n := rewriteLine(text, resolve)
		left += n
		b.WriteString(out)
		b.WriteString(tail)
	}
	return b.String(), left
}

// fenceRun reports how many fence characters a line starts with, after leading
// spaces, and which character they are. Fewer than three is not a fence.
func fenceRun(line string) (int, byte) {
	s := strings.TrimLeft(line, " \t")
	if s == "" || (s[0] != '`' && s[0] != '~') {
		return 0, 0
	}
	n := 0
	for n < len(s) && s[n] == s[0] {
		n++
	}
	return n, s[0]
}

// rewriteLine rewrites the wikilinks of a single line and reports how many were
// left as written. A link never spans lines.
func rewriteLine(s string, resolve func(target string) (string, bool)) (string, int) {
	var b strings.Builder
	b.Grow(len(s))
	left := 0

	for i := 0; i < len(s); {
		if s[i] == '`' {
			run := 0
			for i+run < len(s) && s[i+run] == '`' {
				run++
			}
			mark := s[i : i+run]
			j := strings.Index(s[i+run:], mark)
			if j < 0 {
				b.WriteString(mark)
				i += run
				continue
			}
			end := i + run + j + run
			b.WriteString(s[i:end])
			i = end
			continue
		}

		embed := false
		open := i
		switch {
		case strings.HasPrefix(s[i:], "![["):
			embed, open = true, i+1
		case strings.HasPrefix(s[i:], "[["):
		default:
			b.WriteByte(s[i])
			i++
			continue
		}

		j := strings.Index(s[open+2:], "]]")
		if j < 0 {
			b.WriteByte(s[i])
			i++
			continue
		}
		end := open + 2 + j
		raw := s[i : end+2]
		inner := s[open+2 : end]

		body, alias := inner, ""
		if k := strings.IndexByte(body, '|'); k >= 0 {
			alias, body = body[k+1:], body[:k]
		}
		target, anchor := body, ""
		if k := strings.IndexByte(target, '#'); k >= 0 {
			target, anchor = target[:k], target[k+1:]
		}
		target = strings.TrimSpace(target)
		// A link to a place in this note has no file to point at.
		if target == "" {
			b.WriteString(raw)
			i = end + 2
			continue
		}

		path, ok := resolve(target)
		if !ok {
			b.WriteString(raw)
			left++
			i = end + 2
			continue
		}

		// An embedded note becomes a plain link: Markdown cannot embed one
		// note inside another. Other embeds keep their "!".
		bang := ""
		if embed && !strings.HasSuffix(strings.ToLower(path), ".md") {
			bang = "!"
		}
		shown := body
		if alias != "" && !embed {
			shown = alias
		}

		b.WriteString(bang)
		b.WriteByte('[')
		b.WriteString(escapeShown(shown))
		b.WriteString("](")
		b.WriteString(escapeLink(path))
		if anchor != "" {
			b.WriteByte('#')
			b.WriteString(headingAnchor(anchor))
		}
		b.WriteByte(')')
		i = end + 2
	}
	return b.String(), left
}

// headingAnchor turns a heading as written into the anchor a Markdown app
// generates for it.
func headingAnchor(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	return strings.ReplaceAll(s, " ", "-")
}

// escapeShown keeps "[" and "]" in link text from ending the link early.
func escapeShown(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		if s[i] == '[' || s[i] == ']' {
			b.WriteByte('\\')
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// escapeLink escapes a plain file path for a Markdown link. Letters outside
// ASCII are kept as they are, which Markdown allows and which keeps the file
// readable.
func escapeLink(p string) string {
	var b strings.Builder
	for i := 0; i < len(p); i++ {
		c := p[i]
		switch {
		case c == ' ' || c == '%' || c == '(' || c == ')' || c == '<' || c == '>' || c < 0x20 || c == 0x7f:
			b.WriteString("%")
			b.WriteByte("0123456789ABCDEF"[c>>4])
			b.WriteByte("0123456789ABCDEF"[c&15])
		default:
			b.WriteByte(c)
		}
	}
	return b.String()
}
