package web

import (
	"bytes"
	"fmt"
	"math/rand"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/encoding/protodelim"

	"styli/core/internal/ink/inkpb"
	"styli/core/internal/vault"
)

// TestScale times the everyday calls on a big made-up vault: STYLI_SCALE=5000 go test -v -run TestScale ./internal/web
// (the number is how many typed notes; there is a notebook of 8 pages for every 50). It only prints; run it before and
// after a change meant to make something faster.
func TestScale(t *testing.T) {
	n, _ := strconv.Atoi(os.Getenv("STYLI_SCALE"))
	if n == 0 {
		t.Skip("set STYLI_SCALE to a number of notes")
	}
	e := newEnv(t)
	e.v.SetNotebooks(true)
	settle := vault.Settle
	vault.Settle = 0
	defer func() { vault.Settle = settle }()
	rnd := rand.New(rand.NewSource(1))
	words := strings.Fields("atrium honey wax tablet stylus river stone lecture proof kernel thread lemma integral matrix server packet quorum ledger meeting budget garden recipe market bridge column marble senate harbour circuit theorem")
	text := func(k int) string {
		var b strings.Builder
		for i := 0; i < k; i++ {
			b.WriteString(words[rnd.Intn(len(words))])
			b.WriteString([]string{" ", " ", " ", ". ", "\n\n"}[rnd.Intn(5)])
		}
		return b.String()
	}
	for i := 0; i < n; i++ {
		dir := filepath.Join(e.root, fmt.Sprintf("Area %02d", i%12), fmt.Sprintf("Topic %02d", i%97))
		must(0, os.MkdirAll(dir, 0o755))
		must(0, os.WriteFile(filepath.Join(dir, fmt.Sprintf("Note %05d.md", i)), []byte(fmt.Sprintf("# Note %d on %s\n\n<!-- styli:tags t%d, %s -->\n\n", i, words[i%len(words)], i%40, words[i%7])+text(300)), 0o644))
	}
	for i := 0; i < n/50; i++ {
		dir := filepath.Join(e.root, "Notebooks", fmt.Sprintf("Book %03d.ink", i))
		must(0, os.MkdirAll(dir, 0o755))
		for p := 0; p < 8; p++ {
			var b bytes.Buffer
			protodelim.MarshalTo(&b, &inkpb.Record{Body: &inkpb.Record_Header{Header: &inkpb.Header{Version: 1}}})
			protodelim.MarshalTo(&b, &inkpb.Record{Body: &inkpb.Record_Event{Event: &inkpb.Event{Device: "t", Seq: 1, Kind: &inkpb.Event_PageSet{PageSet: &inkpb.PageSet{Width: 21000, Height: 29700, Row: int32(p)}}}}})
			for s := 0; s < 400; s++ {
				st := &inkpb.StrokeAdded{Color: 0xff000000, Width: 40, X0: int32(1000 + rnd.Intn(18000)), Y0: int32(1000 + rnd.Intn(27000))}
				for k := 0; k < 40; k++ {
					st.Dx, st.Dy = append(st.Dx, int32(rnd.Intn(40)-10)), append(st.Dy, int32(rnd.Intn(60)-30))
				}
				protodelim.MarshalTo(&b, &inkpb.Record{Body: &inkpb.Record_Event{Event: &inkpb.Event{Device: "t", Seq: uint64(s + 2), Id: []byte(fmt.Sprintf("s%05d", s)), Kind: &inkpb.Event_StrokeAdded{StrokeAdded: st}}}})
			}
			must(0, os.WriteFile(filepath.Join(dir, fmt.Sprintf("page-%03d.stylog", p+1)), b.Bytes(), 0o644))
		}
	}
	took := func(name string, times int, f func()) {
		t.Helper()
		var m0, m1 runtime.MemStats
		runtime.ReadMemStats(&m0)
		start := time.Now()
		for i := 0; i < times; i++ {
			f()
		}
		d := time.Since(start) / time.Duration(times)
		runtime.ReadMemStats(&m1)
		fmt.Printf("%-34s %10.2f ms %9.1f MB\n", name, float64(d.Microseconds())/1000, float64(m1.TotalAlloc-m0.TotalAlloc)/float64(times)/1e6)
	}
	get := func(p string) func() {
		return func() {
			t.Helper()
			if r, b := e.req(t, "GET", p, nil); r.StatusCode != http.StatusOK {
				t.Fatalf("%s: %d %.200s", p, r.StatusCode, b)
			}
		}
	}
	took("first scan", 1, func() { must2(e.v.Rescan()) })
	took("first index", 1, func() { must(0, e.st.Reindex(e.v)) })
	took("start: scan", 1, func() { v := must(vault.Open(e.root)); v.SetNotebooks(true); must2(v.Rescan()) })
	took("start: index, nothing changed", 1, func() { must(0, e.st.Reindex(e.v)) })
	took("scan, nothing changed", 3, func() { must2(e.v.Rescan()) })
	took("list records", 5, func() { must(e.v.List()) })
	var id, book string
	for _, g := range must(e.v.List()) {
		if g.Dir != "" {
			book = g.ID
		} else {
			id = g.ID
		}
	}
	took("GET notes, 500", 5, get("/api/notes?limit=500"))
	took("GET notes, last 500", 5, get(fmt.Sprintf("/api/notes?limit=500&offset=%d", n-500)))
	took("GET notes in a folder", 5, get("/api/notes?limit=500&folder=Area%2003"))
	took("search", 5, get("/api/notes?q=lemma+quor"))
	took("open a note", 20, get("/api/notes/"+id))
	took("folders", 5, get("/api/folders"))
	took("tags", 5, get("/api/tags"))
	took("conflict count", 5, get("/api/conflicts?count=1"))
	took("status", 5, get("/api/status"))
	took("trash", 5, get("/api/trash"))
	took("missing", 5, get("/api/missing"))
	took("recovery", 3, get("/api/recovery"))
	took("nexus", 3, get("/api/nexus"))
	took("audire list", 3, get("/api/audire"))
	took("paths", 3, get("/api/paths"))
	took("ai", 3, get("/api/ai"))
	took("settings", 3, get("/api/settings"))
	took("notebook pages", 5, get("/api/notes/"+book+"/pages"))
	took("a page's picture", 5, get("/api/notes/"+book+"/pages/1"))
	took("export a notebook", 2, get("/api/notes/"+book+"/export.pdf"))
	_, ver, _ := e.v.ReadNote(id)
	k := 0
	took("save a note", 10, func() {
		k++
		r, b := e.req(t, "PUT", "/api/notes/"+id, map[string]any{"text": fmt.Sprintf("# Edited %d\n\n", k) + text(300), "base": ver})
		if r.StatusCode != http.StatusOK {
			t.Fatalf("%d %s", r.StatusCode, b)
		}
		_, ver, _ = e.v.ReadNote(id)
	})
	took("make a note", 10, func() {
		k++
		if r, b := e.req(t, "POST", "/api/notes", map[string]any{"path": fmt.Sprintf("New %d.md", k), "text": "# New"}); r.StatusCode != http.StatusCreated {
			t.Fatalf("%d %s", r.StatusCode, b)
		}
	})
	took("changes since the start", 3, func() { must2(e.v.Changes(0, 1<<30)) })
}

func must2[A, B any](a A, _ B, err error) A { return must(a, err) }
