package syncdev

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path"
	"slices"
	"strings"
	"sync"
	"time"

	"styli/core/internal/atomicfile"
	"styli/core/internal/nexusmap"
)

// The Nexus map, kept on this device too (decided 2026-12-13). The links come from the atrium's AI, so a device can't
// work the map out alone: it keeps the last map the atrium sent (in NexusFile, outside the notes folder) and shows that
// while the atrium can't be reached, fitted to the notes it has now. The saved copy is replaced each time the Nexus is
// asked for and, at most every NexusRefresh, after a sync pass that worked. It is only ever read here: nothing of it
// goes back to the atrium, and it holds no note text (titles, folders, the AI's reasons and topic names).

// NexusFileName is the name devices give NexusFile, in their settings folder.
const NexusFileName = "nexus.json"

// NexusRefresh is how often a sync pass that worked also fetches the map to keep.
var NexusRefresh = 10 * time.Minute

// nexusQuick is how long a live ask waits before the map shown is the saved one, or the empty chart when nothing is
// kept: an atrium that is out of reach can take far longer than this to fail (a phone away from home: its packets go
// nowhere), and the screen should not sit on "Asking the atrium" until then.
var nexusQuick = 6 * time.Second

const nexusLimit = 32 << 20

// nexusKeep is the engine's state for the saved map.
type nexusKeep struct {
	mu    sync.Mutex // the file
	tried time.Time  // the last refresh after a pass, worked or not
}

// nexusSaved is NexusFile: the atrium's map as it sent it, which atrium, and when.
type nexusSaved struct {
	Atrium string          `json:"atrium"`
	Saved  time.Time       `json:"saved"`
	Map    json.RawMessage `json:"map"`
}

// The map as GET /sync/v1/nexus sends it (syncsrv/nexus.go); a and b index nodes, topic indexes topics (-1 for none).
// Saved is set only on a map that came from this device's copy: when the atrium sent it, as RFC 3339.
type nexusWire struct {
	Nodes  []nexusNode  `json:"nodes"`
	Edges  []nexusEdge  `json:"edges"`
	Topics []nexusTopic `json:"topics"`
	Saved  string       `json:"saved,omitempty"`
	// Away says the atrium couldn't be reached, so this map is the one kept here (Saved) or, with nothing kept, empty.
	Away bool `json:"away,omitempty"`
	// Synced is when this device last finished a sync pass, on an empty away map, if it has since it started.
	Synced string `json:"synced,omitempty"`
}

type nexusNode struct {
	ID     string  `json:"id"`
	Title  string  `json:"title"`
	Folder string  `json:"folder"`
	Kind   string  `json:"kind"`
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Topic  int     `json:"topic"`
}

type nexusEdge struct {
	A      int     `json:"a"`
	B      int     `json:"b"`
	Score  float64 `json:"score"`
	Reason string  `json:"reason"`
}

type nexusTopic struct {
	Name string  `json:"name"`
	Tone float64 `json:"tone"`
	Icon string  `json:"icon"`
}

// Nexus is the atrium's Nexus map as JSON (see syncsrv/nexus.go): every note where the map settled it, the confirmed
// links and the topics. Read only for the notes; the atrium may save positions it worked out for new ones. A map that
// comes back is kept in NexusFile (see NexusHere).
func (e *Engine) Nexus(ctx context.Context) ([]byte, error) {
	b, err := e.askPath(ctx, http.MethodGet, "/sync/v1/nexus", nexusLimit+1)
	if err == nil && len(b) > nexusLimit {
		return nil, errors.New("the Nexus map is too big to send")
	}
	if err == nil {
		if kerr := e.keepNexus(b, time.Now()); kerr != nil {
			e.logf("sync: the Nexus map could not be kept on this device: %v", kerr)
		}
	}
	return b, err
}

// NexusHere is the Nexus map to show on this device: the atrium's, or, when the atrium can't be reached, the one kept
// here, fitted to the notes on this device now, with "saved" set to when the atrium sent it, and "away" set. With nothing
// kept yet it is an empty map with "away" set (and "synced", when this device last synced), so the screens draw the
// chart and say why it is empty rather than an error. It never waits long for the atrium (nexusQuick), and with a kept
// map not at all when the last sync pass could not reach it. Errors other than the atrium being out of reach
// (an atrium with no AI, an older atrium) come back as they are.
func (e *Engine) NexusHere(ctx context.Context) ([]byte, error) {
	saved, ok := e.savedNexus()
	away := e.unreachable()
	if away {
		e.Poke() // try the atrium again now, so the next look may find it back
		if ok {
			return e.offlineNexus(saved)
		}
	}
	live, cancel := context.WithTimeout(ctx, nexusQuick)
	defer cancel()
	b, err := e.Nexus(live)
	if err == nil {
		return b, nil
	}
	if errors.Is(err, ErrUnreachable) && ctx.Err() == nil {
		if ok {
			return e.offlineNexus(saved)
		}
		return e.emptyNexus()
	}
	return nil, err
}

