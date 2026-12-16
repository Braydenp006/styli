package importer

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"io/fs"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
	"testing/fstest"
)

// Notion's "Markdown & CSV" export names every page "Title <id>.md", where the
// id is 32 hex digits, and puts that page's own pages and pictures in a folder
// "Title <id>/" beside it. A database is "Name <id>.csv", often with
// "Name <id>_all.csv" (the same table with every row), and its rows are pages
// in "Name <id>/". The ids are noise to a note app, and the links between pages
// are URL-encoded paths that stop working the moment a name changes, so an
// export is read into a clean tree: names without ids, notes whose links point
// at the new names, and one Markdown note holding each database.

// notionNameRe matches a page's or database's name without its extension: a
// title, a space and the 32 hex-digit id, and for a database's full copy a
// trailing "_all".
var notionNameRe = regexp.MustCompile(`^(.*) ([0-9a-f]{32})(_all)?$`)

// notionIDRe matches the id that ends a Notion name.
var notionIDRe = regexp.MustCompile(` [0-9a-f]{32}$`)

// notionLostLink is what a link to a page the export does not hold is counted
// as.
const notionLostLink = "link to a page not in the export"

// IsNotionExport says whether fsys looks like a Notion "Markdown & CSV" export:
// a .md or .csv file whose name, without the extension and without a trailing
// "_all", ends in a space and a 32 hex-digit id. It stops after 500 entries.
func IsNotionExport(fsys fs.FS) bool {
	n := 0
	found := false
	_ = fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		n++
		if n > 500 {
			return fs.SkipAll
		}
		if d.IsDir() {
			return nil
		}
		stem, ext := splitExt(d.Name())
		if ext != ".md" && ext != ".csv" {
			return nil
		}
		if notionIDRe.MatchString(strings.TrimSuffix(stem, "_all")) {
			found = true
			return fs.SkipAll
		}
		return nil
	})
	return found
}

// notionDB is one database of the export: the CSV to read, the note written for
// it and the folder holding its rows.
type notionDB struct {
	out     string // new path of the note written for the database
	src     string // old path of the CSV to read (the "_all" one when there is one)
	title   string // new name, without the extension
	raw     string // title as exported, before renaming
	id      string
	parent  string // old folder holding the CSV
	folder  string // old folder holding the rows, empty when there is none
	hasFull bool
}

// notionPass is the tree notionTree returns: notes in the MapFS, every other
// file read from the source export where it stands. Open is its only method, so
// fs.WalkDir and fs.ReadDir reach the MapFS through it.
type notionPass struct {
	fsys fstest.MapFS
	src  fs.FS
	pass map[string]string // new path -> old path in src
}

func (n notionPass) Open(name string) (fs.File, error) {
	if old, ok := n.pass[name]; ok {
		return n.src.Open(old)
	}
	return n.fsys.Open(name)
}

