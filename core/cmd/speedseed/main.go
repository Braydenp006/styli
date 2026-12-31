// Measuring only, never for main: makes a big made-up vault as a phone paired with an atrium has it, and times the core's calls.
package main

import (
	"compress/gzip"
	"encoding/json"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"time"

	"styli/core/internal/audire"
	"styli/core/internal/audire/audiretest"
	"styli/core/internal/settings"
	"styli/core/internal/syncdev"
	"styli/core/internal/vault"
)

const b32 = "abcdefghijklmnopqrstuvwxyz234567"

func id(r *rand.Rand) string {
	b := make([]byte, 26)
	for i := range b {
		b[i] = b32[r.Intn(32)]
	}
	return string(b)
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}

func main() {
	notes, cfg := os.Args[1], os.Args[2]
	r := rand.New(rand.NewSource(7))
	vault.Settle = 0
	must(os.MkdirAll(notes, 0o755))
	must(os.MkdirAll(cfg, 0o700))
	words := strings.Fields("atrium honey wax tablet stylus river stone lecture proof kernel thread lemma integral matrix server packet quorum ledger meeting budget garden recipe")
	old := time.Now().Add(-48 * time.Hour)
	for i := 0; i < 250; i++ {
		d := filepath.Join(notes, fmt.Sprintf("Subject %02d", i%12))
		must(os.MkdirAll(d, 0o755))
		var s strings.Builder
		fmt.Fprintf(&s, "# Note %d\n\n", i)
		for k := 0; k < 300; k++ {
			s.WriteString(words[r.Intn(len(words))] + " ")
		}
		p := filepath.Join(d, fmt.Sprintf("Note %03d.md", i))
		must(os.WriteFile(p, []byte(s.String()), 0o644))
		must(os.Chtimes(p, old, old))
	}
	v, err := vault.OpenWith(notes, nil)
	must(err)
	set, err := settings.Open(notes, cfg)
	must(err)
	_, _, err = v.Rescan()
	must(err)
	for i := 0; i < 40; i++ {
		g, err := audire.NewNote(v, old.Add(time.Duration(i)*time.Minute), audire.MarkAs(""))
		must(err)
		name, err := audire.AddAudio(v, g.ID, strings.NewReader(string(audiretest.Opus(4*time.Second))))
		must(err)
		must(audire.PutTranscript(v, g.ID, name, []byte("WEBVTT\n\n00:00:01.000 --> 00:00:03.000\n<v You>A made-up line.\n")))
	}
	atrium := strings.Repeat("ab", 32)
	if len(os.Args) > 3 {
		atrium = os.Args[3]
	}
	must(set.SetAtrium(&settings.AtriumLink{ID: atrium, Addr: "10.255.255.1:7879", PairedAt: old}))
	dev := set.Device()
	dev.Name, dev.AudireNoticeSeen, dev.OnlineOnly = "Test phone", true, []string{"markdown", "ink", "pdf"}
	must(set.SetDevice(dev))
	state := filepath.Join(notes, ".ids", "sync", "state")
	must(os.MkdirAll(state, 0o755))
	type node struct {
		ID, Title, Folder, Kind string
	}
	var nodes []node
	for i := 0; i < 1500; i++ {
		n := node{id(r), fmt.Sprintf("Sample note number %d", i), fmt.Sprintf("Sample folder %d", i%12), "note"}
		p := n.Folder + "/" + n.Title + ".md"
		f, err := os.Create(filepath.Join(state, n.ID))
		must(err)
		zw := gzip.NewWriter(f)
		must(json.NewEncoder(zw).Encode(syncdev.Base{Rev: uint64(i + 1), Note: &vault.File{Path: p, Version: strings.Repeat("0", 64)}, Files: []vault.File{}, Cleared: true, OnlineOnly: true}))
		must(zw.Close())
		must(f.Close())
		nodes = append(nodes, n)
	}
	gs, err := v.List()
	must(err)
	for _, g := range gs {
		nodes = append(nodes, node{g.ID, strings.TrimSuffix(filepath.Base(g.Note.Path), ".md"), filepath.Dir(g.Note.Path), "note"})
	}
	var ns, es, ts []map[string]any
	for i, n := range nodes {
		t := i % 40
		ns = append(ns, map[string]any{"id": n.ID, "title": n.Title, "folder": n.Folder, "kind": n.Kind, "x": float64(t%7)*300 + r.Float64()*200, "y": float64(t/7)*300 + r.Float64()*200, "topic": t})
		for k := 0; k < 3; k++ {
			if o := (i + 40*(1+r.Intn(20))) % len(nodes); o != i {
				es = append(es, map[string]any{"a": i, "b": o, "score": 0.5 + r.Float64()/2, "reason": "Both are about " + words[r.Intn(len(words))]})
			}
		}
	}
	for t := 0; t < 40; t++ {
		ts = append(ts, map[string]any{"name": fmt.Sprintf("Topic %d", t), "tone": float64(t) / 40, "icon": ""})
	}
	b, _ := json.Marshal(map[string]any{"atrium": atrium, "saved": old.UTC(), "map": map[string]any{"nodes": ns, "edges": es, "topics": ts}})
	must(os.WriteFile(filepath.Join(cfg, syncdev.NexusFileName), b, 0o600))

}
