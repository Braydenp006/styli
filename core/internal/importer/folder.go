package importer

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"testing/fstest"

	"styli/core/internal/vault"
)

// Whole folders from other note apps: Obsidian and Logseq vaults, Markdown
// exports (Joplin, Bear, anything that writes .md files) and folders of
// Notability or Samsung Notes files. Detect finds them; ImportTree copies one
// into the notes. The originals are only ever read: nothing here writes,
// moves or deletes anything outside the destination folder.

// The apps a folder can come from.
const (
	AppObsidian   = "obsidian"
	AppLogseq     = "logseq"
	AppJoplin     = "joplin"
	AppMarkdown   = "markdown"
	AppNotability = "notability"
	AppSamsung    = "samsung"
	AppGoodNotes  = "goodnotes"
	AppCollaNote  = "collanote"
	AppEvernote   = "evernote"
	AppNotion     = "notion"
)

const (
	// maxTreeFiles and maxTreeBytes cap one folder brought in, so a folder
	// picked by mistake (a whole disk) is refused instead of copied.
	maxTreeFiles = 20000
	maxTreeBytes = 4 << 30
	// maxParts caps the unpacked zips of an export that comes in parts.
	maxParts = 1 << 30
	// maxScanDirs caps the folders one Detect looks into.
	maxScanDirs = 30000
	// minLooseMD is how many .md files a folder with no app marker needs
	// before it counts as a Markdown folder (a lone README does not).
	minLooseMD = 3
)

// ErrTooBig means the folder holds more than one import takes.
var ErrTooBig = errors.New("That folder is too big to bring in at once (over 20,000 files or 4 GB). Pick a smaller folder inside it.")

// ErrInsideNotes means the folder picked is the notes folder itself, or
// inside it, or holds it.
var ErrInsideNotes = errors.New("That folder holds your Styli notes, so it can't be brought in.")

// Found is a folder of notes from another app.
type Found struct {
	Path      string         `json:"path"` // absolute
	Name      string         `json:"name"` // the folder's own name
	App       string         `json:"app"`
	Notes     int            `json:"notes"` // Markdown notes or note files
	Bytes     int64          `json:"bytes"`
	CanImport bool           `json:"can_import"`
	Why       string         `json:"why,omitempty"` // why it can't, as a sentence
	byApp     map[string]int // for a folder of note files: how many each app made, all the way down
}

// noteFileApp says which app a note file comes from by its extension, or "".
func noteFileApp(name string) string {
	switch strings.ToLower(path.Ext(name)) {
	case ".note":
		return AppNotability
	case ".sdocx":
		return AppSamsung
	case ".goodnotes":
		return AppGoodNotes
	case ".cnote", ".collanote":
		return AppCollaNote
	case ".enex":
		return AppEvernote
	}
	return ""
}

func whyNot(app string) string {
	switch app {
	case AppCollaNote:
		return "CollaNote files can't be brought in. In CollaNote, export the notes as PDF and bring those in."
	}
	return ""
}

// skipDir says whether a folder is never looked into or copied: hidden
// folders (.obsidian, .git, .trash and our own), and folders of program
// files that are never notes.
func skipDir(name string) bool {
	return strings.HasPrefix(name, ".") || name == "node_modules" || name == "__MACOSX" || name == "$RECYCLE.BIN"
}

// scanSkip are folders Detect never walks into: other programs' data, huge
// and never a note folder someone picked (copying still takes them).
var scanSkip = map[string]bool{"Library": true, "AppData": true, "Android": true, "Applications": true, "Program Files": true, "Windows": true, "snap": true}

// KnownRoots are the places a scan of this computer or tablet starts from,
// for home (the user's home folder, or Android's shared storage), with how
// far down each is looked into.
func KnownRoots(home, goos string) map[string]int {
	r := map[string]int{home: 3}
	if goos == "darwin" {
		// iCloud Drive, where Obsidian and many Mac apps keep their folders.
		r[filepath.Join(home, "Library", "Mobile Documents")] = 3
	}
	return r
}

