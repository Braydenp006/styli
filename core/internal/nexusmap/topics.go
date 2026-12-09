// Package nexusmap holds the Nexus map's pure data helpers: the seeded random
// source, the topic grouping and the topic ordering and tones. It mirrors the
// web's JavaScript (nexuslayout.js, nexustopics.js) answer for answer, so the
// atrium can lay out the same map the page does.
package nexusmap

import (
	"math"
	"sort"
)

// minWeight is the floor a link keeps even when its score is zero.
const minWeight = 0.05

// Edge is one link between two notes, with the AI's score in 0..1.
type Edge struct {
	A     int
	B     int
	Score float64
}

// Mulberry32 is the web's tiny seeded PRNG: the same seed gives the same
// sequence, so a graph always starts the same way.
func Mulberry32(seed uint32) func() float64 {
	a := seed
	return func() float64 {
		a += 0x6d2b79f5
		t := (a ^ (a >> 15)) * (1 | a)
		t = (t + (t^(t>>7))*(61|t)) ^ t
		return float64(t^(t>>14)) / 4294967296
	}
}

// FindTopics groups the notes into topics. Every note starts as its own topic,
// then for up to 30 rounds each linked note takes the best-weighted label among
// its neighbours (the edge score is the weight, ties go to the smallest label).
// The visiting order of each round comes from the seed, so the same notes,
// edges and seed always give the same answer. A note without any edge belongs
// to no topic (-1); a topic of a single pair is allowed. Topics are numbered by
// size, then by their smallest note id, then small topics join the neighbour
// they link to most.
func FindTopics(count int, edges []Edge, seed uint32) []int {
	if count <= 0 {
		return []int{}
	}
	type link struct {
		to     int
		weight float64
	}
	adj := make([][]link, count)
	for _, e := range edges {
		if e.A < 0 || e.A >= count || e.B < 0 || e.B >= count || e.A == e.B {
			continue
		}
		score := e.Score
		if math.IsNaN(score) {
			score = 0
		}
		w := math.Max(math.Min(math.Max(score, 0), 1), minWeight) // even a zero-score edge still links a little
		adj[e.A] = append(adj[e.A], link{e.B, w})
		adj[e.B] = append(adj[e.B], link{e.A, w})
	}

	labels := make([]int, count)
	for i := range labels {
		labels[i] = i
	}
	order := make([]int, count)
	for round := 0; round < 30; round++ {
		for i := range order {
			order[i] = i
		}
		rand := Mulberry32(seed + uint32(round)*7919)
		for i := len(order) - 1; i > 0; i-- {
			j := int(math.Floor(rand() * float64(i+1)))
			order[i], order[j] = order[j], order[i]
		}
		changed := false
		for _, i := range order {
			if len(adj[i]) == 0 {
				continue
			}
			counts := make(map[int]float64, len(adj[i]))
			seen := make([]int, 0, len(adj[i]))
			for _, nb := range adj[i] {
				label := labels[nb.to]
				if _, ok := counts[label]; !ok {
					seen = append(seen, label)
				}
				counts[label] += nb.weight
			}
			best := -1
			bestW := -1.0
			for _, label := range seen {
				w := counts[label]
				if w > bestW || (w == bestW && label < best) {
					best = label
					bestW = w
				}
			}
			if best >= 0 && best != labels[i] {
				labels[i] = best
				changed = true
			}
		}
		if !changed {
			break
		}
	}

	groups := make(map[int][]int)
	var groupOrder []int
	for i := 0; i < count; i++ {
		if len(adj[i]) == 0 {
			continue // no edge: no topic
		}
		if _, ok := groups[labels[i]]; !ok {
			groupOrder = append(groupOrder, labels[i])
		}
		groups[labels[i]] = append(groups[labels[i]], i) // in ascending i, so [0] is the smallest note id
	}
	sort.Slice(groupOrder, func(x, y int) bool {
		left, right := groups[groupOrder[x]], groups[groupOrder[y]]
		if len(left) != len(right) {
			return len(left) > len(right)
		}
		return left[0] < right[0]
	})

	out := make([]int, count)
	for i := range out {
		out[i] = -1
	}
	for k, label := range groupOrder {
		for _, i := range groups[label] {
			out[i] = k
		}
	}
	// Propagation splits big groups into many small topics; those join the neighbour they link to most.
	return MergeSmallTopics(out, edges, max(3, int(math.Floor(float64(count)/100+0.5))))
}

