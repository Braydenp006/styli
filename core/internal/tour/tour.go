// Package tour makes the first-run tour's sample (docs/TOUR.md): a small library, a few things in the trash, two Audire
// recordings, and a large made-up Nexus map with one path on it. Every app shows the same sample, so it is made here once.
// Nothing in it is a real note and nothing of it is ever written to the vault.
package tour

import (
	"encoding/json"
	"fmt"
	"math"
	"math/rand"
	"time"

	"styli/core/internal/audire"
)

// Sample is the tour's sample as JSON:
//
//	{"library":[{"folder":"Work","notes":[{"name","kind"}]}],   kind ink, markdown or pdf; folder "" is the top
//	 "trash":[{"name","kind","from","at"}],                     from is the folder it was in, at is Unix ms
//	 "audire":{"recordings":[...],"settings":{...},"folders":[]}, as mobile.Core.AudireJSON
//	 "nexus":{...},                                             as syncdev's nexusWire: nodes, edges, topics
//	 "path":[3,17,...],                                         the sample path's stops, as indices into nexus.nodes
//	 "charts":[{"alt","strokes","labels"}]}                     the syncing step's pictures (charts.go)
func Sample(now time.Time) ([]byte, error) {
	ms := func(d time.Duration) int64 { return now.Add(-d).UnixMilli() }
	day := 24 * time.Hour
	type note struct {
		Name string `json:"name"`
		Kind string `json:"kind"`
	}
	type folder struct {
		Folder string `json:"folder"`
		Notes  []note `json:"notes"`
	}
	n := func(name, kind string) note { return note{name, kind} }
	library := []folder{
		{"Work", []note{n("Weekly plan", "ink"), n("Project kickoff", "ink"), n("Budget review", "markdown"), n("Supplier contract", "pdf")}},
		{"Reading", []note{n("The Name of the Rose", "ink"), n("Meditations, book II", "markdown"), n("Field guide to mosses", "pdf")}},
		{"Ideas", []note{n("Garden layout", "ink"), n("Trip to Lisbon", "markdown"), n("Bookshelf build", "ink")}},
		{"", []note{n("Shopping list", "markdown"), n("Sketch", "ink")}},
	}
	type trashed struct {
		Name string `json:"name"`
		Kind string `json:"kind"`
		From string `json:"from"`
		At   int64  `json:"at"`
	}
	trash := []trashed{
		{"Old draft", "ink", "Work", ms(2 * day)},
		{"Packing list", "markdown", "Ideas", ms(5 * day)},
		{"Scan 0412", "pdf", "Reading", ms(12 * day)},
	}
	rec := func(title string, length, ago time.Duration) audire.Listed {
		return audire.Listed{Note: "tour-rec-" + title, Title: title, Path: "Audire/" + title + ".md", Audio: "recording-1.m4a",
			AudioFile: 1, Transcript: 2, LengthMS: length.Milliseconds(), Made: ms(ago), State: "filled"}
	}
	recordings := map[string]any{
		"recordings": []audire.Listed{
			rec("Team meeting", 23*time.Minute+41*time.Second, 3*time.Hour),
			rec("Voice note: garden ideas", 2*time.Minute+8*time.Second, day+4*time.Hour),
		},
		"settings": map[string]any{"tap_only": false},
		"folders":  []string{},
	}
	m, path := Nexus(7)
	return json.Marshal(map[string]any{"library": library, "trash": trash, "audire": recordings, "nexus": m, "path": path, "charts": Charts()})
}

// The map's wire shapes, as syncdev's nexusWire (GET /sync/v1/nexus).
type node struct {
	ID     string  `json:"id"`
	Title  string  `json:"title"`
	Folder string  `json:"folder"`
	Kind   string  `json:"kind"`
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Topic  int     `json:"topic"`
}

type edge struct {
	A      int     `json:"a"`
	B      int     `json:"b"`
	Score  float64 `json:"score"`
	Reason string  `json:"reason"`
}