// within says whether p is dir or inside it (both absolute and clean).
func within(p, dir string) bool {
	if dir == "" {
		return false
	}
	rel, err := filepath.Rel(dir, p)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

// Detect looks for note folders under each root, at most its depth of
// folders down, and never inside notesDir (the Styli notes). A root that is
// missing or can't be read is passed over. Results are in path order.
func Detect(roots map[string]int, notesDir string) []Found {
	if notesDir != "" {
		notesDir, _ = filepath.Abs(notesDir)
	}
	var out []Found
	seen := map[string]bool{}
	visited := 0
	for root, depth := range roots {
		root, err := filepath.Abs(root)
		if err != nil {
			continue
		}
		out = append(out, detectIn(root, depth, true, notesDir, &visited, seen)...)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Path != out[j].Path {
			return out[i].Path < out[j].Path
		}
		return out[i].App < out[j].App
	})
	return out
}

func detectIn(dir string, depth int, root bool, notesDir string, visited *int, seen map[string]bool) []Found {
	if seen[dir] || *visited >= maxScanDirs || within(dir, notesDir) {
		return nil
	}
	seen[dir] = true
	*visited++
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	has := map[string]bool{}
	md := 0
	notion := false
	byApp := map[string]int{}
	var size int64 // of the note files right here
	for _, e := range ents {
		n := e.Name()
		if e.IsDir() {
			has[n] = true
			continue
		}
		if !e.Type().IsRegular() {
			continue
		}
		if stem, ext := splitExt(n); (ext == ".md" || ext == ".csv") && notionIDRe.MatchString(strings.TrimSuffix(stem, "_all")) {
			notion = true // a Notion export's page or database
		}
		if strings.EqualFold(path.Ext(n), ".md") {
			md++
		} else if a := noteFileApp(n); a != "" {
			byApp[a]++
			if fi, err := e.Info(); err == nil {
				size += fi.Size()
			}
		}
	}
	vaultApp := ""
	switch {
	case has[".obsidian"]:
		vaultApp = AppObsidian
	case has["logseq"] && (has["pages"] || has["journals"]):
		vaultApp = AppLogseq
	case notion:
		vaultApp = AppNotion
	case has["_resources"] && md > 0:
		vaultApp = AppJoplin
	case md >= minLooseMD && !has[".git"] && !within(notesDir, dir):
		vaultApp = AppMarkdown
	}
	if vaultApp != "" && !within(notesDir, dir) {
		files, notes, size := countTree(dir, notesDir)
		f := Found{Path: dir, Name: filepath.Base(dir), App: vaultApp, Notes: notes, Bytes: size, CanImport: true}
		if files > maxTreeFiles || size > maxTreeBytes {
			f.CanImport, f.Why = false, ErrTooBig.Error()
		}
		return []Found{f} // a vault's own subfolders are part of it
	}
	var below []Found
	if depth > 0 && !has[".git"] {
		for _, e := range ents {
			if e.IsDir() && !skipDir(e.Name()) && !scanSkip[e.Name()] {
				below = append(below, detectIn(filepath.Join(dir, e.Name()), depth-1, false, notesDir, visited, seen)...)
			}
		}
	}
	// Folders of note files below this one, and this one's own: offered as this one folder when it holds them
	// together (its own and some below, or two or more below), so the folders inside keep their layout.
	var files, vaults []Found
	for _, f := range below {
		if isNoteFileApp(f.App) {
			files = append(files, f)
		} else {
			vaults = append(vaults, f)
		}
	}
	own := 0
	for _, n := range byApp {
		own += n
	}
	if !root && (own > 0 && len(files) > 0 || len(files) >= 2) {
		count := map[string]int{}
		for a, n := range byApp {
			count[a] += n
		}
		f := Found{Path: dir, Name: filepath.Base(dir), Bytes: size, CanImport: true}
		for _, g := range files {
			for a, n := range g.byApp {
				count[a] += n
			}
			f.Bytes += g.Bytes
		}
		rank := func(a string) int { // CollaNote's files are left out, so it names the folder only when it is all there is
			if a == AppCollaNote {
				return -1
			}
			return count[a]
		}
		for a, n := range count {
			f.Notes += n
			if f.App == "" || rank(a) > rank(f.App) || rank(a) == rank(f.App) && a < f.App {
				f.App = a // named after the app most of its files come from
			}
		}
		if f.Why = whyNot(f.App); f.Why != "" {
			f.CanImport = false
		}
		if f.Bytes > maxTreeBytes {
			f.CanImport, f.Why = false, ErrTooBig.Error()
		}
		f.byApp = count
		return append(vaults, f)
	}
	var out []Found
	for app, n := range byApp {
		f := Found{Path: dir, Name: filepath.Base(dir), App: app, Notes: n, CanImport: whyNot(app) == "", Why: whyNot(app), byApp: map[string]int{app: n}}
		for _, e := range ents {
			if noteFileApp(e.Name()) == app {
				if fi, err := e.Info(); err == nil {
					f.Bytes += fi.Size()
				}
			}
		}
		out = append(out, f)
	}
	return append(out, below...)
}