// NexusKept is the map kept on this device, as NexusHere gives it with the atrium away, or nil when none is kept. It only
// reads, and never asks the atrium: a screen shows it at once while NexusHere asks.
func (e *Engine) NexusKept() []byte {
	saved, ok := e.savedNexus()
	if !ok {
		return nil
	}
	b, err := e.offlineNexus(saved)
	if err != nil {
		return nil
	}
	return b
}

// emptyNexus is the map shown when the atrium can't be reached and nothing is kept here yet.
func (e *Engine) emptyNexus() ([]byte, error) {
	out := nexusWire{Nodes: []nexusNode{}, Edges: []nexusEdge{}, Topics: []nexusTopic{}, Away: true}
	e.mu.Lock()
	last := e.status.LastSync
	e.mu.Unlock()
	if !last.IsZero() {
		out.Synced = last.UTC().Format(time.RFC3339)
	}
	return json.Marshal(out)
}

// NexusTopicNames names the topics of a map the page worked out itself (a desktop device's web Nexus) from the map kept
// here: each topic, given as its notes' IDs, takes the name and icon of the kept topic most of its notes were in, or ""
// when none was. It never asks the atrium.
func (e *Engine) NexusTopicNames(topics [][]string) (names, icons []string) {
	names, icons = make([]string, len(topics)), make([]string, len(topics))
	saved, ok := e.savedNexus()
	if !ok {
		return names, icons
	}
	var m nexusWire
	if json.Unmarshal(saved.Map, &m) != nil {
		return names, icons
	}
	of := make(map[string]int, len(m.Nodes))
	for _, n := range m.Nodes {
		of[n.ID] = n.Topic
	}
	for i, ids := range topics {
		if t := mostOf(ids, of, len(m.Topics)); t >= 0 {
			names[i], icons[i] = m.Topics[t].Name, m.Topics[t].Icon
		}
	}
	return names, icons
}

// refreshNexus fetches the map to keep after a sync pass that worked, at most every NexusRefresh. Called from Run.
func (e *Engine) refreshNexus(ctx context.Context) {
	if e.NexusFile == "" {
		return
	}
	e.nexus.mu.Lock()
	due := time.Since(e.nexus.tried) >= NexusRefresh
	if due {
		e.nexus.tried = time.Now()
	}
	e.nexus.mu.Unlock()
	if !due {
		return
	}
	c, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if _, err := e.Nexus(c); err != nil && !errors.Is(err, ErrNoReader) && ctx.Err() == nil {
		e.logf("sync: the Nexus map was not fetched to keep: %v", err)
	}
}

// unreachable says whether the last sync pass stopped because the atrium could not be reached.
func (e *Engine) unreachable() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return strings.HasPrefix(e.status.Error, "cannot reach the atrium")
}

// keepNexus saves the atrium's map b as this device's copy. A map that is not a map is not kept.
func (e *Engine) keepNexus(b []byte, now time.Time) error {
	if e.NexusFile == "" {
		return nil
	}
	var m nexusWire
	if err := json.Unmarshal(b, &m); err != nil {
		return err
	}
	out, err := json.Marshal(nexusSaved{Atrium: e.NexusAtrium, Saved: now.UTC(), Map: b})
	if err != nil {
		return err
	}
	e.nexus.mu.Lock()
	defer e.nexus.mu.Unlock()
	_, err = atomicfile.Write(e.NexusFile, bytes.NewReader(out), true)
	return err
}

// savedNexus reads this device's copy; false when there is none, it is unreadable, or it came from another atrium.
func (e *Engine) savedNexus() (nexusSaved, bool) {
	if e.NexusFile == "" {
		return nexusSaved{}, false
	}
	e.nexus.mu.Lock()
	b, err := os.ReadFile(e.NexusFile)
	e.nexus.mu.Unlock()
	if err != nil || len(b) > 2*nexusLimit {
		return nexusSaved{}, false
	}
	var s nexusSaved
	if json.Unmarshal(b, &s) != nil || s.Atrium != e.NexusAtrium || len(s.Map) == 0 {
		return nexusSaved{}, false
	}
	return s, true
}

