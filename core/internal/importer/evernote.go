package importer

import (
	"bytes"
	"crypto/md5"
	"encoding/base64"
	"encoding/hex"
	"encoding/xml"
	"fmt"
	"io"
	"path"
	"regexp"
	"strconv"
	"strings"
	"testing/fstest"
	"time"
	"unicode"

	"golang.org/x/net/html"

	"styli/core/internal/vault"
)

// Evernote: one .enex file holds a whole export as XML, each note a title,
// dates, tags and an ENML (XHTML) body with its attachments in it. ImportEnex
// turns an export into Markdown notes and their files, then hands the lot to
// ImportTree, so the folder, names and links are handled as any other folder.

// enexHead is how much of a file IsEnex looks into for the export's root.
const enexHead = 4096

// IsEnex says whether a file is an Evernote export, by its name or by the
// first few bytes of it.
func IsEnex(name string, data []byte) bool {
	if strings.EqualFold(path.Ext(name), ".enex") {
		return true
	}
	if len(data) > enexHead {
		data = data[:enexHead]
	}
	return bytes.Contains(data, []byte("<en-export"))
}

type enexNote struct {
	Title      string         `xml:"title"`
	Created    string         `xml:"created"`
	Updated    string         `xml:"updated"`
	Tags       []string       `xml:"tag"`
	Content    string         `xml:"content"`
	Attributes enexAttributes `xml:"note-attributes"`
	Resources  []enexResource `xml:"resource"`
}

type enexAttributes struct {
	SourceURL string `xml:"source-url"`
}

type enexResource struct {
	Data       enexData `xml:"data"`
	Mime       string   `xml:"mime"`
	Attributes struct {
		FileName string `xml:"file-name"`
	} `xml:"resource-attributes"`
}

type enexData struct {
	Encoding string `xml:"encoding,attr"`
	Text     string `xml:",chardata"`
}

// enexFile is one attachment, as the note's body names it.
type enexFile struct {
	file string // its name in _resources
	name string // its own name, shown in the note
	mime string
}

// enex carries what an export's notes share while they are turned into
// Markdown: the notes' names (for the links between them), the attachments
// and what had to be left out.
type enex struct {
	links    map[string]string // a note's title, lower case → its file name
	resNames map[string]bool   // names taken in _resources, lower case
	skips    map[string]int    // what was left out, for the report
	fsys     fstest.MapFS      // the notes and their files, as they are written
}

func (e *enex) skip(what string, n int) { e.skips[what] += n }

// ImportEnex reads an Evernote .enex export: every note becomes a Markdown
// note named after its title, its pictures, PDFs and other attachments go
// under _resources/ where the note had them. The new folder is named after
// the export.
func ImportEnex(name string, data []byte, destParent string, notebooks bool) (string, *TreeReport, error) {
	fsys, skips, err := enexFS(name, data)
	if err != nil {
		return "", nil, err
	}
	folder, rep, err := ImportTree(fsys, strings.TrimSuffix(name, path.Ext(name)), destParent, notebooks)
	if rep != nil {
		for what, n := range skips {
			rep.Skipped = addSkip(rep.Skipped, what, n)
		}
	}
	return folder, rep, err
}

// enexFS is an export's notes and attachments as files, with names every
// device can hold (so the links between them need no fixing), and what was
// left out.
func enexFS(name string, data []byte) (fstest.MapFS, map[string]int, error) {
	notes, cut, err := parseEnex(name, data)
	if err != nil {
		return nil, nil, err
	}
	e := &enex{
		links:    map[string]string{},
		resNames: map[string]bool{},
		skips:    map[string]int{},
		fsys:     fstest.MapFS{},
	}
	if cut {
		e.skip("rest of the export: it is damaged after the last note here", 1)
	}
	taken := map[string]bool{}
	titles := make([]string, len(notes))
	for i := range notes {
		title := uniqueName(taken, portable(exTitle(notes[i].Title)))
		titles[i] = title
		if k := strings.ToLower(strings.TrimSpace(notes[i].Title)); e.links[k] == "" { // links name a note by its own title
			e.links[k] = title + ".md"
		}
	}
	for i := range notes {
		n := &notes[i]
		files := e.resources(n)
		body := e.body(n.Content, files)
		text := body
		if fm := frontmatter(n); fm != "" {
			text = fm + "\n" + body
		}
		e.fsys[titles[i]+".md"] = &fstest.MapFile{Data: []byte(text)}
	}
	return e.fsys, e.skips, nil
}

