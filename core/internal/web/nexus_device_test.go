package web

import (
	"crypto/tls"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"styli/core/internal/maid"
	"styli/core/internal/syncdev"
)

// On a paired desktop device the Nexus comes from the atrium, and while the atrium is away from the map kept here, in
// the shape the page reads: edges by note ID, each note with its topic's tone, "saved" saying when the atrium sent it,
// and topic names from the kept map. With no map kept it is an empty map that says the atrium is away.
func TestDeviceNexusShowsTheKeptMap(t *testing.T) {
	e := newEnv(t)
	a := e.create(t, "Ideas/a.md", "sample a")
	b := e.create(t, "Ideas/b.md", "sample b")
	eng := syncdev.New(e.v, nil, &tls.Config{}, "127.0.0.1:1", t.Logf) // nothing listens there
	eng.NexusFile, eng.NexusAtrium = filepath.Join(t.TempDir(), syncdev.NexusFileName), "sample-atrium"
	e.ts.Config.Handler = New(Deps{Vault: e.v, Store: e.st, Settings: e.set, Maid: maid.New(e.v, e.set, t.Logf), Logf: t.Logf, Addr: e.host, Sync: eng})

	if m := e.call(t, "GET", "/api/nexus", nil, 200); m["away"] != true || len(m["nodes"].([]any)) != 0 || len(m["edges"].([]any)) != 0 || m["saved"] != nil {
		t.Fatalf("nothing kept: %v", m)
	}

	kept := map[string]any{
		"nodes": []any{
			map[string]any{"id": a, "title": "a", "folder": "Ideas", "kind": "note", "x": 10.5, "y": -4, "topic": 0},
			map[string]any{"id": b, "title": "b", "folder": "Ideas", "kind": "note", "x": -10.5, "y": 4, "topic": 0},
		},
		"edges":  []any{map[string]any{"a": 0, "b": 1, "score": 0.9, "reason": "same idea"}},
		"topics": []any{map[string]any{"name": "Sample topic", "tone": 0.25, "icon": "M0 0"}},
	}
	raw := must(json.Marshal(kept))
	when := time.Date(2026, 12, 1, 9, 30, 0, 0, time.UTC)
	file := must(json.Marshal(map[string]any{"atrium": "sample-atrium", "saved": when, "map": json.RawMessage(raw)}))
	must(0, os.WriteFile(eng.NexusFile, file, 0o600))

	m := e.call(t, "GET", "/api/nexus", nil, 200)
	if m["saved"] != "2026-12-01T09:30:00Z" || m["away"] != true {
		t.Fatalf("saved: %v", m["saved"])
	}
	nodes, edges := m["nodes"].([]any), m["edges"].([]any)
	if len(nodes) != 2 || len(edges) != 1 {
		t.Fatalf("%v", m)
	}
	byID := map[string]map[string]any{}
	for _, n := range nodes {
		byID[n.(map[string]any)["id"].(string)] = n.(map[string]any)
	}
	if na := byID[a]; na["x"] != 10.5 || na["y"] != -4.0 || na["tone"] != 0.25 || na["folder"] != "Ideas" {
		t.Fatalf("a note: %v", na)
	}
	ed := edges[0].(map[string]any)
	if !((ed["a"] == a && ed["b"] == b) || (ed["a"] == b && ed["b"] == a)) || ed["reason"] != "same idea" {
		t.Fatalf("a link: %v", ed)
	}

	names := e.call(t, "POST", "/api/nexus/topics", map[string]any{"topics": [][]string{{a, b}, {"other"}}}, 200)
	if n := names["names"].([]any); n[0] != "Sample topic" || n[1] != "" {
		t.Fatalf("names: %v", names)
	}
	if ic := names["icons"].([]any); ic[0] != "M0 0" {
		t.Fatalf("icons: %v", names)
	}
}