type topic struct {
	Name string  `json:"name"`
	Tone float64 `json:"tone"`
	Icon string  `json:"icon"`
}

// Map is a Nexus map.
type Map struct {
	Nodes  []node  `json:"nodes"`
	Edges  []edge  `json:"edges"`
	Topics []topic `json:"topics"`
}

// A constellation: a topic's shape on the chart. Topics come in the order the tour reveals them, from the middle out.
type shape struct {
	name   string
	tone   float64  // palette position (0..1): related topics share nearby tones
	words  []string // note titles are made from these
	kind   string   // disc, arc or knot
	cx, cy float64  // centre
	n      int      // notes
	r      float64  // disc and knot: radius; arc: the circle the arc lies on
	a0, a1 float64  // arc: start and end angle (radians)
	width  float64  // arc: how wide the band of notes is
}

// Grouped by colour family so similar topics look related on the map:
//
//	0.00–0.15 Study & writing (Thesis, Reading, History, Languages)
//	0.25–0.33 Work & planning (Meetings, Finance)
//	0.48–0.60 Home & daily life (Home, Recipes, Garden)
//	0.74–0.82 Outdoors & health (Fitness, Travel)
//	0.90–1.00 Science & arts (Biology, Astronomy, Music)
var shapes = []shape{
	{name: "Thesis", tone: 0.00, words: []string{"Chapter draft", "Argument", "Sources", "Outline", "Feedback"}, kind: "disc", cx: 50, cy: -20, n: 220, r: 68},
	{name: "Biology", tone: 0.90, words: []string{"Cell membranes", "Enzymes", "Lab report", "Genetics", "Lecture"}, kind: "arc", cx: 40, cy: -40, n: 150, r: 200, a0: 3.4, a1: 6.5, width: 14},
	{name: "Reading", tone: 0.06, words: []string{"Book notes", "Quotes", "Reading list", "Review"}, kind: "disc", cx: -155, cy: 105, n: 110, r: 48},
	{name: "Meetings", tone: 0.25, words: []string{"Standup", "Planning", "Retro", "One to one", "Kickoff"}, kind: "arc", cx: 10, cy: 50, n: 170, r: 265, a0: 0.3, a1: 3.0, width: 16},
	{name: "Garden", tone: 0.60, words: []string{"Planting plan", "Seeds", "Compost", "Harvest"}, kind: "disc", cx: -130, cy: -185, n: 70, r: 38},
	{name: "Recipes", tone: 0.54, words: []string{"Bread", "Soup", "Pasta", "Pickles"}, kind: "knot", cx: -60, cy: -315, n: 40, r: 30},
	{name: "Travel", tone: 0.80, words: []string{"Lisbon", "Packing", "Itinerary", "Train times"}, kind: "arc", cx: 315, cy: -35, n: 110, r: 85, a0: 3.6, a1: 7.2, width: 12},
	{name: "Music", tone: 1.00, words: []string{"Scales", "Chord charts", "Set list"}, kind: "knot", cx: 175, cy: 205, n: 40, r: 32},
	{name: "Fitness", tone: 0.74, words: []string{"Run log", "Workout", "Stretches"}, kind: "knot", cx: -305, cy: 145, n: 50, r: 34},
	{name: "History", tone: 0.11, words: []string{"Rome", "Timeline", "Essay", "Primary sources"}, kind: "arc", cx: -235, cy: -20, n: 140, r: 120, a0: 1.7, a1: 4.6, width: 14},
	{name: "Home", tone: 0.48, words: []string{"Bookshelf build", "Repairs", "Bills"}, kind: "knot", cx: 345, cy: 165, n: 60, r: 38},
	{name: "Languages", tone: 0.15, words: []string{"Latin verbs", "Vocabulary", "Grammar"}, kind: "knot", cx: 125, cy: -305, n: 40, r: 30},
	{name: "Finance", tone: 0.32, words: []string{"Budget", "Taxes", "Savings"}, kind: "knot", cx: -60, cy: 335, n: 45, r: 32},
	{name: "Astronomy", tone: 0.96, words: []string{"Star chart", "Observing log", "Moons"}, kind: "knot", cx: 385, cy: -265, n: 30, r: 24},
}

