package mobile

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/encoding/protodelim"

	"styli/core/internal/aiqueue"
	"styli/core/internal/ink/inkpb"
	"styli/core/internal/settings"
	"styli/core/internal/syncsrv"
	"styli/core/internal/vault"
)

// The whole way: a page written on the tablet, read by the atrium's reader because the tablet asked, and its Markdown
// back on the tablet once the notebook is closed. An edit of it on the tablet survives the next reading.
func TestConvertFromTheTablet(t *testing.T) {
	says := make(chan string, 10)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": <-says}}}})
	}))
	defer srv.Close()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	atriumAI = func(v *vault.Vault) syncsrv.Converter {
		set, err := settings.Open(v.Root(), t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		h := set.Hub()
		h.AI.Conversion = settings.Reader{Server: srv.URL, Model: "m"}
		set.SetHub(h)
		q, err := aiqueue.Open(t.TempDir(), v, set, nil, aiqueue.Options{Poll: 10 * time.Millisecond})
		if err != nil {
			t.Fatal(err)
		}
		q.Scan() // so that what the tablet brings is new
		go func() { q.Run(ctx); q.Close(); close(done) }()
		return q
	}
	t.Cleanup(func() { atriumAI = nil })
	_, c, notes, app, id := notebookTablet(t)
	t.Cleanup(func() { cancel(); <-done })

	page := func(x int32) string {
		var b bytes.Buffer
		for _, r := range []*inkpb.Record{
			{Body: &inkpb.Record_Header{Header: &inkpb.Header{Version: 1}}},
			{Body: &inkpb.Record_Event{Event: &inkpb.Event{Device: "t", Seq: 1, Id: []byte("s"), Kind: &inkpb.Event_StrokeAdded{StrokeAdded: &inkpb.StrokeAdded{Color: 0xFF000000, Width: 90, X0: x, Y0: 900, Dx: []int32{900}, Dy: []int32{0}}}}}},
		} {
			protodelim.MarshalTo(&b, r)
		}
		return b.String()
	}
	convert := func(text string) {
		t.Helper()
		says <- text
		if _, err := c.ConvertNow(id); err != nil {
			t.Fatal(err)
		}
		for end := time.Now().Add(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
			s, err := c.Conversion(id)
			if err != nil {
				t.Fatal(err)
			}
			var p aiqueue.Progress
			json.Unmarshal([]byte(s), &p)
			if !p.Converting && p.Total == 0 {
				return
			}
			if time.Now().After(end) {
				t.Fatal(s)
			}
		}
	}
	md := func() string { b, _ := os.ReadFile(filepath.Join(notes, nbDir, "N.md")); return string(b) }

	write(t, notes, nbDir+"/page-001.stylog", page(100))
	app.mu.Lock()
	app.open[nbDir] = true // the person has it open: the strokes go up, the text waits
	app.mu.Unlock()
	convert("one\n\ntwo")
	syncs(t, c)
	if md() != "" {
		t.Fatal("written into an open notebook")
	}
	app.mu.Lock()
	app.open[nbDir] = false
	app.mu.Unlock()
	syncs(t, c)
	if !strings.HasSuffix(md(), "one\n\ntwo\n\n") {
		t.Fatalf("%q", md())
	}
	write(t, notes, nbDir+"/N.md", strings.Replace(md(), "two", "TWO!", 1))
	write(t, notes, nbDir+"/page-001.stylog", page(5000))
	convert("one\n\ntwo\nthree")
	syncs(t, c)
	if !strings.HasSuffix(md(), "one\n\nTWO!\nthree\n\n") {
		t.Fatalf("%q", md())
	}
}
