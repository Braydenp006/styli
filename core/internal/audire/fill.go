package audire

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// The filled-out notes go in the note's own Markdown, after the person's text, under a marker, so the lines above it
// are never touched by the AI (plan, Part 4, Files):
//
//	<!-- styli:audire made=TAG sum=SUM -->
//	## Filled out from the recording
//	…
//
// made is the tag of the person's notes and the transcripts it was written from (MadeTag), so the screens can say
// when either changed; sum is the tag of the section as it was written, so "Fill out again" can tell whether the
// person edited it. The section ends at the speakers lines, a cards block or the end of the note.
//
// A note the person spoke (Speak a note) keeps its write-up in the same section, with no heading of its own and two
// more tags: as, the template it is written in ("" lets the reader pick), and of, the recording it is written from (""
// is all of them). Either kind has best, the template the reader picked, if it was let.

const (
	audireMark = "<!-- styli:audire"
	cardsMark  = "<!-- styli:cards"
	// Heading is the section's own heading.
	Heading = "## Filled out from the recording"
	// MaxSection is the most of the reader's text kept.
	MaxSection = 40000
)

var audireRe = regexp.MustCompile(`(?m)^<!-- styli:audire([^\n]*?)-->[ \t]*\r?$`)

// Section is the filled-out section found in a note.
type Section struct {
	Start, End int    // byte offsets of the whole section, marker line included
	Made, Sum  string // from the marker
	Spoken     bool   // a spoken note's write-up, not a meeting's
	As, Of     string // its template and its recording
	Best       string // the template the reader picked for what was said, "" when it never did
	Body       string // what follows the marker line
}

// Edited reports whether the section was changed by hand since it was written.
func (s Section) Edited() bool { return s.Sum != "" && s.Sum != sum([]byte(s.Body)) }

// Waiting reports whether a kind is chosen but no reader has written the section yet: it is empty, or the words as said.
func (s Section) Waiting() bool { return s.Spoken && s.Made == "" }

// FindSection finds the filled-out section of a note.
func FindSection(note []byte) (Section, bool) {
	loc := audireRe.FindSubmatchIndex(note)
	if loc == nil {
		return Section{}, false
	}
	s := Section{Start: loc[0]}
	for _, f := range strings.Fields(string(note[loc[2]:loc[3]])) {
		if v, ok := strings.CutPrefix(f, "made="); ok {
			s.Made = v
		} else if v, ok := strings.CutPrefix(f, "sum="); ok {
			s.Sum = v
		} else if v, ok := strings.CutPrefix(f, "as="); ok {
			s.Spoken = true
			s.As, _ = url.QueryUnescape(v)
		} else if v, ok := strings.CutPrefix(f, "of="); ok {
			s.Of, _ = url.QueryUnescape(v)
		} else if v, ok := strings.CutPrefix(f, "best="); ok {
			s.Best, _ = url.QueryUnescape(v)
		}
	}
	bodyStart := loc[1]
	if bodyStart < len(note) && note[bodyStart] == '\n' {
		bodyStart++
	}
	s.End = len(note)
	if i := nextMark(note[bodyStart:]); i >= 0 {
		s.End = bodyStart + i
	}
	s.Body = string(note[bodyStart:s.End])
	return s, true
}

// nextMark is where the first speakers line or cards block starts in b, or -1.
func nextMark(b []byte) int {
	best := -1
	for _, mark := range []string{speakersMark, cardsMark} {
		for off := 0; ; {
			i := bytes.Index(b[off:], []byte(mark))
			if i < 0 {
				break
			}
			at := off + i
			if at == 0 || b[at-1] == '\n' {
				if best < 0 || at < best {
					best = at
				}
				break
			}
			off = at + len(mark)
		}
	}
	return best
}

// tailStart is where the hidden lines at the end of a note start: the first speakers line or a cards block that
// comes after the person's text and any filled-out section.
func tailStart(note []byte) int {
	from := 0
	if s, ok := FindSection(note); ok {
		from = s.End
	}
	if i := nextMark(note[from:]); i >= 0 {
		return from + i
	}
	return len(note)
}

// UserNotes is a note without its filled-out section and speakers lines: the person's own notes, which the reader is
// given and which the made tag follows.
func UserNotes(note []byte) []byte {
	if s, ok := FindSection(note); ok {
		note = append(append([]byte{}, note[:s.Start]...), note[s.End:]...)
	}
	note = speakersRe.ReplaceAll(note, nil)
	return bytes.TrimRight(note, "\n \t")
}

// MadeTag is the tag of what a section is written from: the person's own notes and every transcript, in order.
func MadeTag(note []byte, transcripts ...[]byte) string {
	h := sha256.New()
	h.Write(UserNotes(note))
	for _, t := range transcripts {
		h.Write([]byte{0})
		h.Write(t)
	}
	return hex.EncodeToString(h.Sum(nil))[:16]
}

