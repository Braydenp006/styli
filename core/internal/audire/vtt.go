package audire

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Cue is one line of a transcript: when it was said, who said it ("You", "Speaker 1"… as the transcriber marked it;
// "" when it could not tell) and what was said.
type Cue struct {
	Start   time.Duration `json:"start_ms"`
	End     time.Duration `json:"end_ms"`
	Speaker string        `json:"speaker,omitempty"`
	Text    string        `json:"text"`
}

// MarshalJSON writes the times as whole milliseconds, which is what the apps and the web screens read.
func (c Cue) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		Start   int64  `json:"start_ms"`
		End     int64  `json:"end_ms"`
		Speaker string `json:"speaker"`
		Text    string `json:"text"`
	}{c.Start.Milliseconds(), c.End.Milliseconds(), c.Speaker, c.Text})
}

// ErrNotVTT: the file does not start with WEBVTT.
var ErrNotVTT = errors.New("audire: not a WebVTT transcript")

// MaxTranscript is the largest transcript read: about 40 hours of talking.
const MaxTranscript = 8 << 20

// FormatVTT writes cues as a WebVTT file, each with its speaker as a voice tag (<v Speaker 1>).
func FormatVTT(cues []Cue) []byte {
	var b bytes.Buffer
	b.WriteString("WEBVTT\n")
	for _, c := range cues {
		text := strings.Join(strings.Fields(c.Text), " ")
		if text == "" {
			continue
		}
		end := c.End
		if end <= c.Start {
			end = c.Start + time.Second
		}
		b.WriteString("\n" + vttTime(c.Start) + " --> " + vttTime(end) + "\n")
		if sp := cleanSpeaker(c.Speaker); sp != "" {
			b.WriteString("<v " + sp + ">")
		}
		b.WriteString(escapeVTT(text) + "\n")
	}
	return b.Bytes()
}

func vttTime(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	ms := d.Milliseconds()
	return fmt.Sprintf("%02d:%02d:%02d.%03d", ms/3600000, ms/60000%60, ms/1000%60, ms%1000)
}

// cleanSpeaker keeps a speaker's name to one line a voice tag can hold.
func cleanSpeaker(s string) string {
	s = strings.NewReplacer(">", "", "<", "", "&", "").Replace(s)
	return strings.Join(strings.Fields(s), " ")
}

func escapeVTT(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(s)
}

func unescapeVTT(s string) string {
	return strings.NewReplacer("&lt;", "<", "&gt;", ">", "&nbsp;", " ", "&lrm;", "", "&rlm;", "", "&amp;", "&").Replace(s)
}

// ParseVTT reads a WebVTT transcript: its cues in order, the speaker from a voice tag, other tags dropped. Notes,
// styles and regions are skipped, so a file from another app reads too.
func ParseVTT(b []byte) ([]Cue, error) {
	if len(b) > MaxTranscript {
		return nil, errors.New("audire: transcript too large")
	}
	b = bytes.TrimPrefix(b, []byte("\xef\xbb\xbf"))
	sc := bufio.NewScanner(bytes.NewReader(b))
	sc.Buffer(make([]byte, 64<<10), MaxTranscript)
	if !sc.Scan() || !strings.HasPrefix(sc.Text(), "WEBVTT") {
		return nil, ErrNotVTT
	}
	var cues []Cue
	var cur *Cue
	var text []string
	flush := func() {
		if cur != nil {
			cur.Text = strings.Join(strings.Fields(strings.Join(text, " ")), " ")
			if cur.Text != "" {
				cues = append(cues, *cur)
			}
		}
		cur, text = nil, nil
	}
	skipping := false
	for sc.Scan() {
		line := strings.TrimRight(sc.Text(), "\r")
		if strings.TrimSpace(line) == "" {
			flush()
			skipping = false
			continue
		}
		if skipping {
			continue
		}
		if cur == nil {
			if strings.HasPrefix(line, "NOTE") || line == "STYLE" || line == "REGION" {
				skipping = true
				continue
			}
			if !strings.Contains(line, "-->") {
				continue // a cue's id
			}
			start, end, ok := cueTimes(line)
			if !ok {
				skipping = true
				continue
			}
			cur = &Cue{Start: start, End: end}
			continue
		}
		sp, t := cueText(line)
		if sp != "" && cur.Speaker == "" {
			cur.Speaker = sp
		}
		text = append(text, t)
	}
	flush()
	return cues, sc.Err()
}

func cueTimes(line string) (time.Duration, time.Duration, bool) {
	a, rest, ok := strings.Cut(line, "-->")
	if !ok {
		return 0, 0, false
	}
	f := strings.Fields(rest)
	if len(f) == 0 {
		return 0, 0, false
	}
	s, ok1 := parseVTTTime(strings.TrimSpace(a))
	e, ok2 := parseVTTTime(f[0])
	return s, e, ok1 && ok2
}

// maxClock is far past any recording, in seconds: more would overflow a Duration.
const maxClock = 1e8

// parseVTTTime reads hh:mm:ss.ttt or mm:ss.ttt.
func parseVTTTime(s string) (time.Duration, bool) {
	sec, frac, _ := strings.Cut(s, ".")
	parts := strings.Split(sec, ":")
	if len(parts) < 2 || len(parts) > 3 {
		return 0, false
	}
	var total int64
	for _, p := range parts {
		n, err := strconv.ParseInt(p, 10, 64)
		if err != nil || n < 0 {
			return 0, false
		}
		if total = total*60 + n; n > maxClock || total > maxClock {
			return 0, false
		}
	}
	ms := int64(0)
	if frac != "" {
		for len(frac) < 3 {
			frac += "0"
		}
		n, err := strconv.ParseInt(frac[:3], 10, 64)
		if err != nil {
			return 0, false
		}
		ms = n
	}
	return time.Duration(total)*time.Second + time.Duration(ms)*time.Millisecond, true
}

// cueText takes the speaker from a <v Name> tag and drops every tag.
func cueText(line string) (speaker, text string) {
	var b strings.Builder
	for {
		i := strings.IndexByte(line, '<')
		if i < 0 {
			b.WriteString(line)
			break
		}
		b.WriteString(line[:i])
		j := strings.IndexByte(line[i:], '>')
		if j < 0 {
			break
		}
		tag := line[i+1 : i+j]
		if strings.HasPrefix(tag, "v ") || strings.HasPrefix(tag, "v.") {
			if _, name, ok := strings.Cut(tag, " "); ok && speaker == "" {
				speaker = strings.TrimSpace(name)
			}
		}
		line = line[i+j+1:]
	}
	return unescapeVTT(speaker), unescapeVTT(b.String())
}

// PlainText is a transcript's words, for the search index: one cue a line.
func PlainText(cues []Cue) string {
	var b strings.Builder
	for _, c := range cues {
		b.WriteString(c.Text)
		b.WriteByte('\n')
	}
	return b.String()
}

// Length is when the last cue ends.
func Length(cues []Cue) time.Duration {
	var d time.Duration
	for _, c := range cues {
		d = max(d, c.End)
	}
	return d
}