// isNoteFileApp says whether app names one of the apps that keep a note per
// file (as against a vault of Markdown).
func isNoteFileApp(app string) bool {
	switch app {
	case AppNotability, AppSamsung, AppGoodNotes, AppCollaNote, AppEvernote:
		return true
	}
	return false
}

// countTree counts the files ImportTree would copy under dir and the
// Markdown notes among them, stopping once past the caps.
func countTree(dir, notesDir string) (files, notes int, size int64) {
	filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if p != dir && (skipDir(d.Name()) || within(p, notesDir)) {
				return fs.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() || strings.HasPrefix(d.Name(), ".") {
			return nil
		}
		files++
		if strings.EqualFold(path.Ext(d.Name()), ".md") {
			notes++
		} else if noteFileApp(d.Name()) != "" {
			notes++
		}
		if fi, err := d.Info(); err == nil {
			size += fi.Size()
		}
		if files > maxTreeFiles || size > maxTreeBytes {
			return fs.SkipAll
		}
		return nil
	})
	return
}

// TreeReport is what an ImportTree brought in.
type TreeReport struct {
	Folder    string         `json:"folder"`     // the new folder's name, inside the destination
	Notes     int            `json:"notes"`      // Markdown notes copied
	Notebooks int            `json:"notebooks"`  // Notability and Samsung notes made into notebooks
	Files     int            `json:"files"`      // other files copied (pictures, PDFs)
	LinksKept int            `json:"links_kept"` // [[links]] left as written: nothing they name came in
	Renamed   int            `json:"renamed"`    // names changed so every device can hold them
	Skipped   map[string]int `json:"-"`
}

// SkippedLines is what was left out, one line each, for showing.
func (r *TreeReport) SkippedLines() []string { return SkippedLines(r.Skipped) }

// ImportFolder copies the folder src into destParent as a new folder named
// after it, refusing src if it is the notes folder, inside it or holds it.
func ImportFolder(src, destParent, notesDir string, notebooks bool) (string, *TreeReport, error) {
	src, err := filepath.Abs(src)
	if err != nil {
		return "", nil, err
	}
	if notesDir != "" {
		n, err := filepath.Abs(notesDir)
		if err != nil {
			return "", nil, err
		}
		// Compared as given and with links followed, so a link to the notes folder is refused too.
		rs, errS := filepath.EvalSymlinks(src)
		rn, errN := filepath.EvalSymlinks(n)
		if within(src, n) || within(n, src) || errS == nil && errN == nil && (within(rs, rn) || within(rn, rs)) {
			return "", nil, ErrInsideNotes
		}
	}
	fi, err := os.Stat(src)
	if err != nil {
		return "", nil, err
	}
	if !fi.IsDir() {
		return "", nil, fmt.Errorf("%w: %s", ErrNotRecognised, filepath.Base(src))
	}
	return importAnyTree(os.DirFS(src), filepath.Base(src), destParent, notebooks)
}