// parseEnex reads the notes out of an export, one at a time. cut
// says the export is damaged partway: the notes from there on are missing.
func parseEnex(name string, data []byte) (notes []enexNote, cut bool, err error) {
	d := xml.NewDecoder(bytes.NewReader(data))
	d.Strict = false
	d.Entity = xml.HTMLEntity
	d.CharsetReader = func(_ string, r io.Reader) (io.Reader, error) { return r, nil }
	notEnough := fmt.Errorf("%w: %s", ErrNotRecognised, name)
	for {
		tok, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			if len(notes) == 0 {
				return nil, false, notEnough
			}
			return notes, true, nil // a broken end of the export keeps the notes read so far
		}
		start, ok := tok.(xml.StartElement)
		if !ok || start.Name.Local != "note" {
			continue
		}
		var n enexNote
		if err := d.DecodeElement(&n, &start); err != nil {
			if len(notes) == 0 {
				return nil, false, notEnough
			}
			return notes, true, nil
		}
		notes = append(notes, n)
	}
	if len(notes) == 0 {
		return nil, false, notEnough
	}
	return notes, false, nil
}

// exTitle is a note's name as a file: trimmed, no slashes.
func exTitle(t string) string {
	t = strings.TrimSpace(t)
	t = strings.ReplaceAll(t, "/", "-")
	t = strings.ReplaceAll(t, "\\", "-")
	if t == "" {
		return "Untitled"
	}
	return t
}

// uniqueName gives name as it is, or with " 2", " 3" before the extension
// when it is taken, and records it.
func uniqueName(taken map[string]bool, name string) string {
	stem, ext := splitExt(name)
	try := name
	for n := 2; taken[strings.ToLower(try)]; n++ {
		try = fmt.Sprintf("%s %d%s", stem, n, ext)
	}
	taken[strings.ToLower(try)] = true
	return try
}

// frontmatter is a note's YAML frontmatter, a line each for what it has.
func frontmatter(n *enexNote) string {
	var b strings.Builder
	if t, ok := exTime(n.Created); ok {
		b.WriteString("created: " + t + "\n")
	}
	if t, ok := exTime(n.Updated); ok {
		b.WriteString("updated: " + t + "\n")
	}
	var tags []string
	for _, tag := range n.Tags {
		if tag = strings.TrimSpace(tag); tag == "" {
			continue
		}
		if strings.ContainsAny(tag, " ,\":#[]{}'&*!|>%@`") { // anything YAML would read as more than a word
			tag = strconv.Quote(tag)
		}
		tags = append(tags, tag)
	}
	if len(tags) > 0 {
		b.WriteString("tags: [" + strings.Join(tags, ", ") + "]\n")
	}
	if src := strings.TrimSpace(n.Attributes.SourceURL); src != "" {
		if strings.Contains(src, ": ") || strings.Contains(src, " #") || strings.ContainsAny(src[:1], "\"'[{&*!|>%@`") {
			src = strconv.Quote(src)
		}
		b.WriteString("source: " + src + "\n")
	}
	if b.Len() == 0 { // nothing to say: no frontmatter at all
		return ""
	}
	return "---\n" + b.String() + "---\n"
}

// exTime is an Evernote date as RFC 3339, or false when it isn't one.
func exTime(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", false
	}
	t, err := time.Parse("20060102T150405Z", s)
	if err != nil {
		return "", false
	}
	return t.UTC().Format(time.RFC3339), true
}

