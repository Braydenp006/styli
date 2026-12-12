package aiqueue

import (
	"slices"
	"strings"
)

// The icons a topic can have in the Nexus list: the reader picks one by name when it names the topic, and devices are
// sent its drawing (SVG path data on the 24 grid, drawn as a 1.5 line with round ends, like the app's other icons), so
// no device keeps a copy of the set. A topic with no icon yet gets TopicIconDefault.
var topicIcons = map[string]string{
	"book":     "M4 5a2 2 0 0 1 2-2h13v16H6a2 2 0 0 0-2 2V5zM6 21h13",
	"flask":    "M9 3h6M10 3v6l-5 9a2 2 0 0 0 2 3h10a2 2 0 0 0 2-3l-5-9V3M7.5 14h9",
	"code":     "M8 7l-5 5 5 5M16 7l5 5-5 5M14 4l-4 16",
	"music":    "M9 18V5l11-2v13M9 18a3 3 0 1 1-6 0 3 3 0 0 1 6 0zM20 16a3 3 0 1 1-6 0 3 3 0 0 1 6 0z",
	"heart":    "M12 20s-8-5-8-11a4.5 4.5 0 0 1 8-2.8A4.5 4.5 0 0 1 20 9c0 6-8 11-8 11z",
	"leaf":     "M5 19c0-9 5-14 15-14 0 10-5 15-14 15M5 19l7-7",
	"globe":    "M3 12a9 9 0 1 0 18 0a9 9 0 1 0-18 0M3 12h18M12 3a14 14 0 0 1 0 18M12 3a14 14 0 0 0 0 18",
	"maths":    "M18 5H6l6 7-6 7h12",
	"chart":    "M4 4v16h16M8 16v-4M12 16V8M16 16v-6",
	"work":     "M4 8h16v11H4zM9 8V5h6v3M4 13h16",
	"money":    "M4 12a8 8 0 1 0 16 0a8 8 0 1 0-16 0M14.5 9.5c-.5-1-1.5-1.5-2.5-1.5-1.5 0-2.5.8-2.5 2s1 1.7 2.5 2 2.5.8 2.5 2-1 2-2.5 2c-1 0-2-.5-2.5-1.5M12 6.5V8M12 16v1.5",
	"home":     "M4 20V10l8-6 8 6v10zM10 20v-5h4v5",
	"people":   "M6 8a3 3 0 1 0 6 0a3 3 0 1 0-6 0M3 20c0-3.5 2.7-6 6-6s6 2.5 6 6M14.5 9a2.5 2.5 0 1 0 5 0a2.5 2.5 0 1 0-5 0M17 14c2.5 0 4 2 4 5",
	"person":   "M8 8a4 4 0 1 0 8 0a4 4 0 1 0-8 0M5 21c0-4 3-7 7-7s7 3 7 7",
	"chat":     "M4 5h16v11H9l-5 4z",
	"writing":  "M4 20h4L19 9l-4-4L4 16zM13.5 6.5l4 4",
	"art":      "M12 3a9 9 0 0 0 0 18c1.5 0 2-1 2-2s-1-1.5-1-2.5 1-1.5 2-1.5h2a4 4 0 0 0 4-4c0-4.5-4-8-9-8zM7.5 11h.01M10 7h.01M15 7.5h.01",
	"camera":   "M4 8h3l2-3h6l2 3h3v11H4zM8.5 13a3.5 3.5 0 1 0 7 0a3.5 3.5 0 1 0-7 0",
	"map":      "M3 6l6-2 6 2 6-2v14l-6 2-6-2-6 2zM9 4v14M15 6v14",
	"travel":   "M3 11l18-7-6 16-3-6z",
	"calendar": "M4 6h16v14H4zM4 10h16M8 3v4M16 3v4",
	"history":  "M3 12a9 9 0 1 0 18 0a9 9 0 1 0-18 0M12 7v5l3 2",
	"idea":     "M9 18h6M10 21h4M12 3a6 6 0 0 0-4 10.5c.7.7 1 1.5 1 2.5h6c0-1 .3-1.8 1-2.5A6 6 0 0 0 12 3z",
	"tech":     "M7 7h10v10H7zM10 10h4v4h-4zM10 3v4M14 3v4M10 17v4M14 17v4M3 10h4M3 14h4M17 10h4M17 14h4",
	"food":     "M7 3v18M4 3v5a3 3 0 0 0 6 0V3M17 21V3c-2 1-3 4-3 8h3",
	"fitness":  "M6 8v8M18 8v8M3 10v4M21 10v4M6 12h12",
	"health":   "M3 12h4l2-4 3 8 2-4h7",
	"star":     "M12 3l2.7 5.6 6.1.9-4.4 4.3 1 6.1L12 17l-5.5 2.9 1-6.1-4.3-4.3 6.1-.9z",
	"law":      "M12 4v16M8 20h8M5 7h14M5 7l-3 6a3 3 0 0 0 6 0zM19 7l-3 6a3 3 0 0 0 6 0z",
	"school":   "M2 9l10-5 10 5-10 5zM6 11v5c3 2 9 2 12 0v-5M22 9v6",
	"games":    "M6 8h12a4 4 0 0 1 0 8c-1.5 0-2.5-1-3.5-2h-5c-1 1-2 2-3.5 2a4 4 0 0 1 0-8zM8 10v4M6 12h4M16 11h.01M18 13h.01",
	"nature":   "M3 20l6-10 4 6 2-3 6 7z",
	"security": "M12 3l8 3v6c0 5-3.5 8-8 9-4.5-1-8-4-8-9V6z",
	"plans":    "M9 6h11M9 12h11M9 18h11M4 6h.01M4 12h.01M4 18h.01",
	"tag":      "M3 12V4h8l10 10-8 8zM7.5 7.5h.01",
}

// TopicIconDefault is the icon of a topic the reader has not given one.
const TopicIconDefault = "tag"

// TopicIconNames is every icon name, sorted, as the reader is told them.
func TopicIconNames() []string {
	names := make([]string, 0, len(topicIcons))
	for k := range topicIcons {
		names = append(names, k)
	}
	slices.Sort(names)
	return names
}

// TopicIconPath is the drawing of the named icon, or of TopicIconDefault for a name that is not in the set.
func TopicIconPath(name string) string {
	if d, ok := topicIcons[name]; ok {
		return d
	}
	return topicIcons[TopicIconDefault]
}

// cleanTopicIcon finds the icon name in the line of the reader's answer that holds it ("" when there is none).
func cleanTopicIcon(s string) string {
	s = strings.ToLower(strings.Trim(strings.TrimSpace(s), "\"'“”‘’*_`. "))
	for _, p := range []string{"icon:", "icon"} {
		s = strings.TrimSpace(strings.TrimPrefix(s, p))
	}
	if _, ok := topicIcons[s]; ok {
		return s
	}
	return ""
}
