package mobile

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/encoding/protodelim"

	"styli/core/internal/ink/inkpb"
	"styli/core/internal/vault"
)

// oneStroke is a page log with one stroke on it.
func oneStroke(t *testing.T) string {
	t.Helper()
	var b bytes.Buffer
	for _, r := range []*inkpb.Record{
		{Body: &inkpb.Record_Header{Header: &inkpb.Header{Version: 1}}},
		{Body: &inkpb.Record_Event{Event: &inkpb.Event{Device: "t", Seq: 1, Kind: &inkpb.Event_PageSet{PageSet: &inkpb.PageSet{Width: 21000, Height: 29700}}}}},
		{Body: &inkpb.Record_Event{Event: &inkpb.Event{Device: "t", Seq: 2, Id: []byte("s"), Kind: &inkpb.Event_StrokeAdded{StrokeAdded: &inkpb.StrokeAdded{
			Color: 0xFF000000, Width: 100, X0: 2000, Y0: 5000, Dx: []int32{3000}, Dy: []int32{0}}}}}},
	} {
		if _, err := protodelim.MarshalTo(&b, r); err != nil {
			t.Fatal(err)
		}
	}
	return b.String()
}

type pageReader struct{ asked int }

func (p *pageReader) Complete(_, _, _, _, image string) (string, error) {
	p.asked++
	if image == "" {
		return "", os.ErrInvalid
	}
	return "Read on this device", nil
}
func (p *pageReader) Embed(string, string) (string, error) { return "[1,0]", nil }

func TestConvertReadsTheNotebookOnThisDevice(t *testing.T) {
	vault.Settle = 0
	notes, cfg := t.TempDir(), t.TempDir()
	write(t, notes, "Maths/N.ink/page-001.stylog", oneStroke(t))
	write(t, notes, "Maths/N.ink/note.json", `{"title":"N","kind":"ink","made":1}`)
	app := &openApp{open: map[string]bool{}}
	c, err := Open(notes, cfg, "Phone", logs{t}, app)
	if err != nil {
		t.Fatal(err)
	}
	c.v.SetNotebooks(true)
	t.Cleanup(c.Close)
	if _, _, err := c.v.Rescan(); err != nil {
		t.Fatal(err)
	}
	model := filepath.Join(t.TempDir(), "m.gguf")
	write(t, filepath.Dir(model), "m.gguf", "GGUF a sample model")
	if err := c.UseCustomLocalModel("vision", model, ""); err != nil {
		t.Fatal(err)
	}
	if err := c.SetLocalAITask("vision", true, "inapp", "", "", ""); err != nil {
		t.Fatal(err)
	}
	r := &pageReader{}
	c.SetNativeAIRunner(r)
	id, err := c.IDForPath("Maths/N.ink")
	if err != nil || id == "" {
		t.Fatal(id, err)
	}
	if _, err := c.ConvertNow(id); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for !written(t, notes, "Read on this device") {
		if time.Now().After(deadline) {
			p, _ := c.Conversion(id)
			t.Fatalf("not written after 10 s; asked %d times; progress %s", r.asked, p)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func written(t *testing.T, root, text string) bool {
	found := false
	filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err == nil && strings.HasSuffix(p, ".md") {
			b, _ := os.ReadFile(p)
			found = found || strings.Contains(string(b), text)
		}
		return nil
	})
	return found
}
