package localai

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"styli/core/internal/atomicfile"
	"styli/core/internal/vault"
)

// Linking on this device (Settings, On-device AI, Linking): the notes here are read with the on-device embedding model,
// for Related, searching by meaning and the Nexus, with no atrium. A note's vector is kept in EmbedCacheName, outside the
// notes folder, so each note is read by the model once until its text changes: the first look takes a while, the next
// ones are quick. Only numbers are kept there, never note text.

// EmbedCacheName is the file the vectors are kept in, in the device's settings folder.
const EmbedCacheName = "embeddings.json"

// ErrNoText is a note with nothing to read yet: a notebook that has not been converted.
var ErrNoText = errors.New("this note has no text to link yet. Convert it first, and its related notes show here")

// EmbedCache keeps each note's vector with the hash of the text and the model it was read from.
type EmbedCache struct {
	path  string
	mu    sync.Mutex
	m     map[string]cachedVec
	dirty bool
}

type cachedVec struct {
	Hash  string `json:"h"`
	Model string `json:"m"`
	Vec   string `json:"v"` // float32s, little endian, base64
}

// OpenEmbedCache reads the kept vectors at path; a missing or broken file is an empty cache.
func OpenEmbedCache(path string) *EmbedCache {
	c := &EmbedCache{path: path, m: map[string]cachedVec{}}
	if b, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(b, &c.m)
		if c.m == nil {
			c.m = map[string]cachedVec{}
		}
	}
	return c
}

// Vector is the note's vector, read by the model only when its text or the model changed since it was kept.
func (c *EmbedCache) Vector(ctx context.Context, runner Runner, modelPath, id, text string) ([]float32, error) {
	sum := sha256.Sum256([]byte(text))
	hash, model := hex.EncodeToString(sum[:8]), filepath.Base(modelPath)
	c.mu.Lock()
	got, ok := c.m[id]
	c.mu.Unlock()
	if ok && got.Hash == hash && got.Model == model {
		if v := decodeVec(got.Vec); v != nil {
			return v, nil
		}
	}
	v, err := runner.Embed(ctx, modelPath, text)
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	c.m[id] = cachedVec{Hash: hash, Model: model, Vec: encodeVec(v)}
	c.dirty = true
	c.mu.Unlock()
	return v, nil
}

// Keep forgets the vectors of notes that are no longer here.
func (c *EmbedCache) Keep(ids map[string]bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for id := range c.m {
		if !ids[id] {
			delete(c.m, id)
			c.dirty = true
		}
	}
}

// Save writes the vectors when something changed.
func (c *EmbedCache) Save() error {
	c.mu.Lock()
	if !c.dirty || c.path == "" {
		c.mu.Unlock()
		return nil
	}
	b, err := json.Marshal(c.m)
	c.dirty = false
	c.mu.Unlock()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(c.path), 0o700); err != nil {
		return err
	}
	_, err = atomicfile.Write(c.path, bytes.NewReader(b), true)
	return err
}

func encodeVec(v []float32) string {
	b := make([]byte, 4*len(v))
	for i, f := range v {
		binary.LittleEndian.PutUint32(b[4*i:], math.Float32bits(f))
	}
	return base64.StdEncoding.EncodeToString(b)
}

func decodeVec(s string) []float32 {
	b, err := base64.StdEncoding.DecodeString(s)
	if err != nil || len(b) == 0 || len(b)%4 != 0 {
		return nil
	}
	v := make([]float32, len(b)/4)
	for i := range v {
		v[i] = math.Float32frombits(binary.LittleEndian.Uint32(b[4*i:]))
	}
	return v
}

// Title is a note's name as the Nexus and Related show it, and its folder ("." for the top).
func Title(g vault.Group) (title, folder, kind string, ok bool) {
	switch {
	case g.Dir != "":
		return strings.TrimSuffix(path.Base(g.Dir), ".ink"), path.Dir(g.Dir), "notebook", true
	case g.Note != nil:
		return strings.TrimSuffix(path.Base(g.Note.Path), ".md"), path.Dir(g.Note.Path), "note", true
	}
	return "", "", "", false
}

// NoteText is what the model reads of a note: its name, then its text (a notebook's converted Markdown). "" when it has
// no text yet.
func NoteText(v *vault.Vault, g vault.Group) string {
	var b []byte
	var err error
	switch {
	case g.Dir != "":
		b, _, err = v.NotebookNote(g.ID)
	case g.Note != nil:
		b, _, err = v.ReadNote(g.ID)
	default:
		return ""
	}
	if err != nil || strings.TrimSpace(string(b)) == "" {
		return ""
	}
	title, _, _, _ := Title(g)
	return trimForEmbed(title + "\n\n" + string(b))
}

// Linked is one note here with its vector (nil when it has no text yet).
type Linked struct {
	Group vault.Group
	Vec   []float32
}

