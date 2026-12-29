package mobile

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"styli/core/internal/aiqueue"
	"styli/core/internal/atomicfile"
	"styli/core/internal/localai"
	"styli/core/internal/nexusmap"
)

// Linking on this device (Settings, On-device AI, Linking): Related, searching by meaning and the Nexus work with the
// on-device linking model, with no atrium. Each note is read by the model once and its vector kept (localai.EmbedCache),
// so only the first look takes long. Nothing runs by itself: the notes are read when the person opens the Nexus, asks
// for related notes or searches by meaning.

// nexusHereName is where this device keeps where its own map's notes settled, so the map keeps its shape between looks.
const nexusHereName = "nexus-here.json"

type linksHere struct {
	mu    sync.Mutex // one reading of the notes at a time
	cache *localai.EmbedCache
	prog  struct {
		sync.Mutex
		done, total int
		on          bool
	}
}

// linksOn is whether the on-device linking model is chosen (it is once it is downloaded).
func (c *Core) linksOn() bool { return c.RelatedHere() }

// readHere reads every note here with the linking model, telling NexusHereProgress how far it is.
func (c *Core) readHere(ctx context.Context) ([]localai.Linked, localai.Runner, string, error) {
	runner, mp, _, err := c.runnerFor(localai.TaskEmbedding)
	if err != nil {
		return nil, nil, "", err
	}
	l := &c.links
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.cache == nil {
		l.cache = localai.OpenEmbedCache(filepath.Join(c.configDir, localai.EmbedCacheName))
	}
	defer func() {
		l.prog.Lock()
		l.prog.on = false
		l.prog.Unlock()
	}()
	all, err := localai.ReadAll(ctx, c.v, runner, mp, l.cache, func(done, total int) {
		l.prog.Lock()
		l.prog.done, l.prog.total, l.prog.on = done, total, true
		l.prog.Unlock()
	})
	return all, runner, mp, err
}

// NexusHereProgress is how far the notes are being read on this device: {"reading":bool,"done":n,"total":n}. It is quick
// and may be called on the UI thread, to say "Linking your notes on this device: 12 of 80".
func (c *Core) NexusHereProgress() string {
	p := &c.links.prog
	p.Lock()
	defer p.Unlock()
	b, _ := json.Marshal(map[string]any{"reading": p.on, "done": p.done, "total": p.total})
	return string(b)
}

// relatedHere is Related answered on this device: {"related":[{"id","title","folder","reason","score"}],"waiting":0}.
func (c *Core) relatedHere(id string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	all, _, _, err := c.readHere(ctx)
	if err != nil {
		return "", err
	}
	hits, err := localai.Related(all, id, 5)
	if err != nil {
		return "", err
	}
	type rel struct {
		ID     string  `json:"id"`
		Title  string  `json:"title"`
		Folder string  `json:"folder"`
		Reason string  `json:"reason"`
		Score  float64 `json:"score"`
	}
	byID := map[string]localai.Linked{}
	for _, l := range all {
		byID[l.Group.ID] = l
	}
	out := []rel{}
	for _, h := range hits {
		title, folder, _, _ := localai.Title(byID[h.ID].Group)
		if folder == "." {
			folder = ""
		}
		out = append(out, rel{ID: h.ID, Title: title, Folder: folder, Score: h.Score})
	}
	b, err := json.Marshal(map[string]any{"related": out, "waiting": 0})
	return string(b), err
}

// searchHere is SearchMeaning answered on this device: {"hits":[{"id","title","path","score"}]}.
func (c *Core) searchHere(q string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	all, runner, mp, err := c.readHere(ctx)
	if err != nil {
		return "", err
	}
	hits, err := localai.Search(ctx, all, runner, mp, q, 20)
	if err != nil {
		return "", err
	}
	type hit struct {
		ID    string  `json:"id"`
		Title string  `json:"title"`
		Path  string  `json:"path"`
		Score float64 `json:"score"`
	}
	out := []hit{}
	for _, h := range hits {
		out = append(out, hit{ID: h.ID, Title: trimExt(path.Base(h.Path)), Path: h.Path, Score: h.Score})
	}
	b, err := json.Marshal(map[string]any{"hits": out})
	return string(b), err
}