// importAnyTree is ImportTree, with a Notion export first given clean names
// and working links.
func importAnyTree(fsys fs.FS, title, destParent string, notebooks bool) (string, *TreeReport, error) {
	if !IsNotionExport(fsys) {
		return ImportTree(fsys, title, destParent, notebooks)
	}
	clean, skips, err := notionTree(fsys)
	if err != nil {
		return "", nil, err
	}
	final, rep, err := ImportTree(clean, title, destParent, notebooks)
	if rep != nil {
		for what, n := range skips {
			rep.Skipped = addSkip(rep.Skipped, what, n)
		}
	}
	return final, rep, err
}

// IsMarkdownZip says whether a zip holds Markdown notes, so it is brought in
// as a folder (an exported vault) rather than as a zip of note files.
func IsMarkdownZip(data []byte) bool {
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return false
	}
	return zipHas(z, func(n string) bool {
		ext := strings.ToLower(path.Ext(n))
		return (ext == ".md" || ext == ".enex" || ext == ".zip") && !strings.Contains(n, "__MACOSX/") // .zip: an export split in parts
	})
}

// ImportZipTree brings in a zip of a whole folder (an exported vault) as
// ImportTree does. name is the zip's own name; the folder is named after it.
func ImportZipTree(name string, data []byte, destParent string, notebooks bool) (string, *TreeReport, error) {
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return "", nil, fmt.Errorf("%w: %s", ErrNotRecognised, name)
	}
	var fsys fs.FS = z
	title := strings.TrimSuffix(name, path.Ext(name))
	if parts, err := zipParts(z); err != nil {
		return "", nil, err
	} else if parts != nil {
		return importAnyTree(parts, title, destParent, notebooks)
	}
	// A zip of one folder (how Files and Finder compress a folder) is that folder.
	if top := zipTop(z); top != "" {
		if sub, err := fs.Sub(z, top); err == nil {
			fsys, title = sub, top
		}
	}
	return importAnyTree(fsys, title, destParent, notebooks)
}

// zipParts reads a zip that holds only zips (how Notion splits a large export:
// Export-…-Part-1.zip, Part-2.zip, …) as the one tree they make together, or
// nil when the zip holds anything else.
func zipParts(z *zip.Reader) (fs.FS, error) {
	var parts []*zip.File
	for _, f := range z.File {
		switch {
		case strings.HasPrefix(f.Name, "__MACOSX/") || f.FileInfo().IsDir():
		case strings.EqualFold(path.Ext(f.Name), ".zip"):
			parts = append(parts, f)
		default:
			return nil, nil
		}
	}
	if len(parts) == 0 {
		return nil, nil
	}
	u := unionFS{tree: fstest.MapFS{}, from: map[string]fs.FS{}}
	var size int64
	for _, f := range parts {
		data, err := readCapped(z, f.Name)
		if err != nil {
			return nil, err
		}
		if size += int64(len(data)); size > maxParts { // they are all in memory together
			return nil, ErrTooBig
		}
		inner, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			return nil, fmt.Errorf("%w: %s", ErrNotRecognised, f.Name)
		}
		for _, g := range inner.File {
			if g.FileInfo().IsDir() || !fs.ValidPath(g.Name) {
				continue
			}
			if _, dup := u.from[g.Name]; !dup {
				u.tree[g.Name] = &fstest.MapFile{}
				u.from[g.Name] = inner
			}
		}
	}
	return u, nil
}

// unionFS is several zips read as one tree: the layout is in tree, and each
// file is opened from the zip it came from.
type unionFS struct {
	tree fstest.MapFS
	from map[string]fs.FS
}

func (u unionFS) Open(name string) (fs.File, error) {
	if src, ok := u.from[name]; ok {
		return src.Open(name)
	}
	return u.tree.Open(name)
}

