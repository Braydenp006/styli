package audire

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"

	"styli/core/internal/atomicfile"
)

// On-device speaker diarization and "Remember my voice" voiceprint storage.
//
// Only a small normalized speaker embedding (~1 KB of floats) is saved in
// configDir/voiceprint.json (0600, never synced, never sent anywhere). Raw
// enrollment audio is never kept.

const (
	voiceprintFile          = "voiceprint.json"
	DefaultSelfThreshold    = 0.68 // cosine similarity to recognize the user's own voice as "You"
	DefaultClusterThreshold = 0.62 // cosine similarity to group another speaker's segments together
)

type voiceprintRecord struct {
	Vector []float32 `json:"vector"`
}

// SaveVoiceprint normalizes and saves the user's voiceprint vector in configDir.
func SaveVoiceprint(configDir string, vec []float32) error {
	norm := normalizeVec(vec)
	if len(norm) == 0 {
		return errors.New("audire: empty voiceprint vector")
	}
	b, err := json.Marshal(voiceprintRecord{Vector: norm})
	if err != nil {
		return err
	}
	_, err = atomicfile.Write(filepath.Join(configDir, voiceprintFile), bytes.NewReader(b), true)
	return err
}

// LoadVoiceprint returns the saved voiceprint vector, or nil if none is saved.
func LoadVoiceprint(configDir string) ([]float32, error) {
	b, err := os.ReadFile(filepath.Join(configDir, voiceprintFile))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var rec voiceprintRecord
	if err := json.Unmarshal(b, &rec); err != nil {
		return nil, err
	}
	return normalizeVec(rec.Vector), nil
}

// HasVoiceprint reports whether a voiceprint is saved in configDir.
func HasVoiceprint(configDir string) bool {
	v, err := LoadVoiceprint(configDir)
	return err == nil && len(v) > 0
}

// DeleteVoiceprint removes the saved voiceprint from configDir.
func DeleteVoiceprint(configDir string) error {
	err := os.Remove(filepath.Join(configDir, voiceprintFile))
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

// Diarize labels cues by voice similarity.
//   - If selfVoice is non-empty and a cue's embedding matches at >= selfThreshold,
//     it is labeled "You".
//   - Otherwise, cues are clustered online into "Speaker 1", "Speaker 2", ...
//     whenever similarity to existing cluster centroids is < clusterThreshold.
//   - Cues without a valid embedding keep their existing Speaker (or "Speaker 1").
func Diarize(cues []Cue, embeddings [][]float32, selfVoice []float32, selfThreshold, clusterThreshold float64) []Cue {
	if selfThreshold <= 0 {
		selfThreshold = DefaultSelfThreshold
	}
	if clusterThreshold <= 0 {
		clusterThreshold = DefaultClusterThreshold
	}
	selfNorm := normalizeVec(selfVoice)

	type cluster struct {
		label string
		sum   []float64
		count int
	}
	var clusters []cluster

	out := make([]Cue, len(cues))
	for i, c := range cues {
		out[i] = c
		if i >= len(embeddings) {
			if out[i].Speaker == "" {
				out[i].Speaker = "Speaker 1"
			}
			continue
		}
		emb := normalizeVec(embeddings[i])
		if len(emb) == 0 {
			if out[i].Speaker == "" {
				out[i].Speaker = "Speaker 1"
			}
			continue
		}
		if len(selfNorm) == len(emb) && dotNorm(emb, selfNorm) >= selfThreshold {
			out[i].Speaker = "You"
			continue
		}
		bestIdx := -1
		bestSim := -1.0
		for j := range clusters {
			if len(clusters[j].sum) != len(emb) {
				continue
			}
			sim := cosineSum(emb, clusters[j].sum)
			if sim > bestSim {
				bestSim = sim
				bestIdx = j
			}
		}
		if bestIdx >= 0 && bestSim >= clusterThreshold {
			out[i].Speaker = clusters[bestIdx].label
			for k := range emb {
				clusters[bestIdx].sum[k] += float64(emb[k])
			}
			clusters[bestIdx].count++
		} else {
			label := fmt.Sprintf("Speaker %d", len(clusters)+1)
			sum := make([]float64, len(emb))
			for k := range emb {
				sum[k] = float64(emb[k])
			}
			clusters = append(clusters, cluster{label: label, sum: sum, count: 1})
			out[i].Speaker = label
		}
	}
	return out
}

func normalizeVec(v []float32) []float32 {
	if len(v) == 0 {
		return nil
	}
	var ss float64
	for _, x := range v {
		ss += float64(x) * float64(x)
	}
	if ss == 0 {
		return nil
	}
	inv := float32(1.0 / math.Sqrt(ss))
	out := make([]float32, len(v))
	for i, x := range v {
		out[i] = x * inv
	}
	return out
}

func dotNorm(a, b []float32) float64 {
	var d float64
	for i := range a {
		d += float64(a[i]) * float64(b[i])
	}
	return d
}

func cosineSum(normA []float32, sumB []float64) float64 {
	var dot, nb float64
	for i := range normA {
		dot += float64(normA[i]) * sumB[i]
		nb += sumB[i] * sumB[i]
	}
	if nb == 0 {
		return 0
	}
	return dot / math.Sqrt(nb)
}