// offlineNexus is the kept map fitted to the notes on this device now, as JSON.
func (e *Engine) offlineNexus(s nexusSaved) ([]byte, error) {
	var m nexusWire
	if err := json.Unmarshal(s.Map, &m); err != nil {
		return nil, err
	}
	groups, err := e.v.List()
	if err != nil {
		return nil, err
	}
	here := map[string]nexusNode{}
	for _, g := range groups {
		switch {
		case g.Dir != "":
			here[g.ID] = nexusNode{ID: g.ID, Title: strings.TrimSuffix(path.Base(g.Dir), ".ink"), Folder: path.Dir(g.Dir), Kind: "notebook"}
		case g.Note != nil:
			here[g.ID] = nexusNode{ID: g.ID, Title: strings.TrimSuffix(path.Base(g.Note.Path), ".md"), Folder: path.Dir(g.Note.Path), Kind: "note"}
		}
	}
	away := map[string]bool{}
	if list, err := e.NotHereList(); err == nil {
		for _, n := range list {
			away[n.ID] = true
		}
	} else {
		e.logf("sync: the Nexus map is shown without the notes that are only on the atrium: %v", err)
	}
	out := fitNexus(m, here, away)
	out.Saved = s.Saved.UTC().Format(time.RFC3339)
	out.Away = true
	return json.Marshal(out)
}

// fitNexus fits the kept map m to this device's notes: here (as the atrium would name them) and away (on the atrium but
// not on this device). A note in neither is gone and drops out with its links; a note here takes its title and folder
// from here; a note the map does not have yet joins with no links. Notes keep their spots, so a map with nothing new is
// the atrium's map as it was; topics are worked out again as the atrium does (nexusmap.Arrange) and each takes the name
// and icon of the kept topic most of its notes were in.
func fitNexus(m nexusWire, here map[string]nexusNode, away map[string]bool) nexusWire {
	old := make(map[string]int, len(m.Nodes))
	for i, n := range m.Nodes {
		old[n.ID] = i
	}
	nodes := make([]nexusNode, 0, len(here)+len(away))
	for _, n := range here {
		nodes = append(nodes, n)
	}
	for _, n := range m.Nodes {
		if _, ok := here[n.ID]; !ok && away[n.ID] {
			nodes = append(nodes, n)
		}
	}
	slices.SortFunc(nodes, func(a, b nexusNode) int { return strings.Compare(a.ID, b.ID) }) // the atrium's order: by ID
	index := make(map[string]int, len(nodes))
	for i, n := range nodes {
		index[n.ID] = i
	}

	edges := []nexusEdge{}
	var seeds []nexusmap.Edge
	for _, l := range m.Edges {
		if l.A < 0 || l.A >= len(m.Nodes) || l.B < 0 || l.B >= len(m.Nodes) {
			continue
		}
		a, okA := index[m.Nodes[l.A].ID]
		b, okB := index[m.Nodes[l.B].ID]
		if !okA || !okB || a == b {
			continue // an end that is gone
		}
		edges = append(edges, nexusEdge{a, b, l.Score, l.Reason})
		seeds = append(seeds, nexusmap.Edge{A: a, B: b, Score: l.Score})
	}

	at := make([]*nexusmap.Saved, len(nodes))
	was := make(map[string]int, len(nodes)) // each note's kept topic
	for i, n := range nodes {
		j, ok := old[n.ID]
		if !ok {
			continue
		}
		o := m.Nodes[j]
		at[i] = &nexusmap.Saved{X: o.X, Y: o.Y}
		if o.Topic >= 0 && o.Topic < len(m.Topics) {
			tone := m.Topics[o.Topic].Tone
			at[i].Tone = &tone
			was[n.ID] = o.Topic
		} else {
			was[n.ID] = -1
		}
	}
	mp := nexusmap.Arrange(len(nodes), seeds, at)

	members := make([][]string, len(mp.Tones))
	for i := range nodes {
		nodes[i].X, nodes[i].Y, nodes[i].Topic = mp.X[i], mp.Y[i], mp.Topics[i]
		if t := mp.Topics[i]; t >= 0 {
			members[t] = append(members[t], nodes[i].ID)
		}
	}
	topics := make([]nexusTopic, len(mp.Tones))
	for t := range topics {
		topics[t].Tone = mp.Tones[t]
		if k := mostOf(members[t], was, len(m.Topics)); k >= 0 {
			topics[t].Name, topics[t].Icon = m.Topics[k].Name, m.Topics[k].Icon
		}
	}
	return nexusWire{Nodes: nodes, Edges: edges, Topics: topics}
}

// mostOf is the topic (below count) that most of ids were in by of, the lowest on a tie; -1 when none was in one.
func mostOf(ids []string, of map[string]int, count int) int {
	votes := map[int]int{}
	for _, id := range ids {
		if t, ok := of[id]; ok && t >= 0 && t < count {
			votes[t]++
		}
	}
	best, most := -1, 0
	for t, n := range votes {
		if n > most || (n == most && t < best) {
			best, most = t, n
		}
	}
	return best
}