// zipTop is the one folder everything in the zip is inside, or "".
func zipTop(z *zip.Reader) string {
	top := ""
	for _, f := range z.File {
		if strings.HasPrefix(f.Name, "__MACOSX/") {
			continue
		}
		first, rest, ok := strings.Cut(f.Name, "/")
		if !ok || (rest == "" && !f.FileInfo().IsDir()) {
			return "" // a file at the top
		}
		if top != "" && first != top {
			return ""
		}
		top = first
	}
	if top == "" || !fs.ValidPath(top) || strings.HasPrefix(top, ".") {
		return ""
	}
	return top
}

type treeEntry struct {
	src  string // path in fsys
	dest string // path in the new folder
	kind int
}

const (
	kindMD = iota
	kindNotebook
	kindFile
	kindEnex // an Evernote export, its notes written in a folder of their own
)

// ImportTree copies a folder of notes (fsys) into destParent as a new
// folder named after title (" 2", " 3" added if taken). Markdown notes are
// copied with their [[links]] made relative Markdown links where what they
// name came in too; Notability and Samsung Notes files become notebooks;
// every other file is copied as it is. Hidden files and folders, links and
// special files are left out. The new folder is built hidden and appears
// whole, or not at all. notebooks false (an atrium that keeps no handwritten
// notebooks) leaves the note files out.
func ImportTree(fsys fs.FS, title, destParent string, notebooks bool) (string, *TreeReport, error) {
	rep := &TreeReport{Skipped: map[string]int{}}
	entries, err := planTree(fsys, rep, notebooks)
	if err != nil {
		return "", nil, err
	}
	if len(entries) == 0 {
		return "", nil, fmt.Errorf("%w: %s holds no notes", ErrNotRecognised, title)
	}
	if err := os.MkdirAll(destParent, 0o755); err != nil {
		return "", nil, err
	}
	tmp, err := os.MkdirTemp(destParent, ".styli-import-")
	if err != nil {
		return "", nil, err
	}
	done := false
	defer func() {
		if !done {
			os.RemoveAll(tmp) // our own hidden folder, never a note
		}
	}()

	resolve := linkIndex(entries)
	writer := NewWriter()
	for _, e := range entries {
		data, err := readCapped(fsys, e.src)
		if err != nil {
			addSkip(rep.Skipped, "file that couldn't be read", 1)
			continue
		}
		out := filepath.Join(tmp, filepath.FromSlash(e.dest))
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return "", nil, err
		}
		switch e.kind {
		case kindMD:
			text, kept := RewriteWikilinks(string(data), func(target string) (string, bool) { return resolve(e.dest, target) })
			rep.LinksKept += kept
			if err := writeNew(out, []byte(text)); err != nil {
				return "", nil, err
			}
			rep.Notes++
		case kindEnex:
			notes, skips, err := enexFS(path.Base(e.src), data)
			if err != nil {
				addSkip(rep.Skipped, "Evernote export that couldn't be read", 1)
				continue
			}
			for what, n := range skips {
				addSkip(rep.Skipped, what, n)
			}
			for f, mf := range notes {
				p := filepath.Join(out, filepath.FromSlash(f))
				if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
					return "", nil, err
				}
				if err := writeNew(p, mf.Data); err != nil {
					return "", nil, err
				}
				if strings.HasSuffix(f, ".md") {
					rep.Notes++
				} else {
					rep.Files++
				}
			}
		case kindNotebook:
			nbs, err := importFile(path.Base(e.src), data, false)
			if err != nil {
				addSkip(rep.Skipped, "note file that couldn't be read", 1)
				continue
			}
			for _, nb := range nbs {
				if _, err := Write(filepath.Dir(out), nb, writer); err != nil {
					addSkip(rep.Skipped, "note that couldn't be saved", 1)
					continue
				}
				rep.Notebooks++
				for k, n := range nb.Skipped {
					addSkip(rep.Skipped, k, n)
				}
			}
		default:
			if err := writeNew(out, data); err != nil {
				return "", nil, err
			}
			rep.Files++
		}
	}
	if rep.Notes+rep.Notebooks+rep.Files == 0 {
		return "", nil, fmt.Errorf("%w: nothing in %s could be read", ErrNotRecognised, title)
	}

	name := SafeName(title)
	if !vault.PortablePath(name) {
		name = "Imported " + name
	}
	for n := 1; ; n++ {
		try := name
		if n > 1 {
			try = fmt.Sprintf("%s %d", name, n)
		}
		if taken, err := dirTaken(destParent, try); err != nil {
			return "", nil, err
		} else if taken {
			continue
		}
		final := filepath.Join(destParent, try)
		if _, err := os.Lstat(final); err == nil {
			continue // appeared just now: a folder is never replaced
		}
		if err := os.Rename(tmp, final); err != nil {
			return "", nil, err
		}
		done = true
		rep.Folder = try
		return final, rep, nil
	}
}

