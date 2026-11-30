package mobile

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"google.golang.org/protobuf/encoding/protodelim"

	"styli/core/internal/ink/inkpb"
)

func stroke(writer string) string {
	var b bytes.Buffer
	protodelim.MarshalTo(&b, &inkpb.Record{Body: &inkpb.Record_Event{Event: &inkpb.Event{Device: writer, Seq: 1, Id: []byte(writer),
		Kind: &inkpb.Event_StrokeAdded{StrokeAdded: &inkpb.StrokeAdded{Width: 30}}}}})
	return b.String()
}

// The app lists a conflict, previews and settles it, and the atrium is told.
func TestSettleFromTheApp(t *testing.T) {
	a, c, notes, app, id := notebookTablet(t)
	var head bytes.Buffer
	protodelim.MarshalTo(&head, &inkpb.Record{Body: &inkpb.Record_Header{Header: &inkpb.Header{Version: 1}}})
	start := head.String() + stroke("start")
	page, cp := nbDir+"/page-003.stylog", nbDir+"/conflict-page-003-0123456789abcdef.stylog"
	os.WriteFile(filepath.Join(notes, page), []byte(start+stroke("a")), 0o644)
	os.WriteFile(filepath.Join(notes, cp), []byte(start+stroke("b")), 0o644)
	list := func() (out struct {
		ID      string
		Flagged bool
		Clashes []clashJS
	}) {
		t.Helper()
		js, err := c.ClashesJSON(nbDir)
		if err == nil {
			err = json.Unmarshal([]byte(js), &out)
		}
		if err != nil {
			t.Fatal(err)
		}
		return
	}
	l := list()
	if l.ID != id || len(l.Clashes) != 1 || !l.Clashes[0].CanMerge || l.Clashes[0].Page != "page-003.stylog" {
		t.Fatalf("%+v", l)
	}
	x := l.Clashes[0]
	if b, err := c.MergedPage(id, x.Copy, x.CopyVersion, x.Page, x.PageVersion); err != nil || string(b) != start+stroke("a")+stroke("b") {
		t.Fatal(err)
	}
	settle := func(choice string) error {
		return c.SettleClash(id, x.Copy, x.CopyVersion, x.Page, x.PageVersion, choice)
	}
	app.mu.Lock()
	app.open[nbDir] = true
	app.mu.Unlock()
	if err := settle("merge"); err == nil || !exists(notes, cp) {
		t.Fatal("settled while open")
	}
	app.mu.Lock()
	app.open[nbDir] = false
	app.mu.Unlock()
	if err := settle("keep"); err == nil {
		t.Fatal("a choice it does not have")
	}
	if err := settle("both"); err != nil {
		t.Fatal(err)
	}
	if l := list(); l.Flagged || len(l.Clashes) != 0 || exists(notes, cp) || !exists(notes, nbDir+"/page-0039-0123456789abcdef.stylog") {
		t.Fatalf("%+v", l)
	}
	if err := settle("both"); err == nil || err.Error() != "it changed since; look at it again" {
		t.Fatal(err)
	}
	syncs(t, c)
	g, err := a.v.Get(id)
	if err != nil || g.Contested() || g.Conflict || len(g.Files) != 5 {
		t.Fatalf("%+v %v", g, err)
	}
	if _, err := c.ClashesJSON("Nowhere.ink"); err == nil {
		t.Fatal("no such note")
	}
}