// spread scales the shapes above out to the spacing a real map settles at, and loose opens up each constellation (and
// widens each arc's band), so the notes sit apart at their usual small size rather than in solid blots.
const (
	spread = 2.6
	loose  = 1.5
)

// Nexus makes the tour's map, the same for the same seed: about 1,300 notes in fourteen constellations of linked notes,
// with a few links between constellations. It also gives a path of six stops across it, each leg a link on the map.
func Nexus(seed int64) (Map, []int) {
	rnd := rand.New(rand.NewSource(seed))
	var m Map
	golden := math.Pi * (3 - math.Sqrt(5))
	first := make([]int, len(shapes)) // each topic's first note
	for t, s := range shapes {
		m.Topics = append(m.Topics, topic{Name: s.name, Tone: s.tone})
		first[t] = len(m.Nodes)
		for i := 0; i < s.n; i++ {
			var x, y float64
			switch s.kind {
			case "disc": // a sunflower: evenly packed, densest in the middle
				r := s.r * loose * math.Sqrt(float64(i)/float64(s.n))
				x, y = s.cx+r*math.Cos(float64(i)*golden), s.cy+r*math.Sin(float64(i)*golden)
			case "arc": // a band along part of a circle
				a := s.a0 + (s.a1-s.a0)*float64(i)/float64(s.n)
				rr := s.r + (rnd.Float64()-0.5)*s.width*2*loose
				x, y = s.cx+rr*math.Cos(a), s.cy+rr*math.Sin(a)
			default: // a loose knot
				a, r := rnd.Float64()*2*math.Pi, s.r*loose*math.Sqrt(rnd.Float64())
				x, y = s.cx+r*math.Cos(a), s.cy+r*math.Sin(a)
			}
			kind := "markdown"
			if i%3 == 0 {
				kind = "notebook"
			}
			m.Nodes = append(m.Nodes, node{
				ID:     fmt.Sprintf("tour-%d", len(m.Nodes)),
				Title:  fmt.Sprintf("%s %d", s.words[i%len(s.words)], i/len(s.words)+1),
				Folder: s.name, Kind: kind, X: round(x * spread), Y: round(y * spread), Topic: t,
			})
		}
	}
	link := func(a, b int, score float64) {
		m.Edges = append(m.Edges, edge{A: a, B: b, Score: round(score), Reason: "Both are about " + m.Topics[m.Nodes[a].Topic].Name + "."})
	}
	// Within a constellation: each note to one or two of its nearest (on a sunflower the neighbours are 1 and 13 apart; on
	// an arc, the next ones), about three links a note, as on a real map, so the dots are the usual small size.
	for t, s := range shapes {
		f := first[t]
		steps := []int{1, 2}
		if s.kind == "disc" {
			steps = []int{1, 13}
		}
		for i := 0; i < s.n; i++ {
			for _, d := range steps {
				if i+d < s.n && (s.kind != "knot" || rnd.Float64() < 0.7) {
					link(f+i, f+i+d, 0.3+0.6*rnd.Float64())
				}
			}
		}
	}
	// Between constellations: a few long links.
	for k := 0; k < 40; k++ {
		a, b := rnd.Intn(len(m.Nodes)), rnd.Intn(len(m.Nodes))
		if m.Nodes[a].Topic != m.Nodes[b].Topic {
			link(a, b, 0.2+0.3*rnd.Float64())
		}
	}
	// The path: one note in each of six constellations, each leg linked on the map so the route is drawn solid.
	var path []int
	for _, t := range []int{4, 2, 0, 3, 7, 10} {
		path = append(path, first[t]+shapes[t].n/2)
	}
	for k := 1; k < len(path); k++ {
		link(path[k-1], path[k], 0.9)
	}
	return m, path
}

func round(v float64) float64 { return math.Round(v*100) / 100 }