// planTree lists what ImportTree copies and where each file goes, with
// names made safe for every device and no two in a folder differing only
// in case.
func planTree(fsys fs.FS, rep *TreeReport, notebooks bool) ([]treeEntry, error) {
	var out []treeEntry
	var size int64
	destDir := map[string]string{".": ""} // a source folder's path → its path in the new folder
	used := map[string]map[string]bool{}  // a new folder's path → names in it, lower case
	place := func(dir, name string) string {
		if used[dir] == nil {
			used[dir] = map[string]bool{}
		}
		fixed := portable(name)
		stem, ext := splitExt(fixed)
		try := fixed
		for n := 2; used[dir][strings.ToLower(try)]; n++ {
			try = fmt.Sprintf("%s %d%s", stem, n, ext)
		}
		if try != name {
			rep.Renamed++
		}
		used[dir][strings.ToLower(try)] = true
		return path.Join(dir, try)
	}
	err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if p == "." {
				return err
			}
			addSkip(rep.Skipped, "folder that couldn't be read", 1)
			return nil
		}
		if p == "." {
			return nil
		}
		parent, ok := destDir[path.Dir(p)]
		if !ok {
			return fs.SkipDir // inside a folder that was left out
		}
		name := d.Name()
		if d.IsDir() {
			if skipDir(name) || name == "logseq" && path.Dir(p) == "." {
				return fs.SkipDir // hidden and app folders: settings, history, trash
			}
			destDir[p] = place(parent, name)
			return nil
		}
		if strings.HasPrefix(name, ".") {
			return nil
		}
		if !d.Type().IsRegular() {
			addSkip(rep.Skipped, "link or special file", 1)
			return nil
		}
		if vault.WindowsShortcut(name) {
			addSkip(rep.Skipped, "Windows shortcut file", 1)
			return nil
		}
		if noteFileApp(name) == AppCollaNote {
			addSkip(rep.Skipped, "CollaNote file", 1)
			return nil
		}
		fi, err := d.Info()
		if err != nil {
			addSkip(rep.Skipped, "file that couldn't be read", 1)
			return nil
		}
		if fi.Size() > maxMember {
			addSkip(rep.Skipped, "file over 256 MB", 1)
			return nil
		}
		size += fi.Size()
		if len(out) >= maxTreeFiles || size > maxTreeBytes {
			return ErrTooBig
		}
		kind := kindFile
		switch {
		case strings.EqualFold(path.Ext(name), ".md"):
			kind = kindMD
		case noteFileApp(name) == AppEvernote: // its notes go in a folder named after it, where it was
			out = append(out, treeEntry{p, place(parent, strings.TrimSuffix(name, path.Ext(name))), kindEnex})
			return nil
		case noteFileApp(name) == AppNotability || noteFileApp(name) == AppSamsung || noteFileApp(name) == AppGoodNotes:
			if !notebooks {
				addSkip(rep.Skipped, "handwritten note (this atrium keeps no notebooks)", 1)
				return nil
			}
			kind = kindNotebook
		}
		dest := place(parent, name)
		if kind == kindNotebook {
			dest = path.Join(parent, name) // a notebook is written beside, under its own title
		}
		out = append(out, treeEntry{p, dest, kind})
		return nil
	})
	return out, err
}

