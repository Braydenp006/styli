package paths

import (
	"fmt"
	"regexp"
	"strings"
)

// A path's overview: a few lines that sum up the whole path, written by the
// person's own reader when they tap "Write an overview". It is kept in the
// path's own file, after the entries, under a marker line that also says which
// versions of the notes it was written from ("made", a SourceTag) and which
// stops were left out of it ("skip", locked notes and notebooks not read yet,
// by note ID):
//
//	<!-- styli:overview made=9f3c0a1b2c3d4e5f skip=ID4 -->
//	The path starts with how cells get energy and ends with where it goes.
//	Glycolysis splits sugar; the Krebs cycle and the electron chain make ATP.
//
// Each plain line is one line of the text. An overview with no text is not
// written at all. The overview is its own block of lines, so a stop moved on
// one device and the overview written on another merge cleanly.

var overviewLine = regexp.MustCompile(`^<!--\s*styli:overview((?:\s+[a-z]+=[^\s>]*)*)\s*-->$`)

var (
	tieID    = regexp.MustCompile(`^[A-Za-z0-9_.-]*$`)
	madeTag  = regexp.MustCompile(`^[A-Za-z0-9]{0,64}$`)
	attrText = regexp.MustCompile(`^[a-z]+=[^\s>]*$`)
)

// Overview is a path's summing up.
type Overview struct {
	Text  string   // plain lines joined with "\n"; "" when the path has none
	Made  string   // the SourceTag of the notes it was written from
	Skip  []string // IDs of stops it leaves out
	Extra string   // marker settings this version does not know, kept as written
}

// parseOverviewHead reads the overview's marker line; ok is false when it is not one.
func parseOverviewHead(trimmed string) (e Overview, ok bool) {
	m := overviewLine.FindStringSubmatch(trimmed)
	if m == nil {
		return Overview{}, false
	}
	for _, attr := range strings.Fields(m[1]) {
		k, v, _ := strings.Cut(attr, "=")
		switch k {
		case "made":
			e.Made = v
		case "skip":
			for _, id := range strings.Split(v, ",") {
				if id != "" {
					e.Skip = append(e.Skip, id)
				}
			}
		default:
			e.Extra = strings.TrimSpace(e.Extra + " " + attr)
		}
	}
	return e, true
}

func (e Overview) write(b *strings.Builder) {
	b.WriteString("<!-- styli:overview")
	if e.Made != "" {
		b.WriteString(" made=" + e.Made)
	}
	if len(e.Skip) > 0 {
		b.WriteString(" skip=" + strings.Join(e.Skip, ","))
	}
	if e.Extra != "" {
		b.WriteString(" " + e.Extra)
	}
	b.WriteString(" -->\n")
	for _, line := range strings.Split(e.Text, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			b.WriteString(line)
			b.WriteString("\n")
		}
	}
}

func (e Overview) check() error {
	if strings.TrimSpace(e.Text) == "" {
		return nil // not written
	}
	if !madeTag.MatchString(e.Made) {
		return fmt.Errorf("%w: overview: made", ErrInvalid)
	}
	for _, id := range e.Skip {
		if id == "" || !tieID.MatchString(id) {
			return fmt.Errorf("%w: overview: a stop it leaves out", ErrInvalid)
		}
	}
	for _, attr := range strings.Fields(e.Extra) {
		k, _, _ := strings.Cut(attr, "=")
		if !attrText.MatchString(attr) || k == "made" || k == "skip" {
			return fmt.Errorf("%w: overview: settings", ErrInvalid)
		}
	}
	for _, line := range strings.Split(e.Text, "\n") {
		if readsAsMarkup(line) {
			return fmt.Errorf("%w: overview: a line of its text reads as an entry or a marker", ErrInvalid)
		}
	}
	return nil
}

// OverviewNotes is the IDs of the stops an overview of p covers: every stop with
// an ID, in order, less the ones it leaves out.
func (p Path) OverviewNotes() []string {
	skip := make(map[string]bool, len(p.Overview.Skip))
	for _, id := range p.Overview.Skip {
		skip[id] = true
	}
	var ids []string
	for _, e := range p.Entries {
		if e.ID != "" && !skip[e.ID] {
			ids = append(ids, e.ID)
		}
	}
	return ids
}