// resources writes a note's attachments under _resources/ and says what each
// one is, by the hash its body names it with.
func (e *enex) resources(n *enexNote) map[string]enexFile {
	out := map[string]enexFile{}
	for _, res := range n.Resources {
		data, ok := exBase64(res.Data.Text)
		if !ok {
			e.skip("attachment that couldn't be read", 1)
			continue
		}
		sum := md5.Sum(data)
		hash := hex.EncodeToString(sum[:])
		if _, seen := out[hash]; seen {
			continue // the same file twice
		}
		name := strings.TrimSpace(res.Attributes.FileName)
		name = strings.ReplaceAll(name, "/", "-")
		name = strings.ReplaceAll(name, "\\", "-")
		if name == "" {
			name = hash + exExt(res.Mime)
		}
		if vault.WindowsShortcut(name) {
			e.skip("Windows shortcut file", 1)
			continue
		}
		file := uniqueName(e.resNames, portable(name))
		e.fsys["_resources/"+file] = &fstest.MapFile{Data: data}
		out[hash] = enexFile{file: file, name: name, mime: res.Mime}
	}
	return out
}

// exBase64 reads attachment data, which is base64 with line breaks in it.
func exBase64(s string) ([]byte, bool) {
	s = strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, s)
	data, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		return nil, false
	}
	return data, true
}

// exExt is the extension an attachment gets when it has no name of its own.
func exExt(mime string) string {
	m := strings.ToLower(strings.TrimSpace(mime))
	if i := strings.IndexByte(m, ';'); i >= 0 {
		m = strings.TrimSpace(m[:i])
	}
	switch {
	case strings.HasPrefix(m, "image/png"):
		return ".png"
	case strings.HasPrefix(m, "image/jpeg"), m == "image/jpg":
		return ".jpg"
	case strings.HasPrefix(m, "image/gif"):
		return ".gif"
	case strings.HasPrefix(m, "application/pdf"):
		return ".pdf"
	}
	return ".bin"
}

// body is a note's ENML as Markdown.
func (e *enex) body(enml string, files map[string]enexFile) string {
	// The HTML parser does not know Evernote's own empty elements, so <en-media/> would take in everything after it.
	enml = selfClosing.ReplaceAllString(enml, "<$1$2></$1>")
	doc, err := html.Parse(strings.NewReader(enml))
	if err != nil {
		return ""
	}
	root := findENNote(doc)
	if root == nil {
		root = findBody(doc)
	}
	if root == nil {
		return ""
	}
	r := &mdRender{e: e, files: files}
	for c := root.FirstChild; c != nil; c = c.NextSibling {
		r.block(c, "")
	}
	return cleanBody(r.b.String())
}

// selfClosing finds Evernote's empty elements written as <x/>.
var selfClosing = regexp.MustCompile(`(?s)<(en-media|en-todo|en-crypt)\b([^>]*?)/\s*>`)

// findENNote is the en-note a body is written from, or the document's body
// when the body has none.
func findENNote(n *html.Node) *html.Node {
	if n.Type == html.ElementNode && n.Data == "en-note" {
		return n
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if f := findENNote(c); f != nil {
			return f
		}
	}
	return nil
}

func findBody(n *html.Node) *html.Node {
	if n.Type == html.ElementNode && n.Data == "body" {
		return n
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if f := findBody(c); f != nil {
			return f
		}
	}
	return nil
}

// mdRender writes the blocks of one note.
type mdRender struct {
	e     *enex
	files map[string]enexFile
	b     strings.Builder
}

// blockEls are the elements that start a block of their own.
var blockEls = map[string]bool{
	"p": true, "div": true, "ul": true, "ol": true, "li": true, "table": true, "pre": true,
	"h1": true, "h2": true, "h3": true, "h4": true, "h5": true, "h6": true,
	"blockquote": true, "hr": true, "en-note": true,
}