func sum(b []byte) string {
	s := sha256.Sum256(bytes.TrimSpace(b))
	return hex.EncodeToString(s[:])[:16]
}

// PutSection writes the filled-out section (body, its heading included) into a note: in place of the old one, or
// after the person's text, before the speakers lines and any cards block.
func PutSection(note []byte, made, best, body string) []byte {
	return putSection(note, made, bestTag(best), body)
}

func bestTag(best string) string {
	if best == "" {
		return ""
	}
	return " best=" + url.QueryEscape(best)
}

// PutSpoken is PutSection for a spoken note: body written from the recording of in the template as.
func PutSpoken(note []byte, made, as, of, best, body string) []byte {
	return putSection(note, made, " as="+url.QueryEscape(as)+" of="+url.QueryEscape(of)+bestTag(best), body)
}

// WriteUp reports whether a note whose recording was just transcribed is written up by itself: always when a kind was
// chosen for it, never when it is written up already, and else unless the person writes up only when they tap.
func WriteUp(note []byte, tapOnly bool) bool {
	if s, ok := FindSection(note); ok {
		return s.Waiting()
	}
	return !tapOnly
}

// MarkAs is what the note of a new recording holds until it is written up, as the kind the person chose before they spoke.
func MarkAs(as string) []byte {
	if as == "" {
		return nil
	}
	return PutSpoken(nil, "", as, "", "", "")
}

// Retemplate marks a write-up to be written again in the template as; its text stays until it is. A meeting's becomes one
// of all the note's recordings.
func Retemplate(note []byte, as string) []byte {
	s, ok := FindSection(note)
	if !ok {
		return note
	}
	mark := audireMark + " made=" + s.Made + " sum=" + s.Sum + " as=" + url.QueryEscape(as) + " of=" + url.QueryEscape(s.Of) + bestTag(s.Best) + " -->\n"
	return slices.Concat(note[:s.Start], []byte(mark), []byte(s.Body), note[s.End:])
}

// AppendText adds text at the end of what a note says, before its hidden lines.
func AppendText(note []byte, text string) []byte {
	at := tailStart(note)
	out := append([]byte{}, bytes.TrimRight(note[:at], "\n \t")...)
	if len(out) > 0 {
		out = append(out, "\n\n"...)
	}
	out = append(out, strings.TrimSpace(text)+"\n"...)
	if at < len(note) {
		out = append(append(out, '\n'), note[at:]...)
	}
	return out
}

func putSection(note []byte, made, tags, body string) []byte {
	body = strings.TrimSpace(body) + "\n"
	sec := audireMark + " made=" + made + " sum=" + sum([]byte(body)) + tags + " -->\n" + body
	if s, ok := FindSection(note); ok {
		out := append([]byte{}, note[:s.Start]...)
		out = append(out, sec...)
		if rest := note[s.End:]; len(rest) > 0 {
			out = append(out, '\n')
			out = append(out, bytes.TrimLeft(rest, "\n")...)
		}
		return out
	}
	at := len(note)
	if i := nextMark(note); i >= 0 {
		at = i
	}
	out := append([]byte{}, bytes.TrimRight(note[:at], "\n \t")...)
	if len(out) > 0 {
		out = append(out, "\n\n"...)
	}
	out = append(out, sec...)
	if rest := note[at:]; len(rest) > 0 {
		out = append(out, '\n')
		out = append(out, rest...)
	}
	return out
}

// Source is one recording given to the reader: its audio file's name, its transcript and its speakers' names.
type Source struct {
	Audio string
	Cues  []Cue
	Names Names
}

// PartBytes is about how much transcript one ask holds: with the notes and the prompt, it fits a reader with a
// context of 16,384 tokens. A longer recording is filled out in parts (by time) and joined.
const PartBytes = 36000

// Asks is the text of each ask to the reader: the person's notes, then a part of the transcripts, each line with its
// time in brackets ("[4:12]", or "[R2 4:12]" when there is more than one recording) and who spoke. The transcript is
// marked as material, so it can't instruct the reader.
func Asks(note []byte, srcs []Source, partBytes int) []string {
	if partBytes <= 0 {
		partBytes = PartBytes
	}
	notes := strings.TrimSpace(string(UserNotes(note)))
	if notes == "" {
		notes = "(The person wrote no notes; write the notes from the transcript.)"
	}
	var lines []string
	for i, s := range srcs {
		for _, c := range s.Cues {
			stamp := Stamp(c.Start)
			if len(srcs) > 1 {
				stamp = "R" + strconv.Itoa(i+1) + " " + stamp
			}
			who := ""
			if c.Speaker != "" {
				who = s.Names.Label(c.Speaker) + ": "
			}
			lines = append(lines, "["+stamp+"] "+who+c.Text)
		}
	}
	var parts [][]string
	size := 0
	for _, l := range lines {
		if len(parts) == 0 || size+len(l) > partBytes && size > 0 {
			parts = append(parts, nil)
			size = 0
		}
		parts[len(parts)-1] = append(parts[len(parts)-1], l)
		size += len(l) + 1
	}
	if len(parts) == 0 {
		parts = [][]string{{"(Nothing was said.)"}}
	}
	out := make([]string, len(parts))
	for i, p := range parts {
		head := "TRANSCRIPT"
		if len(parts) > 1 {
			head += " (part " + strconv.Itoa(i+1) + " of " + strconv.Itoa(len(parts)) + "; fill out only what this part covers)"
		}
		out[i] = "MY NOTES:\n" + notes + "\n\n" + head + ":\n<<<\n" + strings.Join(p, "\n") + "\n>>>\n"
	}
	return out
}