// notionTree reads a Notion export into a tree with clean names and working
// links. The counts it returns say what was left out, keyed by phrase the way
// addSkip keys them.
func notionTree(src fs.FS) (fs.FS, map[string]int, error) {
	var skips map[string]int

	type item struct {
		old string
		dir bool
	}
	var items []item
	var size int64

	err := fs.WalkDir(src, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p == "." {
			return nil
		}
		if notionHidden(path.Base(p)) {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			items = append(items, item{p, true})
			return nil
		}
		fi, err := d.Info()
		if err != nil {
			return err
		}
		size += fi.Size()
		if size > maxTreeBytes {
			return ErrTooBig
		}
		items = append(items, item{p, false})
		return nil
	})
	if err != nil {
		return nil, nil, err
	}

	// Names first: a page and its folder share one choice of stem, so the map
	// is keyed by their folder and id, and each folder has its own taken set.
	dirNew := map[string]string{".": ""}
	names := map[string]string{}
	chosen := map[string]string{}
	taken := map[string]map[string]bool{}
	stems := map[string]map[string]bool{} // per new folder: stems given to pages, their folders and databases
	dbs := map[string]*notionDB{}
	var order []string

	for _, it := range items {
		parent := path.Dir(it.old)
		parentNew := dirNew[parent]
		base := path.Base(it.old)

		title, id, all := notionStem(base, it.dir)
		ext := ""
		if !it.dir {
			_, ext = splitExt(base)
		}
		isDB := ext == ".csv" && id != ""

		key := parent + "\x00" + id
		if id == "" {
			key = parent + "\x00." + title
		}

		stem, ok := chosen[key]
		if !ok {
			want := portable(title)
			if want == "" {
				want = "Untitled"
			}
			if taken[parentNew] == nil {
				taken[parentNew] = map[string]bool{}
				stems[parentNew] = map[string]bool{}
			}
			t := taken[parentNew]
			if it.dir || ext == ".md" || isDB {
				// A page, its folder and a database note share one stem, so stems are kept apart from file names:
				// "Notes" taken by a page alone must not be given to another page's folder (and then its page).
				stem = want
				for n := 2; stems[parentNew][strings.ToLower(stem)] || t[strings.ToLower(stem)] || t[strings.ToLower(stem)+".md"]; n++ {
					stem = fmt.Sprintf("%s %d", want, n)
				}
				stems[parentNew][strings.ToLower(stem)] = true
			} else {
				stem = strings.TrimSuffix(uniqueName(t, want+ext), ext)
			}
			chosen[key] = stem
		}

		newBase := stem
		if it.dir {
			dirNew[it.old] = notionJoin(parentNew, stem)
		} else {
			if isDB {
				newBase = stem + ".md"
			} else {
				newBase = stem + ext
			}
			newPath := notionJoin(parentNew, newBase)
			names[it.old] = newPath
			if isDB {
				db := dbs[key]
				if db == nil {
					db = &notionDB{out: newPath, title: stem, raw: title, id: id, parent: parent}
					dbs[key] = db
					order = append(order, key)
				}
				if db.src == "" || (all && !db.hasFull) {
					db.src, db.hasFull = it.old, all
				}
			}
		}
		taken[parentNew][strings.ToLower(newBase)] = true
	}

	// A database's rows are the pages straight inside the folder that pairs
	// with it.
	dbOf := map[string]*notionDB{}
	for _, key := range order {
		db := dbs[key]
		for _, v := range []string{"", "_all"} { // a link may name either CSV, whichever the export holds
			names[path.Join(db.parent, db.raw+" "+db.id+v+".csv")] = db.out
		}
		folder := path.Join(db.parent, db.raw+" "+db.id)
		if _, ok := dirNew[folder]; ok {
			db.folder = folder
			dbOf[folder] = db
		}
	}
	rowPages := map[string]map[string]string{}
	for _, it := range items {
		if it.dir {
			continue
		}
		parent := path.Dir(it.old)
		if dbOf[parent] == nil {
			continue
		}
		if _, ext := splitExt(path.Base(it.old)); ext != ".md" {
			continue
		}
		if rowPages[parent] == nil {
			rowPages[parent] = map[string]string{}
		}
		p := names[it.old]
		rowPages[parent][strings.TrimSuffix(path.Base(p), ".md")] = p
	}

	out := fstest.MapFS{}
	pass := map[string]string{}
	headers := map[string][]string{} // old database folder -> its columns

	for _, key := range order {
		db := dbs[key]
		data, err := readCapped(src, db.src)
		if err != nil {
			skips = addSkip(skips, "database that couldn't be read", 1)
			continue
		}
		rows, err := notionCSV(data)
		if err != nil {
			skips = addSkip(skips, "database that couldn't be read", 1)
			continue
		}

		dbDir := path.Dir(db.out)
		var b strings.Builder
		b.WriteString("# " + db.title + "\n\n")
		if len(rows) > 0 {
			header := rows[0]
			if db.folder != "" {
				headers[db.folder] = header
			}
			b.WriteString("|")
			for _, c := range header {
				b.WriteString(" " + notionCell(c) + " |")
			}
			b.WriteString("\n|")
			for range header {
				b.WriteString(" --- |")
			}
			b.WriteString("\n")
			for _, rec := range rows[1:] {
				b.WriteString("|")
				for i := range header {
					c := ""
					if i < len(rec) {
						c = rec[i]
					}
					if i == 0 {
						if row, ok := rowPages[db.folder][portable(c)]; ok {
							b.WriteString(" [" + notionCell(c) + "](" + escapeLink(notionRel(dbDir, row)) + ") |")
							continue
						}
					}
					b.WriteString(" " + notionCell(c) + " |")
				}
				b.WriteString("\n")
			}
		}
		out[db.out] = &fstest.MapFile{Data: []byte(b.String())}
	}

	for _, it := range items {
		if it.dir {
			continue
		}
		base := path.Base(it.old)
		_, ext := splitExt(base)
		if ext == ".csv" {
			if _, id, _ := notionStem(base, false); id != "" {
				continue // read into its database's note
			}
		}
		newPath := names[it.old]
		if ext != ".md" {
			out[newPath] = &fstest.MapFile{}
			pass[newPath] = it.old
			continue
		}
		data, err := readCapped(src, it.old)
		if err != nil {
			skips = addSkip(skips, "note that couldn't be read", 1)
			continue
		}
		text := string(data)
		if h := headers[path.Dir(it.old)]; h != nil {
			text = notionFrontmatter(text, h)
		}
		left := 0
		text = notionLinks(text, path.Dir(it.old), path.Dir(newPath), names, &left)
		if left > 0 {
			skips = addSkip(skips, notionLostLink, left)
		}
		out[newPath] = &fstest.MapFile{Data: []byte(text)}
	}

	return notionPass{fsys: out, src: src, pass: pass}, skips, nil
}