func hasBlockChild(n *html.Node) bool {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.ElementNode && blockEls[c.Data] {
			return true
		}
	}
	return false
}

// block writes one element, or the paragraph a loose run of text makes.
func (r *mdRender) block(n *html.Node, indent string) {
	switch n.Type {
	case html.TextNode:
		if strings.TrimSpace(n.Data) != "" {
			r.para(n, indent)
		}
		return
	case html.ElementNode:
	default:
		return
	}
	switch n.Data {
	case "h1", "h2", "h3", "h4", "h5", "h6":
		if s := strings.TrimSpace(r.inline(n, true)); s != "" {
			r.b.WriteString(strings.Repeat("#", int(n.Data[1]-'0')) + " " + s + "\n\n")
		}
	case "p", "div":
		switch style := attr(n, "style"); {
		case strings.Contains(style, "-en-codeblock"):
			lang := ""
			if m := syntaxLang.FindStringSubmatch(style); m != nil {
				lang = m[1]
			}
			r.code(n, lang)
			return
		case strings.Contains(style, "-en-mermaidblock"): // Styli draws Mermaid itself
			r.code(n, "mermaid")
			return
		case strings.Contains(style, "-en-formulablock"): // LaTeX, which Styli draws as a $$ block
			if t := strings.TrimSpace(codeText(n)); t != "" {
				r.b.WriteString("$$\n" + t + "\n$$\n\n")
			}
			return
		}
		if n.Data == "div" && hasBlockChild(n) {
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				r.block(c, indent)
			}
			return
		}
		r.para(n, indent)
	case "pre":
		r.code(n, "")
	case "ul", "ol":
		r.list(n, indent)
	case "li":
		r.listItem(n, indent, "- ")
	case "table":
		r.table(n, indent)
	case "hr":
		r.b.WriteString("---\n\n")
	case "br":
		return
	case "en-crypt":
		r.e.skip("encrypted section", 1)
	case "blockquote":
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			r.block(c, indent)
		}
	default:
		r.para(n, indent)
	}
}

// para writes a paragraph's inline content, and nothing for one that is
// only space or line breaks.
func (r *mdRender) para(n *html.Node, indent string) {
	if exEmpty(n) {
		return
	}
	s := strings.TrimSpace(r.inline(n, true))
	for strings.HasSuffix(s, "\\") { // a line break at the end of a paragraph shows as a lone backslash
		s = strings.TrimSpace(strings.TrimSuffix(s, "\\"))
	}
	if s == "" {
		return
	}
	if indent != "" {
		s = indent + strings.ReplaceAll(s, "\n", "\n"+indent)
	}
	r.b.WriteString(s + "\n\n")
}

// exEmpty says whether a paragraph holds nothing but space and <br>, also
// inside spans and the like (Evernote's hidden markers).
func exEmpty(n *html.Node) bool {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		switch c.Type {
		case html.TextNode:
			if strings.TrimSpace(c.Data) != "" {
				return false
			}
		case html.ElementNode:
			switch c.Data {
			case "br":
			case "en-media", "en-todo", "img", "hr", "table", "en-crypt":
				return false
			default:
				if !exEmpty(c) {
					return false
				}
			}
		}
	}
	return true
}

// codeText is a code block's text: each line Evernote keeps in a div of its
// own, its spaces as they are.
func codeText(n *html.Node) string {
	var b []byte
	var walk func(*html.Node)
	walk = func(x *html.Node) {
		for c := x.FirstChild; c != nil; c = c.NextSibling {
			switch {
			case c.Type == html.TextNode:
				b = append(b, c.Data...)
			case c.Type == html.ElementNode && c.Data == "br":
				b = append(b, '\n')
			case c.Type == html.ElementNode && (c.Data == "div" || c.Data == "p"):
				walk(c)
				if len(b) > 0 && b[len(b)-1] != '\n' {
					b = append(b, '\n')
				}
			case c.Type == html.ElementNode:
				walk(c)
			}
		}
	}
	walk(n)
	return string(b)
}

