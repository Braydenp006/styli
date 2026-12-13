package audire

import (
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Stamp is a time as a person reads it: "4:12", or "1:02:03" past an hour.
func Stamp(d time.Duration) string {
	s := int64(d / time.Second)
	if s < 0 {
		s = 0
	}
	if s >= 3600 {
		return strconv.FormatInt(s/3600, 10) + ":" + pad2(s/60%60) + ":" + pad2(s%60)
	}
	return strconv.FormatInt(s/60, 10) + ":" + pad2(s%60)
}

func pad2(n int64) string {
	if n < 10 {
		return "0" + strconv.FormatInt(n, 10)
	}
	return strconv.FormatInt(n, 10)
}

// LinkTarget is a relative link to an audio file beside the note at a moment, as a W3C media fragment:
// "Dec%2013%2014.02.opus#t=761".
func LinkTarget(audio string, d time.Duration) string {
	return url.PathEscape(audio) + "#t=" + strconv.FormatInt(int64(d/time.Second), 10)
}

// Link is a timestamp link in Markdown: "[12:41](Dec%2013%2014.02.opus#t=761)".
func Link(audio string, d time.Duration) string {
	return "[" + Stamp(d) + "](" + LinkTarget(audio, d) + ")"
}

var linkRe = regexp.MustCompile(`\]\(([^)\s]+\.opus)#t=([0-9]+(?:\.[0-9]+)?)\)`)

// TimeLink is one timestamp link found in a note: the audio file's name and the moment.
type TimeLink struct {
	Audio string        `json:"audio"`
	At    time.Duration `json:"at"`
}

// Links finds the timestamp links in a note's text, in order.
func Links(note []byte) []TimeLink {
	var out []TimeLink
	for _, m := range linkRe.FindAllSubmatch(note, -1) {
		name, err := url.PathUnescape(string(m[1]))
		if err != nil || strings.Contains(name, "/") {
			continue
		}
		sec, err := strconv.ParseFloat(string(m[2]), 64)
		if err != nil {
			continue
		}
		out = append(out, TimeLink{Audio: name, At: time.Duration(sec * float64(time.Second))})
	}
	return out
}