// Progress is told how many notes are read so far, of how many.
type Progress func(done, total int)

// Unread is every note here, none read yet.
func Unread(v *vault.Vault) ([]Linked, error) {
	groups, err := v.List()
	if err != nil {
		return nil, err
	}
	out := make([]Linked, 0, len(groups))
	for _, g := range groups {
		if _, _, _, ok := Title(g); ok {
			out = append(out, Linked{Group: g})
		}
	}
	return out, nil
}

// ReadAll reads every note here into a vector, the kept ones first, and keeps the cache to the notes that are here.
func ReadAll(ctx context.Context, v *vault.Vault, runner Runner, modelPath string, cache *EmbedCache, progress Progress) ([]Linked, error) {
	out, err := Unread(v)
	if err != nil {
		return nil, err
	}
	here := map[string]bool{}
	for _, l := range out {
		here[l.Group.ID] = true
	}
	for i := range out {
		if progress != nil {
			progress(i, len(out))
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		txt := NoteText(v, out[i].Group)
		if txt == "" {
			continue
		}
		vec, err := cache.Vector(ctx, runner, modelPath, out[i].Group.ID, txt)
		if err != nil {
			return nil, err
		}
		out[i].Vec = vec
	}
	if progress != nil {
		progress(len(out), len(out))
	}
	cache.Keep(here)
	return out, cache.Save()
}

// relatedMin is how alike two notes must be to count as related.
const relatedMin = 0.35

// Related is the notes most alike in meaning to noteID, best first, at most topK.
func Related(all []Linked, noteID string, topK int) ([]RelatedHit, error) {
	var target []float32
	found := false
	for _, l := range all {
		if l.Group.ID == noteID {
			target, found = l.Vec, true
		}
	}
	if !found {
		return nil, errors.New("this note could not be found")
	}
	if target == nil {
		return nil, ErrNoText
	}
	hits := []RelatedHit{}
	for _, l := range all {
		if l.Group.ID == noteID || l.Vec == nil {
			continue
		}
		if s := cosine(target, l.Vec); s > relatedMin {
			hits = append(hits, RelatedHit{ID: l.Group.ID, Path: pathOf(l.Group), Score: s})
		}
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].Score > hits[j].Score })
	if topK > 0 && len(hits) > topK {
		hits = hits[:topK]
	}
	return hits, nil
}

// searchMin is how close a note must come to a search to be found.
const searchMin = 0.3

// Search is the notes closest in meaning to the words, best first, at most topK.
func Search(ctx context.Context, all []Linked, runner Runner, modelPath, words string, topK int) ([]RelatedHit, error) {
	q, err := runner.Embed(ctx, modelPath, trimForEmbed(words))
	if err != nil {
		return nil, err
	}
	hits := []RelatedHit{}
	for _, l := range all {
		if l.Vec == nil {
			continue
		}
		if s := cosine(q, l.Vec); s > searchMin {
			hits = append(hits, RelatedHit{ID: l.Group.ID, Path: pathOf(l.Group), Score: s})
		}
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].Score > hits[j].Score })
	if topK > 0 && len(hits) > topK {
		hits = hits[:topK]
	}
	return hits, nil
}

// Link is a link between two notes of a ReadAll list, by index, with a score in 0..1.
type Link struct {
	A, B  int
	Score float64
}

// linkMin and linksEach: a note links to its closest few notes that are alike enough.
const (
	linkMin   = 0.45
	linksEach = 4
)

// Links joins each note to the notes closest to it in meaning, so alike notes sit together on the Nexus.
func Links(all []Linked) []Link {
	type near struct {
		j int
		s float64
	}
	seen := map[[2]int]float64{}
	for i := range all {
		if all[i].Vec == nil {
			continue
		}
		var best []near
		for j := range all {
			if j == i || all[j].Vec == nil {
				continue
			}
			if s := cosine(all[i].Vec, all[j].Vec); s >= linkMin {
				best = append(best, near{j, s})
			}
		}
		sort.SliceStable(best, func(a, b int) bool { return best[a].s > best[b].s })
		if len(best) > linksEach {
			best = best[:linksEach]
		}
		for _, n := range best {
			k := [2]int{min(i, n.j), max(i, n.j)}
			seen[k] = n.s
		}
	}
	out := make([]Link, 0, len(seen))
	for k, s := range seen {
		out = append(out, Link{A: k[0], B: k[1], Score: math.Min(1, (s-linkMin)/(1-linkMin)*0.8+0.2)})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].A != out[j].A {
			return out[i].A < out[j].A
		}
		return out[i].B < out[j].B
	})
	return out
}

func pathOf(g vault.Group) string {
	if g.Dir != "" {
		return g.Dir
	}
	if g.Note != nil {
		return g.Note.Path
	}
	return ""
}