// syntaxLang is a code block's language in its style.
var syntaxLang = regexp.MustCompile(`--en-syntaxLanguage:\s*([A-Za-z0-9+#_-]+)`)

// code writes a code block, its text as it is.
func (r *mdRender) code(n *html.Node, lang string) {
	text := codeText(n)
	r.b.WriteString("```" + lang + "\n" + text)
	if !strings.HasSuffix(text, "\n") {
		r.b.WriteString("\n")
	}
	r.b.WriteString("```\n\n")
}

// list writes a list's items, indented inside the one holding it.
func (r *mdRender) list(n *html.Node, indent string) {
	ordered := n.Data == "ol"
	todo := strings.Contains(attr(n, "style"), "--en-todo:true")
	nth, last := 0, "- "
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.ElementNode && (c.Data == "ul" || c.Data == "ol") {
			// Evernote puts a nested list straight inside its list, after the item it belongs to.
			r.list(c, indent+strings.Repeat(" ", len(last)))
			continue
		}
		if c.Type != html.ElementNode || c.Data != "li" {
			continue
		}
		marker := "- "
		if ordered {
			nth++
			marker = strconv.Itoa(nth) + ". "
		}
		last = marker
		if todo { // a checklist of Evernote's newer kind
			box := "[ ] "
			if strings.Contains(attr(c, "style"), "--en-checked:true") {
				box = "[x] "
			}
			marker += box
		}
		r.listItem(c, indent, marker)
	}
	if indent == "" {
		r.b.WriteString("\n")
	}
}

// listItem writes one item: its own text on the marker's line, then anything
// block-like inside it, indented under the marker.
func (r *mdRender) listItem(li *html.Node, indent, marker string) {
	text, inner := r.itemParts(li)
	r.b.WriteString(strings.TrimRight(indent+marker+text, " ") + "\n")
	for _, sub := range inner {
		r.block(sub, indent+strings.Repeat(" ", len(marker)))
	}
}

// itemParts is an item's inline text and the blocks (nested lists, code,
// tables) that come after it on their own lines.
func (r *mdRender) itemParts(li *html.Node) (string, []*html.Node) {
	w := &inl{e: r.e, files: r.files, ls: true}
	var inner []*html.Node
	var walk func(n *html.Node)
	walk = func(n *html.Node) {
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if c.Type == html.ElementNode {
				switch {
				case c.Data == "ul", c.Data == "ol", c.Data == "table", c.Data == "pre", c.Data == "hr":
					inner = append(inner, c)
					continue
				case (c.Data == "p" || c.Data == "div") && hasBlockChild(c):
					inner = append(inner, c)
					continue
				case c.Data == "p", c.Data == "div":
					walk(c)
					continue
				}
			}
			w.node(c)
		}
	}
	walk(li)
	return strings.TrimSpace(w.b.String()), inner
}

// table writes a GFM table, the first row its header.
func (r *mdRender) table(n *html.Node, indent string) {
	var rows [][]string
	var walk func(x *html.Node)
	walk = func(x *html.Node) {
		for c := x.FirstChild; c != nil; c = c.NextSibling {
			if c.Type != html.ElementNode {
				continue
			}
			switch c.Data {
			case "tr":
				var cells []string
				for cell := c.FirstChild; cell != nil; cell = cell.NextSibling {
					if cell.Type == html.ElementNode && (cell.Data == "td" || cell.Data == "th") {
						cells = append(cells, exCell(r.inline(cell, true)))
					}
				}
				rows = append(rows, cells)
			case "thead", "tbody", "tfoot":
				walk(c)
			}
		}
	}
	walk(n)
	width := 0
	for _, row := range rows {
		if len(row) > width {
			width = len(row)
		}
	}
	if width == 0 {
		return
	}
	line := func(cells []string) {
		var b strings.Builder
		b.WriteString(indent + "|")
		for j := 0; j < width; j++ {
			cell := ""
			if j < len(cells) {
				cell = cells[j]
			}
			b.WriteString(" " + cell + " |")
		}
		r.b.WriteString(b.String() + "\n")
	}
	if len(rows) > 0 {
		line(rows[0])
		sep := make([]string, width)
		for j := range sep {
			sep[j] = "---"
		}
		line(sep)
		for _, row := range rows[1:] {
			line(row)
		}
	}
	if indent == "" {
		r.b.WriteString("\n")
	}
}