// The Nexus as this device draws it with its own links: the same shape as the atrium's (syncdev's nexusWire), with
// "here" set. Topics are named after the folder most of their notes are in.
type hereNode struct {
	ID     string  `json:"id"`
	Title  string  `json:"title"`
	Folder string  `json:"folder"`
	Kind   string  `json:"kind"`
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Topic  int     `json:"topic"`
}

type hereEdge struct {
	A      int     `json:"a"`
	B      int     `json:"b"`
	Score  float64 `json:"score"`
	Reason string  `json:"reason"`
}

type hereTopic struct {
	Name string  `json:"name"`
	Tone float64 `json:"tone"`
	Icon string  `json:"icon"`
}

type hereMap struct {
	Nodes  []hereNode  `json:"nodes"`
	Edges  []hereEdge  `json:"edges"`
	Topics []hereTopic `json:"topics"`
	Here   bool        `json:"here"`
	Plain  bool        `json:"plain,omitempty"` // no linking model yet: the notes, with no links between them
}

// nexusHere builds the Nexus from the notes on this device: with no linking model, the notes as they are.
func (c *Core) nexusHere() (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	plainMap := !c.linksOn()
	var all []localai.Linked
	var err error
	if plainMap {
		all, err = localai.Unread(c.v)
	} else {
		all, _, _, err = c.readHere(ctx)
	}
	if err != nil {
		return "", err
	}
	nodes := make([]hereNode, len(all))
	for i, l := range all {
		title, folder, kind, _ := localai.Title(l.Group)
		nodes[i] = hereNode{ID: l.Group.ID, Title: title, Folder: folder, Kind: kind, Topic: -1}
	}
	links := localai.Links(all)
	edges := make([]hereEdge, len(links))
	seeds := make([]nexusmap.Edge, len(links))
	for i, k := range links {
		edges[i] = hereEdge{A: k.A, B: k.B, Score: k.Score}
		seeds[i] = nexusmap.Edge{A: k.A, B: k.B, Score: k.Score}
	}

	keep := filepath.Join(c.configDir, nexusHereName)
	saved := map[string][3]float64{}
	if b, err := os.ReadFile(keep); err == nil {
		_ = json.Unmarshal(b, &saved)
	}
	at := make([]*nexusmap.Saved, len(nodes))
	for i, n := range nodes {
		if p, ok := saved[n.ID]; ok {
			s := &nexusmap.Saved{X: p[0], Y: p[1]}
			if p[2] >= 0 {
				tone := p[2]
				s.Tone = &tone
			}
			at[i] = s
		}
	}
	m := nexusmap.Arrange(len(nodes), seeds, at)
	pos := map[string][3]float64{}
	members := make([][]string, len(m.Tones))
	for i := range nodes {
		nodes[i].X, nodes[i].Y, nodes[i].Topic = m.X[i], m.Y[i], m.Topics[i]
		tone := -1.0
		if t := m.Topics[i]; t >= 0 {
			tone = m.Tones[t]
			members[t] = append(members[t], nodes[i].Folder)
		}
		pos[nodes[i].ID] = [3]float64{m.X[i], m.Y[i], tone}
	}
	if m.Changed || len(pos) != len(saved) {
		if b, err := json.Marshal(pos); err == nil {
			if _, err := atomicfile.Write(keep, bytes.NewReader(b), true); err != nil {
				c.logf("nexus: the map's places could not be kept on this device: %v", err)
			}
		}
	}
	topics := make([]hereTopic, len(m.Tones))
	for t := range topics {
		name := topicName(members[t])
		topics[t] = hereTopic{Name: name, Tone: m.Tones[t], Icon: aiqueue.TopicIconPath(aiqueue.TopicIconDefault)}
	}
	b, err := json.Marshal(hereMap{Nodes: nodes, Edges: edges, Topics: topics, Here: true, Plain: plainMap})
	return string(b), err
}

// topicName is the folder most of a topic's notes are in, "" when most are at the top.
func topicName(folders []string) string {
	count := map[string]int{}
	for _, f := range folders {
		count[f]++
	}
	names := make([]string, 0, len(count))
	for f := range count {
		names = append(names, f)
	}
	sort.Slice(names, func(i, j int) bool {
		if count[names[i]] != count[names[j]] {
			return count[names[i]] > count[names[j]]
		}
		return names[i] < names[j]
	})
	if len(names) == 0 || names[0] == "." || names[0] == "" {
		return ""
	}
	return path.Base(names[0])
}