// topicPair is an unordered pair of topic ids, the key a link between two topics is
// filed under.
type topicPair struct {
	lo int
	hi int
}

func makePair(a, b int) topicPair {
	if a < b {
		return topicPair{a, b}
	}
	return topicPair{b, a}
}

// weightTable is a map that remembers the order its keys arrived in, because
// it decides the order the sums run in.
type weightTable struct {
	value map[topicPair]float64
	order []topicPair
}

func newWeightTable() *weightTable {
	return &weightTable{value: make(map[topicPair]float64)}
}

func (w *weightTable) add(a, b int, weight float64) {
	key := makePair(a, b)
	if _, ok := w.value[key]; !ok {
		w.order = append(w.order, key)
	}
	w.value[key] += weight
}

func (w *weightTable) remove(key topicPair) {
	if _, ok := w.value[key]; !ok {
		return
	}
	delete(w.value, key)
	for i, other := range w.order {
		if other == key {
			w.order = append(w.order[:i], w.order[i+1:]...)
			break
		}
	}
}

// neighbours is the topic graph the merge walks: both ends of a kept link,
// pointing at each other with the summed link weight.
func (w *weightTable) neighbours(groups map[int][]int) map[int][]pairLink {
	adjacent := make(map[int][]pairLink)
	for _, key := range w.order {
		if _, ok := groups[key.lo]; !ok {
			continue
		}
		if _, ok := groups[key.hi]; !ok {
			continue
		}
		weight := w.value[key]
		adjacent[key.lo] = append(adjacent[key.lo], pairLink{key.hi, weight})
		adjacent[key.hi] = append(adjacent[key.hi], pairLink{key.lo, weight})
	}
	return adjacent
}

type pairLink struct {
	topic  int
	weight float64
}

func linkWeight(score float64) float64 {
	if math.IsNaN(score) || math.IsInf(score, 0) {
		return minWeight
	}
	return math.Max(math.Min(math.Max(score, 0), 1), minWeight)
}

// MergeSmallTopics folds every topic below minSize into the neighbour it links
// to most, one at a time, smallest first, until none is left to move.
func MergeSmallTopics(topics []int, edges []Edge, minSize int) []int {
	noteCount := len(topics)
	groups := make(map[int][]int)
	var groupOrder []int
	for note := 0; note < noteCount; note++ {
		topic := topics[note]
		if topic == -1 {
			continue
		}
		if _, ok := groups[topic]; !ok {
			groupOrder = append(groupOrder, topic)
		}
		groups[topic] = append(groups[topic], note)
	}

	weights := newWeightTable()
	for _, e := range edges {
		if e.A < 0 || e.A >= noteCount || e.B < 0 || e.B >= noteCount || e.A == e.B {
			continue
		}
		topicA, topicB := topics[e.A], topics[e.B]
		if topicA == -1 || topicB == -1 || topicA == topicB {
			continue
		}
		weights.add(topicA, topicB, linkWeight(e.Score))
	}

	for {
		adjacent := weights.neighbours(groups)
		source := -1
		sourceSize := 0
		for _, topic := range groupOrder {
			list := groups[topic]
			if len(list) >= minSize {
				continue
			}
			if _, ok := adjacent[topic]; !ok {
				continue
			}
			tied := source != -1 && len(list) == sourceSize && topic > source
			if source == -1 || len(list) < sourceSize || tied {
				source = topic
				sourceSize = len(list)
			}
		}
		if source == -1 {
			break
		}

		target := -1
		bestWeight := -1.0
		for _, other := range adjacent[source] {
			tied := target != -1 && other.weight == bestWeight && other.topic < target
			if target == -1 || other.weight > bestWeight || tied {
				target = other.topic
				bestWeight = other.weight
			}
		}
		if target == -1 {
			break
		}

		moved := groups[source]
		kept := groups[target]
		delete(groups, source)
		for i, topic := range groupOrder {
			if topic == source {
				groupOrder = append(groupOrder[:i], groupOrder[i+1:]...)
				break
			}
		}
		kept = append(kept, moved...)
		sort.Ints(kept)
		groups[target] = kept

		for _, key := range append([]topicPair(nil), weights.order...) {
			if key.lo != source && key.hi != source {
				continue
			}
			other := key.lo
			if key.lo == source {
				other = key.hi
			}
			weight := weights.value[key]
			weights.remove(key)
			if other == target {
				continue
			}
			weights.add(target, other, weight)
		}
	}

	type entry struct {
		topic int
		size  int
		first int
	}
	order := make([]entry, 0, len(groupOrder))
	for _, topic := range groupOrder {
		list := groups[topic]
		order = append(order, entry{topic, len(list), list[0]})
	}
	sort.Slice(order, func(x, y int) bool {
		if order[x].size != order[y].size {
			return order[x].size > order[y].size
		}
		return order[x].first < order[y].first
	})
	renumbered := make(map[int]int, len(order))
	for i, e := range order {
		renumbered[e.topic] = i
	}

	result := make([]int, noteCount)
	for i := range result {
		result[i] = -1
	}
	for topic, list := range groups {
		value := renumbered[topic]
		for _, note := range list {
			result[note] = value
		}
	}
	return result
}