// exCell is a table cell's text on one line, its pipes made safe.
func exCell(s string) string {
	s = strings.ReplaceAll(s, "\\\n", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	return strings.TrimSpace(strings.Join(strings.Fields(s), " "))
}

// inl writes inline content: text, emphasis, links, pictures, checkboxes.
type inl struct {
	e     *enex
	files map[string]enexFile
	b     strings.Builder
	ls    bool // at the start of a line
	sp    bool // the last thing written ends in a space
}

// inline writes n's children as inline Markdown; ls is whether it starts a
// line.
func (r *mdRender) inline(n *html.Node, ls bool) string {
	w := &inl{e: r.e, files: r.files, ls: ls}
	w.nodes(n)
	return strings.TrimRight(w.b.String(), " ")
}

func (w *inl) nodes(n *html.Node) {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		w.node(c)
	}
}

func (w *inl) node(n *html.Node) {
	switch n.Type {
	case html.TextNode:
		w.text(n.Data)
	case html.ElementNode:
		w.elem(n)
	}
}

func (w *inl) write(s string) {
	if s == "" {
		return
	}
	w.b.WriteString(s)
	last := s[len(s)-1]
	w.ls = last == '\n'
	w.sp = last == ' '
}

// text writes a run of text, its spaces run together and its Markdown
// characters made literal.
func (w *inl) text(s string) {
	s = exSpace(s)
	if w.ls || w.sp {
		s = strings.TrimLeft(s, " ")
	}
	if s == "" {
		return
	}
	s = exEscape(s)
	if w.ls {
		s = exLineStart(s)
	}
	w.write(s)
}

func (w *inl) elem(n *html.Node) {
	switch n.Data {
	case "b", "strong":
		w.wrap(n, "**", "**")
	case "i", "em":
		w.wrap(n, "*", "*")
	case "s", "strike", "del":
		w.wrap(n, "~~", "~~")
	case "code":
		w.write("`" + exText(n) + "`")
	case "a":
		w.link(n)
	case "br":
		w.write("\\\n")
	case "img":
		w.write("![" + attr(n, "alt") + "](" + attr(n, "src") + ")")
	case "en-media":
		w.media(n)
	case "en-crypt":
		w.e.skip("encrypted section", 1)
	case "en-todo":
		if strings.EqualFold(attr(n, "checked"), "true") {
			w.write("- [x] ")
		} else {
			w.write("- [ ] ")
		}
		w.nodes(n) // the HTML parser keeps the line inside the empty element
	case "hr":
		w.write("---\n")
	default:
		w.nodes(n)
	}
}

// wrap writes an element's content inside its Markdown markers, spelling
// them out for the empty ones.
func (w *inl) wrap(n *html.Node, open, close string) {
	inner := w.e.inlineAt(n, w.files)
	if strings.TrimSpace(inner) == "" {
		return
	}
	w.write(open + strings.TrimSpace(inner) + close)
}

// inlineAt is a nested element's content, never the start of a line.
func (e *enex) inlineAt(n *html.Node, files map[string]enexFile) string {
	w := &inl{e: e, files: files, ls: false}
	w.nodes(n)
	return w.b.String()
}

