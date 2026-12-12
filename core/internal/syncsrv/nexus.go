package syncsrv

import (
	"math"
	"net/http"
	"path"
	"strings"
	"sync"

	"styli/core/internal/aiqueue"
	"styli/core/internal/nexusmap"
)

// The Nexus map, for a device: every note as a dot where the map settled it, every link the AI confirmed, and the
// topics with their names and colours. Read only for the notes, and it carries no note text: titles, folders, the AI's
// short reasons and topic names. The atrium arranges the map itself (nexusmap.Arrange, the same rules the web page
// follows), so a device only draws; positions it works out are saved like the web's, so both show the same map.
//
//	GET /sync/v1/nexus
//	{"nodes":[{"id","title","folder","kind","x","y","topic"}],"edges":[{"a","b","score","reason"}],
//	 "topics":[{"name","tone","icon"}]}
//
// a and b are indices into nodes; topic is an index into topics, or -1 for a note with no link. icon is the topic's
// icon as SVG path data on the 24 grid (aiqueue.TopicIconPath), drawn as a line.

// Nexus is the atrium's AI queue, as far as the Nexus map goes.
type Nexus interface {
	Edges() ([]aiqueue.Edge, error)
	Layout() (map[string][3]float64, error)
	SaveLayout(map[string][3]float64) error
	TopicNames(topics [][]string) ([]string, []string, error)
}

// nexusMu keeps two devices from arranging and saving the map at the same time.
var nexusMu sync.Mutex

func (s *server) nexusRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /sync/v1/nexus", func(w http.ResponseWriter, r *http.Request) {
		if s.Nexus == nil {
			fail(w, http.StatusConflict, "no_reader", "this atrium does not find related notes")
			return
		}
		groups, err := s.Vault.List()
		if err != nil {
			s.failErr(w, err)
			return
		}
		type node struct {
			ID     string  `json:"id"`
			Title  string  `json:"title"`
			Folder string  `json:"folder"`
			Kind   string  `json:"kind"` // "note" or "notebook"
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
		nodes := []node{}
		index := map[string]int{}
		for _, g := range groups {
			n := node{ID: g.ID, Kind: "notebook"}
			switch {
			case g.Dir != "":
				n.Title, n.Folder = strings.TrimSuffix(path.Base(g.Dir), ".ink"), path.Dir(g.Dir)
			case g.Note != nil:
				n.Title, n.Folder, n.Kind = strings.TrimSuffix(path.Base(g.Note.Path), ".md"), path.Dir(g.Note.Path), "note"
			default:
				continue
			}
			index[g.ID] = len(nodes)
			nodes = append(nodes, n)
		}

		nexusMu.Lock()
		defer nexusMu.Unlock()
		links, err := s.Nexus.Edges()
		if err != nil {
			s.failErr(w, err)
			return
		}
		saved, err := s.Nexus.Layout()
		if err != nil {
			s.failErr(w, err)
			return
		}
		edges := []edge{}
		var seeds []nexusmap.Edge
		for _, l := range links {
			a, okA := index[l.A]
			b, okB := index[l.B]
			if !okA || !okB || a == b {
				continue // an end that is no longer a note
			}
			score := math.Min(math.Max(float64(l.Score), 0), 1)
			edges = append(edges, edge{a, b, score, l.Reason})
			seeds = append(seeds, nexusmap.Edge{A: a, B: b, Score: score})
		}
		at := make([]*nexusmap.Saved, len(nodes))
		for i, n := range nodes {
			if p, ok := saved[n.ID]; ok {
				at[i] = &nexusmap.Saved{X: p[0], Y: p[1]}
				if p[2] >= 0 {
					tone := p[2]
					at[i].Tone = &tone
				}
			}
		}
		m := nexusmap.Arrange(len(nodes), seeds, at)
		if m.Changed {
			pos := make(map[string][3]float64, len(nodes))
			for i, n := range nodes {
				tone := -1.0
				if m.Topics[i] >= 0 {
					tone = m.Tones[m.Topics[i]]
				}
				pos[n.ID] = [3]float64{m.X[i], m.Y[i], tone}
			}
			if err := s.Nexus.SaveLayout(pos); err != nil {
				s.Logf("sync: the Nexus map was arranged but not saved: %v", err) // still sent; arranged again next time
			}
		}

		members := make([][]string, len(m.Tones))
		for i := range nodes {
			nodes[i].X, nodes[i].Y, nodes[i].Topic = m.X[i], m.Y[i], m.Topics[i]
			if t := m.Topics[i]; t >= 0 {
				members[t] = append(members[t], nodes[i].ID)
			}
		}
		names, icons, err := s.Nexus.TopicNames(members) // a topic not named yet is "" and waits for the queue to name it
		if err != nil {
			s.failErr(w, err)
			return
		}
		topics := make([]topic, len(m.Tones))
		for t := range topics {
			topics[t] = topic{names[t], m.Tones[t], icons[t]}
		}
		writeJSON(w, http.StatusOK, map[string]any{"nodes": nodes, "edges": edges, "topics": topics})
	})
}