// OrderTopics lays the topics out along one line: it starts from topic 0 and
// keeps taking the topic tied most strongly to the chain so far, then spreads
// them evenly over 0..1.
func OrderTopics(topics []int, edges []Edge) []float64 {
	count := 0
	if len(topics) > 0 {
		largest := -1
		for _, topic := range topics {
			if topic > largest {
				largest = topic
			}
		}
		count = largest + 1
	}
	if count <= 1 {
		if count == 1 {
			return []float64{0}
		}
		return []float64{}
	}

	w := make([][]float64, count)
	for i := range w {
		w[i] = make([]float64, count)
	}
	for _, e := range edges {
		if e.A < 0 || e.A >= len(topics) || e.B < 0 || e.B >= len(topics) {
			continue
		}
		topicA, topicB := topics[e.A], topics[e.B]
		if topicA < 0 || topicB < 0 || topicA == topicB {
			continue
		}
		score := e.Score
		if math.IsNaN(score) {
			score = 0
		}
		score = math.Max(score, minWeight)
		w[topicA][topicB] += score
		w[topicB][topicA] += score
	}

	chain := make([]int, 0, count)
	chain = append(chain, 0)
	placed := make([]bool, count)
	placed[0] = true
	for len(chain) < count {
		last := chain[len(chain)-1]
		best := -1
		bestFirst := 0.0
		bestSum := 0.0
		for t := 0; t < count; t++ {
			if placed[t] {
				continue
			}
			sum := 0.0
			for _, p := range chain {
				sum += w[p][t]
			}
			first := w[last][t]
			if best == -1 || first > bestFirst || (first == bestFirst && sum > bestSum) {
				best = t
				bestFirst = first
				bestSum = sum
			}
		}
		chain = append(chain, best)
		placed[best] = true
	}

	pos := make([]float64, count)
	for k, topic := range chain {
		pos[topic] = float64(k) / float64(count-1)
	}
	return pos
}

// KeepTones picks each topic's tone: the tone most of its notes saved, rounded
// to three decimals, or the fallback tone when none did. On a tie the lower
// tone wins, and the notes are read in the order they came.
func KeepTones(topics []int, saved []*float64, fallback []float64) []float64 {
	type votes struct {
		keys   []float64
		counts map[float64]int
	}
	all := make([]votes, len(fallback))
	for i := range all {
		all[i] = votes{counts: make(map[float64]int)}
	}
	for i, topic := range topics {
		if topic < 0 || topic >= len(all) || i >= len(saved) || saved[i] == nil {
			continue
		}
		tone := math.Floor(*saved[i]*1000+0.5) / 1000
		vote := &all[topic]
		if _, ok := vote.counts[tone]; !ok {
			vote.keys = append(vote.keys, tone)
		}
		vote.counts[tone]++
	}
	out := make([]float64, len(fallback))
	for t, x := range fallback {
		best := x
		most := 0
		for _, tone := range all[t].keys {
			n := all[t].counts[tone]
			if n > most || (n == most && tone < best) {
				best = tone
				most = n
			}
		}
		out[t] = best
	}
	return out
}