// link writes an anchor, following Evernote's own links between notes to the
// note they name.
func (w *inl) link(n *html.Node) {
	href := strings.TrimSpace(attr(n, "href"))
	text := strings.TrimSpace(w.e.inlineAt(n, w.files))
	if strings.HasPrefix(strings.ToLower(href), "evernote:") {
		file, ok := w.e.links[strings.ToLower(text)]
		if !ok {
			w.e.skip("link to a note that wasn't in the export", 1)
			w.write(text)
			return
		}
		if text == "" {
			text = strings.TrimSuffix(file, path.Ext(file))
		}
		w.write("[" + text + "](" + exURL(file) + ")")
		return
	}
	if text == "" {
		text = href
	}
	w.write("[" + text + "](" + href + ")")
}

// media writes an attachment where the note had it, a picture inline.
func (w *inl) media(n *html.Node) {
	file, ok := w.files[attr(n, "hash")]
	if !ok {
		w.e.skip("attachment that was missing", 1)
		return
	}
	if !w.ls && !w.sp && w.b.Len() > 0 { // two attachments side by side stay apart
		w.write(" ")
	}
	mark := ""
	if strings.HasPrefix(strings.ToLower(file.mime), "image/") {
		mark = "!"
	}
	w.write(mark + "[" + file.name + "](" + exURL("_resources/"+file.file) + ")")
}

// exURL is a link target with its spaces made safe.
func exURL(s string) string { return strings.ReplaceAll(s, " ", "%20") }

// exText is an element's text as it is, spaces and newlines kept.
func exText(n *html.Node) string {
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(x *html.Node) {
		for c := x.FirstChild; c != nil; c = c.NextSibling {
			switch c.Type {
			case html.TextNode:
				b.WriteString(c.Data)
			case html.ElementNode:
				walk(c)
			}
		}
	}
	walk(n)
	return b.String()
}

// exSpace is a run of text with each run of space in it made one space,
// kept where it separates what is on either side.
func exSpace(s string) string {
	var b strings.Builder
	space := false
	for _, r := range s {
		if unicode.IsSpace(r) {
			space = true
			continue
		}
		if space {
			b.WriteByte(' ')
			space = false
		}
		b.WriteRune(r)
	}
	if space {
		b.WriteByte(' ')
	}
	return b.String()
}

// exEscape makes the characters Markdown would read as something else
// literal.
func exEscape(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch r {
		case '\\', '*', '_', '[', ']', '<', '>', '|', '`':
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	return b.String()
}

// exLineStart keeps a line from being read as a heading, list or numbered
// item.
func exLineStart(s string) string {
	if s == "" {
		return s
	}
	switch s[0] {
	case '#', '-', '+':
		return "\\" + s
	}
	i := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	if i > 0 && i < len(s) && s[i] == '.' {
		return s[:i] + "\\" + s[i:]
	}
	return s
}

// attr is an element's attribute, or "".
func attr(n *html.Node, name string) string {
	for _, a := range n.Attr {
		if a.Key == name {
			return a.Val
		}
	}
	return ""
}

// cleanBody finishes a note's body: one blank line at most in a row, and one
// newline at the end.
func cleanBody(s string) string {
	lines := strings.Split(s, "\n")
	out := make([]string, 0, len(lines))
	fenced := false // inside a code block, lines stay as they are
	for _, ln := range lines {
		if strings.HasPrefix(strings.TrimSpace(ln), "```") {
			fenced = !fenced
		}
		if fenced && !strings.HasPrefix(strings.TrimSpace(ln), "```") {
			out = append(out, ln)
			continue
		}
		if strings.TrimSpace(ln) == "" {
			if len(out) == 0 || out[len(out)-1] == "" {
				continue
			}
			out = append(out, "")
			continue
		}
		out = append(out, ln)
	}
	for len(out) > 0 && out[len(out)-1] == "" {
		out = out[:len(out)-1]
	}
	if len(out) == 0 {
		return ""
	}
	return strings.Join(out, "\n") + "\n"
}