// notionStem splits a Notion file or folder name into its title and the id that
// follows it. The id is empty for a name that carries none.
func notionStem(name string, dir bool) (title, id string, all bool) {
	stem := name
	if !dir {
		stem, _ = splitExt(name)
	}
	if m := notionNameRe.FindStringSubmatch(stem); m != nil {
		return m[1], m[2], m[3] != ""
	}
	return stem, "", false
}

// notionHidden says whether a name is one the export writes and nobody wants:
// a dot file, or the __MACOSX folder a zip leaves behind.
func notionHidden(base string) bool {
	return strings.HasPrefix(base, ".") || base == "__MACOSX"
}

func notionJoin(dir, base string) string {
	if dir == "" {
		return base
	}
	return dir + "/" + base
}

// notionRel is the path from one folder to another, or to a file in it, both
// relative to the root of the tree.
func notionRel(from, to string) string {
	if from == "" || from == "." {
		return to
	}
	f := strings.Split(from, "/")
	t := strings.Split(to, "/")
	n := 0
	for n < len(f) && n < len(t) && f[n] == t[n] {
		n++
	}
	parts := make([]string, 0, len(f)-n+len(t)-n)
	for i := n; i < len(f); i++ {
		parts = append(parts, "..")
	}
	parts = append(parts, t[n:]...)
	return strings.Join(parts, "/")
}

// notionCell writes one table cell: a bar would end the column and a newline
// would end the row.
func notionCell(s string) string {
	s = strings.ReplaceAll(s, "|", `\|`)
	s = strings.ReplaceAll(s, "\r\n", "<br>")
	s = strings.ReplaceAll(s, "\n", "<br>")
	return strings.ReplaceAll(s, "\r", "<br>")
}

// notionCSV reads a database's CSV, without its byte order mark.
func notionCSV(data []byte) ([][]string, error) {
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	r := csv.NewReader(bytes.NewReader(data))
	r.FieldsPerRecord = -1
	r.LazyQuotes = true
	return r.ReadAll()
}

// notionFrontmatter moves the properties Notion writes under a row page's
// title into YAML frontmatter at the top of the note. A line is a property only
// while its key is a column of the database. A note with none is left as it is.
func notionFrontmatter(md string, header []string) string {
	columns := make(map[string]bool, len(header))
	for _, h := range header {
		columns[h] = true
	}

	first, rest := md, ""
	if i := strings.IndexByte(md, '\n'); i >= 0 {
		first, rest = md[:i], md[i+1:]
	}
	first = strings.TrimSuffix(first, "\r")
	if !strings.HasPrefix(first, "# ") {
		return md
	}

	body := rest
	if strings.HasPrefix(body, "\r\n") {
		body = body[2:]
	} else if strings.HasPrefix(body, "\n") {
		body = body[1:]
	}

	var props []string
	for body != "" {
		line, tail := body, ""
		if i := strings.IndexByte(body, '\n'); i >= 0 {
			line, tail = body[:i], body[i+1:]
		}
		key, val, ok := notionProp(strings.TrimSuffix(line, "\r"), columns)
		if !ok {
			break
		}
		props = append(props, notionKey(key)+": "+notionValue(val))
		body = tail
	}
	if len(props) == 0 {
		return md
	}

	var b strings.Builder
	b.WriteString("---\n")
	for _, p := range props {
		b.WriteString(p + "\n")
	}
	b.WriteString("---\n\n")
	b.WriteString(first)
	b.WriteString("\n")
	b.WriteString(body)
	return b.String()
}

