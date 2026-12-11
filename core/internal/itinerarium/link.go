package itinerarium

import (
	"net/url"
	"strings"
)

// Links in a path file are written the standard Markdown way, with a space as
// %20 (and %, (, ), < and > escaped too), so other Markdown apps open them and
// a name with ")" in it no longer ends the link early. In memory an entry's
// Path is the plain file path, so finding the note by its link just works.

// readLink turns a link as written into a plain file path: "%20" becomes a
// space, and <angle brackets> around the link are dropped. A link that does
// not decode cleanly (a bare "%", or one that would decode to a line break)
// is kept as written.
func readLink(s string) string {
	if len(s) >= 2 && s[0] == '<' && s[len(s)-1] == '>' {
		s = s[1 : len(s)-1]
	}
	if !strings.Contains(s, "%") {
		return s
	}
	d, err := url.PathUnescape(s)
	if err != nil {
		return s
	}
	for _, r := range d {
		if r < 0x20 || r == 0x7f {
			return s
		}
	}
	return d
}

// writeLink escapes a plain file path for a Markdown link. Letters outside
// ASCII are kept as they are, which Markdown allows and which keeps the file
// readable.
func writeLink(p string) string {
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

// writeAttr escapes a setting's value inside a styli comment (a piece's
// part). writeLink already escapes spaces and ">", so nothing in it can end
// the comment, and readLink undoes it.
func writeAttr(v string) string { return writeLink(v) }