var (
	mdLinkRe  = regexp.MustCompile(`!?\[([^\]\n]*)\]\([^)\n]*\)`)
	stampRe   = regexp.MustCompile(`\[(?:R([0-9]+) )?([0-9]{1,2}(?::[0-9]{2}){1,2})\]`)
	topHeadRe = regexp.MustCompile(`(?m)^#{1,2}[ \t]+`)
	// bulletHeadRe is a bullet that holds a heading: "- ### Budget".
	bulletHeadRe = regexp.MustCompile(`^\s*[-*+]\s+#{1,6}\s+(.+)$`)
	// labelRe is the name of something the reader was given, made a heading: "MY NOTES", "Transcript:".
	labelRe = regexp.MustCompile(`(?i)^(my notes|transcript)\s*:?$`)
)

// Clean makes the reader's answers into the section's body: its heading first; the reader's own headings moved under
// it; no comments, raw HTML or links of its own; each bracketed time it cites made a timestamp link into the right
// recording (a time past the end of the recording is left as text). The answers of the parts are joined in order.
func Clean(answers []string, srcs []Source) string {
	var b strings.Builder
	b.WriteString(Heading + "\n\n")
	for _, a := range answers {
		a = strings.TrimSpace(a)
		a = strings.TrimPrefix(a, "```markdown")
		a = strings.TrimPrefix(a, "```")
		a = strings.TrimSuffix(a, "```")
		var keep []string
		under := -1 // the indent of a bullet that held a heading: the lines under it move out to the heading's level
		for _, line := range strings.Split(a, "\n") {
			if under >= 0 {
				if n := len(line) - len(strings.TrimLeft(line, " \t")); n > under && strings.TrimSpace(line) != "" {
					line = strings.TrimLeft(line, " \t")
					if !strings.HasPrefix(line, "-") && !strings.HasPrefix(line, "*") {
						line = "- " + line
					}
				} else if strings.TrimSpace(line) != "" {
					under = -1
				}
			}
			if strings.Contains(line, "<!--") || strings.Contains(line, "-->") {
				continue
			}
			// A heading the reader put inside a bullet ("- ### Budget") stands on its own line.
			if m := bulletHeadRe.FindStringSubmatch(line); m != nil {
				under = len(line) - len(strings.TrimLeft(line, " \t"))
				line = "### " + m[1]
			}
			if t := strings.TrimSpace(strings.TrimLeft(line, "# ")); strings.EqualFold(t, strings.TrimPrefix(Heading, "## ")) ||
				strings.HasPrefix(strings.TrimSpace(line), "#") && labelRe.MatchString(t) {
				continue // the reader repeated the heading, or made one of the names of what it was given
			}
			keep = append(keep, line)
		}
		a = strings.Join(keep, "\n")
		a = mdLinkRe.ReplaceAllString(a, "$1")
		a = strings.NewReplacer("<", "&lt;", ">", "&gt;").Replace(a)
		a = topHeadRe.ReplaceAllString(a, "### ")
		a = stampRe.ReplaceAllStringFunc(a, func(m string) string {
			sm := stampRe.FindStringSubmatch(m)
			i := 0
			if sm[1] != "" {
				n, _ := strconv.Atoi(sm[1])
				i = n - 1
			}
			if i < 0 || i >= len(srcs) {
				return m
			}
			d, ok := parseStamp(sm[2])
			if !ok || d > Length(srcs[i].Cues)+time.Minute {
				return m
			}
			return Link(srcs[i].Audio, d)
		})
		if a = strings.TrimSpace(a); a != "" {
			b.WriteString(a + "\n\n")
		}
	}
	out := strings.TrimSpace(b.String())
	if len(out) > MaxSection {
		cut := strings.LastIndexByte(out[:MaxSection], '\n')
		if cut <= 0 {
			cut = MaxSection
		}
		out = strings.TrimSpace(out[:cut])
	}
	return out + "\n"
}

// parseStamp reads "4:12" or "1:02:03".
func parseStamp(s string) (time.Duration, bool) {
	var total int64
	for _, p := range strings.Split(s, ":") {
		n, err := strconv.ParseInt(p, 10, 64)
		if err != nil {
			return 0, false
		}
		total = total*60 + n
	}
	return time.Duration(total) * time.Second, true
}
