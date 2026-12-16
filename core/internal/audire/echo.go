package audire

import (
	"strings"
	"time"
	"unicode"
)

// DropEcho removes microphone ("You") cues that repeat what a call's computer
// audio ("Speaker 1", …) just said through speakers. Single-source recordings
// (no "You" or no other speaker) are returned unchanged.
func DropEcho(cues []Cue) []Cue {
	hasYou, hasOther := false, false
	for _, c := range cues {
		if strings.EqualFold(c.Speaker, "You") {
			hasYou = true
		} else if c.Speaker != "" {
			hasOther = true
		}
	}
	if !hasYou || !hasOther {
		return cues
	}

	words := make([][]string, len(cues))
	wordSets := make([]map[string]struct{}, len(cues))
	for i, c := range cues {
		w := echoWords(c.Text)
		words[i] = w
		if !strings.EqualFold(c.Speaker, "You") && c.Speaker != "" {
			m := make(map[string]struct{}, len(w))
			for _, tok := range w {
				m[tok] = struct{}{}
			}
			wordSets[i] = m
		}
	}

	out := make([]Cue, 0, len(cues))
	for i, u := range cues {
		if !strings.EqualFold(u.Speaker, "You") || len(words[i]) == 0 {
			out = append(out, u)
			continue
		}
		if isEcho(u, words[i], cues, wordSets) {
			continue
		}
		out = append(out, u)
	}
	return out
}

func isEcho(u Cue, uWords []string, cues []Cue, wordSets []map[string]struct{}) bool {
	const beforeMargin = 1 * time.Second
	const afterMargin = 2 * time.Second
	for j, s := range cues {
		if wordSets[j] == nil {
			continue
		}
		// Speaker cue must overlap u's window (with small acoustic/timestamp drift margin).
		if u.Start > s.End+afterMargin || u.End < s.Start-beforeMargin {
			continue
		}
		if len(uWords) == 1 {
			if len(uWords[0]) >= 4 {
				if _, ok := wordSets[j][uWords[0]]; ok {
					return true
				}
			}
			continue
		}
		matched := 0
		for _, tok := range uWords {
			if _, ok := wordSets[j][tok]; ok {
				matched++
			}
		}
		if float64(matched)/float64(len(uWords)) >= 0.75 {
			return true
		}
	}
	return false
}

func echoWords(s string) []string {
	var out []string
	var cur strings.Builder
	flush := func() {
		if cur.Len() > 0 {
			out = append(out, cur.String())
			cur.Reset()
		}
	}
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			cur.WriteRune(r)
		} else {
			flush()
		}
	}
	flush()
	return out
}