// portable makes one name safe on every device (Windows names, the vault's
// own rules), keeping its extension.
func portable(name string) string {
	if vault.PortablePath(name) && !strings.ContainsAny(name, `\:`) {
		return name
	}
	stem, ext := splitExt(name)
	s := SafeName(stem) + strings.Map(func(r rune) rune {
		if strings.ContainsRune(`/\:*?"<>| `, r) || r < 0x20 {
			return -1
		}
		return r
	}, ext)
	if !vault.PortablePath(s) {
		s = "_" + s
	}
	return s
}

func splitExt(name string) (string, string) {
	ext := path.Ext(name)
	if ext == name {
		return name, ""
	}
	return strings.TrimSuffix(name, ext), ext
}

func readCapped(fsys fs.FS, p string) ([]byte, error) {
	f, err := fsys.Open(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxMember+1))
	if err != nil {
		return nil, err
	}
	if len(b) > maxMember {
		return nil, errors.New("file too large")
	}
	return b, nil
}

// writeNew writes a file that must not exist yet (inside our own new folder).
func writeNew(p string, data []byte) error {
	f, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// dirTaken says whether dir already holds name (any case) as a file or folder.
func dirTaken(dir, name string) (bool, error) {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return false, err
	}
	for _, e := range ents {
		if strings.EqualFold(e.Name(), name) || strings.EqualFold(e.Name(), name+".md") || strings.EqualFold(e.Name(), name+".ink") {
			return true, nil
		}
	}
	return false, nil
}

// linkIndex returns how a [[link]] in the note at from (a path in the new
// folder) finds what it names, the way Obsidian does: by name anywhere in
// the vault, or by a path inside it; when several match, the one in the
// note's own folder, else the one with the shortest path. Logseq's
// namespaced pages ("a___b.md" for [[a/b]]) are found too.
func linkIndex(entries []treeEntry) func(from, target string) (string, bool) {
	byName := map[string][]string{} // lower-case name, with and without .md → paths
	byPath := map[string]string{}   // lower-case path, with and without .md → path
	add := func(m map[string][]string, k, v string) { m[strings.ToLower(k)] = append(m[strings.ToLower(k)], v) }
	for _, e := range entries {
		if e.kind == kindNotebook || e.kind == kindEnex {
			continue
		}
		// Links name a file as it was in the other app, so a renamed file is found by its old name and path too.
		for _, p := range []string{e.src, e.dest} {
			base := path.Base(p)
			add(byName, base, e.dest)
			byPath[strings.ToLower(p)] = e.dest
			if e.kind == kindMD {
				stem := strings.TrimSuffix(base, path.Ext(base))
				add(byName, stem, e.dest)
				add(byName, strings.ReplaceAll(stem, "___", "/"), e.dest) // Logseq namespaces
				add(byName, strings.ReplaceAll(stem, "%2F", "/"), e.dest)
				byPath[strings.ToLower(strings.TrimSuffix(p, path.Ext(p)))] = e.dest
			}
		}
	}
	return func(from, target string) (string, bool) {
		t := strings.TrimPrefix(target, "/")
		hit, ok := byPath[strings.ToLower(t)]
		if !ok {
			cands := byName[strings.ToLower(t)]
			if len(cands) == 0 {
				return "", false
			}
			hit = cands[0]
			for _, c := range cands[1:] {
				here, hitHere := path.Dir(c) == path.Dir(from), path.Dir(hit) == path.Dir(from)
				if here && !hitHere || here == hitHere && len(c) < len(hit) {
					hit = c
				}
			}
		}
		rel, err := filepath.Rel(filepath.FromSlash(path.Dir(from)), filepath.FromSlash(hit))
		if err != nil {
			return "", false
		}
		return filepath.ToSlash(rel), true
	}
}