// notionProp reads one "Key: value" line of a row page, when the key is a
// column of the database.
func notionProp(line string, columns map[string]bool) (key, value string, ok bool) {
	if line == "" {
		return "", "", false
	}
	key, value = line, ""
	if i := strings.Index(line, ": "); i >= 0 {
		key, value = line[:i], line[i+2:]
	} else if strings.HasSuffix(line, ":") {
		key = strings.TrimSuffix(line, ":")
	} else {
		return "", "", false
	}
	if !columns[key] {
		return "", "", false
	}
	return key, value, true
}

// notionSpecials are the characters that make YAML read a plain key or value as
// something else.
const notionSpecials = "\"'[{&*!|>%@`"

// notionKey writes a frontmatter key, quoted when YAML would misread it.
func notionKey(s string) string {
	if notionPlain(s) {
		return s
	}
	return strconv.Quote(s)
}

// notionValue writes a frontmatter value, quoted when YAML would misread it or
// read it as null.
func notionValue(s string) string {
	if s != "" && notionPlain(s) {
		return s
	}
	return strconv.Quote(s)
}

func notionPlain(s string) bool {
	return s != "" && !strings.Contains(s, ": ") && !strings.Contains(s, " #") &&
		!strings.ContainsRune(notionSpecials, rune(s[0]))
}

// notionLinks rewrites the Markdown links of one note so they point at the new
// tree. Links inside inline code and inside a fenced code block are code, not
// links, and are left untouched. left counts the links dropped because their
// page is not in the export.
func notionLinks(md, oldDir, newDir string, names map[string]string, left *int) string {
	var b strings.Builder
	b.Grow(len(md))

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
		b.WriteString(notionLinkLine(text, oldDir, newDir, names, left))
		b.WriteString(tail)
	}
	return b.String()
}

// What to do with one link.
const (
	notionKeep  = iota // leave it exactly as written
	notionFixed        // write the new target
	notionGone         // its page is not in the export: keep only the text
)

// notionLinkLine rewrites the links of a single line. A link never spans lines.
func notionLinkLine(s, oldDir, newDir string, names map[string]string, left *int) string {
	var b strings.Builder
	b.Grow(len(s))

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

		open := i
		if s[open] == '!' && open+1 < len(s) && s[open+1] == '[' {
			open++
		}
		if s[open] != '[' {
			b.WriteByte(s[i])
			i++
			continue
		}
		j := strings.IndexByte(s[open+1:], ']')
		if j < 0 {
			b.WriteByte(s[i])
			i++
			continue
		}
		textEnd := open + 1 + j
		if textEnd+1 >= len(s) || s[textEnd+1] != '(' {
			b.WriteByte(s[i])
			i++
			continue
		}
		k := strings.IndexByte(s[textEnd+2:], ')')
		if k < 0 {
			b.WriteByte(s[i])
			i++
			continue
		}
		hrefEnd := textEnd + 2 + k
		text := s[open+1 : textEnd]

		href, what := notionHref(s[textEnd+2:hrefEnd], oldDir, newDir, names)
		switch what {
		case notionFixed:
			b.WriteString(s[i : open+1])
			b.WriteString(text)
			b.WriteString("](")
			b.WriteString(href)
			b.WriteByte(')')
		case notionGone:
			b.WriteString(text)
			*left = *left + 1
		default:
			b.WriteString(s[i : hrefEnd+1])
		}
		i = hrefEnd + 1
	}
	return b.String()
}

// notionHref says what one link's target becomes.
func notionHref(href, oldDir, newDir string, names map[string]string) (string, int) {
	if href == "" || strings.Contains(href, "://") || strings.HasPrefix(href, "mailto:") ||
		strings.HasPrefix(href, "#") {
		return "", notionKeep
	}
	target, anchor := href, ""
	if k := strings.IndexByte(target, '#'); k >= 0 {
		target, anchor = target[:k], target[k:]
	}
	decoded, err := url.PathUnescape(target)
	if err != nil {
		return "", notionKeep
	}
	old := path.Clean(path.Join(oldDir, decoded))
	if newPath, ok := names[old]; ok {
		return escapeLink(notionRel(newDir, newPath)) + anchor, notionFixed
	}
	if strings.HasSuffix(decoded, ".md") || strings.HasSuffix(decoded, ".csv") {
		return "", notionGone
	}
	return "", notionKeep
}
